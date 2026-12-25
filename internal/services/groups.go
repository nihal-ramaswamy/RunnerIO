package services

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/nihal-ramaswamy/RunnerIO/internal/constants"
	dtoschema "github.com/nihal-ramaswamy/RunnerIO/internal/dto/schema"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

var (
	ErrGroupNotFound  = errors.New("group not found")
	ErrAlreadyMember  = errors.New("already a member of this group")
	ErrGroupFull      = errors.New("group is full")
	ErrAlreadyStarted = errors.New("the game has already started")
	ErrNotOwner       = errors.New("only the owner of the group can start the game")
)

// notStarted also matches groups that were made before games had a start time
var notStarted = bson.M{"$in": bson.A{0, nil}}

func groupCollection(mongoClient *mongo.Client) *mongo.Collection {
	return mongoClient.Database(constants.RUNNER_DATABASE).Collection(constants.RUNNER_GROUP_COLLECTION)
}

func GetGroup(ctx context.Context, mongoClient *mongo.Client, groupCode string) (dtoschema.RunnerGroupSchema, error) {
	var group dtoschema.RunnerGroupSchema
	err := groupCollection(mongoClient).FindOne(ctx, bson.M{"groupcode": groupCode}).Decode(&group)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return group, ErrGroupNotFound
	}
	return group, err
}

// JoinGroup adds one member. MongoDB checks and changes the group in one step,
// so people who join at the same moment cannot overwrite each other.
func JoinGroup(ctx context.Context, mongoClient *mongo.Client, groupCode, sub string) error {
	lastPlace := fmt.Sprintf("members.%d", constants.MAX_GROUP_MEMBERS-1)
	result, err := groupCollection(mongoClient).UpdateOne(ctx,
		bson.M{
			"groupcode": groupCode,
			"members":   bson.M{"$ne": sub},
			lastPlace:   bson.M{"$exists": false},
			"startedat": notStarted,
		},
		bson.M{"$push": bson.M{"members": sub}})
	if err != nil {
		return err
	}
	if result.ModifiedCount == 1 {
		return nil
	}

	// Find out why
	group, err := GetGroup(ctx, mongoClient, groupCode)
	switch {
	case err != nil:
		return err
	case group.IsMember(sub):
		return ErrAlreadyMember
	case group.StartedAt != 0:
		return ErrAlreadyStarted
	default:
		return ErrGroupFull
	}
}

// StartGame starts the timer. Only the owner can, and only once.
func StartGame(ctx context.Context, mongoClient *mongo.Client, groupCode, sub string, length time.Duration) (dtoschema.RunnerGroupSchema, error) {
	now := time.Now()
	var group dtoschema.RunnerGroupSchema
	err := groupCollection(mongoClient).FindOneAndUpdate(ctx,
		bson.M{"groupcode": groupCode, "owner": sub, "startedat": notStarted},
		bson.M{"$set": bson.M{"startedat": now.UnixMilli(), "endsat": now.Add(length).UnixMilli()}},
		options.FindOneAndUpdate().SetReturnDocument(options.After),
	).Decode(&group)
	if !errors.Is(err, mongo.ErrNoDocuments) {
		return group, err
	}

	// Find out why
	group, err = GetGroup(ctx, mongoClient, groupCode)
	switch {
	case err != nil:
		return group, err
	case group.Owner != sub:
		return group, ErrNotOwner
	default:
		return group, ErrAlreadyStarted
	}
}

// saveResult makes the ranking final.
func saveResult(ctx context.Context, mongoClient *mongo.Client, groupCode string, ranking []dtoschema.RunnerScore) error {
	_, err := groupCollection(mongoClient).UpdateOne(ctx,
		bson.M{"groupcode": groupCode},
		bson.M{"$set": bson.M{"finished": true, "ranking": ranking}})
	return err
}

// gamesToFinish returns the groups whose timer ended before the given time, and that have no result yet.
func gamesToFinish(ctx context.Context, mongoClient *mongo.Client, before time.Time) ([]string, error) {
	cursor, err := groupCollection(mongoClient).Find(ctx, bson.M{
		"endsat":   bson.M{"$gt": 0, "$lte": before.UnixMilli()},
		"finished": bson.M{"$ne": true},
	})
	if err != nil {
		return nil, err
	}
	groups := []dtoschema.RunnerGroupSchema{}
	if err := cursor.All(ctx, &groups); err != nil {
		return nil, err
	}
	codes := []string{}
	for _, group := range groups {
		codes = append(codes, group.GroupCode)
	}
	return codes, nil
}
