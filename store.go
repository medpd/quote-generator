package main

import (
	"context"
	"database/sql"
	"log/slog"
)

type SQLiteRecordStore struct {
	db     *sql.DB
	logger *slog.Logger
}

func NewSQLiteRecordStore(db *sql.DB, logger *slog.Logger) *SQLiteRecordStore {
	return &SQLiteRecordStore{db: db, logger: logger}
}

func (s *SQLiteRecordStore) Ping(ctx context.Context) error {
	return s.db.PingContext(ctx)
}
