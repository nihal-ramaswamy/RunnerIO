package services

import (
	"context"
	"math"

	"github.com/nihal-ramaswamy/RunnerIO/internal/constants"
	dtoschema "github.com/nihal-ramaswamy/RunnerIO/internal/dto/schema"
	"go.mongodb.org/mongo-driver/mongo"
	"go.uber.org/zap"
)

func AreaProcessor(ctx context.Context, groupCode string, mongoClient *mongo.Client, log *zap.Logger) (map[string]float64, error) {
	saved, err := loadGroupMap(ctx, constants.RUNNER_POLYGON_COLLECTION, mongoClient, groupCode)

	if err != nil {
		log.Error("Failed to get polygon data from mongo", zap.Error(err))
		return nil, err
	}

	return areaByRunner(saved.Polygons), nil
}

// areaByRunner adds up each runner's land in square metres.
func areaByRunner(polygons []dtoschema.PolygonData) map[string]float64 {
	areaForEachUser := make(map[string]float64)
	for _, polygon := range polygons {
		areaForEachUser[polygon.Runner] += areaInSquareMetres(polygon)
	}
	return areaForEachUser
}

// Shoelace formula
func getPolygonArea(coords []dtoschema.CoordinateStruct) float64 {
	coords = sortPointsByDistance(coords)
	area := 0.0

	for i := 0; i < len(coords); i++ {
		x1 := coords[i].X
		y1 := coords[i].Y
		x2 := coords[(i+1)%len(coords)].X
		y2 := coords[(i+1)%len(coords)].Y

		area += (x1*y2 - x2*y1)
	}

	return math.Abs(area / 2)
}
