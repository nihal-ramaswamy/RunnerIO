package services

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/nihal-ramaswamy/RunnerIO/internal/constants"
	dtoschema "github.com/nihal-ramaswamy/RunnerIO/internal/dto/schema"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
	"go.uber.org/zap"
)

// Stores all polygons for a particular group. Additionally stores a timestamp for a runner's last used point
type groupMap struct {
	GroupCode string                  `bson:"_id"`
	Polygons  []dtoschema.PolygonData `bson:"polygons"`
	Used      map[string][]usedSpan   `bson:"used"` // runner -> parts of the line that loops have used up
	Lost      map[string]time.Time    `bson:"lost"` // runner -> their trail up to this time was lost when someone crossed it
}

func loadGroupMap(ctx context.Context, collection string, mongoClient *mongo.Client, groupCode string) (groupMap, error) {
	coll := mongoClient.Database(constants.RUNNER_DATABASE).Collection(collection)
	saved := groupMap{GroupCode: groupCode}
	err := coll.FindOne(ctx, bson.M{"_id": groupCode}).Decode(&saved)
	if err != nil && !errors.Is(err, mongo.ErrNoDocuments) {
		return groupMap{}, err
	}
	if saved.Used == nil {
		saved.Used = map[string][]usedSpan{} // writing to a nil map panics
	}
	if saved.Lost == nil {
		saved.Lost = map[string]time.Time{}
	}
	return saved, nil
}

func saveGroupMap(ctx context.Context, collection string, mongoClient *mongo.Client, saved groupMap) error {
	coll := mongoClient.Database(constants.RUNNER_DATABASE).Collection(collection)

	_, err := coll.ReplaceOne(ctx,
		bson.M{"_id": saved.GroupCode}, saved,
		options.Replace().SetUpsert(true))
	return err
}

func getLiveLinesDataFromMongo(ctx context.Context, mongoClient *mongo.Client, groupCode string, log *zap.Logger) ([]dtoschema.LiveLinesData, error) {
	return getData[dtoschema.LiveLinesData](ctx, mongoClient, groupCode, log, constants.RUNNER_LIVE_LINES_COLLECTION)
}

func getPolygonDataFromMongo(ctx context.Context, mongoClient *mongo.Client, groupCode string, log *zap.Logger) ([]dtoschema.PolygonData, error) {
	return getData[dtoschema.PolygonData](ctx, mongoClient, groupCode, log, constants.RUNNER_POLYGON_COLLECTION)
}

func segregatePointsByUser(liveLinesData []dtoschema.LiveLinesData) map[string][]dtoschema.LiveLinesData {
	mapOfLiveLinesForEachUSer := make(map[string][]dtoschema.LiveLinesData)
	for _, liveLine := range liveLinesData {
		mapOfLiveLinesForEachUSer[liveLine.Sender] = append(mapOfLiveLinesForEachUSer[liveLine.Sender], liveLine)
	}
	for userSub, liveLines := range mapOfLiveLinesForEachUSer {
		slices.SortFunc(liveLines, func(a, b dtoschema.LiveLinesData) int {
			return a.Time.Compare(b.Time)
		})
		mapOfLiveLinesForEachUSer[userSub] = liveLines
	}
	return mapOfLiveLinesForEachUSer
}

func createUserPolygonsMap(mapOfLiveLinesForEachUSer map[string][]dtoschema.LiveLinesData, runProcessorConfig RunProcessorConfig) map[string][][]dtoschema.LiveLinesData {
	mapOfPolygonsForEachUser := make(map[string][][]dtoschema.LiveLinesData)

	for userSub, liveLines := range mapOfLiveLinesForEachUSer {
		if !IsCycle(&liveLines, &runProcessorConfig) {
			continue
		}
		mapOfPolygonsForEachUser[userSub] = append(mapOfPolygonsForEachUser[userSub], liveLines)
	}
	return mapOfPolygonsForEachUser
}

func addPolygonsToNewPolygonArray(polygonData []dtoschema.PolygonData, mapOfPolygonsForEachUser map[string][][]dtoschema.LiveLinesData) []dtoschema.PolygonData {
	newPolygons := []dtoschema.PolygonData{}
	for _, polygon := range polygonData {
		newPolygons = append(newPolygons, polygon)
	}
	for _, polygons := range mapOfPolygonsForEachUser {
		for _, polygon := range polygons {
			newPolygons = append(newPolygons, dtoschema.ToPolygonData(&polygon))
		}
	}
	return newPolygons
}
