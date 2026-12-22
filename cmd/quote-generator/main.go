package main

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	_ "github.com/mattn/go-sqlite3"

	"github.com/medpd/quote-generator/internal/config"
	"github.com/medpd/quote-generator/internal/server"
	"github.com/medpd/quote-generator/internal/store"
)

func main() {
	cfg := config.Load()
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: cfg.LogLevel}))

	db, err := sql.Open("sqlite3", store.SQLiteDSN(cfg.DBPath))
	if err != nil {
		logger.Error("Failed to open database", slog.Any("error", err))
		os.Exit(1)
	}
	defer func() { _ = db.Close() }()

	// SQLite handles one writer at a time; a single pooled connection guarantees
	// per-connection pragmas (like foreign_keys) apply consistently.
	db.SetMaxOpenConns(1)

	if _, err := db.Exec("PRAGMA foreign_keys = ON"); err != nil {
		logger.Error("Failed to enable SQLite foreign keys", slog.Any("error", err))
		os.Exit(1)
	}

	recordStore := store.NewSQLiteRecordStore(db, logger, cfg.Location)
	if err := recordStore.Init(context.Background()); err != nil {
		logger.Error("Failed to initialize database store", slog.Any("error", err))
		os.Exit(1)
	}

	if err := recordStore.SeedDefaultAdmin(context.Background()); err != nil {
		logger.Error("Failed to seed default admin user", slog.Any("error", err))
		os.Exit(1)
	}

	app, err := server.New(logger, recordStore, cfg.Location)
	if err != nil {
		logger.Error("Failed to initialize application server", slog.Any("error", err))
		os.Exit(1)
	}
	app.SetDefaultLanguage(cfg.DefaultLanguage)

	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           app.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go func() {
		logger.Info("Server starting", slog.String("addr", cfg.Addr))
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("Server failed to start", slog.Any("error", err))
			os.Exit(1)
		}
	}()

	<-ctx.Done()
	logger.Info("Shutting down server...")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("Server forced to shutdown", slog.Any("error", err))
		os.Exit(1)
	}
	logger.Info("Server stopped cleanly")
}
