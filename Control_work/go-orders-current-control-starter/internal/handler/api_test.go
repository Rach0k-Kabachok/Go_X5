package handler_test

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"example.com/order-service/internal/handler"
	"example.com/order-service/internal/order"
	"example.com/order-service/internal/repository/memory"
	"example.com/order-service/internal/service"
	"github.com/stretchr/testify/require"
)

func apiRequest(t *testing.T, client *http.Client, method, url, body string, want int) []byte {
	t.Helper()
	req, err := http.NewRequest(method, url, strings.NewReader(body))
	require.NoError(t, err)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := client.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	require.Equal(t, want, resp.StatusCode, string(data))
	require.Contains(t, resp.Header.Get("Content-Type"), "application/json")
	return data
}

func TestAPIOrderLifecycle(t *testing.T) {
	srv := httptest.NewServer(handler.NewRouter(service.NewOrderService(memory.NewOrderRepository()), slog.New(slog.NewTextHandler(io.Discard, nil))))
	defer srv.Close()
	client := srv.Client()
	base := srv.URL
	apiRequest(t, client, "GET", base+"/health", "", 200)
	require.JSONEq(t, `[]`, string(apiRequest(t, client, "GET", base+"/api/v1/orders", "", 200)))
	var value order.Order
	require.NoError(t, json.Unmarshal(apiRequest(t, client, "POST", base+"/api/v1/orders", `{"items":[{"name":"Keyboard","quantity":2,"price":500000},{"name":"Mouse","quantity":1,"price":150000}]}`, 201), &value))
	require.Positive(t, value.ID)
	require.Equal(t, int64(1150000), value.TotalPrice)
	require.Equal(t, order.StatusNew, value.Status)
	path := fmt.Sprintf("%s/api/v1/orders/%d", base, value.ID)
	var fetched order.Order
	require.NoError(t, json.Unmarshal(apiRequest(t, client, "GET", path, "", 200), &fetched))
	require.Equal(t, value, fetched)
	var list []order.Order
	require.NoError(t, json.Unmarshal(apiRequest(t, client, "GET", base+"/api/v1/orders", "", 200), &list))
	require.Equal(t, []order.Order{value}, list)
	for _, status := range []string{"processing", "completed"} {
		apiRequest(t, client, "PATCH", path+"/status", `{"status":"`+status+`"}`, 200)
	}
	before := apiRequest(t, client, "GET", path+"/history", "", 200)
	var history []order.StatusChange
	require.NoError(t, json.Unmarshal(before, &history))
	require.Len(t, history, 3)
	for i, status := range []order.Status{order.StatusNew, order.StatusProcessing, order.StatusCompleted} {
		require.Equal(t, status, history[i].Status)
		if i > 0 {
			require.False(t, history[i].ChangedAt.Before(history[i-1].ChangedAt))
		}
	}
	apiRequest(t, client, "PATCH", path+"/status", `{"status":"cancelled"}`, 409)
	require.JSONEq(t, string(before), string(apiRequest(t, client, "GET", path+"/history", "", 200)))
}

func TestAPIValidationAndErrors(t *testing.T) {
	srv := httptest.NewServer(handler.NewRouter(service.NewOrderService(memory.NewOrderRepository()), slog.New(slog.NewTextHandler(io.Discard, nil))))
	defer srv.Close()
	for _, tt := range []struct {
		name, method, path, body string
		status                   int
		code                     string
	}{
		{"empty items", "POST", "/api/v1/orders", `{"items":[]}`, 400, "INVALID_ORDER"},
		{"blank name", "POST", "/api/v1/orders", `{"items":[{"name":" ","quantity":1,"price":1}]}`, 400, "INVALID_ORDER"},
		{"zero quantity", "POST", "/api/v1/orders", `{"items":[{"name":"x","quantity":0,"price":1}]}`, 400, "INVALID_ORDER"},
		{"negative price", "POST", "/api/v1/orders", `{"items":[{"name":"x","quantity":1,"price":-1}]}`, 400, "INVALID_ORDER"},
		{"overflow", "POST", "/api/v1/orders", `{"items":[{"name":"x","quantity":2,"price":9223372036854775807}]}`, 400, "INVALID_ORDER"},
		{"malformed", "POST", "/api/v1/orders", `{`, 400, "INVALID_JSON"},
		{"empty body", "POST", "/api/v1/orders", "", 400, "INVALID_JSON"},
		{"unknown field", "POST", "/api/v1/orders", `{"unexpected":1}`, 400, "INVALID_JSON"},
		{"multiple objects", "POST", "/api/v1/orders", `{} {}`, 400, "INVALID_JSON"},
		{"invalid id", "GET", "/api/v1/orders/abc", "", 400, "INVALID_ID"},
		{"negative id", "GET", "/api/v1/orders/-1", "", 400, "INVALID_ID"},
		{"missing order", "GET", "/api/v1/orders/999", "", 404, "ORDER_NOT_FOUND"},
		{"missing history", "GET", "/api/v1/orders/999/history", "", 404, "ORDER_NOT_FOUND"},
		{"unknown status", "PATCH", "/api/v1/orders/999/status", `{"status":"unknown"}`, 400, "INVALID_STATUS"},
		{"missing update", "PATCH", "/api/v1/orders/999/status", `{"status":"processing"}`, 404, "ORDER_NOT_FOUND"},
		{"unknown route", "GET", "/absent", "", 404, "NOT_FOUND"},
		{"wrong method", "DELETE", "/api/v1/orders", "", 405, "METHOD_NOT_ALLOWED"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			data := apiRequest(t, srv.Client(), tt.method, srv.URL+tt.path, tt.body, tt.status)
			var result map[string]string
			require.NoError(t, json.Unmarshal(data, &result))
			require.Equal(t, tt.code, result["code"])
			require.NotEmpty(t, result["error"])
		})
	}
}

func TestAPICancelTransitions(t *testing.T) {
	for _, processing := range []bool{false, true} {
		t.Run(fmt.Sprint(processing), func(t *testing.T) {
			srv := httptest.NewServer(handler.NewRouter(service.NewOrderService(memory.NewOrderRepository()), slog.New(slog.NewTextHandler(io.Discard, nil))))
			defer srv.Close()
			var value order.Order
			require.NoError(t, json.Unmarshal(apiRequest(t, srv.Client(), "POST", srv.URL+"/api/v1/orders", `{"items":[{"name":"x","quantity":1,"price":1}]}`, 201), &value))
			path := fmt.Sprintf("%s/api/v1/orders/%d/status", srv.URL, value.ID)
			if processing {
				apiRequest(t, srv.Client(), "PATCH", path, `{"status":"processing"}`, 200)
			}
			apiRequest(t, srv.Client(), "PATCH", path, `{"status":"cancelled"}`, 200)
			apiRequest(t, srv.Client(), "PATCH", path, `{"status":"processing"}`, 409)
		})
	}
}

func TestAPISwagger(t *testing.T) {
	srv := httptest.NewServer(handler.NewRouter(service.NewOrderService(memory.NewOrderRepository()), slog.New(slog.NewTextHandler(io.Discard, nil))))
	defer srv.Close()
	for _, path := range []string{"/swagger/index.html", "/swagger/doc.json"} {
		resp, err := srv.Client().Get(srv.URL + path)
		require.NoError(t, err)
		require.Equal(t, 200, resp.StatusCode)
		resp.Body.Close()
	}
	resp, err := srv.Client().Get(srv.URL + "/swagger/doc.json")
	require.NoError(t, err)
	defer resp.Body.Close()
	var spec struct {
		Paths map[string]map[string]any `json:"paths"`
	}
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&spec))
	for path, methods := range map[string][]string{"/health": {"get"}, "/api/v1/orders": {"get", "post"}, "/api/v1/orders/{id}": {"get"}, "/api/v1/orders/{id}/status": {"patch"}, "/api/v1/orders/{id}/history": {"get"}} {
		for _, method := range methods {
			require.Contains(t, spec.Paths[path], method)
		}
	}
}
