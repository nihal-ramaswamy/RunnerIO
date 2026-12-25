package runner_api

import (
	"context"
	"net/http"

	"github.com/gin-gonic/gin"
	interfaces "github.com/nihal-ramaswamy/RunnerIO/internal/interface"
	group_middleware "github.com/nihal-ramaswamy/RunnerIO/internal/middlewares/group"
	"github.com/nihal-ramaswamy/RunnerIO/internal/services"
	"go.mongodb.org/mongo-driver/mongo"
	"go.uber.org/zap"
)

// @Summary Find Area for each runner of the group
// @Description Find Area for each runner of the group
// @Tags Runner Group
// @Produce json
// @Success 200 {object} map[string]float64
// @Router /runner/area/{groupcode} [get]
type AreaCalculatorGroupHandler struct {
	ctx         context.Context
	mongoClient *mongo.Client
	log         *zap.Logger

	interfaces.HandlerInterface
}

func NewAreaCalculatorGroupHandler(ctx context.Context, mongoClient *mongo.Client, log *zap.Logger) *AreaCalculatorGroupHandler {
	return &AreaCalculatorGroupHandler{
		mongoClient: mongoClient,
		log:         log,
		ctx:         ctx,
	}
}

func (*AreaCalculatorGroupHandler) Pattern() string {
	return "/area/:groupcode"
}

func (*AreaCalculatorGroupHandler) RequestMethod() string {
	return http.MethodGet
}

func (h *AreaCalculatorGroupHandler) Middlewares() []gin.HandlerFunc {
	return []gin.HandlerFunc{group_middleware.RequireMember(h.ctx, h.mongoClient, h.log)}
}

func (h *AreaCalculatorGroupHandler) Handler() gin.HandlerFunc {
	return func(c *gin.Context) {
		code := c.Param("groupcode")
		area, err := services.AreaProcessor(h.ctx, code, h.mongoClient, h.log)
		if err != nil {
			h.log.Error("Failed to calculate area", zap.Error(err))
			c.AbortWithError(http.StatusInternalServerError, err)
			return
		}

		c.JSON(http.StatusOK, area)
	}
}
