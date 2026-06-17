package config

import (
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

type Config struct {
	HTTPAddr          string
	PublicURL         string
	DatabaseURL       string
	Storage           string
	Executor          string
	SessionCookieName string
	SessionTTL        time.Duration
	AppMasterKey      string
	AllowedOrigin     string
	SSHTimeout        time.Duration
	SSHKnownHosts     string
	SSHHostKeyMode    string
	HostConcurrency   int
	JobLogRetention   int
	AuditRetention    int
	MaxBodyBytes      int64
	AuthRateLimit     int
	LogLevel          slog.Level
}

func FromEnv() Config {
	return Config{
		HTTPAddr:          getenv("LGSMGUI_HTTP_ADDR", ":8080"),
		PublicURL:         getenv("LGSMGUI_PUBLIC_URL", "http://localhost:5173"),
		DatabaseURL:       getenv("DATABASE_URL", "postgres://lgsm_gui:lgsm_gui@localhost:5432/lgsm_gui?sslmode=disable"),
		Storage:           getenv("LGSMGUI_STORAGE", "memory"),
		Executor:          getenv("LGSMGUI_EXECUTOR", "dry-run"),
		SessionCookieName: getenv("LGSMGUI_SESSION_COOKIE", "lgsm_gui_session"),
		SessionTTL:        durationEnv("LGSMGUI_SESSION_TTL", 24*time.Hour),
		AppMasterKey:      getenv("LGSMGUI_APP_MASTER_KEY", "dev-only-change-me-32-bytes-minimum"),
		AllowedOrigin:     getenv("LGSMGUI_ALLOWED_ORIGIN", "http://localhost:5173"),
		SSHTimeout:        durationEnv("LGSMGUI_SSH_TIMEOUT", 30*time.Second),
		SSHKnownHosts:     getenv("LGSMGUI_SSH_KNOWN_HOSTS", defaultKnownHostsPath()),
		SSHHostKeyMode:    getenv("LGSMGUI_SSH_HOST_KEY_MODE", "known_hosts"),
		HostConcurrency:   intEnv("LGSMGUI_HOST_CONCURRENCY", 2),
		JobLogRetention:   intEnv("LGSMGUI_JOB_RETENTION", 200),
		AuditRetention:    intEnv("LGSMGUI_AUDIT_RETENTION", 2000),
		MaxBodyBytes:      int64(intEnv("LGSMGUI_MAX_BODY_BYTES", 8<<20)),
		AuthRateLimit:     intEnv("LGSMGUI_AUTH_RATE_LIMIT", 20),
		LogLevel:          logLevelEnv("LGSMGUI_LOG_LEVEL", slog.LevelInfo),
	}
}

func defaultKnownHostsPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".ssh", "known_hosts")
}

func getenv(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func intEnv(key string, fallback int) int {
	raw := os.Getenv(key)
	if raw == "" {
		return fallback
	}
	value, err := strconv.Atoi(raw)
	if err != nil {
		return fallback
	}
	return value
}

func durationEnv(key string, fallback time.Duration) time.Duration {
	raw := os.Getenv(key)
	if raw == "" {
		return fallback
	}
	value, err := time.ParseDuration(raw)
	if err != nil {
		return fallback
	}
	return value
}

func logLevelEnv(key string, fallback slog.Level) slog.Level {
	raw := os.Getenv(key)
	if raw == "" {
		return fallback
	}
	switch raw {
	case "debug":
		return slog.LevelDebug
	case "warn":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		if level, err := strconv.Atoi(raw); err == nil {
			return slog.Level(level)
		}
		return fallback
	}
}
