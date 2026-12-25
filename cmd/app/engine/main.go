package main

import (
	"context"

	"github.com/gin-gonic/gin"
	amqpconfig "github.com/nihal-ramaswamy/RunnerIO/internal/config/amqp"
	serverconfig "github.com/nihal-ramaswamy/RunnerIO/internal/config/server"
	fx_utils "github.com/nihal-ramaswamy/RunnerIO/internal/fx"
	"github.com/nihal-ramaswamy/RunnerIO/internal/services"

	"github.com/nihal-ramaswamy/RunnerIO/internal/utils"
	"github.com/redis/go-redis/v9"
	"go.mongodb.org/mongo-driver/mongo"
	"go.uber.org/fx"
	"go.uber.org/fx/fxevent"
	"go.uber.org/zap"
)

func main() {
	fx.New(
		fx.Provide(utils.NewProduction),
		fx.WithLogger(func(log *zap.Logger) fxevent.Logger {
			return &fxevent.ZapLogger{Logger: log}
		}),

		fx_utils.ConfigModule,
		fx_utils.DBModule,
		fx_utils.MicroServicesModule,

		fx.Invoke(Invoke),
	).Run()
}

func Invoke(server *gin.Engine, config *serverconfig.Config, log *zap.Logger, ctx context.Context, amqpconfig *amqpconfig.AmqpConfig, mongoClient *mongo.Client, redisClient *redis.Client) {
	go func() {
		log.Info("Starting Audit Consumer")
		services.PersistAuditData(ctx, amqpconfig, mongoClient, redisClient, log)
	}()
}
