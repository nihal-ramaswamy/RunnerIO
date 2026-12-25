package runner_api

import (
	"context"
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/nihal-ramaswamy/RunnerIO/internal/auth0"
	interfaces "github.com/nihal-ramaswamy/RunnerIO/internal/interface"
	"github.com/nihal-ramaswamy/RunnerIO/internal/services"
	"github.com/nihal-ramaswamy/RunnerIO/internal/utils"
	"go.mongodb.org/mongo-driver/mongo"
	"go.uber.org/zap"
)

// @Summary Join Runner Group
// @Description Join Runner Group
// @Tags Runner Group
// @Produce json
// @Success 200 {object} {message: "Joined group successfully"}
// @Success 200 {object} {message: "You are already a member of this group"}
// @Failure 200 {object} {message: "Group is full"}
// @Failure 404 {object} dto.ErrorMessage
// @Failure 409 {object} dto.ErrorMessage "The game has already started"
// @Router /runner/joinRunnerGroup/{groupcode} [get]
type JoinRunnerGroupHandler struct {
	ctx         context.Context
	mongoClient *mongo.Client
	auth0Client *auth0.Client
	log         *zap.Logger

	interfaces.HandlerInterface
}

func NewJoinRunnerGroupHandler(ctx context.Context, mongoClient *mongo.Client, auth0Client *auth0.Client, log *zap.Logger) *JoinRunnerGroupHandler {
	return &JoinRunnerGroupHandler{
		mongoClient: mongoClient,
		auth0Client: auth0Client,
		log:         log,
		ctx:         ctx,
	}
}

func (*JoinRunnerGroupHandler) Pattern() string {
	return "/joinRunnerGroup/:groupcode"
}

func (h *JoinRunnerGroupHandler) Handler() gin.HandlerFunc {
	return func(c *gin.Context) {
		userData, err := utils.GetUserData(c)
		if err != nil {
			c.AbortWithError(http.StatusInternalServerError, err)
			return
		}

		err = services.JoinGroup(h.ctx, h.mongoClient, c.Param("groupcode"), userData.Sub)
		switch {
		case err == nil:
			saveName(h.ctx, c, h.mongoClient, h.auth0Client, userData.Sub, h.log)
			c.JSON(http.StatusOK, gin.H{"message": "Joined group successfully"})
		case errors.Is(err, services.ErrAlreadyMember):
			c.JSON(http.StatusOK, gin.H{"message": "You are already a member of this group"})
		case errors.Is(err, services.ErrGroupFull):
			c.JSON(http.StatusOK, gin.H{"message": "Group is full"})
		case errors.Is(err, services.ErrAlreadyStarted):
			utils.AbortWithMessage(c, http.StatusConflict, "The game has already started")
		case errors.Is(err, services.ErrGroupNotFound):
			utils.AbortWithMessage(c, http.StatusNotFound, "Group not found")
		default:
			h.log.Error("Failed to join group", zap.Error(err))
			c.AbortWithError(http.StatusInternalServerError, err)
		}
	}
}

func (*JoinRunnerGroupHandler) RequestMethod() string {
	return http.MethodGet
}

func (h *JoinRunnerGroupHandler) Middlewares() []gin.HandlerFunc {
	return []gin.HandlerFunc{}
}
