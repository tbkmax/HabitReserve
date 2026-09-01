package main

import (
	"os"
	"os/signal"
	"syscall"
	"time"
	"log/slog"

	"app/internal/config"
	"app/internal/handler"
	"app/internal/server"
)

func main() {
	// 1. Setup server
	srv := server.New(config.Port(), handler.NewMux())
	srv.Start()

	// 2. Wait for interrupt signal
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)
	<-sigChan

	// 3. Graceful shutdown
	slog.Info("Shutting down server...")
	if err := srv.Stop(10 * time.Second); err != nil {
		slog.Info("Server forced shutdown: %v\n", err)
	}

	slog.Info("Server exited cleanly")
}