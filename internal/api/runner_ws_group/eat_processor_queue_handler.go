package runner_ws

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"github.com/nihal-ramaswamy/RunnerIO/internal/constants"
	interfaces "github.com/nihal-ramaswamy/RunnerIO/internal/interface"
	group_middleware "github.com/nihal-ramaswamy/RunnerIO/internal/middlewares/group"
	"github.com/nihal-ramaswamy/RunnerIO/internal/services"
	"github.com/nihal-ramaswamy/RunnerIO/internal/utils"
	"github.com/redis/go-redis/v9"
	"go.mongodb.org/mongo-driver/mongo"
	"go.uber.org/zap"
)

const (
	// How often to check if the cached map has changed
	checkInterval = time.Second
)

// @Summary Eat Processor Queue
// @Description Join the websocket room for the group. Sends the cached map at once, and again whenever the cache has changed. For members only.
// @Tags Runner WS Group
// @Message {object} dtoschema.RunnerResponse
// @Router /ws/eatProcessorQueue/{groupcode} [ws]
type EatProcessorQueueHandler struct {
	ctx         context.Context
	log         *zap.Logger
	upgrader    *websocket.Upgrader
	redisClient *redis.Client
	mongoClient *mongo.Client
	connections *utils.Counter

	interfaces.HandlerInterface
}

func NewEatProcessorQueueHandler(
	ctx context.Context,
	log *zap.Logger,
	upgrader *websocket.Upgrader,
	redisClient *redis.Client,
	mongoClient *mongo.Client,
) *EatProcessorQueueHandler {
	return &EatProcessorQueueHandler{
		ctx:         ctx,
		log:         log,
		upgrader:    upgrader,
		redisClient: redisClient,
		mongoClient: mongoClient,
		connections: utils.NewCounter(constants.MAX_CONNECTIONS),
	}
}

func (*EatProcessorQueueHandler) Pattern() string {
	return "/eatProcessorQueue/:groupcode"
}

func (h *EatProcessorQueueHandler) Handler() gin.HandlerFunc {
	return func(c *gin.Context) {
		userData, err := utils.GetUserData(c)
		if err != nil {
			c.AbortWithError(http.StatusInternalServerError, err)
			return
		}
		if !h.connections.Open(userData.Sub) {
			utils.AbortWithMessage(c, http.StatusTooManyRequests, "Too many open connections")
			return
		}
		defer h.connections.Close(userData.Sub)

		groupCode := c.Param("groupcode")
		ws, err := h.upgrader.Upgrade(c.Writer, c.Request, nil)
		if err != nil {
			h.log.Error("Failed to upgrade connection", zap.Error(err)) // Upgrade has already answered the phone
			return
		}
		defer ws.Close()
		defer keepAlive(ws, constants.PING_INTERVAL, constants.PONG_TIMEOUT)()

		gone := make(chan struct{})
		go func() {
			defer close(gone)
			for {
				if _, _, err := ws.ReadMessage(); err != nil {
					return
				}
			}
		}()

		h.sendLiveMap(ws, groupCode, gone)
		h.log.Info("Client disconnected", zap.String("groupcode", groupCode))
	}
}

// sendLiveMap sends the cached map every time it changes. Each phone has its own loop,
// so only one goroutine writes to a connection and a slow phone does not hold up the others.
func (h *EatProcessorQueueHandler) sendLiveMap(ws *websocket.Conn, groupCode string, gone <-chan struct{}) {
	check := time.NewTicker(checkInterval)
	defer check.Stop()

	seen := ""
	for {
		data, version, err := services.GetLiveMap(h.ctx, h.redisClient, h.mongoClient, groupCode, seen, h.log)
		if err != nil {
			h.log.Error("Failed to get the live map, retrying", zap.String("groupcode", groupCode), zap.Error(err))
		} else if data != nil {
			ws.SetWriteDeadline(time.Now().Add(writeTimeout))
			if err := ws.WriteMessage(websocket.TextMessage, data); err != nil {
				h.log.Info("Failed to write message", zap.Error(err))
				return
			}
			seen = version
		}

		select {
		case <-gone:
			return
		case <-check.C:
		}
	}
}

func (*EatProcessorQueueHandler) RequestMethod() string {
	return http.MethodGet
}

func (h *EatProcessorQueueHandler) Middlewares() []gin.HandlerFunc {
	return []gin.HandlerFunc{group_middleware.RequireMember(h.ctx, h.mongoClient, h.log)}
}
