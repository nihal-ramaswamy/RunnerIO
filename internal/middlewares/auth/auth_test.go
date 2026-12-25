package auth_middleware

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/nihal-ramaswamy/RunnerIO/internal/utils"
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
)

// fakeAuth0 knows the user "nihal". The other tokens make it fail in different ways.
func fakeAuth0(w http.ResponseWriter, r *http.Request) {
	token := strings.TrimSpace(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer"))
	switch {
	case r.URL.Path == "/oauth/token":
		fmt.Fprint(w, `{"access_token":"management"}`)
	case strings.HasSuffix(r.URL.Path, "/permissions"):
		if strings.Contains(r.URL.Path, "nopermissions") {
			w.WriteHeader(http.StatusTooManyRequests)
			fmt.Fprint(w, `{"error":"too many requests"}`)
			return
		}
		fmt.Fprint(w, `[]`)
	case token == "nihal" || token == "nopermissions":
		fmt.Fprintf(w, `{"sub":"auth0|%s"}`, token)
	case token == "nosub":
		fmt.Fprint(w, `{}`)
	case token == "busy":
		w.WriteHeader(http.StatusTooManyRequests)
		fmt.Fprint(w, "Too Many Requests")
	default:
		w.WriteHeader(http.StatusUnauthorized)
		fmt.Fprint(w, "Unauthorized")
	}
}

func newTestServer(t *testing.T, auth0URL string) *gin.Engine {
	t.Helper()
	t.Chdir(t.TempDir())
	env := fmt.Sprintf("AUTH0_AUTHORITY=%s\nMGMT_AUTH0_AUDIENCE=%s\n", auth0URL, auth0URL)
	if err := os.WriteFile(".env", []byte(env), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AUTH0_AUTHORITY", auth0URL)
	t.Setenv("MGMT_AUTH0_AUDIENCE", auth0URL)

	// There is no Redis here, so the middleware asks for a new management token every time
	redisClient := redis.NewClient(&redis.Options{Addr: "127.0.0.1:1", MaxRetries: -1})
	t.Cleanup(func() { redisClient.Close() })

	gin.SetMode(gin.TestMode)
	server := gin.New()
	server.Use(UserInfoMiddleware(context.Background(), redisClient, zap.NewNop()))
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

func TestUserInfoMiddleware(t *testing.T) {
	auth0 := httptest.NewServer(http.HandlerFunc(fakeAuth0))
	defer auth0.Close()
	server := newTestServer(t, auth0.URL)

	tests := []struct {
		name   string
		header string
		code   int
	}{
		{"valid token", "Bearer nihal", http.StatusOK},
		{"no token", "", http.StatusUnauthorized},
		{"badly formed header", "nihal", http.StatusUnauthorized},
		{"expired token", "Bearer expired", http.StatusUnauthorized},
		{"token without a user", "Bearer nosub", http.StatusUnauthorized},
		{"Auth0 is busy", "Bearer busy", http.StatusInternalServerError},
		{"permissions fail", "Bearer nopermissions", http.StatusInternalServerError},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, "/", nil)
			if test.header != "" {
				request.Header.Set("Authorization", test.header)
			}
			// Nobody can choose who they are by sending this themselves
			request.Header.Set("userData", `{"sub":"auth0|someone-else"}`)

			response := httptest.NewRecorder()
			server.ServeHTTP(response, request)

			if response.Code != test.code {
				t.Fatalf("Expected %v, got %v", test.code, response.Code)
			}
			if test.code == http.StatusOK && response.Body.String() != "auth0|nihal" {
				t.Errorf("Expected auth0|nihal, got %v", response.Body.String())
			}
		})
	}
}

func TestUserInfoMiddlewareAuth0Down(t *testing.T) {
	auth0 := httptest.NewServer(http.HandlerFunc(fakeAuth0))
	auth0.Close()
	server := newTestServer(t, auth0.URL)

	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.Header.Set("Authorization", "Bearer nihal")
	response := httptest.NewRecorder()
	server.ServeHTTP(response, request)
	if response.Code != http.StatusInternalServerError {
		t.Errorf("Expected 500, got %v", response.Code)
	}
}
