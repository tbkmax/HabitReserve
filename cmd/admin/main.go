package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"app/internal/admin"
	"app/internal/auth"
	"app/internal/config"
	"app/internal/database"
	"app/internal/middleware"
	"app/internal/server"
)

func main() {
	cfg := config.Load()
	pool, err := database.Connect(context.Background(), cfg.DatabaseURL)
	if err != nil {
		slog.Error("Admin database connection failed", "error", err)
		os.Exit(1)
	}
	if err := database.Migrate(context.Background(), pool); err != nil {
		pool.Close()
		slog.Error("Admin database migration failed", "error", err)
		os.Exit(1)
	}

	store := admin.NewDatabaseStore(pool)
	if cfg.AdminBootstrapEmail != "" || cfg.AdminBootstrapPassword != "" {
		if cfg.AdminBootstrapEmail == "" || len(cfg.AdminBootstrapPassword) < 12 {
			pool.Close()
			slog.Error("ADMIN_BOOTSTRAP_EMAIL and an ADMIN_BOOTSTRAP_PASSWORD of at least 12 characters must be set together")
			os.Exit(1)
		}
		hash, err := auth.HashPassword(cfg.AdminBootstrapPassword)
		if err != nil {
			pool.Close()
			slog.Error("Could not hash bootstrap administrator password", "error", err)
			os.Exit(1)
		}
		if err := store.BootstrapAdmin(context.Background(), cfg.AdminBootstrapEmail, hash); err != nil {
			pool.Close()
			slog.Error("Could not bootstrap administrator", "error", err)
			os.Exit(1)
		}
		slog.Info("Administrator bootstrap checked", "email", cfg.AdminBootstrapEmail)
	}
	if cfg.AdminEnablePermanentDelete {
		slog.Warn("Permanent admin account deletion is enabled")
	}

	handler := admin.NewHandler(store, cfg.AdminSessionTTL, cfg.AdminEnablePermanentDelete)
	srv := server.New(cfg, middleware.Chain(handler.Mux(), middleware.Logger, middleware.Recover))
	srv.Start()

	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	<-signals
	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()
	if err := srv.Stop(shutdownCtx); err != nil {
		slog.Error("Admin server shutdown incomplete", "error", err)
	}
	pool.Close()
}
