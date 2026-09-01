package main

import (
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"app/internal/config"
	"app/internal/handler"
	"app/internal/middleware"
	"app/internal/server"
)

func main() {
	// 1. Setup server with middleware
	mux := handler.NewMux()
	wrappedHandler := middleware.Chain(mux, middleware.Logger, middleware.Recover)

	srv := server.New(config.Port(), wrappedHandler)
	srv.Start()

	// 2. Wait for interrupt signal
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)
	<-sigChan

	// 3. Graceful shutdown
	slog.Info("Shutting down server...")
	if err := srv.Stop(10 * time.Second); err != nil {
		slog.Error("Server forced shutdown", "error", err)
	}

	slog.Info("Server exited cleanly")
}