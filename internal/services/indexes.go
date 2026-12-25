package services

import (
	"context"

	"github.com/nihal-ramaswamy/RunnerIO/internal/constants"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.uber.org/zap"
)

// CreateIndexes makes the lookups fast. Without them, MongoDB reads every group and every point ever saved.
// It does nothing if they are already there.
func CreateIndexes(ctx context.Context, mongoClient *mongo.Client, log *zap.Logger) {
	indexes := []struct{ collection, field string }{
		{constants.RUNNER_GROUP_COLLECTION, "groupcode"},
		{constants.RUNNER_GROUP_COLLECTION, "members"},
		{constants.RUNNER_GROUP_COLLECTION, "endsat"},
		{constants.RUNNER_LIVE_LINES_COLLECTION, "group_code"},
		{constants.RUNNER_LIVE_LINES_COLLECTION, "sender"},
		{constants.RUNNER_USER_COLLECTION, "deleted"},
	}
	for _, index := range indexes {
		collection := mongoClient.Database(constants.RUNNER_DATABASE).Collection(index.collection)
		_, err := collection.Indexes().CreateOne(ctx, mongo.IndexModel{Keys: bson.D{{Key: index.field, Value: 1}}})
		if err != nil {
			log.Error("Failed to create index", zap.String("field", index.field), zap.Error(err))
		}
	}
}
