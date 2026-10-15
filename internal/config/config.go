package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"app/internal/abuse"
)

// Config holds the application configuration settings.
type Config struct {
	Port                           string
	Host                           string
	MetricsAddr                    string
	ReadTimeout                    time.Duration
	WriteTimeout                   time.Duration
	IdleTimeout                    time.Duration
	ShutdownTimeout                time.Duration
	DatabaseURL                    string
	JWTSecret                      string
	TokenTTL                       time.Duration
	AdminSessionTTL                time.Duration
	AdminBootstrapEmail            string
	AdminBootstrapPassword         string
	AdminAutoBootstrap             bool
	AdminEnablePermanentDelete     bool
	AdminAllowInsecureLocalHTTP    bool
	AccountCleanupExecutionEnabled bool
	TrustedProxyCIDRs              string
	WebAuthnRPID                   string
	WebAuthnOrigin                 string
	PasskeySignupRequired          bool
	RateLimits                     abuse.Config
}

// LoadPublic reads and validates configuration for the public service.
// Credentials and signing secrets deliberately have no development fallback.
func LoadPublic() (*Config, error) {
	cfg := load()
	cleanupExecution, err := getEnvBool("ACCOUNT_CLEANUP_EXECUTION_ENABLED", false)
	if err != nil {
		return nil, err
	}
	cfg.AccountCleanupExecutionEnabled = cleanupExecution
	cfg.PasskeySignupRequired, err = getEnvBool("PASSKEY_SIGNUP_REQUIRED", true)
	if err != nil {
		return nil, err
	}
	cfg.RateLimits.Disabled, err = getEnvBool("LOCAL_DEV_DISABLE_RATE_LIMITS", false)
	if err != nil {
		return nil, err
	}
	if cfg.RateLimits.Disabled && (cfg.WebAuthnRPID != "localhost" || cfg.WebAuthnOrigin != "https://localhost") {
		return nil, errors.New("LOCAL_DEV_DISABLE_RATE_LIMITS requires WEBAUTHN_RP_ID=localhost and WEBAUTHN_ORIGIN=https://localhost")
	}
	if cfg.WebAuthnRPID == "" || cfg.WebAuthnOrigin == "" {
		return nil, errors.New("WEBAUTHN_RP_ID and WEBAUTHN_ORIGIN are required")
	}
	if err := requireDatabaseURL(cfg); err != nil {
		return nil, err
	}
	if err := validateJWTSecret(cfg.JWTSecret); err != nil {
		return nil, err
	}
	return cfg, nil
}

// LoadAdmin reads and validates configuration for the private admin service.
// JWT_SECRET is intentionally not required because admin sessions are stored
// server-side and do not use the public token signer.
func LoadAdmin() (*Config, error) {
	cfg := load()
	cfg.MetricsAddr = getEnv("METRICS_ADDR", "127.0.0.1:9091")
	var err error
	cfg.AdminSessionTTL, err = adminSessionTTL(os.Getenv("ADMIN_SESSION_TTL"))
	if err != nil {
		return nil, err
	}
	cfg.AdminAllowInsecureLocalHTTP, err = getEnvBool("ADMIN_ALLOW_INSECURE_LOCAL_HTTP", false)
	if err != nil {
		return nil, err
	}
	cfg.AdminAutoBootstrap, err = getEnvBool("ADMIN_AUTO_BOOTSTRAP", false)
	if err != nil {
		return nil, err
	}
	adminDelete, err := getEnvBool("ADMIN_ENABLE_PERMANENT_DELETE", false)
	if err != nil {
		return nil, err
	}
	cleanupExecution, err := getEnvBool("ACCOUNT_CLEANUP_EXECUTION_ENABLED", false)
	if err != nil {
		return nil, err
	}
	cfg.AdminEnablePermanentDelete = adminDelete
	cfg.AccountCleanupExecutionEnabled = cleanupExecution
	if err := requireDatabaseURL(cfg); err != nil {
		return nil, err
	}
	return cfg, nil
}

func adminSessionTTL(raw string) (time.Duration, error) {
	if strings.TrimSpace(raw) == "" {
		return 30 * time.Minute, nil
	}
	duration, err := time.ParseDuration(raw)
	if err != nil || duration < 5*time.Minute || duration > 60*time.Minute {
		return 0, errors.New("ADMIN_SESSION_TTL must be between 5m and 60m")
	}
	return duration, nil
}

func load() *Config {
	return &Config{
		Port:                   getEnv("PORT", "8080"),
		Host:                   getEnv("HOST", ""),
		MetricsAddr:            getEnv("METRICS_ADDR", "127.0.0.1:9090"),
		ReadTimeout:            getEnvDuration("READ_TIMEOUT", 10*time.Second),
		WriteTimeout:           getEnvDuration("WRITE_TIMEOUT", 10*time.Second),
		IdleTimeout:            getEnvDuration("IDLE_TIMEOUT", 120*time.Second),
		ShutdownTimeout:        getEnvDuration("SHUTDOWN_TIMEOUT", 10*time.Second),
		DatabaseURL:            strings.TrimSpace(os.Getenv("DATABASE_URL")),
		JWTSecret:              strings.TrimSpace(os.Getenv("JWT_SECRET")),
		TokenTTL:               getEnvDuration("TOKEN_TTL", 24*time.Hour),
		AdminSessionTTL:        getEnvDuration("ADMIN_SESSION_TTL", 30*time.Minute),
		AdminBootstrapEmail:    strings.ToLower(strings.TrimSpace(os.Getenv("ADMIN_BOOTSTRAP_EMAIL"))),
		AdminBootstrapPassword: os.Getenv("ADMIN_BOOTSTRAP_PASSWORD"),
		TrustedProxyCIDRs:      strings.TrimSpace(os.Getenv("TRUSTED_PROXY_CIDRS")),
		WebAuthnRPID:           getEnv("WEBAUTHN_RP_ID", "localhost"),
		WebAuthnOrigin:         getEnv("WEBAUTHN_ORIGIN", "https://localhost"),
		RateLimits:             loadRateLimits(),
	}
}

func requireDatabaseURL(cfg *Config) error {
	if cfg.DatabaseURL == "" {
		return errors.New("DATABASE_URL is required")
	}
	return nil
}

func validateJWTSecret(secret string) error {
	if secret == "" {
		return errors.New("JWT_SECRET is required")
	}
	switch strings.ToLower(secret) {
	case "development-only-change-me", "replace-with-a-long-random-secret":
		return errors.New("JWT_SECRET must not use a documented placeholder")
	}
	if len(secret) < 32 {
		return errors.New("JWT_SECRET must be at least 32 characters")
	}
	return nil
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

func getEnvBool(key string, fallback bool) (bool, error) {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback, nil
	}
	parsed, err := strconv.ParseBool(value)
	if err != nil || (value != "true" && value != "false") {
		return false, fmt.Errorf("%s must be true or false", key)
	}
	return parsed, nil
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
