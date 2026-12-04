package main

import (
	"context"
	"log/slog"
	"os"
	"time"

	"example.com/order-service/internal/config"
	"example.com/order-service/migrations"
)

func main() {
	if err := run(); err != nil {
		slog.Error("migration failed", "error", err)
		os.Exit(1)
	}
}

func run() error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool, err := config.OpenDB(ctx)
	if err != nil {
		return err
	}
	defer pool.Close()
	direction := "up"
	if len(os.Args) > 1 {
		direction = os.Args[1]
	}
	if err = migrations.Run(ctx, pool, direction); err != nil {
		return err
	}
	slog.Info("migration complete", "direction", direction)
	return nil
}
