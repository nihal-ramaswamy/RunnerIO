package group_middleware

import (
	"context"
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	dtoschema "github.com/nihal-ramaswamy/RunnerIO/internal/dto/schema"
	"github.com/nihal-ramaswamy/RunnerIO/internal/services"
	"github.com/nihal-ramaswamy/RunnerIO/internal/utils"
	"go.mongodb.org/mongo-driver/mongo"
	"go.uber.org/zap"
)

const groupKey = "group"

// RequireMember only lets members of the group in the path through. It must run after UserInfoMiddleware.
func RequireMember(ctx context.Context, mongoClient *mongo.Client, log *zap.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		userData, err := utils.GetUserData(c)
		if err != nil {
			c.AbortWithError(http.StatusInternalServerError, err)
			return
		}

		group, err := services.GetGroup(ctx, mongoClient, c.Param("groupcode"))
		if errors.Is(err, services.ErrGroupNotFound) {
			utils.AbortWithMessage(c, http.StatusNotFound, "Group not found")
			return
		}
		if err != nil {
			log.Error("Failed to get group", zap.Error(err))
			c.AbortWithError(http.StatusInternalServerError, err)
			return
		}
		if !group.IsMember(userData.Sub) {
			utils.AbortWithMessage(c, http.StatusForbidden, "You are not a member of this group")
			return
		}

		c.Set(groupKey, group)
		c.Next()
	}
}

// GetGroup returns the group that RequireMember loaded.
func GetGroup(c *gin.Context) dtoschema.RunnerGroupSchema {
	return c.MustGet(groupKey).(dtoschema.RunnerGroupSchema)
}
