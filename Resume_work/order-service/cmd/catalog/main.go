package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"example.com/order-service/internal/config"
	"example.com/order-service/internal/remote"
	shopv1 "example.com/order-service/proto"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := remote.Run(ctx, config.Env("GRPC_ADDR", ":50051"), func(s *grpc.Server, p *pgxpool.Pool) { shopv1.RegisterCatalogServer(s, &remote.CatalogServer{Pool: p}) }); err != nil {
		slog.Error("server failed", "error", err)
		os.Exit(1)
	}
}
