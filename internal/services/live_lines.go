package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	amqpconfig "github.com/nihal-ramaswamy/RunnerIO/internal/config/amqp"
	"github.com/nihal-ramaswamy/RunnerIO/internal/constants"
	dtoschema "github.com/nihal-ramaswamy/RunnerIO/internal/dto/schema"
	"github.com/rabbitmq/amqp091-go"
	"github.com/redis/go-redis/v9"
	"go.mongodb.org/mongo-driver/mongo"
	"go.uber.org/zap"
)

const retryDelay = 2 * time.Second

// engine reads the points of all games, one at a time. Everything runs in one goroutine, so it needs no locks.
type engine struct {
	amqpConfig  *amqpconfig.AmqpConfig
	mongoClient *mongo.Client
	redisClient *redis.Client
	log         *zap.Logger

	groups    map[string]*groupState // the games being played now
	finishing map[string]bool        // games with a finish message on the queue
	failing   map[string]bool        // games whose last message could not be processed
}

// maxTries is how often a message is tried while MongoDB works. After that something is wrong with the message.
const maxTries = 3

// PersistAuditData saves every point, updates the map of its group and finishes games when their timer ends.
func PersistAuditData(
	ctx context.Context,
	amqpConfig *amqpconfig.AmqpConfig,
	mongoClient *mongo.Client,
	redisClient *redis.Client,
	log *zap.Logger) {
	e := &engine{
		amqpConfig:  amqpConfig,
		mongoClient: mongoClient,
		redisClient: redisClient,
		log:         log,
		groups:      map[string]*groupState{},
		failing:     map[string]bool{},
	}

	CreateIndexes(ctx, mongoClient, log)

	for {
		msgs, err := amqpConfig.Consume()
		if err != nil {
			log.Error("Failed to read the queue, retrying", zap.Error(err))
			time.Sleep(retryDelay)
			continue
		}
		log.Info("Waiting for messages. To exit press CTRL+C")
		e.finishing = map[string]bool{}
		e.run(ctx, msgs)
		log.Error("Lost the connection to RabbitMQ, connecting again")
	}
}

// run returns when the connection to RabbitMQ is lost.
func (e *engine) run(ctx context.Context, msgs <-chan amqp091.Delivery) {
	refresh := time.NewTicker(constants.LIVE_MAP_REFRESH)
	defer refresh.Stop()
	timers := time.NewTicker(time.Second)
	defer timers.Stop()

	for {
		select {
		case d, ok := <-msgs:
			if !ok {
				return
			}
			e.handle(ctx, d)
		case <-refresh.C:
			e.refreshLiveMaps(ctx)
		case <-timers.C:
			e.queueFinishedGames(ctx)
			e.deleteUsers(ctx)
		}
	}
}

func (e *engine) handle(ctx context.Context, d amqp091.Delivery) {
	// A new variable for every message. Otherwise a message without some fields gets those of the one before.
	var message dtoschema.QueueMessage
	if err := json.Unmarshal(d.Body, &message); err != nil {
		e.log.Error("Failed to unmarshal message", zap.Error(err))
		d.Nack(false, false)
		return
	}

	process := e.addPoint
	if message.Finish {
		process = e.finishGame
	}
	e.process(ctx, message, process)

	if err := d.Ack(false); err != nil {
		e.log.Error("Failed to ack message", zap.Error(err))
	}
}

// process tries a message until it works. While MongoDB is down it waits, so no point is lost.
// If MongoDB works and the message still fails, it is skipped, so one broken game cannot stop all the others.
func (e *engine) process(ctx context.Context, message dtoschema.QueueMessage, process func(context.Context, dtoschema.QueueMessage) error) {
	code := message.GroupCode
	for try := 1; ; try++ {
		err := noPanic(func() error { return process(ctx, message) })
		if err == nil {
			delete(e.failing, code)
			return
		}
		e.log.Error("Failed to process message", zap.String("groupcode", code), zap.Error(err))
		// What is in memory may not match MongoDB now, so load it again
		delete(e.groups, code)

		if e.mongoWorks(ctx) && (try >= maxTries || e.failing[code]) {
			e.log.Error("Skipping a message", zap.String("groupcode", code), zap.Any("message", message.ID))
			e.failing[code] = true // the next one gets one try only
			return
		}
		time.Sleep(retryDelay)
	}
}

func (e *engine) mongoWorks(ctx context.Context) bool {
	ctx, cancel := context.WithTimeout(ctx, retryDelay)
	defer cancel()
	return e.mongoClient.Ping(ctx, nil) == nil
}

func noPanic(run func() error) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("panic: %v", r)
		}
	}()
	return run()
}

// state returns the group from memory, or from MongoDB the first time. It is nil if the game is not being played.
func (e *engine) state(ctx context.Context, groupCode string) (*groupState, error) {
	state, ok := e.groups[groupCode]
	if !ok {
		group, err := GetGroup(ctx, e.mongoClient, groupCode)
		if errors.Is(err, ErrGroupNotFound) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		if group.StartedAt == 0 || group.Finished {
			return nil, nil
		}
		state, err = loadGroupState(ctx, e.mongoClient, group, e.log)
		if err != nil {
			return nil, err
		}
		e.groups[groupCode] = state
	}
	state.LastUsed = time.Now()
	return state, nil
}

func (e *engine) addPoint(ctx context.Context, message dtoschema.QueueMessage) error {
	state, err := e.state(ctx, message.GroupCode)
	if err != nil {
		return err
	}
	if state == nil || !state.Group.Accepts(message.ArrivedAt) || !state.Group.IsMember(message.Sender) {
		e.log.Info("Skipping a point from outside the game", zap.String("groupcode", message.GroupCode))
		return nil
	}
	ok, mapChanged := state.accepts(message.LiveLinesData, GameConfig())
	if !ok {
		e.log.Info("Skipping a point that is too far away", zap.String("groupcode", message.GroupCode), zap.String("runner", message.Sender))
		return nil
	}
	if mapChanged {
		if err := saveGroupMap(ctx, constants.RUNNER_POLYGON_COLLECTION, e.mongoClient, state.Map); err != nil {
			return err
		}
	}

	points := e.mongoClient.Database(constants.RUNNER_DATABASE).Collection(constants.RUNNER_LIVE_LINES_COLLECTION)
	if _, err := points.InsertOne(ctx, message); err != nil && !mongo.IsDuplicateKeyError(err) {
		return err
	}

	if state.addPoint(message.LiveLinesData, GameConfig(), e.log) {
		return saveGroupMap(ctx, constants.RUNNER_POLYGON_COLLECTION, e.mongoClient, state.Map)
	}
	return nil
}

// queueFinishedGames puts a finish message on the queue for every game whose timer has ended.
// The queue keeps its order, so the engine reads that message after the last point of the game.
func (e *engine) queueFinishedGames(ctx context.Context) {
	codes, err := gamesToFinish(ctx, e.mongoClient, time.Now().Add(-constants.FINISH_DELAY))
	if err != nil {
		e.log.Error("Failed to look for finished games", zap.Error(err))
		return
	}
	for _, code := range codes {
		if e.finishing[code] {
			continue
		}
		data, err := json.Marshal(dtoschema.QueueMessage{
			LiveLinesData: dtoschema.LiveLinesData{GroupCode: code},
			Finish:        true,
		})
		if err == nil {
			err = e.amqpConfig.Publish(data)
		}
		if err != nil {
			e.log.Error("Failed to finish game, retrying", zap.String("groupcode", code), zap.Error(err))
			continue
		}
		e.finishing[code] = true
	}
}

func (e *engine) finishGame(ctx context.Context, message dtoschema.QueueMessage) error {
	state, err := e.state(ctx, message.GroupCode)
	if err != nil || state == nil {
		return err // nil if the game already has its result
	}

	state.Group.Ranking = state.ranking()
	state.Group.Finished = true
	if err := saveResult(ctx, e.mongoClient, message.GroupCode, state.Group.Ranking); err != nil {
		return err
	}
	e.log.Info("Game finished", zap.String("groupcode", message.GroupCode))

	// Keep the group for the next refresh if this fails
	if err := saveLiveMap(ctx, e.redisClient, state); err != nil {
		e.log.Error("Failed to update the live map", zap.Error(err))
		state.Changed = true
		return nil
	}
	delete(e.groups, message.GroupCode)
	return nil
}

// refreshLiveMaps updates the cached map of every group that has changed.
func (e *engine) refreshLiveMaps(ctx context.Context) {
	for code, state := range e.groups {
		if state.Changed {
			if err := saveLiveMap(ctx, e.redisClient, state); err != nil {
				e.log.Error("Failed to update the live map", zap.String("groupcode", code), zap.Error(err))
				continue
			}
			state.Changed = false
		}
		if state.Group.Finished || time.Since(state.LastUsed) > constants.IDLE_GROUP_EXPIRY {
			delete(e.groups, code)
		}
	}
}
