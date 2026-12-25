package auth_middleware

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	jwtmiddleware "github.com/auth0/go-jwt-middleware/v2"
	"github.com/gin-gonic/gin"
	adapter "github.com/gwatts/gin-adapter"
	"github.com/nihal-ramaswamy/RunnerIO/internal/auth0"
	"github.com/nihal-ramaswamy/RunnerIO/internal/dto"
	"github.com/nihal-ramaswamy/RunnerIO/internal/utils"
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
)

func AuthMiddleware(log *zap.Logger) gin.HandlerFunc {
	jwtValidator := newTokenValidator(log)

	// Set up the middleware.
	middleware := jwtmiddleware.New(jwtValidator.ValidateToken)

	return adapter.Wrap(middleware.CheckJWT)
}

func ValidatePermissions(log *zap.Logger, expectedClaims []string) gin.HandlerFunc {
	return func(c *gin.Context) {
		userPermissions := c.GetHeader("userPermissions")
		var userPermissionsDto []dto.UserPermission

		if err := json.Unmarshal([]byte(userPermissions), &userPermissionsDto); err != nil {
			log.Error("Failed to unmarshal the user permissions", zap.Error(err))
			c.AbortWithError(http.StatusInternalServerError, err)
			return
		}

		foundPermission := make([]bool, len(expectedClaims))
		for i := range expectedClaims {
			foundPermission[i] = false
		}

		for _, permission := range userPermissionsDto {
			for i := range expectedClaims {
				if permission.PermissionName == expectedClaims[i] {
					foundPermission[i] = true
				}
			}
		}

		ok := true

		for _, permission := range foundPermission {
			if !permission {
				ok = false
				break
			}
		}

		if !ok {
			log.Error("User does not have the required permissions", zap.Any("expectedClaims", expectedClaims))
			c.AbortWithError(http.StatusUnauthorized, errors.New("User does not have the required permissions"))
			return
		}

		c.Next()
	}
}

// UserInfoMiddleware asks Auth0 who the user is and what they may do. That is two calls for every request, and
// Auth0 limits those, so the game uses TokenMiddleware instead.
func UserInfoMiddleware(
	ctx context.Context,
	redisClient *redis.Client,
	log *zap.Logger) gin.HandlerFunc {
	auth0Client := auth0.NewClient(redisClient, log)

	return func(c *gin.Context) {
		token, err := jwtmiddleware.AuthHeaderTokenExtractor(c.Request)
		if err != nil || token == "" {
			log.Info("Request without a valid login token", zap.Error(err))
			utils.AbortWithMessage(c, http.StatusUnauthorized, "Please log in")
			return
		}

		// Fetch the user info
		userData, err := auth0Client.UserInfo(token)
		if errors.Is(err, utils.ErrBadToken) {
			utils.AbortWithMessage(c, http.StatusUnauthorized, "Please log in")
			return
		}
		if err != nil {
			log.Error("Failed to get the user info", zap.Error(err))
			c.AbortWithError(http.StatusInternalServerError, err)
			return
		}

		// Fetch the user permissions
		userPermissions, err := auth0Client.Permissions(ctx, userData.Sub)
		if err != nil {
			log.Error("Failed to get the user permissions", zap.Error(err))
			c.AbortWithError(http.StatusInternalServerError, err)
			return
		}
		userPermissionsMarshal, err := json.Marshal(userPermissions)
		if err != nil {
			log.Error("Failed to marshal the user permissions", zap.Error(err))
			c.AbortWithError(http.StatusInternalServerError, err)
			return
		}

		if err := utils.SetUserData(c, *userData); err != nil {
			log.Error("Failed to marshal the user data", zap.Error(err))
			c.AbortWithError(http.StatusInternalServerError, err)
			return
		}
		c.Request.Header.Set("userPermissions", string(userPermissionsMarshal))
		c.Next()
	}
}
