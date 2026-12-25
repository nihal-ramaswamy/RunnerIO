package runner_api

import (
	"context"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/nihal-ramaswamy/RunnerIO/internal/auth0"
	amqpconfig "github.com/nihal-ramaswamy/RunnerIO/internal/config/amqp"
	"github.com/nihal-ramaswamy/RunnerIO/internal/constants"
	interfaces "github.com/nihal-ramaswamy/RunnerIO/internal/interface"
	"github.com/redis/go-redis/v9"
	"go.mongodb.org/mongo-driver/mongo"
	"go.uber.org/zap"

	auth_middleware "github.com/nihal-ramaswamy/RunnerIO/internal/middlewares/auth"
)

type RunnerGroup struct {
	routeHandlers []interfaces.HandlerInterface
	middlewares   []gin.HandlerFunc

	interfaces.ServerGroupInterface
}

func (h *RunnerGroup) Group() string {
	return "/runner"
}

func (h *RunnerGroup) RouteHandlers() []interfaces.HandlerInterface {
	return h.routeHandlers
}

func NewRunnerGroup(
	ctx context.Context,
	redisClient *redis.Client,
	log *zap.Logger,
	mongoClient *mongo.Client,
	ampqconfig *amqpconfig.AmqpConfig) *RunnerGroup {
	auth0Client := auth0.NewClient(redisClient, log)
	handlers := []interfaces.HandlerInterface{
		NewCreateRunnerGroupHandler(ctx, mongoClient, auth0Client, log),
		NewJoinRunnerGroupHandler(ctx, mongoClient, auth0Client, log),
		NewStartGameHandler(ctx, mongoClient, redisClient, log),
		NewResultsHandler(ctx, mongoClient, log),
		NewAreaCalculatorGroupHandler(ctx, mongoClient, log),
		NewGroupDetailsHandler(ctx, mongoClient, log),
		NewMyGroupsHandler(ctx, mongoClient, log),
		NewGetMeHandler(ctx, mongoClient, auth0Client, log),
		NewSetMyNameHandler(ctx, mongoClient, log),
		NewDeleteMeHandler(ctx, mongoClient, redisClient, auth0Client, log),
	}

	return &RunnerGroup{
		routeHandlers: handlers,
		middlewares: []gin.HandlerFunc{
			limitBody,
			auth_middleware.TokenMiddleware(ctx, redisClient, log),
		},
	}
}

// limitBody makes reading a request fail if it is far larger than the app ever sends.
func limitBody(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, constants.MAX_BODY_BYTES)
	c.Next()
}

func (*RunnerGroup) AuthRequired() bool {
	return true
}

func (h *RunnerGroup) Middlewares() []gin.HandlerFunc {
	return h.middlewares
}
