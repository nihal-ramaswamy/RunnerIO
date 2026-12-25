package runner_api

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	dtoschema "github.com/nihal-ramaswamy/RunnerIO/internal/dto/schema"
	interfaces "github.com/nihal-ramaswamy/RunnerIO/internal/interface"
	group_middleware "github.com/nihal-ramaswamy/RunnerIO/internal/middlewares/group"
	"github.com/nihal-ramaswamy/RunnerIO/internal/services"
	"go.mongodb.org/mongo-driver/mongo"
	"go.uber.org/zap"
)

// @Summary Group Details
// @Description The group with its owner, its game, and the ids and names of its members. For members only.
// @Tags Runner Group
// @Produce json
// @Success 200 {object} dtoschema.GroupDetails
// @Failure 403 {object} dto.ErrorMessage
// @Failure 404 {object} dto.ErrorMessage
// @Router /runner/group/{groupcode} [get]
type GroupDetailsHandler struct {
	ctx         context.Context
	mongoClient *mongo.Client
	log         *zap.Logger

	interfaces.HandlerInterface
}

func NewGroupDetailsHandler(ctx context.Context, mongoClient *mongo.Client, log *zap.Logger) *GroupDetailsHandler {
	return &GroupDetailsHandler{
		mongoClient: mongoClient,
		log:         log,
		ctx:         ctx,
	}
}

func (*GroupDetailsHandler) Pattern() string {
	return "/group/:groupcode"
}

func (h *GroupDetailsHandler) Handler() gin.HandlerFunc {
	return func(c *gin.Context) {
		group := group_middleware.GetGroup(c)
		members, err := services.GetMembers(h.ctx, h.mongoClient, group)
		if err != nil {
			h.log.Error("Failed to get members", zap.Error(err))
			c.AbortWithError(http.StatusInternalServerError, err)
			return
		}
		c.JSON(http.StatusOK, dtoschema.GroupDetails{GroupSummary: group.Summary(time.Now()), Members: members})
	}
}

func (*GroupDetailsHandler) RequestMethod() string {
	return http.MethodGet
}

func (h *GroupDetailsHandler) Middlewares() []gin.HandlerFunc {
	return []gin.HandlerFunc{group_middleware.RequireMember(h.ctx, h.mongoClient, h.log)}
}
