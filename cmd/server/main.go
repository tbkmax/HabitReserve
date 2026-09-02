package main

import (
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"app/internal/config"
	"app/internal/handler"
	"app/internal/middleware"
	"app/internal/server"
	//"app/internal/database"
)

func main() {
	// 1. Load configuration
	cfg := config.Load()

	// 2. Setup server with middleware
	mux := handler.NewMux()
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

	slog.Info("Server exited cleanly")

	

}