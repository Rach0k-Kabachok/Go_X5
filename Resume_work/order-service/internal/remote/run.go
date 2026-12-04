package remote

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"time"

	"example.com/order-service/internal/config"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	healthv1 "google.golang.org/grpc/health/grpc_health_v1"
)

func Run(ctx context.Context, address string, register func(*grpc.Server, *pgxpool.Pool)) error {
	pool, err := config.OpenDB(ctx)
	if err != nil {
		return err
	}
	defer pool.Close()
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return err
	}
	defer listener.Close()
	server := grpc.NewServer()
	register(server, pool)
	checker := health.NewServer()
	healthv1.RegisterHealthServer(server, checker)
	checker.SetServingStatus("", healthv1.HealthCheckResponse_SERVING)
	done := make(chan error, 1)
	go func() { done <- server.Serve(listener) }()
	slog.Info("gRPC server started", "address", address)
	select {
	case err := <-done:
		return fmt.Errorf("gRPC serve: %w", err)
	case <-ctx.Done():
	}
	checker.Shutdown()
	stopped := make(chan struct{})
	go func() { server.GracefulStop(); close(stopped) }()
	timer := time.NewTimer(5 * time.Second)
	defer timer.Stop()
	select {
	case <-stopped:
		slog.Info("gRPC shutdown complete")
	case <-timer.C:
		server.Stop()
		<-stopped
		slog.Warn("gRPC shutdown forced")
	}
	return nil
}
