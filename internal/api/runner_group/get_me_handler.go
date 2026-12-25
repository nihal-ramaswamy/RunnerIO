package runner_api

import (
	"context"
	"net/http"

	jwtmiddleware "github.com/auth0/go-jwt-middleware/v2"
	"github.com/gin-gonic/gin"
	"github.com/nihal-ramaswamy/RunnerIO/internal/auth0"
	"github.com/nihal-ramaswamy/RunnerIO/internal/dto"
	dtoschema "github.com/nihal-ramaswamy/RunnerIO/internal/dto/schema"
	interfaces "github.com/nihal-ramaswamy/RunnerIO/internal/interface"
	"github.com/nihal-ramaswamy/RunnerIO/internal/services"
	"github.com/nihal-ramaswamy/RunnerIO/internal/utils"
	"go.mongodb.org/mongo-driver/mongo"
	"go.uber.org/zap"
)

// @Summary Me
// @Description The id and name of the user.
// @Tags Runner Group
// @Produce json
// @Success 200 {object} dtoschema.Member
// @Router /runner/me [get]
type GetMeHandler struct {
	ctx         context.Context
	mongoClient *mongo.Client
	auth0Client *auth0.Client
	log         *zap.Logger

	interfaces.HandlerInterface
}

func NewGetMeHandler(ctx context.Context, mongoClient *mongo.Client, auth0Client *auth0.Client, log *zap.Logger) *GetMeHandler {
	return &GetMeHandler{
		mongoClient: mongoClient,
		auth0Client: auth0Client,
		log:         log,
		ctx:         ctx,
	}
}

func (*GetMeHandler) Pattern() string {
	return "/me"
}

func (h *GetMeHandler) Handler() gin.HandlerFunc {
	return func(c *gin.Context) {
		userData, err := utils.GetUserData(c)
		if err != nil {
			c.AbortWithError(http.StatusInternalServerError, err)
			return
		}

		user, err := getUser(h.ctx, c, h.mongoClient, h.auth0Client, userData.Sub, h.log)
		if err != nil {
			h.log.Error("Failed to get user", zap.Error(err))
			c.AbortWithError(http.StatusInternalServerError, err)
			return
		}
		c.JSON(http.StatusOK, user)
	}
}

func (*GetMeHandler) RequestMethod() string {
	return http.MethodGet
}

func (h *GetMeHandler) Middlewares() []gin.HandlerFunc {
	return []gin.HandlerFunc{}
}

// getUser asks Auth0 for the name only if the user is new.
func getUser(ctx context.Context, c *gin.Context, mongoClient *mongo.Client, auth0Client *auth0.Client, sub string, log *zap.Logger) (dtoschema.Member, error) {
	return services.GetUser(ctx, mongoClient, sub, func() (*dto.UserData, error) {
		token, err := jwtmiddleware.AuthHeaderTokenExtractor(c.Request)
		if err != nil {
			return nil, err
		}
		return auth0Client.UserInfo(token)
	}, log)
}

// saveName makes sure that the others in a group can see a name. Joining works without it too.
func saveName(ctx context.Context, c *gin.Context, mongoClient *mongo.Client, auth0Client *auth0.Client, sub string, log *zap.Logger) {
	if _, err := getUser(ctx, c, mongoClient, auth0Client, sub, log); err != nil {
		log.Error("Failed to save the name of a user", zap.Error(err))
	}
}
