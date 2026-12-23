package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/medpd/quote-generator/internal/model"
)

var (
	ErrQuoteReadOnly = errors.New("quote access is read-only")
	ErrShareSelf     = errors.New("cannot share quote with yourself")
)

func (s *SQLiteRecordStore) GetOwnedQuote(ctx context.Context, quoteID int, ownerID int) (*model.Quote, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT q.id, q.user_id, q.name, q.client_id,
		        COALESCE(q.client_company_name, ''), COALESCE(q.client_address, ''), COALESCE(q.client_vat_id, ''),
		        COALESCE(q.client_contact_name, ''), COALESCE(q.client_email, ''), COALESCE(q.client_phone, ''),
		        q.quote_number, COALESCE(NULLIF(q.status, ''), 'active'), COALESCE(q.version, 1), COALESCE(q.vat_rate, 23),
		        q.created_at, q.total_value, q.total_value_with_vat, q.total_markup,
		        (SELECT COUNT(*) FROM quote_shares qs WHERE qs.quote_id = q.id)
		FROM quotes q
		WHERE q.id = ? AND q.user_id = ?`,
		quoteID, ownerID)
	var q model.Quote
	var cid sql.NullInt64
	var qn sql.NullString
	err := row.Scan(
		&q.ID, &q.UserID, &q.Name, &cid,
		&q.ClientCompanyName, &q.ClientAddress, &q.ClientVatID, &q.ClientContactName, &q.ClientEmail, &q.ClientPhone,
		&qn, &q.Status, &q.Version, &q.VATRate, &q.CreatedAt,
		&q.TotalValue, &q.TotalValueWithVAT, &q.TotalMarkup, &q.ShareCount,
	)
	q.ClientID = nullInt64Ptr(cid)
	q.QuoteNumber = qn.String
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("quote with ID %d not found: %w", quoteID, err)
		}
		return nil, fmt.Errorf("error scanning owned quote ID %d: %w", quoteID, err)
	}
	return &q, nil
}

// ShareQuote creates or updates a share for quoteID owned by ownerID with targetUserID.
// It returns updated=true if an existing share was updated, false if newly created.
func (s *SQLiteRecordStore) ShareQuote(ctx context.Context, quoteID, ownerID, targetUserID int, permission string) (bool, error) {
	if !model.IsValidSharePermission(permission) {
		return false, fmt.Errorf("invalid share permission: %s", permission)
	}
	if ownerID == targetUserID {
		return false, ErrShareSelf
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, fmt.Errorf("error starting transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var exists int
	if err := tx.QueryRowContext(ctx, "SELECT 1 FROM quotes WHERE id = ? AND user_id = ?", quoteID, ownerID).Scan(&exists); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return false, fmt.Errorf("quote with ID %d not found: %w", quoteID, err)
		}
		return false, fmt.Errorf("error verifying quote ownership: %w", err)
	}

	if err := tx.QueryRowContext(ctx, "SELECT 1 FROM users WHERE id = ?", targetUserID).Scan(&exists); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return false, fmt.Errorf("user with ID %d not found: %w", targetUserID, err)
		}
		return false, fmt.Errorf("error verifying target user: %w", err)
	}

	var existingCount int
	if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM quote_shares WHERE quote_id = ? AND shared_with_user_id = ?", quoteID, targetUserID).Scan(&existingCount); err != nil {
		return false, fmt.Errorf("error checking existing share: %w", err)
	}

	if _, err := tx.ExecContext(ctx,
		`INSERT INTO quote_shares(quote_id, shared_with_user_id, shared_by_user_id, permission)
		VALUES (?, ?, ?, ?)
		ON CONFLICT(quote_id, shared_with_user_id)
		DO UPDATE SET permission = excluded.permission, shared_by_user_id = excluded.shared_by_user_id`,
		quoteID, targetUserID, ownerID, permission); err != nil {
		return false, fmt.Errorf("error upserting quote share: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return false, fmt.Errorf("error committing share transaction: %w", err)
	}

	return existingCount > 0, nil
}

// UnshareQuote removes targetUserID's access to quoteID owned by ownerID and returns the recipient's email.
func (s *SQLiteRecordStore) UnshareQuote(ctx context.Context, quoteID, ownerID, targetUserID int) (string, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", fmt.Errorf("error starting transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var exists int
	if err := tx.QueryRowContext(ctx, "SELECT 1 FROM quotes WHERE id = ? AND user_id = ?", quoteID, ownerID).Scan(&exists); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", fmt.Errorf("quote with ID %d not found: %w", quoteID, err)
		}
		return "", fmt.Errorf("error verifying quote ownership: %w", err)
	}

	var targetEmail string
	if err := tx.QueryRowContext(ctx,
		`SELECT u.email
		FROM quote_shares qs
		INNER JOIN users u ON u.id = qs.shared_with_user_id
		WHERE qs.quote_id = ? AND qs.shared_with_user_id = ?`,
		quoteID, targetUserID).Scan(&targetEmail); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", fmt.Errorf("share not found for quote %d and user %d: %w", quoteID, targetUserID, err)
		}
		return "", fmt.Errorf("error querying share recipient: %w", err)
	}

	if _, err := tx.ExecContext(ctx,
		"DELETE FROM quote_shares WHERE quote_id = ? AND shared_with_user_id = ?",
		quoteID, targetUserID); err != nil {
		return "", fmt.Errorf("error deleting quote share: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return "", fmt.Errorf("error committing unshare transaction: %w", err)
	}

	return targetEmail, nil
}

// LeaveSharedQuote removes userID's share for quoteID and clears draft source linkage if present.
func (s *SQLiteRecordStore) LeaveSharedQuote(ctx context.Context, quoteID, userID int) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("error starting transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	res, err := tx.ExecContext(ctx,
		"DELETE FROM quote_shares WHERE quote_id = ? AND shared_with_user_id = ?",
		quoteID, userID)
	if err != nil {
		return fmt.Errorf("error leaving shared quote %d: %w", quoteID, err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("error checking rows affected for quote %d: %w", quoteID, err)
	}
	if affected == 0 {
		return fmt.Errorf("shared quote %d not found for user %d: %w", quoteID, userID, sql.ErrNoRows)
	}

	if _, err := tx.ExecContext(ctx,
		"UPDATE draft_meta SET source_quote_id = 0 WHERE user_id = ? AND source_quote_id = ?",
		userID, quoteID); err != nil {
		return fmt.Errorf("error clearing draft source quote reference: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("error committing leave share transaction: %w", err)
	}
	return nil
}

func (s *SQLiteRecordStore) GetQuoteShares(ctx context.Context, quoteID, ownerID int) ([]model.QuoteShare, error) {
	if _, err := s.GetOwnedQuote(ctx, quoteID, ownerID); err != nil {
		return nil, err
	}

	rows, err := s.db.QueryContext(ctx,
		`SELECT qs.id, qs.quote_id, qs.shared_with_user_id, ur.email,
		        qs.shared_by_user_id, ub.email, qs.permission, qs.created_at
		FROM quote_shares qs
		INNER JOIN users ur ON ur.id = qs.shared_with_user_id
		INNER JOIN users ub ON ub.id = qs.shared_by_user_id
		WHERE qs.quote_id = ?
		ORDER BY qs.created_at DESC, qs.id DESC`,
		quoteID)
	if err != nil {
		return nil, fmt.Errorf("error querying quote shares: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var shares []model.QuoteShare
	for rows.Next() {
		var sh model.QuoteShare
		var createdAt time.Time
		if err := rows.Scan(
			&sh.ID, &sh.QuoteID, &sh.SharedWithUserID, &sh.SharedWithEmail,
			&sh.SharedByUserID, &sh.SharedByEmail, &sh.Permission, &createdAt,
		); err != nil {
			return nil, fmt.Errorf("error scanning quote share: %w", err)
		}
		sh.CreatedAt = createdAt
		shares = append(shares, sh)
	}
	return shares, rows.Err()
}

func (s *SQLiteRecordStore) GetSharedQuotesWithUser(ctx context.Context, userID int) ([]model.SharedQuote, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT q.id, q.user_id, q.name, q.client_id,
		        COALESCE(q.client_company_name, ''), COALESCE(q.client_address, ''), COALESCE(q.client_vat_id, ''),
		        COALESCE(q.client_contact_name, ''), COALESCE(q.client_email, ''), COALESCE(q.client_phone, ''),
		        q.quote_number, COALESCE(NULLIF(q.status, ''), 'active'), COALESCE(q.version, 1), COALESCE(q.vat_rate, 23),
		        q.created_at, q.total_value, q.total_value_with_vat, q.total_markup,
		        u.email, qs.permission, qs.created_at
		FROM quote_shares qs
		INNER JOIN quotes q ON q.id = qs.quote_id
		INNER JOIN users u ON u.id = q.user_id
		WHERE qs.shared_with_user_id = ?
		ORDER BY qs.created_at DESC, q.id DESC`,
		userID)
	if err != nil {
		return nil, fmt.Errorf("error querying shared quotes: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var quotes []model.SharedQuote
	for rows.Next() {
		var sq model.SharedQuote
		var cid sql.NullInt64
		var qn sql.NullString
		if err := rows.Scan(
			&sq.ID, &sq.UserID, &sq.Name, &cid,
			&sq.ClientCompanyName, &sq.ClientAddress, &sq.ClientVatID, &sq.ClientContactName, &sq.ClientEmail, &sq.ClientPhone,
			&qn, &sq.Status, &sq.Version, &sq.VATRate,
			&sq.CreatedAt, &sq.TotalValue, &sq.TotalValueWithVAT, &sq.TotalMarkup,
			&sq.OwnerEmail, &sq.Permission, &sq.SharedAt,
		); err != nil {
			return nil, fmt.Errorf("error scanning shared quote: %w", err)
		}
		sq.ClientID = nullInt64Ptr(cid)
		sq.QuoteNumber = qn.String
		quotes = append(quotes, sq)
	}
	return quotes, rows.Err()
}

func (s *SQLiteRecordStore) CountSharedQuotesWithUser(ctx context.Context, userID int) (int, error) {
	var count int
	if err := s.db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM quote_shares WHERE shared_with_user_id = ?",
		userID).Scan(&count); err != nil {
		return 0, fmt.Errorf("error counting shared quotes: %w", err)
	}
	return count, nil
}
