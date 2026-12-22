package config

import (
	"log/slog"
	"testing"
)

func TestParseLogLevel(t *testing.T) {
	if ParseLogLevel("debug") != slog.LevelDebug {
		t.Error("expected debug level")
	}
	if ParseLogLevel("WARN") != slog.LevelWarn {
		t.Error("expected warn level")
	}
	if ParseLogLevel("warning") != slog.LevelWarn {
		t.Error("expected warning to map to warn level")
	}
	if ParseLogLevel("error") != slog.LevelError {
		t.Error("expected error level")
	}
	if ParseLogLevel("") != slog.LevelInfo {
		t.Error("expected default info level")
	}
}

func TestLoadLocation(t *testing.T) {
	if loc := LoadLocation("UTC"); loc.String() != "UTC" {
		t.Errorf("LoadLocation(UTC) = %q, want UTC", loc.String())
	}
	if loc := LoadLocation("Invalid/Zone_Name"); loc.String() != "UTC" {
		t.Errorf("LoadLocation(invalid) = %q, want UTC fallback", loc.String())
	}
}

func TestLoad(t *testing.T) {
	t.Setenv("ADDR", "")
	t.Setenv("DB_PATH", "")
	t.Setenv("LOG_LEVEL", "debug")
	t.Setenv("TZ", "UTC")
	t.Setenv("DEFAULT_LANGUAGE", "")

	cfg := Load()
	if cfg.Addr != DefaultAddr {
		t.Errorf("Addr = %q, want %q", cfg.Addr, DefaultAddr)
	}
	if cfg.DBPath != DefaultDBPath {
		t.Errorf("DBPath = %q, want %q", cfg.DBPath, DefaultDBPath)
	}
	if cfg.LogLevel != slog.LevelDebug {
		t.Errorf("LogLevel = %v, want debug", cfg.LogLevel)
	}
	if cfg.Location.String() != "UTC" {
		t.Errorf("Location = %q, want UTC", cfg.Location.String())
	}
	if cfg.DefaultLanguage != "pl" {
		t.Errorf("DefaultLanguage = %q, want pl", cfg.DefaultLanguage)
	}

	t.Setenv("DEFAULT_LANGUAGE", "en-US")
	if got := Load().DefaultLanguage; got != "en" {
		t.Errorf("DefaultLanguage(en-US) = %q, want en", got)
	}

	t.Setenv("DEFAULT_LANGUAGE", "xx")
	if got := Load().DefaultLanguage; got != "pl" {
		t.Errorf("DefaultLanguage(xx) = %q, want pl", got)
	}
}
