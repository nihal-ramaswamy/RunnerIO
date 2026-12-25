package services

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"time"

	"github.com/nihal-ramaswamy/RunnerIO/internal/constants"
	dtoschema "github.com/nihal-ramaswamy/RunnerIO/internal/dto/schema"
	"github.com/redis/go-redis/v9"
	"go.mongodb.org/mongo-driver/mongo"
	"go.uber.org/zap"
)

/*
The live map of a group is cached in Redis. The engine updates it every LIVE_MAP_REFRESH,
and the service sends it to the phones. The version tells the service if there is anything new.
*/

const (
	liveMapData    = "data"
	liveMapVersion = "version"
)

func liveMapKey(groupCode string) string {
	return "live_map:" + groupCode
}

func newVersion() string {
	return strconv.FormatInt(time.Now().UnixNano(), 10)
}

// saveLiveMap replaces the cached map.
func saveLiveMap(ctx context.Context, redisClient *redis.Client, state *groupState) error {
	data, err := json.Marshal(state.response(time.Now()))
	if err != nil {
		return err
	}
	key := liveMapKey(state.Group.GroupCode)
	_, err = redisClient.TxPipelined(ctx, func(pipe redis.Pipeliner) error {
		pipe.HSet(ctx, key, liveMapData, data, liveMapVersion, newVersion())
		pipe.Expire(ctx, key, constants.LIVE_MAP_EXPIRY)
		return nil
	})
	return err
}

// GetLiveMap returns the cached map and its version. The data is nil if the phone already has that version.
func GetLiveMap(
	ctx context.Context,
	redisClient *redis.Client,
	mongoClient *mongo.Client,
	groupCode, seen string,
	log *zap.Logger) ([]byte, string, error) {
	key := liveMapKey(groupCode)
	version, err := redisClient.HGet(ctx, key, liveMapVersion).Result()
	if errors.Is(err, redis.Nil) {
		if err := fillLiveMap(ctx, redisClient, mongoClient, groupCode, log); err != nil {
			return nil, "", err
		}
	} else if err != nil {
		return nil, "", err
	} else if version == seen {
		return nil, seen, nil
	}

	values, err := redisClient.HMGet(ctx, key, liveMapData, liveMapVersion).Result()
	if err != nil {
		return nil, "", err
	}
	data, ok := values[0].(string)
	version, hasVersion := values[1].(string)
	if !ok || !hasVersion {
		return nil, "", errors.New("the cached map is not complete yet")
	}
	return []byte(data), version, nil
}

// fillLiveMap makes the cached map from MongoDB, for a group that has none.
// It never replaces one that the engine has just saved.
func fillLiveMap(ctx context.Context, redisClient *redis.Client, mongoClient *mongo.Client, groupCode string, log *zap.Logger) error {
	group, err := GetGroup(ctx, mongoClient, groupCode)
	if err != nil {
		return err
	}
	state, err := loadGroupState(ctx, mongoClient, group, log)
	if err != nil {
		return err
	}
	data, err := json.Marshal(state.response(time.Now()))
	if err != nil {
		return err
	}
	key := liveMapKey(groupCode)
	_, err = redisClient.TxPipelined(ctx, func(pipe redis.Pipeliner) error {
		pipe.HSetNX(ctx, key, liveMapData, data)
		pipe.HSetNX(ctx, key, liveMapVersion, newVersion())
		pipe.Expire(ctx, key, constants.LIVE_MAP_EXPIRY)
		return nil
	})
	return err
}

// ShowGameStart puts the started game on the cached map, so phones see it at once.
func ShowGameStart(ctx context.Context, redisClient *redis.Client, mongoClient *mongo.Client, group dtoschema.RunnerGroupSchema, log *zap.Logger) error {
	state, err := loadGroupState(ctx, mongoClient, group, log)
	if err != nil {
		return err
	}
	return saveLiveMap(ctx, redisClient, state)
}
