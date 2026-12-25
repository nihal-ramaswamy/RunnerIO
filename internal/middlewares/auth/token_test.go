package auth_middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/nihal-ramaswamy/RunnerIO/internal/constants"
	"github.com/nihal-ramaswamy/RunnerIO/internal/fakeauth0"
	"github.com/nihal-ramaswamy/RunnerIO/internal/utils"
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
)

func newTokenServer(t *testing.T, auth0 *fakeauth0.Auth0) *gin.Engine {
	t.Helper()
	t.Chdir(t.TempDir())
	for name, value := range auth0.Env() {
		t.Setenv(name, value)
	}
	redisClient := redis.NewClient(&redis.Options{Addr: "127.0.0.1:1", MaxRetries: -1})
	t.Cleanup(func() { redisClient.Close() })

	gin.SetMode(gin.TestMode)
	server := gin.New()
	server.Use(TokenMiddleware(context.Background(), redisClient, zap.NewNop()))
	server.GET("/", func(c *gin.Context) {
		userData, err := utils.GetUserData(c)
		if err != nil {
			c.AbortWithError(http.StatusInternalServerError, err)
			return
		}
		c.String(http.StatusOK, userData.Sub)
	})
	return server
}

func get(server *gin.Engine, authorization string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	if authorization != "" {
		request.Header.Set("Authorization", authorization)
	}
	// Nobody can choose who they are by sending this themselves
	request.Header.Set("userData", `{"sub":"auth0|someone-else"}`)
	response := httptest.NewRecorder()
	server.ServeHTTP(response, request)
	return response
}

func TestTokenMiddleware(t *testing.T) {
	auth0, other := fakeauth0.New(), fakeauth0.New()
	defer auth0.Close()
	defer other.Close()
	server := newTokenServer(t, auth0)

	const sub = "auth0|nihal"
	hourAgo := time.Now().Add(-time.Hour).Unix()
	tests := []struct {
		name   string
		header string
		code   int
	}{
		{"valid token", "Bearer " + auth0.Token(sub, nil), http.StatusOK},
		{"several audiences", "Bearer " + auth0.Token(sub, map[string]any{"aud": []string{fakeauth0.Audience, auth0.URL + "/userinfo"}}), http.StatusOK},
		{"no token", "", http.StatusUnauthorized},
		{"empty token", "Bearer ", http.StatusUnauthorized},
		{"badly formed header", "nihal", http.StatusUnauthorized},
		{"not a token", "Bearer nihal", http.StatusUnauthorized},
		{"expired", "Bearer " + auth0.Token(sub, map[string]any{"exp": hourAgo}), http.StatusUnauthorized},
		{"for another app", "Bearer " + auth0.Token(sub, map[string]any{"aud": "https://other.test"}), http.StatusUnauthorized},
		{"from another issuer", "Bearer " + auth0.Token(sub, map[string]any{"iss": other.URL + "/"}), http.StatusUnauthorized},
		{"signed by someone else", "Bearer " + other.Token(sub, map[string]any{"iss": auth0.URL + "/"}), http.StatusUnauthorized},
		{"token of a machine", "Bearer " + auth0.Token("abc@clients", nil), http.StatusUnauthorized},
		{"no user", "Bearer " + auth0.Token("", nil), http.StatusUnauthorized},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			response := get(server, test.header)
			if response.Code != test.code {
				t.Fatalf("Expected %v, got %v", test.code, response.Code)
			}
			if test.code == http.StatusOK && response.Body.String() != sub {
				t.Errorf("Expected %v, got %v", sub, response.Body.String())
			}
		})
	}
}

// Issue 19: the free plan of Auth0 allows only a few calls, so requests must not make any
func TestTokenMiddlewareDoesNotCallAuth0(t *testing.T) {
	auth0 := fakeauth0.New()
	defer auth0.Close()
	server := newTokenServer(t, auth0)

	for i := range 100 {
		user := string(rune('a' + i%10))
		if code := get(server, "Bearer "+auth0.Token(user, nil)).Code; code != http.StatusOK {
			t.Fatalf("Expected 200, got %v", code)
		}
	}
	if calls := auth0.Calls("keys"); calls != 1 {
		t.Errorf("Expected to get the keys once, got %v", calls)
	}
	for _, kind := range []string{"userinfo", "permissions", "token"} {
		if calls := auth0.Calls(kind); calls != 0 {
			t.Errorf("Expected no %v calls, got %v", kind, calls)
		}
	}
}

// A phone must not log its user out because Auth0 is down
func TestTokenMiddlewareAuth0Down(t *testing.T) {
	auth0 := fakeauth0.New()
	server := newTokenServer(t, auth0)
	token := auth0.Token("auth0|nihal", nil)
	auth0.Close()
	if code := get(server, "Bearer "+token).Code; code != http.StatusServiceUnavailable {
		t.Errorf("Expected 503, got %v", code)
	}
}

func TestTokenMiddlewareLimitsEachUser(t *testing.T) {
	auth0 := fakeauth0.New()
	defer auth0.Close()
	server := newTokenServer(t, auth0)

	token := "Bearer " + auth0.Token("auth0|busy", nil)
	refused := 0
	for range 2 * constants.REQUESTS_BURST {
		if get(server, token).Code == http.StatusTooManyRequests {
			refused++
		}
	}
	if refused == 0 {
		t.Errorf("Expected 429 for a user who makes too many requests")
	}
	if code := get(server, "Bearer "+auth0.Token("auth0|other", nil)).Code; code != http.StatusOK {
		t.Errorf("Expected 200 for someone else, got %v", code)
	}
}
