package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"

	"github.com/medpd/quote-generator/internal/model"
)

func (s *SQLiteRecordStore) GetAll(ctx context.Context, userID int) ([]model.DBRecord, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT id, user_id, name, value, quantity, markup, comments, gwarancja, COALESCE(description, ''), COALESCE(link, '') FROM records WHERE user_id = ? ORDER BY position ASC, id ASC", userID)
	if err != nil {
		return nil, fmt.Errorf("error querying records: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var records []model.DBRecord
	for rows.Next() {
		var rec model.DBRecord
		if err := rows.Scan(&rec.ID, &rec.UserID, &rec.Name, &rec.Value, &rec.Quantity, &rec.Markup, &rec.Comments, &rec.Gwarancja, &rec.Description, &rec.Link); err != nil {
			s.logger.ErrorContext(ctx, "Error scanning a database row", slog.Any("error", err))
			continue
		}
		records = append(records, rec)
	}

	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating records: %w", err)
	}

	return records, nil
}

func (s *SQLiteRecordStore) GetByID(ctx context.Context, id int, userID int) (*model.DBRecord, error) {
	row := s.db.QueryRowContext(ctx, "SELECT id, user_id, name, value, quantity, markup, comments, gwarancja, COALESCE(description, ''), COALESCE(link, '') FROM records WHERE id = ? AND user_id = ?", id, userID)
	var rec model.DBRecord
	if err := row.Scan(&rec.ID, &rec.UserID, &rec.Name, &rec.Value, &rec.Quantity, &rec.Markup, &rec.Comments, &rec.Gwarancja, &rec.Description, &rec.Link); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("record with ID %d not found: %w", id, err)
		}
		return nil, fmt.Errorf("error scanning record ID %d: %w", id, err)
	}
	return &rec, nil
}

func (s *SQLiteRecordStore) Create(ctx context.Context, userID int, name, valueStr string, quantity int, markupStr string, comments string, gwarancja string, description string, link string) (int64, error) {
	stmt, err := s.db.PrepareContext(ctx, `INSERT INTO records(user_id, name, value, quantity, markup, comments, gwarancja, description, link, position)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, (SELECT COALESCE(MAX(position), 0) + 1 FROM records WHERE user_id = ?))`)
	if err != nil {
		return 0, fmt.Errorf("error preparing insert statement: %w", err)
	}
	defer func() { _ = stmt.Close() }()

	res, err := stmt.ExecContext(ctx, userID, name, valueStr, quantity, markupStr, comments, gwarancja, description, link, userID)
	if err != nil {
		return 0, fmt.Errorf("error executing insert statement: %w", err)
	}

	return res.LastInsertId()
}

func (s *SQLiteRecordStore) Update(ctx context.Context, id int, userID int, name, valueStr string, quantity int, markupStr string, comments string, gwarancja string, description string, link string) (int64, error) {
	stmt, err := s.db.PrepareContext(ctx, "UPDATE records SET name = ?, value = ?, quantity = ?, markup = ?, comments = ?, gwarancja = ?, description = ?, link = ? WHERE id = ? AND user_id = ?")
	if err != nil {
		return 0, fmt.Errorf("error preparing update statement: %w", err)
	}
	defer func() { _ = stmt.Close() }()

	res, err := stmt.ExecContext(ctx, name, valueStr, quantity, markupStr, comments, gwarancja, description, link, id, userID)
	if err != nil {
		return 0, fmt.Errorf("error executing update statement: %w", err)
	}

	return res.RowsAffected()
}

func (s *SQLiteRecordStore) Delete(ctx context.Context, id int, userID int) (int64, error) {
	stmt, err := s.db.PrepareContext(ctx, "DELETE FROM records WHERE id = ? AND user_id = ?")
	if err != nil {
		return 0, fmt.Errorf("error preparing delete statement: %w", err)
	}
	defer func() { _ = stmt.Close() }()

	res, err := stmt.ExecContext(ctx, id, userID)
	if err != nil {
		return 0, fmt.Errorf("error executing delete statement: %w", err)
	}

	return res.RowsAffected()
}

func (s *SQLiteRecordStore) DeleteAll(ctx context.Context, userID int) error {
	if _, err := s.db.ExecContext(ctx, "DELETE FROM records WHERE user_id = ?", userID); err != nil {
		return fmt.Errorf("error deleting all records: %w", err)
	}
	if _, err := s.db.ExecContext(ctx, "DELETE FROM draft_meta WHERE user_id = ?", userID); err != nil {
		return fmt.Errorf("error clearing draft metadata: %w", err)
	}
	return nil
}

func (s *SQLiteRecordStore) Reorder(ctx context.Context, userID int, orderedIDs []int) error {
	if len(orderedIDs) == 0 {
		return fmt.Errorf("no record IDs provided")
	}

	seen := make(map[int]struct{}, len(orderedIDs))
	for _, id := range orderedIDs {
		if id <= 0 {
			return fmt.Errorf("invalid record ID: %d", id)
		}
		if _, exists := seen[id]; exists {
			return fmt.Errorf("duplicate record ID: %d", id)
		}
		seen[id] = struct{}{}
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("error starting reorder transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	stmt, err := tx.PrepareContext(ctx, "UPDATE records SET position = ? WHERE id = ? AND user_id = ?")
	if err != nil {
		return fmt.Errorf("error preparing reorder statement: %w", err)
	}
	defer func() { _ = stmt.Close() }()

	for idx, id := range orderedIDs {
		res, err := stmt.ExecContext(ctx, idx+1, id, userID)
		if err != nil {
			return fmt.Errorf("error updating position for record %d: %w", id, err)
		}
		affected, err := res.RowsAffected()
		if err != nil {
			return fmt.Errorf("error checking rows affected for record %d: %w", id, err)
		}
		if affected != 1 {
			return fmt.Errorf("record %d not found", id)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("error committing reorder transaction: %w", err)
	}

	return nil
}

type BatchRecordInput struct {
	Name        string
	Value       string
	Quantity    int
	Markup      string
	Comments    string
	Gwarancja   string
	Description string
	Link        string
}

func (s *SQLiteRecordStore) CreateBatchTx(ctx context.Context, userID int, items []BatchRecordInput, replace bool) error {
	if len(items) == 0 {
		return fmt.Errorf("no records to import")
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("error starting batch import transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if replace {
		if _, err := tx.ExecContext(ctx, "DELETE FROM records WHERE user_id = ?", userID); err != nil {
			return fmt.Errorf("error clearing existing records before import: %w", err)
		}
	}

	var maxPos int
	if err := tx.QueryRowContext(ctx, "SELECT COALESCE(MAX(position), 0) FROM records WHERE user_id = ?", userID).Scan(&maxPos); err != nil {
		return fmt.Errorf("error reading max record position: %w", err)
	}

	stmt, err := tx.PrepareContext(ctx, `INSERT INTO records(user_id, name, value, quantity, markup, comments, gwarancja, description, link, position)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return fmt.Errorf("error preparing batch insert statement: %w", err)
	}
	defer func() { _ = stmt.Close() }()

	for i, item := range items {
		if _, err := stmt.ExecContext(ctx, userID, item.Name, item.Value, item.Quantity, item.Markup, item.Comments, item.Gwarancja, item.Description, item.Link, maxPos+i+1); err != nil {
			return fmt.Errorf("error inserting imported record %d: %w", i+1, err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("error committing batch import transaction: %w", err)
	}

	return nil
}
