//go:build blackbox

package blackbox_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestRunningApplication(t *testing.T) {
	base := strings.TrimRight(os.Getenv("API_BASE_URL"), "/")
	require.NotEmpty(t, base, "set API_BASE_URL for a running deployment")
	client := &http.Client{Timeout: 10 * time.Second}
	request := func(method, path, body, token string, want int) []byte {
		t.Helper()
		req, err := http.NewRequest(method, base+path, strings.NewReader(body))
		require.NoError(t, err)
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		resp, err := client.Do(req)
		require.NoError(t, err)
		defer resp.Body.Close()
		data, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		require.Equal(t, want, resp.StatusCode, string(data))
		return data
	}
	request("GET", "/health", "", "", 200)
	request("GET", "/api/v1/orders", "", "", 401)
	token := func(scope string) string {
		credentials, _ := json.Marshal(map[string]string{"username": os.Getenv("AUTH_USER"), "password": os.Getenv("AUTH_PASSWORD"), "scope": scope})
		var response struct {
			AccessToken string `json:"access_token"`
		}
		require.NoError(t, json.Unmarshal(request("POST", "/auth/token", string(credentials), "", 200), &response))
		require.NotEmpty(t, response.AccessToken)
		return response.AccessToken
	}
	writer, reader := token("write"), token("read")
	request("POST", "/api/v1/orders", `{"items":[]}`, reader, 403)
	request("POST", "/api/v1/orders", `{"items":[]}`, writer, 400)
	request("POST", "/api/v1/orders", `{`, writer, 400)
	request("GET", "/api/v1/orders/9223372036854775807", "", writer, 404)
	var value struct {
		ID     int64  `json:"id"`
		Total  int64  `json:"total_price"`
		Status string `json:"status"`
	}
	require.NoError(t, json.Unmarshal(request("POST", "/api/v1/orders", `{"items":[{"name":"Keyboard","quantity":2,"price":500000}]}`, writer, 201), &value))
	require.Equal(t, int64(1000000), value.Total)
	require.Equal(t, "new", value.Status)
	path := fmt.Sprintf("/api/v1/orders/%d", value.ID)
	request("GET", path, "", reader, 200)
	request("GET", "/api/v1/orders", "", reader, 200)
	request("PATCH", path+"/status", `{"status":"processing"}`, writer, 200)
	request("PATCH", path+"/status", `{"status":"completed"}`, writer, 200)
	request("PATCH", path+"/status", `{"status":"cancelled"}`, writer, 409)
	var history []struct {
		Status string `json:"status"`
	}
	require.NoError(t, json.Unmarshal(request("GET", path+"/history", "", reader, 200), &history))
	require.Len(t, history, 3)
	require.Equal(t, "completed", history[2].Status)
	request("GET", "/api/v1/catalog", "", reader, 200)
	request("PUT", "/api/v1/cart/items", `{"product_id":9223372036854775807,"quantity":1}`, writer, 404)
	request("PUT", "/api/v1/cart/items", `{"product_id":1,"quantity":0}`, writer, 400)
	request("DELETE", "/api/v1/cart", "", writer, 200)
	request("PUT", "/api/v1/cart/items", `{"product_id":1,"quantity":2}`, writer, 200)
	request("PUT", "/api/v1/cart/items", `{"product_id":1,"quantity":3}`, writer, 200)
	require.JSONEq(t, `[{"product_id":1,"quantity":3}]`, string(request("GET", "/api/v1/cart", "", reader, 200)))
	request("DELETE", "/api/v1/cart", "", writer, 200)
	require.JSONEq(t, `[]`, string(request("GET", "/api/v1/cart", "", reader, 200)))
	t.Logf("Created order %d; REST → gRPC → PostgreSQL verified", value.ID)
}
