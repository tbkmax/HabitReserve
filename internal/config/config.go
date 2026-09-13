package config

import (
	"os"
	"strings"
	"time"
)

// Config holds the application configuration settings.
type Config struct {
	Port                       string
	Host                       string
	ReadTimeout                time.Duration
	WriteTimeout               time.Duration
	IdleTimeout                time.Duration
	ShutdownTimeout            time.Duration
	DatabaseURL                string
	JWTSecret                  string
	TokenTTL                   time.Duration
	AdminSessionTTL            time.Duration
	AdminBootstrapEmail        string
	AdminBootstrapPassword     string
	AdminEnablePermanentDelete bool
}

// Load reads configuration from environment variables with sensible defaults.
func Load() *Config {
	return &Config{
		Port:                       getEnv("PORT", "8080"),
		Host:                       getEnv("HOST", ""),
		ReadTimeout:                getEnvDuration("READ_TIMEOUT", 10*time.Second),
		WriteTimeout:               getEnvDuration("WRITE_TIMEOUT", 10*time.Second),
		IdleTimeout:                getEnvDuration("IDLE_TIMEOUT", 120*time.Second),
		ShutdownTimeout:            getEnvDuration("SHUTDOWN_TIMEOUT", 10*time.Second),
		DatabaseURL:                getEnv("DATABASE_URL", "postgres://postgres:postgres@localhost:5432/myapp?sslmode=disable"),
		JWTSecret:                  getEnv("JWT_SECRET", "development-only-change-me"),
		TokenTTL:                   getEnvDuration("TOKEN_TTL", 24*time.Hour),
		AdminSessionTTL:            getEnvDuration("ADMIN_SESSION_TTL", 30*time.Minute),
		AdminBootstrapEmail:        strings.ToLower(strings.TrimSpace(os.Getenv("ADMIN_BOOTSTRAP_EMAIL"))),
		AdminBootstrapPassword:     os.Getenv("ADMIN_BOOTSTRAP_PASSWORD"),
		AdminEnablePermanentDelete: strings.EqualFold(os.Getenv("ADMIN_ENABLE_PERMANENT_DELETE"), "true"),
	}
}

// Addr returns the formatted network address (e.g. ":8080" or "127.0.0.1:8080").
func (c *Config) Addr() string {
	return c.Host + ":" + c.Port
}

func getEnv(key, fallback string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return fallback
}

func getEnvDuration(key string, fallback time.Duration) time.Duration {
	val := os.Getenv(key)
	if val == "" {
		return fallback
	}
	d, err := time.ParseDuration(val)
	if err != nil {
		return fallback
	}
	return d
}
