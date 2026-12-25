package runner_api

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/nihal-ramaswamy/RunnerIO/internal/constants"
	dtoschema "github.com/nihal-ramaswamy/RunnerIO/internal/dto/schema"
	interfaces "github.com/nihal-ramaswamy/RunnerIO/internal/interface"
	"github.com/nihal-ramaswamy/RunnerIO/internal/services"
	"github.com/nihal-ramaswamy/RunnerIO/internal/utils"
	"go.mongodb.org/mongo-driver/mongo"
	"go.uber.org/zap"
)

// @Summary My Groups
// @Description The newest groups that the user is in.
// @Tags Runner Group
// @Produce json
// @Success 200 {array} dtoschema.GroupSummary
// @Router /runner/groups [get]
type MyGroupsHandler struct {
	ctx         context.Context
	mongoClient *mongo.Client
	log         *zap.Logger

	interfaces.HandlerInterface
}

func NewMyGroupsHandler(ctx context.Context, mongoClient *mongo.Client, log *zap.Logger) *MyGroupsHandler {
	return &MyGroupsHandler{
		mongoClient: mongoClient,
		log:         log,
		ctx:         ctx,
	}
}

func (*MyGroupsHandler) Pattern() string {
	return "/groups"
}

func (h *MyGroupsHandler) Handler() gin.HandlerFunc {
	return func(c *gin.Context) {
		userData, err := utils.GetUserData(c)
		if err != nil {
			c.AbortWithError(http.StatusInternalServerError, err)
			return
		}

		groups, err := services.GetGroupsOf(h.ctx, h.mongoClient, userData.Sub, constants.MAX_USER_GROUPS)
		if err != nil {
			h.log.Error("Failed to get groups", zap.Error(err))
			c.AbortWithError(http.StatusInternalServerError, err)
			return
		}
		summaries := []dtoschema.GroupSummary{}
		for _, group := range groups {
			summaries = append(summaries, group.Summary(time.Now()))
		}
		c.JSON(http.StatusOK, summaries)
	}
}

func (*MyGroupsHandler) RequestMethod() string {
	return http.MethodGet
}

func (h *MyGroupsHandler) Middlewares() []gin.HandlerFunc {
	return []gin.HandlerFunc{}
}
