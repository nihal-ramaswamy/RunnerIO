package utils

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/nihal-ramaswamy/RunnerIO/internal/dto"
	"go.uber.org/zap"
)

var (
	// ErrBadToken means Auth0 did not accept the token
	ErrBadToken = errors.New("invalid token")
	// ErrMissingScope means that the Management API application may not do this
	ErrMissingScope = errors.New("the Auth0 Management API application is missing a permission")
)

func GetUserInfo(issuerURL *url.URL, token string, log *zap.Logger) (*dto.UserData, error) {
	userInfoUrl, err := url.JoinPath(issuerURL.String(), "/userinfo")
	if err != nil {
		log.Error("Failed to join the user info url", zap.Error(err))
		return nil, err
	}

	client := &http.Client{Timeout: 10 * time.Second}
	method := http.MethodGet

	req, err := http.NewRequest(method, userInfoUrl, nil)

	if err != nil {
		log.Error("Failed to create the request", zap.Error(err))
		return nil, err
	}

	req.Header.Add("Accept", "application/json")
	req.Header.Add("authorization", "Bearer "+token)
	res, err := client.Do(req)

	if err != nil {
		log.Error("Failed to make the request", zap.Error(err))
		return nil, err
	}
	defer res.Body.Close()

	body, err := io.ReadAll(res.Body)
	if err != nil {
		log.Error("Failed to read the response body", zap.Error(err))
		return nil, err
	}

	if res.StatusCode == http.StatusUnauthorized {
		return nil, ErrBadToken
	}
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("user info request returned %d", res.StatusCode)
	}

	var userData dto.UserData
	if err := json.Unmarshal([]byte(body), &userData); err != nil {
		log.Error("Failed to unmarshal the user data", zap.Error(err))
		return nil, err
	}
	if userData.Sub == "" {
		return nil, ErrBadToken
	}

	return &userData, nil
}

func GetMgmtPostResponse(mgmtClientId, mgmtClientSecret, mgmtAudienceApi, mgmtTokenUrl string, log *zap.Logger) (*dto.MgmtPostResponse, error) {
	client := &http.Client{Timeout: 10 * time.Second}
	method := http.MethodPost
	mgmtBody := dto.NewMgmtPostRequest(mgmtClientId, mgmtClientSecret, mgmtAudienceApi)
	bbody, err := json.Marshal(mgmtBody)
	if err != nil {
		log.Error("Failed to marshal the body", zap.Error(err))
		return nil, err
	}

	req, err := http.NewRequest(method, mgmtTokenUrl, bytes.NewBuffer(bbody))
	if err != nil {
		log.Error("Failed to create the request", zap.Error(err))
		return nil, err
	}
	req.Header.Add("Content-Type", "application/json")
	res, err := client.Do(req)

	if err != nil {
		log.Error("Failed to make the request", zap.Error(err))
		return nil, err
	}
	defer res.Body.Close()

	body, err := io.ReadAll(res.Body)
	if err != nil {
		log.Error("Failed to read the response body", zap.Error(err))
		return nil, err
	}

	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("management token request returned %d", res.StatusCode)
	}

	var mgmtPostResponse dto.MgmtPostResponse
	if err := json.Unmarshal([]byte(string(body)), &mgmtPostResponse); err != nil {
		log.Error("Failed to unmarshal the user data", zap.Error(err))
		return nil, err
	}

	return &mgmtPostResponse, nil
}

func GetUserPermissions(mgmtPermissionUrl, access_token string, log *zap.Logger) ([]dto.UserPermission, error) {
	client := &http.Client{Timeout: 10 * time.Second}
	method := http.MethodGet

	req, err := http.NewRequest(method, mgmtPermissionUrl, nil)

	if err != nil {
		log.Error("Failed to create the request", zap.Error(err))
		return nil, err
	}

	req.Header.Add("Accept", "application/json")
	req.Header.Add("authorization", "Bearer "+access_token)
	res, err := client.Do(req)

	if err != nil {
		log.Error("Failed to make the request", zap.Error(err))
		return nil, err
	}
	defer res.Body.Close()

	body, err := io.ReadAll(res.Body)
	if err != nil {
		log.Error("Failed to read the response body", zap.Error(err))
		return nil, err
	}

	if res.StatusCode == http.StatusUnauthorized {
		return nil, ErrBadToken
	}
	if res.StatusCode == http.StatusForbidden {
		return nil, ErrMissingScope
	}
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("permissions request returned %d", res.StatusCode)
	}

	var userPermissions []dto.UserPermission
	if err := json.Unmarshal([]byte(string(body)), &userPermissions); err != nil {
		log.Error("Failed to unmarshal the user data", zap.Error(err))
		return nil, err
	}

	return userPermissions, nil
}

// DeleteUser deletes the login of a user. Auth0 also answers 204 if that user is already gone.
func DeleteUser(mgmtUserUrl, access_token string, log *zap.Logger) error {
	client := &http.Client{Timeout: 10 * time.Second}

	req, err := http.NewRequest(http.MethodDelete, mgmtUserUrl, nil)
	if err != nil {
		log.Error("Failed to create the request", zap.Error(err))
		return err
	}
	req.Header.Add("authorization", "Bearer "+access_token)
	res, err := client.Do(req)
	if err != nil {
		log.Error("Failed to make the request", zap.Error(err))
		return err
	}
	defer res.Body.Close()

	switch res.StatusCode {
	case http.StatusNoContent:
		return nil
	case http.StatusUnauthorized:
		return ErrBadToken
	case http.StatusForbidden:
		return ErrMissingScope
	default:
		return fmt.Errorf("delete user request returned %d", res.StatusCode)
	}
}
