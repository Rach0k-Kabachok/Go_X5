package auth_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"example.com/order-service/internal/auth"
	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/require"
)

const secret = "unit-test-signing-secret-32-bytes-long"

func TestJWTAccess(t *testing.T) {
	a, err := auth.New(secret, "student", "test-password")
	require.NoError(t, err)
	next := a.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "student", auth.UserID(r.Context()))
		w.WriteHeader(204)
	}))
	signed := func(key, scope string, expiry time.Time, method jwt.SigningMethod) string {
		token, err := jwt.NewWithClaims(method, auth.Claims{Scope: scope, RegisteredClaims: jwt.RegisteredClaims{Issuer: "order-service", Subject: "student", ExpiresAt: jwt.NewNumericDate(expiry)}}).SignedString([]byte(key))
		require.NoError(t, err)
		return token
	}
	for _, tt := range []struct {
		name, token, method string
		want                int
	}{
		{"missing", "", "GET", 401},
		{"malformed", "broken", "GET", 401},
		{"expired", signed(secret, "write", time.Now().Add(-time.Minute), jwt.SigningMethodHS256), "GET", 401},
		{"wrong signature", signed("different-test-secret", "write", time.Now().Add(time.Hour), jwt.SigningMethodHS256), "GET", 401},
		{"wrong algorithm", signed(secret, "write", time.Now().Add(time.Hour), jwt.SigningMethodHS384), "GET", 401},
		{"unknown scope", signed(secret, "admin", time.Now().Add(time.Hour), jwt.SigningMethodHS256), "GET", 401},
		{"write", signed(secret, "write", time.Now().Add(time.Hour), jwt.SigningMethodHS256), "POST", 204},
		{"read", signed(secret, "read", time.Now().Add(time.Hour), jwt.SigningMethodHS256), "GET", 204},
		{"read cannot write", signed(secret, "read", time.Now().Add(time.Hour), jwt.SigningMethodHS256), "POST", 403},
	} {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(tt.method, "/api/v1/orders", nil)
			if tt.token != "" {
				req.Header.Set("Authorization", "Bearer "+tt.token)
			}
			resp := httptest.NewRecorder()
			next.ServeHTTP(resp, req)
			require.Equal(t, tt.want, resp.Code)
		})
	}
}

func TestIssueToken(t *testing.T) {
	a, err := auth.New(secret, "student", "test-password")
	require.NoError(t, err)
	for _, tt := range []struct {
		body string
		want int
	}{
		{`{"username":"student","password":"test-password","scope":"read"}`, 200},
		{`{"username":"student","password":"wrong"}`, 401},
		{`{"username":"student","password":"test-password","scope":"admin"}`, 400},
		{`{}`, 401}, {`{`, 400}, {`{} {}`, 400},
	} {
		r := httptest.NewRecorder()
		a.Token(r, httptest.NewRequest("POST", "/auth/token", strings.NewReader(tt.body)))
		require.Equal(t, tt.want, r.Code)
		if tt.want == 200 {
			var token auth.TokenResponse
			require.NoError(t, json.Unmarshal(r.Body.Bytes(), &token))
			require.NotEmpty(t, token.AccessToken)
			require.Equal(t, 3600, token.ExpiresIn)
		}
	}
}
