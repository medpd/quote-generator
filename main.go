package main

import (
	"context"
	"database/sql"
	"encoding/gob"
	"errors"
	"html/template"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/gorilla/sessions"
	_ "github.com/mattn/go-sqlite3"

	"github.com/medpd/quote-generator/internal/model"
	"github.com/medpd/quote-generator/web"
)

var warsawLoc *time.Location

func loadAppLocation() *time.Location {
	tzName := strings.TrimSpace(os.Getenv("TZ"))
	if tzName == "" {
		tzName = "Europe/Warsaw"
	}
	loc, err := time.LoadLocation(tzName)
	if err != nil {
		return time.UTC
	}
	return loc
}

func init() {
	warsawLoc = loadAppLocation()
}

const (
	defaultDBPath = "/data/data.db"
)

func sqliteDSN(path string) string {
	sep := "?"
	if strings.Contains(path, "?") {
		sep = "&"
	}
	return path + sep + "_foreign_keys=on&_journal_mode=WAL&_busy_timeout=5000"
}

type Application struct {
	logger      *slog.Logger
	store       *SQLiteRecordStore
	templates   *template.Template
	sessions    *sessions.CookieStore
	authLimiter *authRateLimiter
}

func parseLogLevel(raw string) slog.Level {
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

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: parseLogLevel(os.Getenv("LOG_LEVEL"))}))

	dbPath := os.Getenv("DB_PATH")
	if dbPath == "" {
		dbPath = defaultDBPath
	}

	db, err := sql.Open("sqlite3", sqliteDSN(dbPath))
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

	store := NewSQLiteRecordStore(db, logger)
	if err := store.Init(context.Background()); err != nil {
		logger.Error("Failed to initialize database store", slog.Any("error", err))
		os.Exit(1)
	}

	if err := store.SeedDefaultAdmin(context.Background()); err != nil {
		logger.Error("Failed to seed default admin user", slog.Any("error", err))
		os.Exit(1)
	}

	gob.Register(&model.User{})

	tmpl, err := template.New("").Funcs(templateFuncs()).ParseFS(web.TemplatesFS, "templates/*.html", "templates/partials/*.html")
	if err != nil {
		logger.Error("Could not parse templates", slog.Any("error", err))
		os.Exit(1)
	}

	cookieStore := newCookieStore(logger)

	app := &Application{
		logger:      logger,
		store:       store,
		templates:   tmpl,
		sessions:    cookieStore,
		authLimiter: newAuthRateLimiter(15, 5*time.Minute),
	}

	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = ":8080"
	}

	srv := &http.Server{
		Addr:              addr,
		Handler:           app.routes(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go func() {
		logger.Info("Server starting", slog.String("addr", addr))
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
