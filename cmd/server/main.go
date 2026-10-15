package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"app/internal/accountcleanup"
	"app/internal/auth"
	"app/internal/config"
	"app/internal/database"
	"app/internal/handler"
	"app/internal/middleware"
	"app/internal/observability"
	"app/internal/requestinfo"
	"app/internal/server"
)

func main() {
	// 1. Load configuration
	cfg, err := config.LoadPublic()
	if err != nil {
		slog.Error("Public service configuration is invalid", "error", err)
		os.Exit(1)
	}
	requestResolver, err := requestinfo.New(cfg.TrustedProxyCIDRs)
	if err != nil {
		slog.Error("Trusted proxy configuration is invalid", "error", err)
		os.Exit(1)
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
	authHandler := handler.NewAuthHandler(users, tokens, handler.NewAbuseProtection(cfg.RateLimits))
	if err := authHandler.ConfigurePasskeys(cfg.WebAuthnRPID, cfg.WebAuthnOrigin, cfg.PasskeySignupRequired); err != nil {
		pool.Close()
		slog.Error("Passkey configuration is invalid", "error", err)
		os.Exit(1)
	}
	metrics := observability.New(pool)
	metricsServer, err := metrics.Start(cfg.MetricsAddr)
	if err != nil {
		pool.Close()
		slog.Error("Private metrics listener failed", "error", err)
		os.Exit(1)
	}
	cleanupCtx, stopCleanup := context.WithCancel(context.Background())
	securityCleanupDone := make(chan struct{})
	go func() {
		defer close(securityCleanupDone)
		prune := func() {
			ctx, cancel := context.WithTimeout(cleanupCtx, 30*time.Second)
			defer cancel()
			err := users.PruneExpiredSecurityState(ctx)
			if cleanupCtx.Err() == nil {
				metrics.ObserveJob("security_state_prune", err)
			}
			if err != nil && cleanupCtx.Err() == nil {
				slog.Error("Could not prune expired security ceremonies", "error", err)
			}
		}
		prune()
		ticker := time.NewTicker(time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-cleanupCtx.Done():
				return
			case <-ticker.C:
				prune()
			}
		}
	}()
	if cfg.AccountCleanupExecutionEnabled {
		accountcleanup.Runner{Store: users, Interval: time.Hour, OnResult: func(err error) {
			if cleanupCtx.Err() == nil {
				metrics.ObserveJob("inactive_account_cleanup", err)
			}
		}}.Start(cleanupCtx)
		slog.Warn("Automatic account-cleanup execution is enabled")
	} else {
		slog.Info("Automatic account-cleanup execution is locked by deployment configuration")
	}
	mux := handler.NewMux(authHandler)
	wrappedHandler := middleware.Chain(mux, requestResolver.Middleware, middleware.Logger, metrics.Middleware, middleware.Recover)

	srv := server.New(cfg, wrappedHandler)
	srv.Start()

	// 3. Wait for interrupt signal
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)
	<-sigChan

	// 4. Graceful shutdown
	slog.Info("Shutting down server...")
	stopCleanup()
	<-securityCleanupDone
	authHandler.CloseEventStreams()
	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancelShutdown()
	shutdownOK := true
	if err := srv.Stop(shutdownCtx); err != nil {
		slog.Error("HTTP server shutdown incomplete", "error", err)
		shutdownOK = false
	}
	if err := users.StopAllTimeBanks(shutdownCtx); err != nil {
		slog.Error("Could not stop running HabitReserve timers", "error", err)
		shutdownOK = false
	}
	if err := metricsServer.Stop(shutdownCtx); err != nil {
		slog.Error("Private metrics listener shutdown incomplete", "error", err)
		shutdownOK = false
	}
	pool.Close()

	if !shutdownOK {
		slog.Error("Server shutdown incomplete")
		return
	}
	slog.Info("Server exited cleanly")
}
