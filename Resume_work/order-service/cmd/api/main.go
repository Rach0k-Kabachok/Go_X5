package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"example.com/order-service/internal/auth"
	"example.com/order-service/internal/config"
	"example.com/order-service/internal/handler"
	"example.com/order-service/internal/repository/postgres"
	"example.com/order-service/internal/service"
	shopv1 "example.com/order-service/proto"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

// @title Orders API
// @version 1.0
// @description Сервис заказов с PostgreSQL. Каталог и корзина доступны через gRPC-шлюз. Передайте JWT в формате Bearer <token>.
// @BasePath /
// @accept json
// @produce json
// @securityDefinitions.apikey BearerAuth
// @in header
// @name Authorization
func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(logger); err != nil {
		logger.Error("application failed", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	access, err := auth.New(os.Getenv("JWT_SECRET"), os.Getenv("AUTH_USER"), os.Getenv("AUTH_PASSWORD"))
	if err != nil {
		return err
	}
	pool, err := config.OpenDB(ctx)
	if err != nil {
		return err
	}
	defer pool.Close()
	catalog, err := grpc.DialContext(ctx, config.Env("CATALOG_ADDR", "localhost:50051"), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return err
	}
	defer catalog.Close()
	cart, err := grpc.DialContext(ctx, config.Env("CART_ADDR", "localhost:50052"), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return err
	}
	defer cart.Close()
	router := handler.NewRouter(service.NewOrderService(postgres.New(pool, config.DBTimeout)), logger, handler.Options{Auth: access, Shop: &handler.Shop{Catalog: shopv1.NewCatalogClient(catalog), Cart: shopv1.NewCartClient(cart), Logger: logger}})
	server := &http.Server{Addr: config.Env("HTTP_ADDR", ":8080"), Handler: router, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 60 * time.Second}
	done := make(chan error, 1)
	go func() { done <- server.ListenAndServe() }()
	logger.Info("HTTP server started", "address", server.Addr)
	select {
	case err := <-done:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	case <-ctx.Done():
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdown); err != nil {
		_ = server.Close()
		return err
	}
	if err := <-done; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	logger.Info("HTTP shutdown complete")
	return nil
}
