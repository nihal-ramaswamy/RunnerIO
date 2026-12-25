package auth_middleware

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	jwtmiddleware "github.com/auth0/go-jwt-middleware/v2"
	"github.com/auth0/go-jwt-middleware/v2/jwks"
	"github.com/auth0/go-jwt-middleware/v2/validator"
	"github.com/gin-gonic/gin"
	"github.com/nihal-ramaswamy/RunnerIO/internal/constants"
	"github.com/nihal-ramaswamy/RunnerIO/internal/dto"
	"github.com/nihal-ramaswamy/RunnerIO/internal/utils"
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
)

const deletedUserKey = "deleted_user:"

// errNoKeys means that nobody could check the token, which is not the fault of the phone
var errNoKeys = errors.New("failed to get the keys of Auth0")

// newTokenValidator checks tokens on this server. It only asks Auth0 for its public keys, every 5 minutes.
func newTokenValidator(log *zap.Logger) *validator.Validator {
	audience := utils.GetDotEnvVariable(constants.AUTH0_AUDIENCE)
	// The issuer in a token always ends in a slash
	authority := strings.TrimRight(utils.GetDotEnvVariable(constants.AUTH0_AUTHORITY), "/") + "/"

	issuerURL, err := url.Parse(authority)
	if err != nil {
		log.Fatal("Failed to parse the issuer url", zap.Error(err))
	}

	provider := jwks.NewCachingProvider(issuerURL, 5*time.Minute)
	keys := func(ctx context.Context) (interface{}, error) {
		// Not the context of the request. If that phone disconnects, the others still need the keys
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()
		found, err := provider.KeyFunc(ctx)
		if err != nil {
			return nil, fmt.Errorf("%w: %s", errNoKeys, err)
		}
		return found, nil
	}

	jwtValidator, err := validator.New(
		keys,
		validator.RS256,
		authority,
		[]string{audience},
		validator.WithAllowedClockSkew(constants.CLOCK_TOLERANCE),
	)
	if err != nil {
		log.Fatal("failed to set up the validator", zap.Error(err))
	}
	return jwtValidator
}

// TokenMiddleware checks the login token without calling Auth0, and limits how fast one user can make requests.
// The token only has the id of the user, so that is all that GetUserData returns.
func TokenMiddleware(ctx context.Context, redisClient *redis.Client, log *zap.Logger) gin.HandlerFunc {
	jwtValidator := newTokenValidator(log)
	limiter := utils.NewLimiter(constants.REQUESTS_PER_SECOND, constants.REQUESTS_BURST)

	return func(c *gin.Context) {
		token, err := jwtmiddleware.AuthHeaderTokenExtractor(c.Request)
		if err != nil || token == "" {
			log.Info("Request without a login token", zap.Error(err))
			utils.AbortWithMessage(c, http.StatusUnauthorized, "Please log in")
			return
		}

		validated, err := jwtValidator.ValidateToken(c.Request.Context(), token)
		if errors.Is(err, errNoKeys) {
			log.Error("Failed to check a login token", zap.Error(err))
			utils.AbortWithMessage(c, http.StatusServiceUnavailable, "Logins cannot be checked right now, please try again")
			return
		}
		if err != nil {
			log.Info("Refused a login token", zap.Error(err))
			utils.AbortWithMessage(c, http.StatusUnauthorized, "Please log in")
			return
		}
		claims := validated.(*validator.ValidatedClaims).RegisteredClaims
		if claims.Subject == "" || strings.HasSuffix(claims.Subject, "@clients") || isDeleted(ctx, redisClient, claims, log) {
			log.Info("Refused a login token that has no user")
			utils.AbortWithMessage(c, http.StatusUnauthorized, "Please log in")
			return
		}

		if !limiter.Allow(claims.Subject) {
			utils.AbortWithMessage(c, http.StatusTooManyRequests, "Too many requests, please slow down")
			return
		}
		if err := utils.SetUserData(c, dto.UserData{Sub: claims.Subject}); err != nil {
			log.Error("Failed to marshal the user data", zap.Error(err))
			c.AbortWithError(http.StatusInternalServerError, err)
			return
		}
		c.Next()
	}
}

// MarkDeleted refuses the tokens that a user got before now. Those keep working for a while otherwise.
func MarkDeleted(ctx context.Context, redisClient *redis.Client, sub string) error {
	return redisClient.Set(ctx, deletedUserKey+sub, time.Now().Unix(), constants.DELETED_USER_EXPIRY).Err()
}

// isDeleted lets tokens through that are newer, because someone can sign up again with the same Google account.
func isDeleted(ctx context.Context, redisClient *redis.Client, claims validator.RegisteredClaims, log *zap.Logger) bool {
	value, err := redisClient.Get(ctx, deletedUserKey+claims.Subject).Result()
	if errors.Is(err, redis.Nil) {
		return false
	}
	if err != nil {
		log.Error("Failed to check if the user is deleted", zap.Error(err))
		return false
	}
	deletedAt, err := strconv.ParseInt(value, 10, 64)
	return err == nil && claims.IssuedAt <= deletedAt
}
