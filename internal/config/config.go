package config

import (
	"os"
	"strconv"
	"strings"
	"time"

	"app/internal/abuse"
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
	TrustedProxyCIDRs          string
	RateLimits                 abuse.Config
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
		TrustedProxyCIDRs:          strings.TrimSpace(os.Getenv("TRUSTED_PROXY_CIDRS")),
		RateLimits:                 loadRateLimits(),
	}
}

func loadRateLimits() abuse.Config {
	value := abuse.DefaultConfig()
	value.MaxEntries = getEnvPositiveInt("RATE_LIMIT_MAX_ENTRIES", value.MaxEntries)
	value.Registration = getEnvLimit("RATE_LIMIT_REGISTRATION", value.Registration)
	value.RegistrationDaily = getEnvLimit("RATE_LIMIT_REGISTRATION_DAILY", value.RegistrationDaily)
	value.LoginIP = getEnvLimit("RATE_LIMIT_LOGIN_IP", value.LoginIP)
	value.DesktopAuthorize = getEnvLimit("RATE_LIMIT_DESKTOP_AUTHORIZE", value.DesktopAuthorize)
	value.DesktopTokenIP = getEnvLimit("RATE_LIMIT_DESKTOP_TOKEN_IP", value.DesktopTokenIP)
	value.DesktopTokenSecret = getEnvLimit("RATE_LIMIT_DESKTOP_TOKEN_SECRET", value.DesktopTokenSecret)
	value.FriendSearch = getEnvLimit("RATE_LIMIT_FRIEND_SEARCH", value.FriendSearch)
	value.MessageSender = getEnvLimit("RATE_LIMIT_MESSAGE_SENDER", value.MessageSender)
	value.MessagePair = getEnvLimit("RATE_LIMIT_MESSAGE_PAIR", value.MessagePair)
	value.MessageHistory = getEnvLimit("RATE_LIMIT_MESSAGE_HISTORY", value.MessageHistory)
	value.MessageList = getEnvLimit("RATE_LIMIT_MESSAGE_LIST", value.MessageList)
	value.MessageRead = getEnvLimit("RATE_LIMIT_MESSAGE_READ", value.MessageRead)
	value.MessageTyping = getEnvLimit("RATE_LIMIT_MESSAGE_TYPING", value.MessageTyping)
	value.MessageEvents = getEnvLimit("RATE_LIMIT_MESSAGE_EVENTS", value.MessageEvents)
	value.LoginFailures.Threshold = getEnvPositiveInt("RATE_LIMIT_LOGIN_FAILURE_THRESHOLD", value.LoginFailures.Threshold)
	value.LoginFailures.BaseDelay = getEnvPositiveDuration("RATE_LIMIT_LOGIN_COOLDOWN_BASE", value.LoginFailures.BaseDelay)
	value.LoginFailures.MaxDelay = getEnvPositiveDuration("RATE_LIMIT_LOGIN_COOLDOWN_MAX", value.LoginFailures.MaxDelay)
	value.LoginFailures.ResetAfter = getEnvPositiveDuration("RATE_LIMIT_LOGIN_FAILURE_RESET", value.LoginFailures.ResetAfter)
	if value.LoginFailures.MaxDelay < value.LoginFailures.BaseDelay {
		value.LoginFailures.MaxDelay = value.LoginFailures.BaseDelay
	}
	return value
}

func getEnvLimit(prefix string, fallback abuse.Limit) abuse.Limit {
	return abuse.Limit{
		Name:     fallback.Name,
		Requests: getEnvPositiveInt(prefix+"_REQUESTS", fallback.Requests),
		Window:   getEnvPositiveDuration(prefix+"_WINDOW", fallback.Window),
		Burst:    getEnvPositiveInt(prefix+"_BURST", fallback.Burst),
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

func getEnvPositiveDuration(key string, fallback time.Duration) time.Duration {
	value := getEnvDuration(key, fallback)
	if value <= 0 {
		return fallback
	}
	return value
}

func getEnvPositiveInt(key string, fallback int) int {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil || parsed < 1 {
		return fallback
	}
	return parsed
}
