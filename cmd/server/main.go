package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"app/internal/auth"
	"app/internal/config"
	"app/internal/database"
	"app/internal/handler"
	"app/internal/middleware"
	"app/internal/server"
)

func main() {
	// 1. Load configuration
	cfg := config.Load()
	if cfg.JWTSecret == "development-only-change-me" {
		slog.Warn("JWT_SECRET is using the development default; set a secure value in production")
	}

	pool, err := database.Connect(context.Background(), cfg.DatabaseURL)
	if err != nil {
		slog.Error("Database connection failed", "error", err)
		os.Exit(1)
	}
	if err := database.Migrate(context.Background(), pool); err != nil {
		pool.Close()
		slog.Error("Database migration failed", "error", err)
		os.Exit(1)
	}

	// 2. Setup server with middleware
	users := database.NewUserStore(pool)
	tokens := auth.NewTokenManager(cfg.JWTSecret, cfg.TokenTTL)
	mux := handler.NewMux(handler.NewAuthHandler(users, tokens))
	wrappedHandler := middleware.Chain(mux, middleware.Logger, middleware.Recover)

	srv := server.New(cfg, wrappedHandler)
	srv.Start()

	// Test Database
	// slog.Info("Start test Database")
	// database.TestDatabase()  // verify: This works

	// 3. Wait for interrupt signal
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)
	<-sigChan

	// 4. Graceful shutdown
	slog.Info("Shutting down server...")
	if err := srv.Stop(cfg.ShutdownTimeout); err != nil {
		slog.Error("Server forced shutdown", "error", err)
	}
	pool.Close()

	slog.Info("Server exited cleanly")
}
