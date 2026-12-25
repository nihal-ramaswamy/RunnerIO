package services

import (
	"context"
	"errors"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/nihal-ramaswamy/RunnerIO/internal/constants"
	"github.com/nihal-ramaswamy/RunnerIO/internal/dto"
	dtoschema "github.com/nihal-ramaswamy/RunnerIO/internal/dto/schema"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
	"go.uber.org/zap"
)

var ErrBadName = errors.New("a name must have 1 to 30 characters")

func userCollection(mongoClient *mongo.Client) *mongo.Collection {
	return mongoClient.Database(constants.RUNNER_DATABASE).Collection(constants.RUNNER_USER_COLLECTION)
}

// GetUser returns a user and their name. The first time, the name comes from Auth0, through getUserInfo.
// It works without Auth0 too. Then the user has the default name for now.
func GetUser(ctx context.Context, mongoClient *mongo.Client, sub string, getUserInfo func() (*dto.UserData, error), log *zap.Logger) (dtoschema.Member, error) {
	user := dtoschema.Member{ID: sub, Name: constants.DEFAULT_NAME}
	err := userCollection(mongoClient).FindOne(ctx, bson.M{"_id": sub}).Decode(&user)
	if err == nil || !errors.Is(err, mongo.ErrNoDocuments) {
		return user, err
	}

	userInfo, err := getUserInfo()
	if err != nil {
		log.Error("Failed to get the name of a user, trying again next time", zap.Error(err))
		return user, nil
	}
	user.Name = defaultName(userInfo)
	// Never replaces a name that the user has just chosen
	_, err = userCollection(mongoClient).UpdateOne(ctx,
		bson.M{"_id": sub},
		bson.M{"$setOnInsert": bson.M{"name": user.Name}},
		options.Update().SetUpsert(true))
	return user, err
}

// defaultName never returns an email address, because everyone in the group can see it.
func defaultName(userInfo *dto.UserData) string {
	name, _, _ := strings.Cut(userInfo.Nickname, "@")
	if runes := []rune(name); len(runes) > constants.MAX_NAME_LENGTH {
		name = string(runes[:constants.MAX_NAME_LENGTH])
	}
	name, err := cleanName(name)
	if err != nil {
		return constants.DEFAULT_NAME
	}
	return name
}

func cleanName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > constants.MAX_NAME_LENGTH || strings.ContainsFunc(name, unicode.IsControl) {
		return "", ErrBadName
	}
	return name, nil
}

func SetName(ctx context.Context, mongoClient *mongo.Client, sub, name string) (dtoschema.Member, error) {
	name, err := cleanName(name)
	if err != nil {
		return dtoschema.Member{}, err
	}
	_, err = userCollection(mongoClient).UpdateOne(ctx,
		bson.M{"_id": sub},
		bson.M{"$set": bson.M{"name": name}},
		options.Update().SetUpsert(true))
	return dtoschema.Member{ID: sub, Name: name}, err
}

// GetMembers returns the names of the members of a group, in the order that they joined.
func GetMembers(ctx context.Context, mongoClient *mongo.Client, group dtoschema.RunnerGroupSchema) ([]dtoschema.Member, error) {
	cursor, err := userCollection(mongoClient).Find(ctx, bson.M{"_id": bson.M{"$in": group.Members}})
	if err != nil {
		return nil, err
	}
	users := []dtoschema.Member{}
	if err := cursor.All(ctx, &users); err != nil {
		return nil, err
	}

	members := []dtoschema.Member{}
	for _, sub := range group.Members {
		i := slices.IndexFunc(users, func(user dtoschema.Member) bool { return user.ID == sub })
		if i == -1 || users[i].Name == "" {
			members = append(members, dtoschema.Member{ID: sub, Name: constants.DEFAULT_NAME})
			continue
		}
		members = append(members, users[i])
	}
	return members, nil
}

// GetGroupsOf returns the groups that a user is in, newest first. A limit of 0 returns all of them.
func GetGroupsOf(ctx context.Context, mongoClient *mongo.Client, sub string, limit int64) ([]dtoschema.RunnerGroupSchema, error) {
	cursor, err := groupCollection(mongoClient).Find(ctx,
		bson.M{"members": sub},
		options.Find().SetSort(bson.D{{Key: "createdat", Value: -1}}).SetLimit(limit))
	if err != nil {
		return nil, err
	}
	groups := []dtoschema.RunnerGroupSchema{}
	err = cursor.All(ctx, &groups)
	return groups, err
}
