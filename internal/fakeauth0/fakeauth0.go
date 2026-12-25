// Package fakeauth0 is a small Auth0 for the tests. It gives out real tokens, signed with its own key.
package fakeauth0

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"time"
)

const Audience = "https://runner.test"

type Auth0 struct {
	*httptest.Server
	key *rsa.PrivateKey

	mu      sync.Mutex
	calls   map[string]int
	deleted []string
	noScope bool
}

func New() *Auth0 {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		panic(err)
	}
	a := &Auth0{key: key, calls: map[string]int{}}
	a.Server = httptest.NewServer(a)
	return a
}

// Env returns the variables that make an app use this Auth0.
func (a *Auth0) Env() map[string]string {
	return map[string]string{
		"AUTH0_AUTHORITY":     a.URL,
		"AUTH0_AUDIENCE":      Audience,
		"MGMT_AUTH0_AUDIENCE": a.URL,
	}
}

// Token returns a login token for a user. The changes replace claims, so a test can make a bad one.
func (a *Auth0) Token(sub string, changes map[string]any) string {
	now := time.Now().Unix()
	claims := map[string]any{"iss": a.URL + "/", "aud": Audience, "sub": sub, "iat": now, "exp": now + 3600}
	for name, value := range changes {
		claims[name] = value
	}
	header, _ := json.Marshal(map[string]string{"alg": "RS256", "typ": "JWT", "kid": "test"})
	body, _ := json.Marshal(claims)
	signed := encode(header) + "." + encode(body)
	sum := sha256.Sum256([]byte(signed))
	signature, err := rsa.SignPKCS1v15(rand.Reader, a.key, crypto.SHA256, sum[:])
	if err != nil {
		panic(err)
	}
	return signed + "." + encode(signature)
}

// Calls returns how often a kind of request was made: keys, userinfo, token, permissions or delete.
func (a *Auth0) Calls(kind string) int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.calls[kind]
}

// Deleted returns the users that were deleted.
func (a *Auth0) Deleted() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]string{}, a.deleted...)
}

// SetNoScope makes the management calls fail, as if their permissions were never added.
func (a *Auth0) SetNoScope(noScope bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.noScope = noScope
}

func (a *Auth0) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	defer a.mu.Unlock()
	user, isManagement := strings.CutPrefix(r.URL.Path, "/api/v2/users/")
	switch {
	case r.URL.Path == "/.well-known/openid-configuration":
		answer(w, map[string]string{"issuer": a.URL + "/", "jwks_uri": a.URL + "/keys"})
	case r.URL.Path == "/keys":
		a.calls["keys"]++
		answer(w, map[string]any{"keys": []any{map[string]string{
			"kty": "RSA", "alg": "RS256", "use": "sig", "kid": "test",
			"n": encode(a.key.N.Bytes()),
			"e": encode(big.NewInt(int64(a.key.E)).Bytes()),
		}}})
	case r.URL.Path == "/oauth/token":
		a.calls["token"]++
		answer(w, map[string]string{"access_token": "management"})
	case r.URL.Path == "/userinfo":
		a.calls["userinfo"]++
		a.userInfo(w, r)
	case isManagement && a.noScope:
		w.WriteHeader(http.StatusForbidden)
		fmt.Fprint(w, `{"error":"Forbidden","errorCode":"insufficient_scope"}`)
	case isManagement && r.Header.Get("Authorization") != "Bearer management":
		w.WriteHeader(http.StatusUnauthorized)
		fmt.Fprint(w, `{"error":"Unauthorized"}`)
	case isManagement && r.Method == http.MethodDelete:
		a.calls["delete"]++
		a.deleted = append(a.deleted, user)
		w.WriteHeader(http.StatusNoContent)
	case strings.HasSuffix(r.URL.Path, "/permissions"):
		a.calls["permissions"]++
		answer(w, []string{})
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

// userInfo gives the user "auth0|sam" the nickname "sam". It is busy for the user "auth0|busy".
func (a *Auth0) userInfo(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(r.Header.Get("Authorization"), ".")
	if len(parts) != 3 {
		w.WriteHeader(http.StatusUnauthorized)
		fmt.Fprint(w, "Unauthorized")
		return
	}
	var claims struct{ Sub string }
	body, _ := base64.RawURLEncoding.DecodeString(parts[1])
	json.Unmarshal(body, &claims)
	if claims.Sub == "auth0|busy" {
		w.WriteHeader(http.StatusTooManyRequests)
		fmt.Fprint(w, "Too Many Requests")
		return
	}
	_, nickname, _ := strings.Cut(claims.Sub, "|")
	answer(w, map[string]string{"sub": claims.Sub, "nickname": nickname})
}

func answer(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(value)
}

func encode(data []byte) string {
	return base64.RawURLEncoding.EncodeToString(data)
}
