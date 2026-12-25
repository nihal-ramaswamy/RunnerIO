package runner_api

import (
	"context"
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/nihal-ramaswamy/RunnerIO/internal/auth0"
	interfaces "github.com/nihal-ramaswamy/RunnerIO/internal/interface"
	auth_middleware "github.com/nihal-ramaswamy/RunnerIO/internal/middlewares/auth"
	"github.com/nihal-ramaswamy/RunnerIO/internal/services"
	"github.com/nihal-ramaswamy/RunnerIO/internal/utils"
	"github.com/redis/go-redis/v9"
	"go.mongodb.org/mongo-driver/mongo"
	"go.uber.org/zap"
)

// @Summary Delete My Account
// @Description Deletes the login of the user at once, and their name, points and land within seconds. This cannot be undone.
// @Tags Runner Group
// @Produce json
// @Success 200 {object} {message: "Your account is deleted"}
// @Failure 500 {object} dto.ErrorMessage "Nothing is lost by trying again"
// @Router /runner/me [delete]
type DeleteMeHandler struct {
	ctx         context.Context
	mongoClient *mongo.Client
	redisClient *redis.Client
	auth0Client *auth0.Client
	log         *zap.Logger

	interfaces.HandlerInterface
}

func NewDeleteMeHandler(ctx context.Context, mongoClient *mongo.Client, redisClient *redis.Client, auth0Client *auth0.Client, log *zap.Logger) *DeleteMeHandler {
	return &DeleteMeHandler{
		mongoClient: mongoClient,
		redisClient: redisClient,
		auth0Client: auth0Client,
		log:         log,
		ctx:         ctx,
	}
}

func (*DeleteMeHandler) Pattern() string {
	return "/me"
}

func (h *DeleteMeHandler) Handler() gin.HandlerFunc {
	return func(c *gin.Context) {
		userData, err := utils.GetUserData(c)
		if err != nil {
			c.AbortWithError(http.StatusInternalServerError, err)
			return
		}

		// The login first. If that fails nothing is deleted, and if a later step fails the phone can try again,
		// because Auth0 accepts deleting a user who is already gone.
		err = h.auth0Client.DeleteUser(h.ctx, userData.Sub)
		if errors.Is(err, utils.ErrMissingScope) {
			h.log.Error("Give the Auth0 Management API application the delete:users permission")
		}
		if err == nil {
			err = services.MarkForDeletion(h.ctx, h.mongoClient, userData.Sub)
		}
		if err != nil {
			h.log.Error("Failed to delete an account", zap.Error(err))
			utils.AbortWithMessage(c, http.StatusInternalServerError, "The account could not be deleted, please try again")
			return
		}

		if err := auth_middleware.MarkDeleted(h.ctx, h.redisClient, userData.Sub); err != nil {
			h.log.Error("The old login tokens of a deleted user still work until they expire", zap.Error(err))
		}
		c.JSON(http.StatusOK, gin.H{"message": "Your account is deleted"})
	}
}

func (*DeleteMeHandler) RequestMethod() string {
	return http.MethodDelete
}

func (h *DeleteMeHandler) Middlewares() []gin.HandlerFunc {
	return []gin.HandlerFunc{}
}
