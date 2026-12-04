package auth

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

type Auth struct {
	secret             []byte
	username, password string
}

type Claims struct {
	Scope string `json:"scope"`
	jwt.RegisteredClaims
}

type claimsKey struct{}
type TokenRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
	Scope    string `json:"scope" validate:"optional" enums:"read,write" example:"write"`
}

type TokenResponse struct {
	AccessToken string `json:"access_token"`
	TokenType   string `json:"token_type"`
	ExpiresIn   int    `json:"expires_in"`
}

func New(secret, username, password string) (*Auth, error) {
	if len(secret) < 32 || username == "" || password == "" {
		return nil, fmt.Errorf("JWT_SECRET (32+ bytes), AUTH_USER and AUTH_PASSWORD are required")
	}
	return &Auth{[]byte(secret), username, password}, nil
}

func failure(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"code": code, "error": message})
}

// Token godoc
// @Summary Получить JWT (read — только чтение; write — чтение и запись)
// @Tags auth
// @Accept json
// @Produce json
// @Param credentials body TokenRequest true "Учётные данные из окружения; scope по умолчанию write"
// @Success 200 {object} TokenResponse
// @Failure 400 {object} map[string]string
// @Failure 401 {object} map[string]string
// @Router /auth/token [post]
func (a *Auth) Token(w http.ResponseWriter, r *http.Request) {
	var input TokenRequest
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if err := d.Decode(&input); err != nil {
		failure(w, http.StatusBadRequest, "INVALID_JSON", "invalid credentials body")
		return
	}
	var extra any
	if err := d.Decode(&extra); err != io.EOF {
		failure(w, http.StatusBadRequest, "INVALID_JSON", "expected one JSON object")
		return
	}
	user, expectedUser := sha256.Sum256([]byte(input.Username)), sha256.Sum256([]byte(a.username))
	pass, expectedPass := sha256.Sum256([]byte(input.Password)), sha256.Sum256([]byte(a.password))
	if subtle.ConstantTimeCompare(user[:], expectedUser[:])&subtle.ConstantTimeCompare(pass[:], expectedPass[:]) != 1 {
		failure(w, http.StatusUnauthorized, "UNAUTHORIZED", "invalid credentials")
		return
	}
	if input.Scope == "" {
		input.Scope = "write"
	}
	if input.Scope != "write" && input.Scope != "read" {
		failure(w, http.StatusBadRequest, "INVALID_SCOPE", "scope must be read or write")
		return
	}
	now := time.Now()
	claims := Claims{input.Scope, jwt.RegisteredClaims{Issuer: "order-service", Subject: a.username, IssuedAt: jwt.NewNumericDate(now), ExpiresAt: jwt.NewNumericDate(now.Add(time.Hour))}}
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(a.secret)
	if err != nil {
		failure(w, http.StatusInternalServerError, "INTERNAL_ERROR", "cannot issue token")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(TokenResponse{token, "Bearer", 3600})
}

func (a *Auth) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header := strings.Fields(r.Header.Get("Authorization"))
		if len(header) != 2 || !strings.EqualFold(header[0], "Bearer") {
			w.Header().Set("WWW-Authenticate", "Bearer")
			failure(w, http.StatusUnauthorized, "UNAUTHORIZED", "bearer token required")
			return
		}
		claims := new(Claims)
		token, err := jwt.ParseWithClaims(header[1], claims, func(*jwt.Token) (any, error) { return a.secret, nil }, jwt.WithValidMethods([]string{"HS256"}), jwt.WithIssuer("order-service"), jwt.WithExpirationRequired())
		if err != nil || !token.Valid || claims.Subject == "" || (claims.Scope != "read" && claims.Scope != "write") {
			w.Header().Set("WWW-Authenticate", "Bearer")
			failure(w, http.StatusUnauthorized, "UNAUTHORIZED", "invalid or expired token")
			return
		}
		if r.Method != "GET" && r.Method != "HEAD" && claims.Scope != "write" {
			failure(w, http.StatusForbidden, "FORBIDDEN", "write scope required")
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), claimsKey{}, claims)))
	})
}

func UserID(ctx context.Context) string {
	claims, _ := ctx.Value(claimsKey{}).(*Claims)
	if claims == nil {
		return ""
	}
	return claims.Subject
}
