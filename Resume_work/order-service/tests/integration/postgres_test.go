//go:build integration

package integration_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"example.com/order-service/internal/handler"
	"example.com/order-service/internal/order"
	"example.com/order-service/internal/repository/postgres"
	"example.com/order-service/internal/service"
	"example.com/order-service/migrations"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
)

func TestPostgres(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	require.NotEmpty(t, url, "set TEST_DATABASE_URL to a dedicated database ending in _test")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cfg, err := pgxpool.ParseConfig(url)
	require.NoError(t, err)
	cfg.ConnConfig.ConnectTimeout = 3 * time.Second
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	require.NoError(t, err)
	defer pool.Close()
	var database string
	require.NoError(t, pool.QueryRow(ctx, "SELECT current_database()").Scan(&database))
	require.True(t, strings.HasSuffix(database, "_test"), "refusing to reset a non-test database")
	require.NoError(t, migrations.Run(ctx, pool, "down"))
	require.NoError(t, migrations.Run(ctx, pool, "up"))
	require.NoError(t, migrations.Run(ctx, pool, "up"))
	repository := postgres.New(pool, 3*time.Second)
	svc := service.NewOrderService(repository)
	input := order.CreateOrderInput{Items: []order.Item{{Name: "Keyboard", Quantity: 2, Price: 500000}}}
	t.Run("HTTP to PostgreSQL", func(t *testing.T) {
		server := httptest.NewServer(handler.NewRouter(svc, slog.New(slog.NewTextHandler(io.Discard, nil))))
		defer server.Close()
		response, err := server.Client().Post(server.URL+"/api/v1/orders", "application/json", strings.NewReader(`{"items":[{"name":"Mouse","quantity":2,"price":150000}]}`))
		require.NoError(t, err)
		defer response.Body.Close()
		require.Equal(t, 201, response.StatusCode)
		var value order.Order
		require.NoError(t, json.NewDecoder(response.Body).Decode(&value))
		require.Equal(t, int64(300000), value.TotalPrice)
		var count int
		require.NoError(t, pool.QueryRow(ctx, "SELECT count(*) FROM order_items WHERE order_id=$1", value.ID).Scan(&count))
		require.Equal(t, 1, count)
		fresh := service.NewOrderService(postgres.New(pool, time.Second))
		stored, err := fresh.GetByID(ctx, value.ID)
		require.NoError(t, err)
		require.Equal(t, value.Items, stored.Items)
		require.Len(t, stored.History, 1)
	})
	t.Run("create rollback", func(t *testing.T) {
		var before int
		require.NoError(t, pool.QueryRow(ctx, "SELECT count(*) FROM orders").Scan(&before))
		_, err := repository.Create(ctx, order.Order{Items: []order.Item{{Name: "valid", Quantity: 1, Price: 1}, {Name: "invalid", Quantity: 0, Price: 1}}, TotalPrice: 1, Status: order.StatusNew, CreatedAt: time.Now(), History: []order.StatusChange{{Status: order.StatusNew, ChangedAt: time.Now()}}})
		require.Error(t, err)
		var after int
		require.NoError(t, pool.QueryRow(ctx, "SELECT count(*) FROM orders").Scan(&after))
		require.Equal(t, before, after)
		require.NoError(t, pool.QueryRow(ctx, "SELECT count(*) FROM order_items WHERE name='valid'").Scan(&after))
		require.Zero(t, after)
	})
	t.Run("update rollback", func(t *testing.T) {
		value, err := svc.Create(ctx, input)
		require.NoError(t, err)
		_, err = pool.Exec(ctx, `CREATE FUNCTION fail_history() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.status='processing' THEN RAISE EXCEPTION 'injected test failure'; END IF; RETURN NEW; END $$; CREATE TRIGGER fail_history BEFORE INSERT ON order_status_history FOR EACH ROW EXECUTE FUNCTION fail_history();`)
		require.NoError(t, err)
		defer func() {
			_, err := pool.Exec(ctx, "DROP TRIGGER fail_history ON order_status_history; DROP FUNCTION fail_history()")
			require.NoError(t, err)
		}()
		_, err = svc.UpdateStatus(ctx, value.ID, order.StatusProcessing)
		require.Error(t, err)
		stored, err := svc.GetByID(ctx, value.ID)
		require.NoError(t, err)
		require.Equal(t, order.StatusNew, stored.Status)
		require.Len(t, stored.History, 1)
	})
	t.Run("concurrent API instances", func(t *testing.T) {
		value, err := svc.Create(ctx, input)
		require.NoError(t, err)
		// Read one common snapshot, then let independent repositories race to update it.
		snapshot, err := repository.GetByID(ctx, value.ID)
		require.NoError(t, err)
		snapshot.Status = order.StatusProcessing
		snapshot.History = append(snapshot.History, order.StatusChange{Status: order.StatusProcessing, ChangedAt: time.Now()})
		done := make(chan error, 2)
		for i := 0; i < 2; i++ {
			go func() { _, err := postgres.New(pool, time.Second).Update(ctx, snapshot); done <- err }()
		}
		successes := 0
		for i := 0; i < 2; i++ {
			if err := <-done; err == nil {
				successes++
			} else {
				require.ErrorIs(t, err, order.ErrInvalidStatusTransition)
			}
		}
		require.Equal(t, 1, successes)
		stored, err := svc.GetByID(ctx, value.ID)
		require.NoError(t, err)
		require.Len(t, stored.History, 2)
	})
	t.Run("cancel and deadline", func(t *testing.T) {
		canceled, cancel := context.WithCancel(ctx)
		cancel()
		_, err := svc.List(canceled)
		require.ErrorIs(t, err, context.Canceled)
		// Hold a conflicting row lock; the repository must stop on its DB timeout.
		value, err := svc.Create(ctx, input)
		require.NoError(t, err)
		tx, err := pool.Begin(ctx)
		require.NoError(t, err)
		defer tx.Rollback(ctx)
		_, err = tx.Exec(ctx, "SELECT id FROM orders WHERE id=$1 FOR UPDATE", value.ID)
		require.NoError(t, err)
		fast := service.NewOrderService(postgres.New(pool, 50*time.Millisecond))
		start := time.Now()
		_, err = fast.UpdateStatus(ctx, value.ID, order.StatusProcessing)
		require.Error(t, err)
		require.Less(t, time.Since(start), time.Second)
	})
	t.Run("down and fresh up", func(t *testing.T) {
		require.NoError(t, migrations.Run(ctx, pool, "down"))
		require.NoError(t, migrations.Run(ctx, pool, "down"))
		var table *string
		require.NoError(t, pool.QueryRow(ctx, "SELECT to_regclass('orders')::text").Scan(&table))
		require.Nil(t, table)
		require.NoError(t, migrations.Run(ctx, pool, "up"))
		values, err := svc.List(ctx)
		require.NoError(t, err)
		require.Empty(t, values)
		_, err = svc.GetByID(ctx, 999999)
		require.ErrorIs(t, err, order.ErrOrderNotFound)
	})
	fmt.Println("PostgreSQL: migrations, rollback, persistence, concurrency, context verified")
}
