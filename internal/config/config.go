package config

import (
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/medpd/quote-generator/internal/i18n"
)

const (
	DefaultAddr   = ":8080"
	DefaultDBPath = "/data/data.db"
	DefaultTZ     = "Europe/Warsaw"
)

// Config holds runtime configuration loaded from environment variables.
type Config struct {
	Addr            string
	DBPath          string
	LogLevel        slog.Level
	Location        *time.Location
	DefaultLanguage string
}

// Load reads application configuration from environment variables with sensible defaults.
func Load() Config {
	addr := strings.TrimSpace(os.Getenv("ADDR"))
	if addr == "" {
		addr = DefaultAddr
	}

	dbPath := strings.TrimSpace(os.Getenv("DB_PATH"))
	if dbPath == "" {
		dbPath = DefaultDBPath
	}

	return Config{
		Addr:            addr,
		DBPath:          dbPath,
		LogLevel:        ParseLogLevel(os.Getenv("LOG_LEVEL")),
		Location:        LoadLocation(os.Getenv("TZ")),
		DefaultLanguage: i18n.Default().Resolve(os.Getenv("DEFAULT_LANGUAGE")),
	}
}

// ParseLogLevel converts a string log level (debug, info, warn, error) to slog.Level.
func ParseLogLevel(raw string) slog.Level {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

// LoadLocation loads an IANA timezone name, falling back to Europe/Warsaw and then UTC.
func LoadLocation(tzName string) *time.Location {
	tzName = strings.TrimSpace(tzName)
	if tzName == "" {
		tzName = DefaultTZ
	}
	loc, err := time.LoadLocation(tzName)
	if err != nil {
		return time.UTC
	}
	return loc
}
