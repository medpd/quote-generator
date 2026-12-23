package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/mattn/go-sqlite3"

	"github.com/medpd/quote-generator/internal/model"
)

const MaxQuoteNumberAttempts = 5

var ErrQuoteArchived = errors.New("quote is archived")

func IsUniqueConstraintErr(err error) bool {
	if err == nil {
		return false
	}
	var sqliteErr sqlite3.Error
	if errors.As(err, &sqliteErr) && sqliteErr.ExtendedCode == sqlite3.ErrConstraintUnique {
		return true
	}
	return strings.Contains(err.Error(), "UNIQUE constraint failed")
}

func (s *SQLiteRecordStore) CreateQuote(ctx context.Context, userID int, name, clientName, quoteNumber string, total, totalVAT, totalMarkup float64) (int64, error) {
	stmt, err := s.db.PrepareContext(ctx,
		"INSERT INTO quotes(user_id, name, client_company_name, quote_number, total_value, total_value_with_vat, total_markup) VALUES (?, ?, ?, ?, ?, ?, ?)")
	if err != nil {
		return 0, fmt.Errorf("error preparing quote insert: %w", err)
	}
	defer func() { _ = stmt.Close() }()

	res, err := stmt.ExecContext(ctx, userID, name, clientName, quoteNumber, total, totalVAT, totalMarkup)
	if err != nil {
		return 0, fmt.Errorf("error executing quote insert: %w", err)
	}
	return res.LastInsertId()
}

func (s *SQLiteRecordStore) CreateQuoteWithItemsTx(ctx context.Context, userID int, name, clientName, quoteNumber string, total, totalVAT, totalMarkup float64, items []model.DBRecord) (int64, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("error starting transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	stmt, err := tx.PrepareContext(ctx,
		"INSERT INTO quotes(user_id, name, client_company_name, quote_number, total_value, total_value_with_vat, total_markup) VALUES (?, ?, ?, ?, ?, ?, ?)")
	if err != nil {
		return 0, fmt.Errorf("error preparing quote insert: %w", err)
	}
	defer func() { _ = stmt.Close() }()

	res, err := stmt.ExecContext(ctx, userID, name, clientName, quoteNumber, total, totalVAT, totalMarkup)
	if err != nil {
		return 0, fmt.Errorf("error executing quote insert: %w", err)
	}

	quoteID, err := res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("error getting quote ID: %w", err)
	}

	itemStmt, err := tx.PrepareContext(ctx,
		"INSERT INTO quote_items(quote_id, name, value, quantity, markup, comments, gwarancja) VALUES (?, ?, ?, ?, ?, ?, ?)")
	if err != nil {
		return 0, fmt.Errorf("error preparing quote item insert: %w", err)
	}
	defer func() { _ = itemStmt.Close() }()

	for _, item := range items {
		if _, err := itemStmt.ExecContext(ctx, quoteID, item.Name, item.Value, item.Quantity, item.Markup, item.Comments, item.Gwarancja); err != nil {
			return 0, fmt.Errorf("error inserting quote item: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("error committing transaction: %w", err)
	}

	return quoteID, nil
}

func insertQuoteVersionSnapshotTx(ctx context.Context, tx *sql.Tx, quoteID int64, version int, name, clientName string, vatRate, total, totalVAT, totalMarkup float64, createdAt *time.Time, items []model.DBRecord) error {
	var res sql.Result
	var err error
	if createdAt != nil {
		res, err = tx.ExecContext(ctx,
			"INSERT INTO quote_versions(quote_id, version, name, client_company_name, vat_rate, total_value, total_value_with_vat, total_markup, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)",
			quoteID, version, name, clientName, vatRate, total, totalVAT, totalMarkup, *createdAt)
	} else {
		res, err = tx.ExecContext(ctx,
			"INSERT INTO quote_versions(quote_id, version, name, client_company_name, vat_rate, total_value, total_value_with_vat, total_markup) VALUES (?, ?, ?, ?, ?, ?, ?, ?)",
			quoteID, version, name, clientName, vatRate, total, totalVAT, totalMarkup)
	}
	if err != nil {
		return fmt.Errorf("error inserting quote version %d: %w", version, err)
	}
	versionID, err := res.LastInsertId()
	if err != nil {
		return fmt.Errorf("error getting quote version ID: %w", err)
	}

	itemStmt, err := tx.PrepareContext(ctx,
		"INSERT INTO quote_version_items(quote_version_id, name, value, quantity, markup, comments, gwarancja) VALUES (?, ?, ?, ?, ?, ?, ?)")
	if err != nil {
		return fmt.Errorf("error preparing quote version item insert: %w", err)
	}
	defer func() { _ = itemStmt.Close() }()

	for _, item := range items {
		if _, err := itemStmt.ExecContext(ctx, versionID, item.Name, item.Value, item.Quantity, item.Markup, item.Comments, item.Gwarancja); err != nil {
			return fmt.Errorf("error inserting quote version item: %w", err)
		}
	}
	return nil
}

func (s *SQLiteRecordStore) SaveQuoteFromDraftTx(ctx context.Context, userID int, name, clientName, quoteNumber string, vatRate, total, totalVAT, totalMarkup float64, items []model.DBRecord) (int64, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("error starting transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	stmt, err := tx.PrepareContext(ctx,
		"INSERT INTO quotes(user_id, name, client_company_name, quote_number, version, vat_rate, total_value, total_value_with_vat, total_markup) VALUES (?, ?, ?, ?, 1, ?, ?, ?, ?)")
	if err != nil {
		return 0, fmt.Errorf("error preparing quote insert: %w", err)
	}
	defer func() { _ = stmt.Close() }()

	res, err := stmt.ExecContext(ctx, userID, name, clientName, quoteNumber, vatRate, total, totalVAT, totalMarkup)
	if err != nil {
		return 0, fmt.Errorf("error executing quote insert: %w", err)
	}

	quoteID, err := res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("error getting quote ID: %w", err)
	}

	itemStmt, err := tx.PrepareContext(ctx,
		"INSERT INTO quote_items(quote_id, name, value, quantity, markup, comments, gwarancja) VALUES (?, ?, ?, ?, ?, ?, ?)")
	if err != nil {
		return 0, fmt.Errorf("error preparing quote item insert: %w", err)
	}
	defer func() { _ = itemStmt.Close() }()

	for _, item := range items {
		if _, err := itemStmt.ExecContext(ctx, quoteID, item.Name, item.Value, item.Quantity, item.Markup, item.Comments, item.Gwarancja); err != nil {
			return 0, fmt.Errorf("error inserting quote item: %w", err)
		}
	}

	if err := insertQuoteVersionSnapshotTx(ctx, tx, quoteID, 1, name, clientName, vatRate, total, totalVAT, totalMarkup, nil, items); err != nil {
		return 0, err
	}

	if _, err := tx.ExecContext(ctx, "DELETE FROM records WHERE user_id = ?", userID); err != nil {
		return 0, fmt.Errorf("error clearing draft records: %w", err)
	}

	if _, err := tx.ExecContext(ctx, "DELETE FROM draft_meta WHERE user_id = ?", userID); err != nil {
		return 0, fmt.Errorf("error clearing draft metadata: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("error committing transaction: %w", err)
	}

	return quoteID, nil
}

func (s *SQLiteRecordStore) SaveNewQuoteVersionTx(ctx context.Context, quoteID int, userID int, name, clientName string, vatRate, total, totalVAT, totalMarkup float64, items []model.DBRecord) (int, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("error starting transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var ownerID int
	var access string
	var origName, origClient, status string
	var curVersion int
	var origVATRate, origTotal, origTotalVAT, origMarkup float64
	var origCreatedAt time.Time
	err = tx.QueryRowContext(ctx,
		`SELECT q.user_id,
		        CASE WHEN q.user_id = ? THEN 'owner' ELSE COALESCE(qs.permission, '') END,
		        q.name, COALESCE(q.client_company_name, ''), COALESCE(NULLIF(q.status, ''), 'active'),
		        COALESCE(q.version, 1), COALESCE(q.vat_rate, 23), q.total_value, q.total_value_with_vat,
		        q.total_markup, q.created_at
		FROM quotes q
		LEFT JOIN quote_shares qs ON qs.quote_id = q.id AND qs.shared_with_user_id = ?
		WHERE q.id = ? AND (q.user_id = ? OR qs.id IS NOT NULL)`,
		userID, userID, quoteID, userID).Scan(&ownerID, &access, &origName, &origClient, &status, &curVersion, &origVATRate, &origTotal, &origTotalVAT, &origMarkup, &origCreatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, fmt.Errorf("quote with ID %d not found: %w", quoteID, err)
		}
		return 0, fmt.Errorf("error querying existing quote: %w", err)
	}

	if access != "owner" && access != model.SharePermissionEdit {
		return 0, fmt.Errorf("quote %d: %w", quoteID, ErrQuoteReadOnly)
	}
	if status == model.QuoteStatusArchived {
		return 0, fmt.Errorf("quote %d: %w", quoteID, ErrQuoteArchived)
	}

	// Ensure the current version is captured in quote_versions before overwriting (for legacy v1 quotes).
	var existingSnapCount int
	if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM quote_versions WHERE quote_id = ? AND version = ?", quoteID, curVersion).Scan(&existingSnapCount); err != nil {
		return 0, fmt.Errorf("error checking quote version history: %w", err)
	}
	if existingSnapCount == 0 {
		origRows, err := tx.QueryContext(ctx,
			"SELECT name, value, quantity, markup, comments, gwarancja FROM quote_items WHERE quote_id = ? ORDER BY id ASC", quoteID)
		if err != nil {
			return 0, fmt.Errorf("error querying original quote items: %w", err)
		}
		var origItems []model.DBRecord
		for origRows.Next() {
			var rec model.DBRecord
			if err := origRows.Scan(&rec.Name, &rec.Value, &rec.Quantity, &rec.Markup, &rec.Comments, &rec.Gwarancja); err != nil {
				_ = origRows.Close()
				return 0, fmt.Errorf("error scanning original quote item: %w", err)
			}
			origItems = append(origItems, rec)
		}
		_ = origRows.Close()
		if err := origRows.Err(); err != nil {
			return 0, fmt.Errorf("error iterating original quote items: %w", err)
		}
		if err := insertQuoteVersionSnapshotTx(ctx, tx, int64(quoteID), curVersion, origName, origClient, origVATRate, origTotal, origTotalVAT, origMarkup, &origCreatedAt, origItems); err != nil {
			return 0, err
		}
	}

	newVersion := curVersion + 1

	if _, err := tx.ExecContext(ctx,
		"UPDATE quotes SET name = ?, client_company_name = ?, version = ?, vat_rate = ?, total_value = ?, total_value_with_vat = ?, total_markup = ?, created_at = CURRENT_TIMESTAMP WHERE id = ? AND user_id = ?",
		name, clientName, newVersion, vatRate, total, totalVAT, totalMarkup, quoteID, ownerID); err != nil {
		return 0, fmt.Errorf("error updating quote to version %d: %w", newVersion, err)
	}

	if _, err := tx.ExecContext(ctx, "DELETE FROM quote_items WHERE quote_id = ?", quoteID); err != nil {
		return 0, fmt.Errorf("error clearing old quote items: %w", err)
	}

	itemStmt, err := tx.PrepareContext(ctx,
		"INSERT INTO quote_items(quote_id, name, value, quantity, markup, comments, gwarancja) VALUES (?, ?, ?, ?, ?, ?, ?)")
	if err != nil {
		return 0, fmt.Errorf("error preparing quote item insert: %w", err)
	}
	defer func() { _ = itemStmt.Close() }()

	for _, item := range items {
		if _, err := itemStmt.ExecContext(ctx, quoteID, item.Name, item.Value, item.Quantity, item.Markup, item.Comments, item.Gwarancja); err != nil {
			return 0, fmt.Errorf("error inserting updated quote item: %w", err)
		}
	}

	if err := insertQuoteVersionSnapshotTx(ctx, tx, int64(quoteID), newVersion, name, clientName, vatRate, total, totalVAT, totalMarkup, nil, items); err != nil {
		return 0, err
	}

	if _, err := tx.ExecContext(ctx, "DELETE FROM records WHERE user_id = ?", userID); err != nil {
		return 0, fmt.Errorf("error clearing draft records: %w", err)
	}

	if _, err := tx.ExecContext(ctx, "DELETE FROM draft_meta WHERE user_id = ?", userID); err != nil {
		return 0, fmt.Errorf("error clearing draft metadata: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("error committing quote version transaction: %w", err)
	}

	return newVersion, nil
}

func (s *SQLiteRecordStore) LoadQuoteToDraftTx(ctx context.Context, quoteID int, userID int) (string, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", fmt.Errorf("error starting transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var access string
	var quoteName, clientName, status string
	var vatRate float64
	err = tx.QueryRowContext(ctx,
		`SELECT CASE WHEN q.user_id = ? THEN 'owner' ELSE COALESCE(qs.permission, '') END,
		        q.name, COALESCE(q.client_company_name, ''), COALESCE(NULLIF(q.status, ''), 'active'), COALESCE(q.vat_rate, 23)
		FROM quotes q
		LEFT JOIN quote_shares qs ON qs.quote_id = q.id AND qs.shared_with_user_id = ?
		WHERE q.id = ? AND (q.user_id = ? OR qs.id IS NOT NULL)`,
		userID, userID, quoteID, userID).Scan(&access, &quoteName, &clientName, &status, &vatRate)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", fmt.Errorf("quote with ID %d not found: %w", quoteID, err)
		}
		return "", fmt.Errorf("error querying quote: %w", err)
	}
	if access == "" {
		return "", fmt.Errorf("quote with ID %d not found: %w", quoteID, sql.ErrNoRows)
	}
	if access != "owner" && access != model.SharePermissionEdit {
		return "", fmt.Errorf("quote %d: %w", quoteID, ErrQuoteReadOnly)
	}
	if status == model.QuoteStatusArchived {
		return "", fmt.Errorf("quote %d: %w", quoteID, ErrQuoteArchived)
	}

	rows, err := tx.QueryContext(ctx,
		"SELECT name, value, quantity, markup, comments, gwarancja FROM quote_items WHERE quote_id = ? ORDER BY id ASC", quoteID)
	if err != nil {
		return "", fmt.Errorf("error querying quote items: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var items []model.DBRecord
	for rows.Next() {
		var rec model.DBRecord
		if err := rows.Scan(&rec.Name, &rec.Value, &rec.Quantity, &rec.Markup, &rec.Comments, &rec.Gwarancja); err != nil {
			return "", fmt.Errorf("error scanning quote item: %w", err)
		}
		items = append(items, rec)
	}
	if err := rows.Err(); err != nil {
		return "", fmt.Errorf("error iterating quote items: %w", err)
	}

	if _, err := tx.ExecContext(ctx, "DELETE FROM records WHERE user_id = ?", userID); err != nil {
		return "", fmt.Errorf("error clearing draft records: %w", err)
	}

	insertStmt, err := tx.PrepareContext(ctx,
		"INSERT INTO records(user_id, name, value, quantity, markup, comments, gwarancja, position) VALUES (?, ?, ?, ?, ?, ?, ?, ?)")
	if err != nil {
		return "", fmt.Errorf("error preparing draft insert: %w", err)
	}
	defer func() { _ = insertStmt.Close() }()

	for idx, item := range items {
		if _, err := insertStmt.ExecContext(ctx, userID, item.Name, item.Value, item.Quantity, item.Markup, item.Comments, item.Gwarancja, idx+1); err != nil {
			return "", fmt.Errorf("error inserting draft record: %w", err)
		}
	}

	if _, err := tx.ExecContext(ctx,
		"INSERT OR REPLACE INTO draft_meta(user_id, source_quote_id, quote_name, client_company_name, vat_rate) VALUES (?, ?, ?, ?, ?)",
		userID, quoteID, quoteName, clientName, vatRate); err != nil {
		return "", fmt.Errorf("error saving draft metadata: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return "", fmt.Errorf("error committing transaction: %w", err)
	}

	return quoteName, nil
}

func (s *SQLiteRecordStore) SetDraftVATRate(ctx context.Context, userID int, vatRate float64) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO draft_meta(user_id, vat_rate) VALUES (?, ?)
		ON CONFLICT(user_id) DO UPDATE SET vat_rate = excluded.vat_rate`,
		userID, vatRate)
	if err != nil {
		return fmt.Errorf("error setting draft VAT rate: %w", err)
	}
	return nil
}

func (s *SQLiteRecordStore) ClearEmptyDraftVATRate(ctx context.Context, userID int) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE draft_meta
		SET vat_rate = NULL
		WHERE user_id = ?
		  AND source_quote_id = 0
		  AND NOT EXISTS (SELECT 1 FROM records WHERE user_id = ?)`,
		userID, userID)
	if err != nil {
		return fmt.Errorf("error clearing empty draft VAT rate: %w", err)
	}
	return nil
}

func (s *SQLiteRecordStore) GetDraftMeta(ctx context.Context, userID int) (*model.DraftMeta, error) {
	var dm model.DraftMeta
	var isShared int
	var vatRate sql.NullFloat64
	err := s.db.QueryRowContext(ctx,
		`SELECT dm.source_quote_id,
		        CASE
		            WHEN q.id IS NOT NULL AND (q.user_id = dm.user_id OR qs.permission = 'edit') THEN COALESCE(q.version, 0)
		            ELSE 0
		        END,
		        CASE
		            WHEN q.id IS NOT NULL AND q.user_id != dm.user_id AND qs.permission = 'edit' THEN COALESCE(u.email, '')
		            ELSE ''
		        END,
		        CASE
		            WHEN q.id IS NOT NULL AND q.user_id != dm.user_id THEN 1
		            ELSE 0
		        END,
		        dm.quote_name, dm.client_company_name, dm.vat_rate
		FROM draft_meta dm
		LEFT JOIN quotes q ON q.id = dm.source_quote_id
		LEFT JOIN users u ON u.id = q.user_id
		LEFT JOIN quote_shares qs ON qs.quote_id = q.id AND qs.shared_with_user_id = dm.user_id
		WHERE dm.user_id = ?`, userID).Scan(&dm.SourceQuoteID, &dm.SourceVersion, &dm.SourceOwnerEmail, &isShared, &dm.QuoteName, &dm.ClientCompanyName, &vatRate)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("error getting draft metadata: %w", err)
	}
	dm.IsSharedSource = isShared != 0
	if vatRate.Valid {
		v := vatRate.Float64
		dm.VATRate = &v
	}
	return &dm, nil
}

func (s *SQLiteRecordStore) FindQuoteByName(ctx context.Context, userID int, name string) (*model.Quote, error) {
	row := s.db.QueryRowContext(ctx,
		"SELECT id, user_id, name, COALESCE(client_company_name, ''), quote_number, COALESCE(NULLIF(status, ''), 'active'), COALESCE(version, 1), COALESCE(vat_rate, 23), created_at, total_value, total_value_with_vat, total_markup FROM quotes WHERE user_id = ? AND name = ? ORDER BY id DESC LIMIT 1",
		userID, name)
	var q model.Quote
	var qn sql.NullString
	err := row.Scan(&q.ID, &q.UserID, &q.Name, &q.ClientCompanyName, &qn, &q.Status, &q.Version, &q.VATRate, &q.CreatedAt, &q.TotalValue, &q.TotalValueWithVAT, &q.TotalMarkup)
	q.QuoteNumber = qn.String
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("error finding quote by name: %w", err)
	}
	return &q, nil
}

func (s *SQLiteRecordStore) GetQuoteVersions(ctx context.Context, quoteID int, userID int) ([]model.QuoteVersion, error) {
	q, err := s.GetQuote(ctx, quoteID, userID)
	if err != nil {
		return nil, err
	}

	rows, err := s.db.QueryContext(ctx,
		"SELECT id, quote_id, version, name, COALESCE(client_company_name, ''), COALESCE(vat_rate, 23), total_value, total_value_with_vat, total_markup, created_at FROM quote_versions WHERE quote_id = ? ORDER BY version DESC",
		quoteID)
	if err != nil {
		return nil, fmt.Errorf("error querying quote versions: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var versions []model.QuoteVersion
	for rows.Next() {
		var v model.QuoteVersion
		if err := rows.Scan(&v.ID, &v.QuoteID, &v.Version, &v.Name, &v.ClientCompanyName, &v.VATRate, &v.TotalValue, &v.TotalValueWithVAT, &v.TotalMarkup, &v.CreatedAt); err != nil {
			return nil, fmt.Errorf("error scanning quote version: %w", err)
		}
		versions = append(versions, v)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// Fallback for legacy quotes created before quote_versions existed.
	if len(versions) == 0 {
		versions = append(versions, model.QuoteVersion{
			QuoteID:           q.ID,
			Version:           q.Version,
			Name:              q.Name,
			ClientCompanyName: q.ClientCompanyName,
			VATRate:           q.VATRate,
			TotalValue:        q.TotalValue,
			TotalValueWithVAT: q.TotalValueWithVAT,
			TotalMarkup:       q.TotalMarkup,
			CreatedAt:         q.CreatedAt,
		})
	}
	return versions, nil
}

func (s *SQLiteRecordStore) GetQuoteVersionItems(ctx context.Context, quoteID int, version int, userID int) (*model.QuoteVersion, []model.DBRecord, error) {
	q, err := s.GetQuote(ctx, quoteID, userID)
	if err != nil {
		return nil, nil, err
	}

	var v model.QuoteVersion
	err = s.db.QueryRowContext(ctx,
		"SELECT id, quote_id, version, name, COALESCE(client_company_name, ''), COALESCE(vat_rate, 23), total_value, total_value_with_vat, total_markup, created_at FROM quote_versions WHERE quote_id = ? AND version = ?",
		quoteID, version).Scan(&v.ID, &v.QuoteID, &v.Version, &v.Name, &v.ClientCompanyName, &v.VATRate, &v.TotalValue, &v.TotalValueWithVAT, &v.TotalMarkup, &v.CreatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			// Legacy quote fallback if requesting its current version.
			if version == q.Version {
				items, itemErr := s.GetQuoteItems(ctx, quoteID, userID)
				if itemErr != nil {
					return nil, nil, itemErr
				}
				return &model.QuoteVersion{
					QuoteID:           q.ID,
					Version:           q.Version,
					Name:              q.Name,
					ClientCompanyName: q.ClientCompanyName,
					VATRate:           q.VATRate,
					TotalValue:        q.TotalValue,
					TotalValueWithVAT: q.TotalValueWithVAT,
					TotalMarkup:       q.TotalMarkup,
					CreatedAt:         q.CreatedAt,
				}, items, nil
			}
			return nil, nil, fmt.Errorf("quote version %d not found: %w", version, err)
		}
		return nil, nil, fmt.Errorf("error querying quote version: %w", err)
	}

	rows, err := s.db.QueryContext(ctx,
		"SELECT id, name, value, quantity, markup, comments, gwarancja FROM quote_version_items WHERE quote_version_id = ? ORDER BY id ASC",
		v.ID)
	if err != nil {
		return nil, nil, fmt.Errorf("error querying quote version items: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var items []model.DBRecord
	for rows.Next() {
		var rec model.DBRecord
		if err := rows.Scan(&rec.ID, &rec.Name, &rec.Value, &rec.Quantity, &rec.Markup, &rec.Comments, &rec.Gwarancja); err != nil {
			return nil, nil, fmt.Errorf("error scanning quote version item: %w", err)
		}
		items = append(items, rec)
	}
	return &v, items, rows.Err()
}

func (s *SQLiteRecordStore) SaveQuoteItem(ctx context.Context, quoteID int64, item model.DBRecord) error {
	stmt, err := s.db.PrepareContext(ctx,
		"INSERT INTO quote_items(quote_id, name, value, quantity, markup, comments, gwarancja) VALUES (?, ?, ?, ?, ?, ?, ?)")
	if err != nil {
		return fmt.Errorf("error preparing quote item insert: %w", err)
	}
	defer func() { _ = stmt.Close() }()

	_, err = stmt.ExecContext(ctx, quoteID, item.Name, item.Value, item.Quantity, item.Markup, item.Comments, item.Gwarancja)
	if err != nil {
		return fmt.Errorf("error executing quote item insert: %w", err)
	}
	return nil
}

func (s *SQLiteRecordStore) CopyQuote(ctx context.Context, quoteID int, newUserID int) (int64, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("error starting transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	row := tx.QueryRowContext(ctx,
		"SELECT name, COALESCE(client_company_name, ''), COALESCE(vat_rate, 23), total_value, total_value_with_vat, total_markup FROM quotes WHERE id = ?", quoteID)
	var name, clientName string
	var vatRate, total, totalVAT, totalMarkup float64
	err = row.Scan(&name, &clientName, &vatRate, &total, &totalVAT, &totalMarkup)
	if err != nil {
		return 0, fmt.Errorf("original quote not found: %w", err)
	}

	rows, err := tx.QueryContext(ctx,
		"SELECT name, value, quantity, markup, comments, gwarancja FROM quote_items WHERE quote_id = ? ORDER BY id ASC", quoteID)
	if err != nil {
		return 0, fmt.Errorf("error querying quote items: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var items []model.DBRecord
	for rows.Next() {
		var rec model.DBRecord
		if err := rows.Scan(&rec.Name, &rec.Value, &rec.Quantity, &rec.Markup, &rec.Comments, &rec.Gwarancja); err != nil {
			s.logger.ErrorContext(ctx, "Error scanning quote item row", slog.Any("error", err))
			continue
		}
		items = append(items, rec)
	}
	if err := rows.Err(); err != nil {
		return 0, fmt.Errorf("error iterating quote items: %w", err)
	}

	stmt, err := tx.PrepareContext(ctx,
		"INSERT INTO quotes(user_id, name, client_company_name, quote_number, vat_rate, total_value, total_value_with_vat, total_markup) VALUES (?, ?, ?, ?, ?, ?, ?, ?)")
	if err != nil {
		return 0, fmt.Errorf("error preparing quote insert: %w", err)
	}
	defer func() { _ = stmt.Close() }()

	var res sql.Result
	for attempt := 0; attempt < MaxQuoteNumberAttempts; attempt++ {
		quoteNumber := model.GenerateQuoteNumber(newUserID, s.loc)
		res, err = stmt.ExecContext(ctx, newUserID, name, clientName, quoteNumber, vatRate, total, totalVAT, totalMarkup)
		if err == nil {
			break
		}
		if !IsUniqueConstraintErr(err) {
			return 0, fmt.Errorf("error creating copied quote: %w", err)
		}
	}
	if err != nil {
		return 0, fmt.Errorf("error creating copied quote after %d attempts: %w", MaxQuoteNumberAttempts, err)
	}

	newQuoteID, err := res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("error getting new quote ID: %w", err)
	}

	itemStmt, err := tx.PrepareContext(ctx,
		"INSERT INTO quote_items(quote_id, name, value, quantity, markup, comments, gwarancja) VALUES (?, ?, ?, ?, ?, ?, ?)")
	if err != nil {
		return 0, fmt.Errorf("error preparing quote item insert: %w", err)
	}
	defer func() { _ = itemStmt.Close() }()

	for _, item := range items {
		if _, err := itemStmt.ExecContext(ctx, newQuoteID, item.Name, item.Value, item.Quantity, item.Markup, item.Comments, item.Gwarancja); err != nil {
			return 0, fmt.Errorf("error inserting copied quote item: %w", err)
		}
	}

	if err := insertQuoteVersionSnapshotTx(ctx, tx, newQuoteID, 1, name, clientName, vatRate, total, totalVAT, totalMarkup, nil, items); err != nil {
		return 0, err
	}

	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("error committing transaction: %w", err)
	}

	return newQuoteID, nil
}

func (s *SQLiteRecordStore) GetAllQuotes(ctx context.Context, userID int) ([]model.Quote, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT q.id, q.user_id, q.name, COALESCE(q.client_company_name, ''), q.quote_number,
		        COALESCE(NULLIF(q.status, ''), 'active'), COALESCE(q.version, 1), COALESCE(q.vat_rate, 23),
		        q.created_at, q.total_value, q.total_value_with_vat, q.total_markup,
		        (SELECT COUNT(*) FROM quote_shares qs WHERE qs.quote_id = q.id)
		FROM quotes q
		WHERE q.user_id = ?
		ORDER BY q.created_at DESC`, userID)
	if err != nil {
		return nil, fmt.Errorf("error querying quotes: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var quotes []model.Quote
	for rows.Next() {
		var q model.Quote
		var qn sql.NullString
		if err := rows.Scan(&q.ID, &q.UserID, &q.Name, &q.ClientCompanyName, &qn, &q.Status, &q.Version, &q.VATRate, &q.CreatedAt, &q.TotalValue, &q.TotalValueWithVAT, &q.TotalMarkup, &q.ShareCount); err != nil {
			s.logger.ErrorContext(ctx, "Error scanning a quote row", slog.Any("error", err))
			continue
		}
		q.QuoteNumber = qn.String
		quotes = append(quotes, q)
	}
	return quotes, rows.Err()
}

func (s *SQLiteRecordStore) GetQuoteItems(ctx context.Context, quoteID int, userID int) ([]model.DBRecord, error) {
	var hasAccess int
	err := s.db.QueryRowContext(ctx,
		`SELECT 1 FROM quotes q
		WHERE q.id = ? AND (q.user_id = ? OR EXISTS (SELECT 1 FROM quote_shares qs WHERE qs.quote_id = q.id AND qs.shared_with_user_id = ?))`,
		quoteID, userID, userID).Scan(&hasAccess)
	if err != nil {
		return nil, fmt.Errorf("quote not found or access denied")
	}

	rows, err := s.db.QueryContext(ctx,
		"SELECT id, name, value, quantity, markup, comments, gwarancja FROM quote_items WHERE quote_id = ? ORDER BY id ASC", quoteID)
	if err != nil {
		return nil, fmt.Errorf("error querying quote items: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var records []model.DBRecord
	for rows.Next() {
		var rec model.DBRecord
		if err := rows.Scan(&rec.ID, &rec.Name, &rec.Value, &rec.Quantity, &rec.Markup, &rec.Comments, &rec.Gwarancja); err != nil {
			s.logger.ErrorContext(ctx, "Error scanning a quote item row", slog.Any("error", err))
			continue
		}
		records = append(records, rec)
	}
	return records, rows.Err()
}

func (s *SQLiteRecordStore) GetAllQuoteItemsByUser(ctx context.Context, userID int) (map[int][]model.DBRecord, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT qi.quote_id, qi.id, qi.name, qi.value, qi.quantity, qi.markup, qi.comments, qi.gwarancja
		FROM quote_items qi
		INNER JOIN quotes q ON q.id = qi.quote_id
		WHERE q.user_id = ?
		ORDER BY qi.quote_id ASC, qi.id ASC`, userID)
	if err != nil {
		return nil, fmt.Errorf("error querying user quote items: %w", err)
	}
	defer func() { _ = rows.Close() }()

	itemsByQuote := make(map[int][]model.DBRecord)
	for rows.Next() {
		var quoteID int
		var rec model.DBRecord
		if err := rows.Scan(&quoteID, &rec.ID, &rec.Name, &rec.Value, &rec.Quantity, &rec.Markup, &rec.Comments, &rec.Gwarancja); err != nil {
			s.logger.ErrorContext(ctx, "Error scanning a quote item row", slog.Any("error", err))
			continue
		}
		itemsByQuote[quoteID] = append(itemsByQuote[quoteID], rec)
	}
	return itemsByQuote, rows.Err()
}

func (s *SQLiteRecordStore) DeleteQuote(ctx context.Context, quoteID int, userID int) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM quotes WHERE id = ? AND user_id = ?", quoteID, userID)
	if err != nil {
		return fmt.Errorf("error deleting quote %d: %w", quoteID, err)
	}
	s.logger.InfoContext(ctx, "Deleted quote", slog.Int("quoteID", quoteID))
	return nil
}

func (s *SQLiteRecordStore) UpdateQuoteStatus(ctx context.Context, quoteID int, userID int, status string) error {
	if !model.IsValidQuoteStatus(status) {
		return fmt.Errorf("invalid quote status: %s", status)
	}
	res, err := s.db.ExecContext(ctx,
		`UPDATE quotes SET status = ?
		WHERE id = ? AND (user_id = ? OR EXISTS (
			SELECT 1 FROM quote_shares qs
			WHERE qs.quote_id = quotes.id AND qs.shared_with_user_id = ? AND qs.permission = ?
		))`,
		status, quoteID, userID, userID, model.SharePermissionEdit)
	if err != nil {
		return fmt.Errorf("error updating status for quote %d: %w", quoteID, err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("error checking rows affected for quote %d: %w", quoteID, err)
	}
	if affected == 0 {
		var exists int
		if checkErr := s.db.QueryRowContext(ctx,
			"SELECT 1 FROM quote_shares WHERE quote_id = ? AND shared_with_user_id = ?",
			quoteID, userID).Scan(&exists); checkErr == nil {
			return fmt.Errorf("quote %d: %w", quoteID, ErrQuoteReadOnly)
		}
		return fmt.Errorf("quote with ID %d not found: %w", quoteID, sql.ErrNoRows)
	}
	return nil
}

func (s *SQLiteRecordStore) GetQuote(ctx context.Context, quoteID int, userID int) (*model.Quote, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT q.id, q.user_id, q.name, COALESCE(q.client_company_name, ''), q.quote_number,
		        COALESCE(NULLIF(q.status, ''), 'active'), COALESCE(q.version, 1), COALESCE(q.vat_rate, 23),
		        q.created_at, q.total_value, q.total_value_with_vat, q.total_markup,
		        (SELECT COUNT(*) FROM quote_shares qs WHERE qs.quote_id = q.id)
		FROM quotes q
		WHERE q.id = ? AND (q.user_id = ? OR EXISTS (SELECT 1 FROM quote_shares qs WHERE qs.quote_id = q.id AND qs.shared_with_user_id = ?))`,
		quoteID, userID, userID)
	var q model.Quote
	var qn sql.NullString
	err := row.Scan(&q.ID, &q.UserID, &q.Name, &q.ClientCompanyName, &qn, &q.Status, &q.Version, &q.VATRate, &q.CreatedAt, &q.TotalValue, &q.TotalValueWithVAT, &q.TotalMarkup, &q.ShareCount)
	q.QuoteNumber = qn.String
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("quote with ID %d not found: %w", quoteID, err)
		}
		return nil, fmt.Errorf("error scanning quote ID %d: %w", quoteID, err)
	}
	return &q, nil
}

func (s *SQLiteRecordStore) GetAllQuotesAdmin(ctx context.Context) ([]model.Quote, error) {
	rows, err := s.db.QueryContext(ctx,
		"SELECT id, user_id, name, client_company_name, quote_number, COALESCE(NULLIF(status, ''), 'active'), COALESCE(version, 1), COALESCE(vat_rate, 23), created_at, total_value, total_value_with_vat, total_markup FROM quotes ORDER BY created_at DESC")
	if err != nil {
		return nil, fmt.Errorf("error querying all quotes: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var quotes []model.Quote
	for rows.Next() {
		var q model.Quote
		var qn sql.NullString
		if err := rows.Scan(&q.ID, &q.UserID, &q.Name, &q.ClientCompanyName, &qn, &q.Status, &q.Version, &q.VATRate, &q.CreatedAt, &q.TotalValue, &q.TotalValueWithVAT, &q.TotalMarkup); err != nil {
			s.logger.ErrorContext(ctx, "Error scanning an admin quote row", slog.Any("error", err))
			continue
		}
		q.QuoteNumber = qn.String
		quotes = append(quotes, q)
	}
	return quotes, rows.Err()
}
