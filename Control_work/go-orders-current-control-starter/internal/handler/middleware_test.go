package handler_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"example.com/order-service/internal/handler"
	"example.com/order-service/internal/order"
	"github.com/stretchr/testify/require"
)

type failingService struct {
	handler.OrderService
	err   error
	panic bool
}

func (s failingService) List(context.Context) ([]order.Order, error) {
	if s.panic {
		panic("private diagnostic")
	}
	return nil, s.err
}

func TestErrorsAndRequestLogs(t *testing.T) {
	for _, tt := range []struct {
		name   string
		err    error
		panic  bool
		status int
		code   string
	}{
		{name: "invalid order", err: order.ErrInvalidOrder, status: 400, code: "INVALID_ORDER"},
		{name: "invalid status", err: order.ErrInvalidStatus, status: 400, code: "INVALID_STATUS"},
		{name: "not found", err: order.ErrOrderNotFound, status: 404, code: "ORDER_NOT_FOUND"},
		{name: "conflict", err: order.ErrInvalidStatusTransition, status: 409, code: "INVALID_STATUS_TRANSITION"},
		{name: "internal error", err: errors.New("private diagnostic"), status: 500, code: "INTERNAL_ERROR"},
		{name: "panic", panic: true, status: 500, code: "INTERNAL_ERROR"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var logs bytes.Buffer
			logger := slog.New(slog.NewJSONHandler(&logs, nil))
			var wrapped error
			if tt.err != nil {
				wrapped = fmt.Errorf("private diagnostic: %w", tt.err)
			}
			router := handler.NewRouter(failingService{err: wrapped, panic: tt.panic}, logger)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/orders", nil))
			require.Equal(t, tt.status, response.Code)
			require.Equal(t, "application/json", response.Header().Get("Content-Type"))
			require.NotContains(t, response.Body.String(), "private diagnostic")
			var body map[string]string
			require.NoError(t, json.Unmarshal(response.Body.Bytes(), &body))
			require.Equal(t, tt.code, body["code"])
			require.NotEmpty(t, body["error"])
			require.NotEmpty(t, response.Header().Get("X-Request-ID"))

			decoder := json.NewDecoder(&logs)
			var requestLog map[string]any
			for decoder.More() {
				var entry map[string]any
				require.NoError(t, decoder.Decode(&entry))
				if entry["msg"] == "HTTP request" {
					requestLog = entry
				}
			}
			require.NotNil(t, requestLog)
			require.Equal(t, "GET", requestLog["method"])
			require.Equal(t, "/api/v1/orders", requestLog["path"])
			require.Equal(t, float64(tt.status), requestLog["status"])
			require.NotEmpty(t, requestLog["duration"])
			require.Equal(t, response.Header().Get("X-Request-ID"), requestLog["request_id"])
			health := httptest.NewRecorder()
			router.ServeHTTP(health, httptest.NewRequest(http.MethodGet, "/health", nil))
			require.Equal(t, http.StatusOK, health.Code)
		})
	}
}
