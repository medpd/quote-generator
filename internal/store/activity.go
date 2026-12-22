package store

import (
	"context"
	"fmt"
	"time"

	"github.com/medpd/quote-generator/internal/model"
)

func (s *SQLiteRecordStore) LogActivity(ctx context.Context, userID int, action, detail string) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO activity_log (user_id, action, detail) VALUES (?, ?, ?)`,
		userID, action, detail)
	if err != nil {
		return fmt.Errorf("insert activity log: %w", err)
	}

	_, err = s.db.ExecContext(ctx,
		`DELETE FROM activity_log WHERE user_id = ? AND id NOT IN
		(SELECT id FROM activity_log WHERE user_id = ? ORDER BY id DESC LIMIT 200)`,
		userID, userID)
	if err != nil {
		s.logger.WarnContext(ctx, "Failed to prune activity log", "err", err)
	}

	return nil
}

func (s *SQLiteRecordStore) GetRecentActivity(ctx context.Context, userID, limit int) ([]model.ActivityLogEntry, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, action, detail, created_at FROM activity_log
		WHERE user_id = ? ORDER BY id DESC LIMIT ?`,
		userID, limit)
	if err != nil {
		return nil, fmt.Errorf("query activity log: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var entries []model.ActivityLogEntry
	for rows.Next() {
		var e model.ActivityLogEntry
		var createdAt time.Time
		if err := rows.Scan(&e.ID, &e.Action, &e.Detail, &createdAt); err != nil {
			return nil, fmt.Errorf("scan activity log: %w", err)
		}
		e.CreatedAt = createdAt.UTC()
		entries = append(entries, e)
	}
	return entries, rows.Err()
}
