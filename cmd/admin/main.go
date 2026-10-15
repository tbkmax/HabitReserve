package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"log/slog"
	"net/mail"
	"os"
	"os/signal"
	"syscall"
	"time"

	"app/internal/admin"
	"app/internal/auth"
	"app/internal/config"
	"app/internal/database"
	"app/internal/middleware"
	"app/internal/observability"
	"app/internal/requestinfo"
	"app/internal/server"
)

func main() {
	cfg, err := config.LoadAdmin()
	if err != nil {
		slog.Error("Admin service configuration is invalid", "error", err)
		os.Exit(1)
	}
	command := "serve"
	if len(os.Args) > 1 {
		command = os.Args[1]
	}
	if command != "serve" && command != "bootstrap-owner" && command != "ensure-owner" && command != "reset-password" {
		slog.Error("Unknown admin command", "command", command)
		os.Exit(1)
	}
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
	switch command {
	case "bootstrap-owner":
		bootstrapAdministrator(cfg, store, pool)
		return
	case "ensure-owner":
		ensureAdministrator(cfg, store, pool)
		return
	case "reset-password":
		resetAdministratorPassword(cfg, store, pool)
		return
	}
	if cfg.AdminBootstrapEmail != "" || cfg.AdminBootstrapPassword != "" {
		pool.Close()
		slog.Error("Bootstrap credentials are not accepted by the long-running admin service")
		os.Exit(1)
	}
	hasAdministrators, err := store.HasAdministrators(context.Background())
	if err != nil {
		pool.Close()
		slog.Error("Could not verify administrator bootstrap state", "error", err)
		os.Exit(1)
	}
	if !hasAdministrators {
		pool.Close()
		slog.Error("No administrator exists; use local auto-bootstrap or run bootstrap-owner before starting the admin service")
		os.Exit(1)
	}
	requestResolver, err := requestinfo.New(cfg.TrustedProxyCIDRs)
	if err != nil {
		pool.Close()
		slog.Error("Trusted proxy configuration is invalid", "error", err)
		os.Exit(1)
	}
	if cfg.AdminEnablePermanentDelete {
		slog.Warn("Permanent admin account deletion is enabled")
	}

	handler := admin.NewHandler(store, cfg.AdminSessionTTL, cfg.AdminEnablePermanentDelete, cfg.AccountCleanupExecutionEnabled)
	if cfg.AdminAllowInsecureLocalHTTP {
		handler.AllowInsecureLocalHTTP()
	}
	metrics := observability.New(pool)
	metricsServer, err := metrics.Start(cfg.MetricsAddr)
	if err != nil {
		pool.Close()
		slog.Error("Private admin metrics listener failed", "error", err)
		os.Exit(1)
	}
	srv := server.New(cfg, middleware.Chain(handler.Mux(), requestResolver.Middleware, middleware.Logger, metrics.Middleware, middleware.Recover))
	srv.Start()
	workerCtx, stopWorker := context.WithCancel(context.Background())
	workerDone := make(chan struct{})
	if cfg.AdminEnablePermanentDelete {
		go func() {
			defer close(workerDone)
			run := func() {
				err := store.RunDueDeletions(workerCtx)
				if workerCtx.Err() == nil {
					metrics.ObserveJob("due_deletions", err)
				}
				if err != nil && workerCtx.Err() == nil {
					slog.Error("Admin account deletion job failed", "error", err)
				}
			}
			run()
			ticker := time.NewTicker(time.Hour)
			defer ticker.Stop()
			for {
				select {
				case <-workerCtx.Done():
					return
				case <-ticker.C:
					run()
				}
			}
		}()
	} else {
		close(workerDone)
	}

	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	<-signals
	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()
	if err := srv.Stop(shutdownCtx); err != nil {
		slog.Error("Admin server shutdown incomplete", "error", err)
	}
	stopWorker()
	<-workerDone
	if err := metricsServer.Stop(shutdownCtx); err != nil {
		slog.Error("Private admin metrics listener shutdown incomplete", "error", err)
	}
	pool.Close()
}

// ensureAdministrator is for the short-lived local Compose initialization container.
// Existing administrators are never changed by subsequent starts.
func ensureAdministrator(cfg *config.Config, store *admin.DatabaseStore, pool interface{ Close() }) {
	defer pool.Close()
	if !cfg.AdminAutoBootstrap {
		slog.Info("Automatic administrator bootstrap is disabled")
		return
	}
	hasAdministrators, err := store.HasAdministrators(context.Background())
	if err != nil {
		slog.Error("Could not check administrator bootstrap state", "error", err)
		os.Exit(1)
	}
	if hasAdministrators {
		slog.Info("Administrator already exists; keeping existing credentials")
		return
	}
	if err := validateAdministratorCredentials(cfg); err != nil {
		slog.Error("Initial administrator credentials are required", "error", err)
		os.Exit(1)
	}
	passwordHash, err := auth.HashPassword(cfg.AdminBootstrapPassword)
	if err != nil {
		slog.Error("Could not hash initial administrator password", "error", err)
		os.Exit(1)
	}
	requestID, err := newRequestID()
	if err != nil {
		slog.Error("Could not create administrator-bootstrap request ID", "error", err)
		os.Exit(1)
	}
	if err := store.BootstrapAdmin(context.Background(), cfg.AdminBootstrapEmail, passwordHash, requestID); err != nil {
		if errors.Is(err, admin.ErrAlreadyBootstrapped) {
			slog.Info("Administrator was initialized by another process")
			return
		}
		slog.Error("Could not initialize administrator", "error", err)
		os.Exit(1)
	}
	slog.Info("Owner administrator created", "email", cfg.AdminBootstrapEmail, "request_id", requestID)
}

func bootstrapAdministrator(cfg *config.Config, store *admin.DatabaseStore, pool interface{ Close() }) {
	defer pool.Close()
	if err := validateAdministratorCredentials(cfg); err != nil {
		slog.Error(err.Error())
		os.Exit(1)
	}
	passwordHash, err := auth.HashPassword(cfg.AdminBootstrapPassword)
	if err != nil {
		slog.Error("Could not hash bootstrap administrator password", "error", err)
		os.Exit(1)
	}
	requestID, err := newRequestID()
	if err != nil {
		slog.Error("Could not create administrator-bootstrap request ID", "error", err)
		os.Exit(1)
	}
	if err := store.BootstrapAdmin(context.Background(), cfg.AdminBootstrapEmail, passwordHash, requestID); err != nil {
		if errors.Is(err, admin.ErrAlreadyBootstrapped) {
			slog.Error("Administrator bootstrap has already been completed; use reset-password for recovery")
		} else {
			slog.Error("Could not bootstrap administrator", "error", err)
		}
		os.Exit(1)
	}
	slog.Info("Owner administrator created", "email", cfg.AdminBootstrapEmail, "request_id", requestID)
}

func resetAdministratorPassword(cfg *config.Config, store *admin.DatabaseStore, pool interface{ Close() }) {
	defer pool.Close()
	if err := validateAdministratorCredentials(cfg); err != nil {
		slog.Error(err.Error())
		os.Exit(1)
	}
	passwordHash, err := auth.HashPassword(cfg.AdminBootstrapPassword)
	if err != nil {
		slog.Error("Could not hash administrator password", "error", err)
		os.Exit(1)
	}
	requestID, err := newRequestID()
	if err != nil {
		slog.Error("Could not create password-reset request ID", "error", err)
		os.Exit(1)
	}
	if err := store.ResetAdministratorPassword(context.Background(), cfg.AdminBootstrapEmail, passwordHash, requestID); err != nil {
		if errors.Is(err, admin.ErrNotFound) {
			slog.Error("Administrator was not found", "email", cfg.AdminBootstrapEmail)
		} else {
			slog.Error("Could not reset administrator password", "error", err)
		}
		os.Exit(1)
	}
	slog.Info("Administrator password reset and existing sessions revoked", "email", cfg.AdminBootstrapEmail, "request_id", requestID)
}

func validateAdministratorCredentials(cfg *config.Config) error {
	if cfg.AdminBootstrapEmail == "" || len(cfg.AdminBootstrapPassword) < 16 {
		return errors.New("ADMIN_BOOTSTRAP_EMAIL and an ADMIN_BOOTSTRAP_PASSWORD of at least 16 characters must be set together")
	}
	address, err := mail.ParseAddress(cfg.AdminBootstrapEmail)
	if err != nil || address.Address != cfg.AdminBootstrapEmail {
		return errors.New("ADMIN_BOOTSTRAP_EMAIL must be a valid email address")
	}
	if cfg.AdminBootstrapPassword == "replaceWithAtLeast12Characters" || cfg.AdminBootstrapPassword == "development-admin-change-me" {
		return errors.New("ADMIN_BOOTSTRAP_PASSWORD must not use a documented placeholder")
	}
	return nil
}

func newRequestID() (string, error) {
	rawID := make([]byte, 12)
	if _, err := rand.Read(rawID); err != nil {
		return "", err
	}
	return hex.EncodeToString(rawID), nil
}
