// Package auth0 calls Auth0 for the things that are not in a login token.
package auth0

import (
	"context"
	"errors"
	"net/url"

	"github.com/nihal-ramaswamy/RunnerIO/internal/constants"
	"github.com/nihal-ramaswamy/RunnerIO/internal/dto"
	"github.com/nihal-ramaswamy/RunnerIO/internal/utils"
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
)

type Client struct {
	redisClient *redis.Client
	log         *zap.Logger

	authority    string
	audience     string
	clientId     string
	clientSecret string
}

func NewClient(redisClient *redis.Client, log *zap.Logger) *Client {
	return &Client{
		redisClient:  redisClient,
		log:          log,
		authority:    utils.GetDotEnvVariable(constants.AUTH0_AUTHORITY),
		audience:     utils.GetDotEnvVariable(constants.MGMT_AUTH0_AUDIENCE),
		clientId:     utils.GetDotEnvVariable(constants.MGMT_AUTH0_CLIENT_ID),
		clientSecret: utils.GetDotEnvVariable(constants.MGMT_AUTH0_CLIENT_SECRET),
	}
}

// UserInfo returns the profile of the user that a login token belongs to.
// Auth0 allows only a few of these calls a minute for each user.
func (c *Client) UserInfo(token string) (*dto.UserData, error) {
	issuerURL, err := url.Parse(c.authority)
	if err != nil {
		return nil, err
	}
	return utils.GetUserInfo(issuerURL, token, c.log)
}

// Permissions needs the read:users permission.
func (c *Client) Permissions(ctx context.Context, sub string) ([]dto.UserPermission, error) {
	permissionsURL, err := url.JoinPath(c.audience, "/api/v2/users/", url.PathEscape(sub), "/permissions")
	if err != nil {
		return nil, err
	}
	var permissions []dto.UserPermission
	err = c.withManagementToken(ctx, func(token string) error {
		permissions, err = utils.GetUserPermissions(permissionsURL, token, c.log)
		return err
	})
	return permissions, err
}

// DeleteUser deletes the login of a user for good. It needs the delete:users permission.
func (c *Client) DeleteUser(ctx context.Context, sub string) error {
	userURL, err := url.JoinPath(c.audience, "/api/v2/users/", url.PathEscape(sub))
	if err != nil {
		return err
	}
	return c.withManagementToken(ctx, func(token string) error {
		return utils.DeleteUser(userURL, token, c.log)
	})
}

// withManagementToken makes a call with the saved access token. If that token no longer works,
// or if it is from before a permission was added, it tries once more with a new one.
func (c *Client) withManagementToken(ctx context.Context, call func(token string) error) error {
	token, err := c.redisClient.Get(ctx, constants.MGMT_ACCESS_TOKEN).Result()
	if err == nil {
		err = call(token)
		if !errors.Is(err, utils.ErrBadToken) && !errors.Is(err, utils.ErrMissingScope) {
			return err
		}
	}

	c.log.Info("Calling auth0 to fetch mgmt access token")
	audienceApi, err := url.JoinPath(c.audience, "/api/v2/")
	if err != nil {
		return err
	}
	tokenURL, err := url.JoinPath(c.audience, "/oauth/token")
	if err != nil {
		return err
	}
	response, err := utils.GetMgmtPostResponse(c.clientId, c.clientSecret, audienceApi, tokenURL, c.log)
	if err != nil {
		return err
	}
	c.redisClient.Set(ctx, constants.MGMT_ACCESS_TOKEN, response.AccessToken, constants.TOKEN_EXPIRY_TIME)
	return call(response.AccessToken)
}
