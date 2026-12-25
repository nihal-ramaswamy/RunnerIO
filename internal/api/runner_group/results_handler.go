package runner_api

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	interfaces "github.com/nihal-ramaswamy/RunnerIO/internal/interface"
	group_middleware "github.com/nihal-ramaswamy/RunnerIO/internal/middlewares/group"
	"go.mongodb.org/mongo-driver/mongo"
	"go.uber.org/zap"
)

// @Summary Results
// @Description Where the game is, and the ranking and winners once its status is finished. For members only.
// @Tags Runner Group
// @Produce json
// @Success 200 {object} dtoschema.GameInfo
// @Failure 403 {object} dto.ErrorMessage
// @Failure 404 {object} dto.ErrorMessage
// @Router /runner/results/{groupcode} [get]
type ResultsHandler struct {
	ctx         context.Context
	mongoClient *mongo.Client
	log         *zap.Logger

	interfaces.HandlerInterface
}

func NewResultsHandler(ctx context.Context, mongoClient *mongo.Client, log *zap.Logger) *ResultsHandler {
	return &ResultsHandler{
		mongoClient: mongoClient,
		log:         log,
		ctx:         ctx,
	}
}

func (*ResultsHandler) Pattern() string {
	return "/results/:groupcode"
}

func (h *ResultsHandler) Handler() gin.HandlerFunc {
	return func(c *gin.Context) {
		group := group_middleware.GetGroup(c)
		c.JSON(http.StatusOK, group.GameInfo(time.Now()))
	}
}

func (*ResultsHandler) RequestMethod() string {
	return http.MethodGet
}

func (h *ResultsHandler) Middlewares() []gin.HandlerFunc {
	return []gin.HandlerFunc{group_middleware.RequireMember(h.ctx, h.mongoClient, h.log)}
}
