package services

import (
	"context"
	"slices"

	"github.com/nihal-ramaswamy/RunnerIO/internal/constants"
	dtoschema "github.com/nihal-ramaswamy/RunnerIO/internal/dto/schema"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
	"go.uber.org/zap"
)

// MarkForDeletion asks the engine to delete everything about a user. The engine does it, because it has
// the running games in memory. It is saved in MongoDB, so it still happens if the engine is down now.
func MarkForDeletion(ctx context.Context, mongoClient *mongo.Client, sub string) error {
	_, err := userCollection(mongoClient).UpdateOne(ctx,
		bson.M{"_id": sub},
		bson.M{"$set": bson.M{"deleted": true}, "$unset": bson.M{"name": ""}},
		options.Update().SetUpsert(true))
	return err
}

// deleteUsers deletes the users who asked for it. If that fails, it tries again later.
func (e *engine) deleteUsers(ctx context.Context) {
	cursor, err := userCollection(e.mongoClient).Find(ctx, bson.M{"deleted": true})
	if err != nil {
		e.log.Error("Failed to look for deleted users", zap.Error(err))
		return
	}
	users := []dtoschema.Member{}
	if err := cursor.All(ctx, &users); err != nil {
		e.log.Error("Failed to look for deleted users", zap.Error(err))
		return
	}
	for _, user := range users {
		if err := noPanic(func() error { return e.deleteUser(ctx, user.ID) }); err != nil {
			e.log.Error("Failed to delete a user, trying again", zap.Error(err))
		}
	}
}

/*
deleteUser deletes the name, the points and the land of a user, and takes them out of their groups.
  - In a running game their land becomes free.
  - In an old result they stay in their place without their id, so the others keep theirs.
  - If they own a group, the member who joined first after them gets it. An empty group is deleted.

It can stop halfway and start again, because a group no longer has the user once it is done.
*/
func (e *engine) deleteUser(ctx context.Context, sub string) error {
	points := e.mongoClient.Database(constants.RUNNER_DATABASE).Collection(constants.RUNNER_LIVE_LINES_COLLECTION)
	if _, err := points.DeleteMany(ctx, bson.M{"sender": sub}); err != nil {
		return err
	}

	groups, err := GetGroupsOf(ctx, e.mongoClient, sub, 0)
	if err != nil {
		return err
	}
	for _, group := range groups {
		delete(e.groups, group.GroupCode) // loaded again without the user when the next point comes
		if err := e.deleteFromGroup(ctx, group, sub); err != nil {
			return err
		}
	}
	// Last, because this is how a second try finds the user
	if _, err := userCollection(e.mongoClient).DeleteOne(ctx, bson.M{"_id": sub}); err != nil {
		return err
	}
	e.log.Info("Deleted a user", zap.Int("groups", len(groups)))
	return nil
}

func (e *engine) deleteFromGroup(ctx context.Context, group dtoschema.RunnerGroupSchema, sub string) error {
	saved, err := loadGroupMap(ctx, constants.RUNNER_POLYGON_COLLECTION, e.mongoClient, group.GroupCode)
	if err != nil {
		return err
	}
	if saved.removeRunner(sub) {
		if err := saveGroupMap(ctx, constants.RUNNER_POLYGON_COLLECTION, e.mongoClient, saved); err != nil {
			return err
		}
	}

	collection := groupCollection(e.mongoClient)
	filter := bson.M{"groupcode": group.GroupCode}
	withoutUser(&group, sub)
	changes := bson.M{"owner": group.Owner}
	if group.Finished {
		changes["ranking"] = group.Ranking
	}
	if _, err := collection.UpdateOne(ctx, filter, bson.M{"$set": changes}); err != nil {
		return err
	}
	// Last, because this is how a second try finds the groups that are left.
	// $pull keeps someone who joins at this moment
	if _, err := collection.UpdateOne(ctx, filter, bson.M{"$pull": bson.M{"members": sub}}); err != nil {
		return err
	}

	deleted, err := collection.DeleteOne(ctx, bson.M{"groupcode": group.GroupCode, "members": bson.M{"$size": 0}})
	if err != nil {
		return err
	}
	if deleted.DeletedCount == 1 {
		_, err := e.mongoClient.Database(constants.RUNNER_DATABASE).Collection(constants.RUNNER_POLYGON_COLLECTION).
			DeleteOne(ctx, bson.M{"_id": group.GroupCode})
		if err != nil {
			return err
		}
		return e.redisClient.Del(ctx, liveMapKey(group.GroupCode)).Err()
	}

	// Show the others the map without the user
	group, err = GetGroup(ctx, e.mongoClient, group.GroupCode)
	if err != nil {
		return err
	}
	if group.Owner == "" { // someone joined just after the last member left
		group.Owner = group.Members[0]
		if _, err := collection.UpdateOne(ctx, filter, bson.M{"$set": bson.M{"owner": group.Owner}}); err != nil {
			return err
		}
	}
	state, err := loadGroupState(ctx, e.mongoClient, group, e.log)
	if err != nil {
		return err
	}
	return saveLiveMap(ctx, e.redisClient, state)
}

// removeRunner returns false if the runner was not on the map.
func (m *groupMap) removeRunner(sub string) bool {
	_, used := m.Used[sub]
	_, lost := m.Lost[sub]
	before := len(m.Polygons)
	m.Polygons = slices.DeleteFunc(m.Polygons, func(p dtoschema.PolygonData) bool { return p.Runner == sub })
	delete(m.Used, sub)
	delete(m.Lost, sub)
	return used || lost || len(m.Polygons) != before
}

func withoutUser(group *dtoschema.RunnerGroupSchema, sub string) {
	group.Members = slices.DeleteFunc(slices.Clone(group.Members), func(member string) bool { return member == sub })
	if group.Owner == sub {
		group.Owner = ""
		if len(group.Members) > 0 {
			group.Owner = group.Members[0]
		}
	}
	for i, score := range group.Ranking {
		if score.Runner == sub {
			group.Ranking[i].Runner = constants.DELETED_USER
		}
	}
}
