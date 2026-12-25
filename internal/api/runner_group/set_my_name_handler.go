package runner_api

import (
	"context"
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	interfaces "github.com/nihal-ramaswamy/RunnerIO/internal/interface"
	"github.com/nihal-ramaswamy/RunnerIO/internal/services"
	"github.com/nihal-ramaswamy/RunnerIO/internal/utils"
	"go.mongodb.org/mongo-driver/mongo"
	"go.uber.org/zap"
)

// @Summary Set My Name
// @Description Changes the name that the others in a group see.
// @Tags Runner Group
// @Produce json
// @Success 200 {object} dtoschema.Member
// @Failure 400 {object} dto.ErrorMessage
// @Router /runner/me [post]
// @Body {object} {name: string}
type SetMyNameHandler struct {
	ctx         context.Context
	mongoClient *mongo.Client
	log         *zap.Logger

	interfaces.HandlerInterface
}

func NewSetMyNameHandler(ctx context.Context, mongoClient *mongo.Client, log *zap.Logger) *SetMyNameHandler {
	return &SetMyNameHandler{
		mongoClient: mongoClient,
		log:         log,
		ctx:         ctx,
	}
}

func (*SetMyNameHandler) Pattern() string {
	return "/me"
}

func (h *SetMyNameHandler) Handler() gin.HandlerFunc {
	return func(c *gin.Context) {
		var requestData struct {
			Name string `json:"name"`
		}

		userData, err := utils.GetUserData(c)
		if err != nil {
			c.AbortWithError(http.StatusInternalServerError, err)
			return
		}

		if err := c.ShouldBindJSON(&requestData); err != nil {
			utils.AbortWithMessage(c, http.StatusBadRequest, services.ErrBadName.Error())
			return
		}

		user, err := services.SetName(h.ctx, h.mongoClient, userData.Sub, requestData.Name)
		if errors.Is(err, services.ErrBadName) {
			utils.AbortWithMessage(c, http.StatusBadRequest, err.Error())
			return
		}
		if err != nil {
			h.log.Error("Failed to save name", zap.Error(err))
			c.AbortWithError(http.StatusInternalServerError, err)
			return
		}
		c.JSON(http.StatusOK, user)
	}
}

func (*SetMyNameHandler) RequestMethod() string {
	return http.MethodPost
}

func (h *SetMyNameHandler) Middlewares() []gin.HandlerFunc {
	return []gin.HandlerFunc{}
}
