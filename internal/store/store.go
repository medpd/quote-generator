package store

import (
	"context"
	"database/sql"
	"log/slog"
	"strings"
	"time"
)

// SQLiteDSN appends standard SQLite pragmas (foreign keys, WAL journal mode,
// busy timeout) to a database path or URI.
func SQLiteDSN(path string) string {
	sep := "?"
	if strings.Contains(path, "?") {
		sep = "&"
	}
	return path + sep + "_foreign_keys=on&_journal_mode=WAL&_busy_timeout=5000"
}

type SQLiteRecordStore struct {
	db     *sql.DB
	logger *slog.Logger
	loc    *time.Location
}

func NewSQLiteRecordStore(db *sql.DB, logger *slog.Logger, loc *time.Location) *SQLiteRecordStore {
	if loc == nil {
		loc = time.UTC
	}
	return &SQLiteRecordStore{
		db:     db,
		logger: logger,
		loc:    loc,
	}
}

func (s *SQLiteRecordStore) Ping(ctx context.Context) error {
	return s.db.PingContext(ctx)
}
