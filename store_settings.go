package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

func (s *SQLiteRecordStore) GetSetting(ctx context.Context, key string, userID int) (string, error) {
	var value string
	err := s.db.QueryRowContext(ctx, "SELECT value FROM settings WHERE key = ? AND user_id = ?", key, userID).Scan(&value)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", nil
		}
		return "", fmt.Errorf("error getting setting %s: %w", key, err)
	}
	return value, nil
}

func (s *SQLiteRecordStore) SetSetting(ctx context.Context, key, value string, userID int) error {
	_, err := s.db.ExecContext(ctx,
		"INSERT OR REPLACE INTO settings (user_id, key, value) VALUES (?, ?, ?)",
		userID, key, value)
	if err != nil {
		return fmt.Errorf("error setting %s: %w", key, err)
	}
	return nil
}

func (s *SQLiteRecordStore) GetAllSettings(ctx context.Context, userID int) (map[string]string, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT key, value FROM settings WHERE user_id = ?", userID)
	if err != nil {
		return nil, fmt.Errorf("error querying settings: %w", err)
	}
	defer func() { _ = rows.Close() }()

	settings := make(map[string]string)
	for rows.Next() {
		var key, value string
		if err := rows.Scan(&key, &value); err != nil {
			continue
		}
		settings[key] = value
	}
	return settings, rows.Err()
}

func (s *SQLiteRecordStore) IsRegistrationOpen(ctx context.Context) (bool, error) {
	var value string
	err := s.db.QueryRowContext(ctx, "SELECT value FROM app_settings WHERE key = 'registration_open'").Scan(&value)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return true, nil
		}
		return false, fmt.Errorf("error checking registration status: %w", err)
	}
	return value == "1", nil
}

func (s *SQLiteRecordStore) SetRegistrationOpen(ctx context.Context, open bool) error {
	val := "0"
	if open {
		val = "1"
	}
	_, err := s.db.ExecContext(ctx, "INSERT OR REPLACE INTO app_settings (key, value) VALUES ('registration_open', ?)", val)
	if err != nil {
		return fmt.Errorf("error setting registration status: %w", err)
	}
	return nil
}
