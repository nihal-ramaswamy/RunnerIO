package runner_ws

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	amqpconfig "github.com/nihal-ramaswamy/RunnerIO/internal/config/amqp"
	"github.com/nihal-ramaswamy/RunnerIO/internal/constants"
	dtoschema "github.com/nihal-ramaswamy/RunnerIO/internal/dto/schema"
	interfaces "github.com/nihal-ramaswamy/RunnerIO/internal/interface"
	"github.com/nihal-ramaswamy/RunnerIO/internal/services"
	"github.com/nihal-ramaswamy/RunnerIO/internal/utils"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.uber.org/zap"
)

var errNotSaved = errors.New("the point was not saved, please send it again")

// @Summary Persist Audit Data
// @Description Join the websocket to continuously send points to the live lines queue. Every message gets one answer: {message} if the point is saved, {error} if it is not.
// @Tags Runner WS Group
// @Message {object} dtoschema.RunnerLiveLinesSchemaRequest
// @Router /ws/putOnQueueGroup/ [ws]
type PersistAuditDataGroupHandler struct {
	ctx         context.Context
	amqpConfig  *amqpconfig.AmqpConfig
	log         *zap.Logger
	upgrader    *websocket.Upgrader
	mongoClient *mongo.Client
	connections *utils.Counter
	limiter     *utils.Limiter

	interfaces.HandlerInterface
}

func NewPutOnQueueGroupHandler(
	ctx context.Context,
	amqpConfig *amqpconfig.AmqpConfig,
	log *zap.Logger,
	upgrader *websocket.Upgrader,
	mongoClient *mongo.Client,
) *PersistAuditDataGroupHandler {
	return &PersistAuditDataGroupHandler{
		ctx:         ctx,
		amqpConfig:  amqpConfig,
		log:         log,
		upgrader:    upgrader,
		mongoClient: mongoClient,
		connections: utils.NewCounter(constants.MAX_CONNECTIONS),
		limiter:     utils.NewLimiter(constants.POINTS_PER_SECOND, constants.POINTS_BURST),
	}
}

func (*PersistAuditDataGroupHandler) Pattern() string {
	return "/putOnQueueGroup/"
}

func (h *PersistAuditDataGroupHandler) Handler() gin.HandlerFunc {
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

		ws, err := h.upgrader.Upgrade(c.Writer, c.Request, nil)
		if err != nil {
			h.log.Error("Failed to upgrade connection", zap.Error(err)) // Upgrade has already answered the phone
			return
		}
		defer ws.Close()
		defer keepAlive(ws, constants.PING_INTERVAL, constants.PONG_TIMEOUT)()

		games := map[string]dtoschema.RunnerGroupSchema{}
		for {
			_, message, err := ws.ReadMessage()
			if err != nil {
				h.log.Info("Client disconnected", zap.String("sub", userData.Sub))
				return
			}

			ws.SetReadDeadline(time.Now().Add(constants.PONG_TIMEOUT))
			// The answer to a phone that sends too much comes later, so it slows down and loses nothing
			time.Sleep(h.limiter.Wait(userData.Sub))

			answer := gin.H{"message": "Points added to queue successfully"}
			if err := h.queuePoint(message, userData.Sub, games); err != nil {
				answer = gin.H{"error": err.Error()}
			}
			ws.SetWriteDeadline(time.Now().Add(writeTimeout))
			if err := ws.WriteJSON(answer); err != nil {
				h.log.Info("Failed to write message", zap.Error(err))
				return
			}
		}
	}
}

// queuePoint checks one message and puts its point on the queue. The phone gets to see the error.
func (h *PersistAuditDataGroupHandler) queuePoint(message []byte, sub string, games map[string]dtoschema.RunnerGroupSchema) error {
	arrivedAt := time.Now()

	var requestData dtoschema.RunnerLiveLinesSchemaRequest
	if err := json.Unmarshal(message, &requestData); err != nil {
		return errors.New("incorrect message format")
	}
	if err := requestData.Validate(); err != nil {
		return err
	}

	group, err := h.getGame(requestData.GroupCode, games)
	if errors.Is(err, services.ErrGroupNotFound) {
		return err
	}
	if err != nil {
		h.log.Error("Failed to get group", zap.Error(err))
		return errNotSaved
	}
	if err := checkPoint(&group, sub, arrivedAt); err != nil {
		return err
	}
	if err := checkTime(&group, time.UnixMilli(requestData.Time), arrivedAt); err != nil {
		return err
	}

	data, err := json.Marshal(dtoschema.QueueMessage{
		ID:            primitive.NewObjectID(),
		LiveLinesData: *requestData.ToRunnerLiveLinesSchema(sub),
		ArrivedAt:     arrivedAt,
	})
	if err != nil {
		h.log.Error("Failed to marshal point", zap.Error(err))
		return errNotSaved
	}
	if err := h.amqpConfig.Publish(data); err != nil {
		h.log.Error("Failed to publish message to RabbitMQ", zap.Error(err))
		return errNotSaved
	}
	return nil
}

// getGame remembers games that have started, because their members and times no longer change.
func (h *PersistAuditDataGroupHandler) getGame(groupCode string, games map[string]dtoschema.RunnerGroupSchema) (dtoschema.RunnerGroupSchema, error) {
	if group, ok := games[groupCode]; ok {
		return group, nil
	}
	group, err := services.GetGroup(h.ctx, h.mongoClient, groupCode)
	if err == nil && group.StartedAt != 0 {
		games[groupCode] = group
	}
	return group, err
}

// checkPoint returns why a runner's point does not count, or nil if it does.
func checkPoint(group *dtoschema.RunnerGroupSchema, sub string, arrivedAt time.Time) error {
	switch {
	case !group.IsMember(sub):
		return errors.New("you are not a member of this group")
	case group.StartedAt == 0:
		return errors.New("the game has not started")
	case !group.Accepts(arrivedAt):
		return errors.New("the game is over")
	}
	return nil
}

// checkTime refuses points that were not run during the game. Both sides allow for a clock that is a bit off.
func checkTime(group *dtoschema.RunnerGroupSchema, at, arrivedAt time.Time) error {
	if at.Before(time.UnixMilli(group.StartedAt).Add(-constants.CLOCK_TOLERANCE)) {
		return errors.New("the point is from before the game started")
	}
	if at.After(arrivedAt.Add(constants.CLOCK_TOLERANCE)) {
		return errors.New("the point is in the future, please check the clock of the phone")
	}
	return nil
}

func (*PersistAuditDataGroupHandler) RequestMethod() string {
	return http.MethodGet
}

func (h *PersistAuditDataGroupHandler) Middlewares() []gin.HandlerFunc {
	return []gin.HandlerFunc{}
}
