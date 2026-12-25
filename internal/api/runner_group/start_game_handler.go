package runner_api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/nihal-ramaswamy/RunnerIO/internal/constants"
	interfaces "github.com/nihal-ramaswamy/RunnerIO/internal/interface"
	"github.com/nihal-ramaswamy/RunnerIO/internal/services"
	"github.com/nihal-ramaswamy/RunnerIO/internal/utils"
	"github.com/redis/go-redis/v9"
	"go.mongodb.org/mongo-driver/mongo"
	"go.uber.org/zap"
)

// @Summary Start Game
// @Description Starts the timer. Only the owner of the group can, and only once. Nobody can join after this.
// @Tags Runner Group
// @Produce json
// @Success 200 {object} dtoschema.GameInfo
// @Failure 400 {object} dto.ErrorMessage "minutes is missing or out of range"
// @Failure 403 {object} dto.ErrorMessage "Only the owner of the group can start the game"
// @Failure 404 {object} dto.ErrorMessage
// @Failure 409 {object} dto.ErrorMessage "The game has already started"
// @Router /runner/startGame/{groupcode} [post]
// @Body {object} {minutes: int}
type StartGameHandler struct {
	ctx         context.Context
	mongoClient *mongo.Client
	redisClient *redis.Client
	log         *zap.Logger

	interfaces.HandlerInterface
}

func NewStartGameHandler(ctx context.Context, mongoClient *mongo.Client, redisClient *redis.Client, log *zap.Logger) *StartGameHandler {
	return &StartGameHandler{
		mongoClient: mongoClient,
		redisClient: redisClient,
		log:         log,
		ctx:         ctx,
	}
}

func (*StartGameHandler) Pattern() string {
	return "/startGame/:groupcode"
}

func (h *StartGameHandler) Handler() gin.HandlerFunc {
	return func(c *gin.Context) {
		var requestData struct {
			Minutes int `json:"minutes"`
		}

		userData, err := utils.GetUserData(c)
		if err != nil {
			c.AbortWithError(http.StatusInternalServerError, err)
			return
		}

		err = c.ShouldBindJSON(&requestData)
		if err != nil || requestData.Minutes < 1 || requestData.Minutes > constants.MAX_GAME_MINUTES {
			utils.AbortWithMessage(c, http.StatusBadRequest,
				fmt.Sprintf("minutes must be a whole number from 1 to %d", constants.MAX_GAME_MINUTES))
			return
		}

		length := time.Duration(requestData.Minutes) * time.Minute
		group, err := services.StartGame(h.ctx, h.mongoClient, c.Param("groupcode"), userData.Sub, length)
		switch {
		case errors.Is(err, services.ErrGroupNotFound):
			utils.AbortWithMessage(c, http.StatusNotFound, "Group not found")
			return
		case errors.Is(err, services.ErrNotOwner):
			utils.AbortWithMessage(c, http.StatusForbidden, "Only the owner of the group can start the game")
			return
		case errors.Is(err, services.ErrAlreadyStarted):
			utils.AbortWithMessage(c, http.StatusConflict, "The game has already started")
			return
		case err != nil:
			h.log.Error("Failed to start game", zap.Error(err))
			c.AbortWithError(http.StatusInternalServerError, err)
			return
		}

		// The game has started even if this fails. The engine updates the map after the first point.
		if err := services.ShowGameStart(h.ctx, h.redisClient, h.mongoClient, group, h.log); err != nil {
			h.log.Error("Failed to show the start on the live map", zap.Error(err))
		}

		c.JSON(http.StatusOK, group.GameInfo(time.Now()))
	}
}

func (*StartGameHandler) RequestMethod() string {
	return http.MethodPost
}

func (h *StartGameHandler) Middlewares() []gin.HandlerFunc {
	return []gin.HandlerFunc{}
}
