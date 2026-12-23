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

var (
	ErrQuoteArchived  = errors.New("quote is archived")
	ErrQuoteNotFound  = errors.New("quote not found")
	ErrUserNotFound   = errors.New("user not found")
	ErrSameQuoteOwner = errors.New("quote already belongs to target user")
)

func dedupePositiveIDs(ids []int) []int {
	seen := make(map[int]struct{}, len(ids))
	out := make([]int, 0, len(ids))
	for _, id := range ids {
		if id <= 0 {
			continue
		}
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

// QuoteSaveInput carries the fields needed to create or version a quote atomically.
type QuoteSaveInput struct {
	UserID      int
	Name        string
	QuoteNumber string
	Client      model.ClientSnapshot
	VATRate     float64
	TotalValue  float64
	TotalVAT    float64
	TotalMarkup float64
	Items       []model.DBRecord
}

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

func nullInt64Ptr(v sql.NullInt64) *int {
	if !v.Valid {
		return nil
	}
	id := int(v.Int64)
	return &id
}

func ptrToNullInt64(p *int) sql.NullInt64 {
	if p == nil || *p <= 0 {
		return sql.NullInt64{}
	}
	return sql.NullInt64{Int64: int64(*p), Valid: true}
}

func resolveOwnedClientIDTx(ctx context.Context, tx *sql.Tx, ownerID int, clientID *int) sql.NullInt64 {
	if clientID == nil || *clientID <= 0 {
		return sql.NullInt64{}
	}
	var exists int
	if err := tx.QueryRowContext(ctx, "SELECT 1 FROM clients WHERE id = ? AND user_id = ?", *clientID, ownerID).Scan(&exists); err != nil {
		return sql.NullInt64{}
	}
	return sql.NullInt64{Int64: int64(*clientID), Valid: true}
}

func insertQuoteItemsTx(ctx context.Context, tx *sql.Tx, quoteID int64, items []model.DBRecord) error {
	if len(items) == 0 {
		return nil
	}
	itemStmt, err := tx.PrepareContext(ctx,
		"INSERT INTO quote_items(quote_id, name, value, quantity, markup, comments, gwarancja, description, link) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)")
	if err != nil {
		return fmt.Errorf("error preparing quote item insert: %w", err)
	}
	defer func() { _ = itemStmt.Close() }()

	for _, item := range items {
		if _, err := itemStmt.ExecContext(ctx, quoteID, item.Name, item.Value, item.Quantity, item.Markup, item.Comments, item.Gwarancja, item.Description, item.Link); err != nil {
			return fmt.Errorf("error inserting quote item: %w", err)
		}
	}
	return nil
}

func insertQuoteVersionSnapshotTx(ctx context.Context, tx *sql.Tx, quoteID int64, version int, name string, clientID sql.NullInt64, client model.ClientSnapshot, vatRate, total, totalVAT, totalMarkup float64, createdAt *time.Time, items []model.DBRecord) error {
	var res sql.Result
	var err error
	if createdAt != nil {
		res, err = tx.ExecContext(ctx,
			`INSERT INTO quote_versions(
				quote_id, version, name, client_id, client_company_name, client_address, client_vat_id, client_contact_name, client_email, client_phone,
				vat_rate, total_value, total_value_with_vat, total_markup, created_at
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			quoteID, version, name, clientID, client.CompanyName, client.Address, client.VatID, client.ContactName, client.Email, client.Phone,
			vatRate, total, totalVAT, totalMarkup, *createdAt)
	} else {
		res, err = tx.ExecContext(ctx,
			`INSERT INTO quote_versions(
				quote_id, version, name, client_id, client_company_name, client_address, client_vat_id, client_contact_name, client_email, client_phone,
				vat_rate, total_value, total_value_with_vat, total_markup
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			quoteID, version, name, clientID, client.CompanyName, client.Address, client.VatID, client.ContactName, client.Email, client.Phone,
			vatRate, total, totalVAT, totalMarkup)
	}
	if err != nil {
		return fmt.Errorf("error inserting quote version %d: %w", version, err)
	}
	versionID, err := res.LastInsertId()
	if err != nil {
		return fmt.Errorf("error getting quote version ID: %w", err)
	}

	if len(items) == 0 {
		return nil
	}

	itemStmt, err := tx.PrepareContext(ctx,
		"INSERT INTO quote_version_items(quote_version_id, name, value, quantity, markup, comments, gwarancja, description, link) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)")
	if err != nil {
		return fmt.Errorf("error preparing quote version item insert: %w", err)
	}
	defer func() { _ = itemStmt.Close() }()

	for _, item := range items {
		if _, err := itemStmt.ExecContext(ctx, versionID, item.Name, item.Value, item.Quantity, item.Markup, item.Comments, item.Gwarancja, item.Description, item.Link); err != nil {
			return fmt.Errorf("error inserting quote version item: %w", err)
		}
	}
	return nil
}

func insertQuoteWithVersionTx(ctx context.Context, tx *sql.Tx, in QuoteSaveInput, clearDraft bool) (int64, error) {
	effectiveClientID := resolveOwnedClientIDTx(ctx, tx, in.UserID, in.Client.ClientID)
	res, err := tx.ExecContext(ctx,
		`INSERT INTO quotes(
			user_id, name, client_id, client_company_name, client_address, client_vat_id, client_contact_name, client_email, client_phone,
			quote_number, version, vat_rate, total_value, total_value_with_vat, total_markup
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1, ?, ?, ?, ?)`,
		in.UserID, in.Name, effectiveClientID,
		in.Client.CompanyName, in.Client.Address, in.Client.VatID, in.Client.ContactName, in.Client.Email, in.Client.Phone,
		in.QuoteNumber, in.VATRate, in.TotalValue, in.TotalVAT, in.TotalMarkup)
	if err != nil {
		return 0, fmt.Errorf("error executing quote insert: %w", err)
	}

	quoteID, err := res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("error getting quote ID: %w", err)
	}

	if err := insertQuoteItemsTx(ctx, tx, quoteID, in.Items); err != nil {
		return 0, err
	}

	if err := insertQuoteVersionSnapshotTx(ctx, tx, quoteID, 1, in.Name, effectiveClientID, in.Client, in.VATRate, in.TotalValue, in.TotalVAT, in.TotalMarkup, nil, in.Items); err != nil {
		return 0, err
	}

	if clearDraft {
		if _, err := tx.ExecContext(ctx, "DELETE FROM records WHERE user_id = ?", in.UserID); err != nil {
			return 0, fmt.Errorf("error clearing draft records: %w", err)
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM draft_meta WHERE user_id = ?", in.UserID); err != nil {
			return 0, fmt.Errorf("error clearing draft metadata: %w", err)
		}
	}

	return quoteID, nil
}

// CreateQuoteTx atomically creates a v1 quote along with its items and initial version snapshot.
func (s *SQLiteRecordStore) CreateQuoteTx(ctx context.Context, in QuoteSaveInput) (int64, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("error starting transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	quoteID, err := insertQuoteWithVersionTx(ctx, tx, in, false)
	if err != nil {
		return 0, err
	}

	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("error committing transaction: %w", err)
	}
	return quoteID, nil
}

// SaveQuoteFromDraftTx atomically creates a v1 quote from the user's draft and clears the draft.
func (s *SQLiteRecordStore) SaveQuoteFromDraftTx(ctx context.Context, in QuoteSaveInput) (int64, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("error starting transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	quoteID, err := insertQuoteWithVersionTx(ctx, tx, in, true)
	if err != nil {
		return 0, err
	}

	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("error committing transaction: %w", err)
	}
	return quoteID, nil
}

func (s *SQLiteRecordStore) SaveNewQuoteVersionTx(ctx context.Context, quoteID int, in QuoteSaveInput) (int, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("error starting transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var ownerID int
	var access string
	var status string
	var curVersion int
	var origClientID sql.NullInt64
	var origClient model.ClientSnapshot
	err = tx.QueryRowContext(ctx,
		`SELECT q.user_id,
		        CASE WHEN q.user_id = ? THEN 'owner' ELSE COALESCE(qs.permission, '') END,
		        COALESCE(NULLIF(q.status, ''), 'active'),
		        COALESCE(q.version, 1),
		        q.client_id,
		        COALESCE(q.client_company_name, ''),
		        COALESCE(q.client_address, ''),
		        COALESCE(q.client_vat_id, ''),
		        COALESCE(q.client_contact_name, ''),
		        COALESCE(q.client_email, ''),
		        COALESCE(q.client_phone, '')
		FROM quotes q
		LEFT JOIN quote_shares qs ON qs.quote_id = q.id AND qs.shared_with_user_id = ?
		WHERE q.id = ? AND (q.user_id = ? OR qs.id IS NOT NULL)`,
		in.UserID, in.UserID, quoteID, in.UserID).Scan(
		&ownerID, &access, &status, &curVersion,
		&origClientID, &origClient.CompanyName, &origClient.Address, &origClient.VatID,
		&origClient.ContactName, &origClient.Email, &origClient.Phone,
	)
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

	var effectiveClientID sql.NullInt64
	if in.UserID == ownerID {
		effectiveClientID = resolveOwnedClientIDTx(ctx, tx, ownerID, in.Client.ClientID)
	} else if in.Client.SameDetails(origClient) {
		// Preserve owner's directory link when a shared editor leaves client details unchanged.
		effectiveClientID = origClientID
	}

	newVersion := curVersion + 1

	if _, err := tx.ExecContext(ctx,
		`UPDATE quotes
		SET name = ?, client_id = ?, client_company_name = ?, client_address = ?, client_vat_id = ?, client_contact_name = ?, client_email = ?, client_phone = ?,
		    version = ?, vat_rate = ?, total_value = ?, total_value_with_vat = ?, total_markup = ?, created_at = CURRENT_TIMESTAMP
		WHERE id = ? AND user_id = ?`,
		in.Name, effectiveClientID,
		in.Client.CompanyName, in.Client.Address, in.Client.VatID, in.Client.ContactName, in.Client.Email, in.Client.Phone,
		newVersion, in.VATRate, in.TotalValue, in.TotalVAT, in.TotalMarkup, quoteID, ownerID); err != nil {
		return 0, fmt.Errorf("error updating quote to version %d: %w", newVersion, err)
	}

	if _, err := tx.ExecContext(ctx, "DELETE FROM quote_items WHERE quote_id = ?", quoteID); err != nil {
		return 0, fmt.Errorf("error clearing old quote items: %w", err)
	}

	if err := insertQuoteItemsTx(ctx, tx, int64(quoteID), in.Items); err != nil {
		return 0, err
	}

	if err := insertQuoteVersionSnapshotTx(ctx, tx, int64(quoteID), newVersion, in.Name, effectiveClientID, in.Client, in.VATRate, in.TotalValue, in.TotalVAT, in.TotalMarkup, nil, in.Items); err != nil {
		return 0, err
	}

	if _, err := tx.ExecContext(ctx, "DELETE FROM records WHERE user_id = ?", in.UserID); err != nil {
		return 0, fmt.Errorf("error clearing draft records: %w", err)
	}

	if _, err := tx.ExecContext(ctx, "DELETE FROM draft_meta WHERE user_id = ?", in.UserID); err != nil {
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

	var ownerID int
	var access string
	var quoteName, status string
	var clientID sql.NullInt64
	var client model.ClientSnapshot
	var vatRate float64
	err = tx.QueryRowContext(ctx,
		`SELECT q.user_id,
		        CASE WHEN q.user_id = ? THEN 'owner' ELSE COALESCE(qs.permission, '') END,
		        q.name, q.client_id,
		        COALESCE(q.client_company_name, ''),
		        COALESCE(q.client_address, ''),
		        COALESCE(q.client_vat_id, ''),
		        COALESCE(q.client_contact_name, ''),
		        COALESCE(q.client_email, ''),
		        COALESCE(q.client_phone, ''),
		        COALESCE(NULLIF(q.status, ''), 'active'), COALESCE(q.vat_rate, 23)
		FROM quotes q
		LEFT JOIN quote_shares qs ON qs.quote_id = q.id AND qs.shared_with_user_id = ?
		WHERE q.id = ? AND (q.user_id = ? OR qs.id IS NOT NULL)`,
		userID, userID, quoteID, userID).Scan(
		&ownerID, &access, &quoteName, &clientID,
		&client.CompanyName, &client.Address, &client.VatID, &client.ContactName, &client.Email, &client.Phone,
		&status, &vatRate,
	)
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
		"SELECT name, value, quantity, markup, comments, gwarancja, COALESCE(description, ''), COALESCE(link, '') FROM quote_items WHERE quote_id = ? ORDER BY id ASC", quoteID)
	if err != nil {
		return "", fmt.Errorf("error querying quote items: %w", err)
	}

	var items []model.DBRecord
	for rows.Next() {
		var rec model.DBRecord
		if err := rows.Scan(&rec.Name, &rec.Value, &rec.Quantity, &rec.Markup, &rec.Comments, &rec.Gwarancja, &rec.Description, &rec.Link); err != nil {
			_ = rows.Close()
			return "", fmt.Errorf("error scanning quote item: %w", err)
		}
		items = append(items, rec)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return "", fmt.Errorf("error iterating quote items: %w", err)
	}
	_ = rows.Close()

	if _, err := tx.ExecContext(ctx, "DELETE FROM records WHERE user_id = ?", userID); err != nil {
		return "", fmt.Errorf("error clearing draft records: %w", err)
	}

	if len(items) > 0 {
		insertStmt, err := tx.PrepareContext(ctx,
			"INSERT INTO records(user_id, name, value, quantity, markup, comments, gwarancja, description, link, position) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)")
		if err != nil {
			return "", fmt.Errorf("error preparing draft insert: %w", err)
		}
		for idx, item := range items {
			if _, err := insertStmt.ExecContext(ctx, userID, item.Name, item.Value, item.Quantity, item.Markup, item.Comments, item.Gwarancja, item.Description, item.Link, idx+1); err != nil {
				_ = insertStmt.Close()
				return "", fmt.Errorf("error inserting draft record: %w", err)
			}
		}
		_ = insertStmt.Close()
	}

	// Only keep client_id when loading the user's own quote.
	draftClientID := sql.NullInt64{}
	if ownerID == userID {
		draftClientID = clientID
	}

	if _, err := tx.ExecContext(ctx,
		`INSERT OR REPLACE INTO draft_meta(
			user_id, source_quote_id, quote_name, client_id, client_company_name, client_address, client_vat_id, client_contact_name, client_email, client_phone, vat_rate
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		userID, quoteID, quoteName, draftClientID,
		client.CompanyName, client.Address, client.VatID, client.ContactName, client.Email, client.Phone, vatRate); err != nil {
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
	var clientID sql.NullInt64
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
		        dm.quote_name,
		        dm.client_id,
		        COALESCE(dm.client_company_name, ''),
		        COALESCE(dm.client_address, ''),
		        COALESCE(dm.client_vat_id, ''),
		        COALESCE(dm.client_contact_name, ''),
		        COALESCE(dm.client_email, ''),
		        COALESCE(dm.client_phone, ''),
		        dm.vat_rate
		FROM draft_meta dm
		LEFT JOIN quotes q ON q.id = dm.source_quote_id
		LEFT JOIN users u ON u.id = q.user_id
		LEFT JOIN quote_shares qs ON qs.quote_id = q.id AND qs.shared_with_user_id = dm.user_id
		WHERE dm.user_id = ?`, userID).Scan(
		&dm.SourceQuoteID, &dm.SourceVersion, &dm.SourceOwnerEmail, &isShared, &dm.QuoteName,
		&clientID, &dm.ClientCompanyName, &dm.ClientAddress, &dm.ClientVatID,
		&dm.ClientContactName, &dm.ClientEmail, &dm.ClientPhone, &vatRate,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("error getting draft metadata: %w", err)
	}
	dm.IsSharedSource = isShared != 0
	dm.ClientID = nullInt64Ptr(clientID)
	if vatRate.Valid {
		v := vatRate.Float64
		dm.VATRate = &v
	}
	return &dm, nil
}

func (s *SQLiteRecordStore) FindQuoteByName(ctx context.Context, userID int, name string) (*model.Quote, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT id, user_id, name, client_id,
		        COALESCE(client_company_name, ''), COALESCE(client_address, ''), COALESCE(client_vat_id, ''),
		        COALESCE(client_contact_name, ''), COALESCE(client_email, ''), COALESCE(client_phone, ''),
		        quote_number, COALESCE(NULLIF(status, ''), 'active'), COALESCE(version, 1), COALESCE(vat_rate, 23),
		        created_at, total_value, total_value_with_vat, total_markup
		FROM quotes WHERE user_id = ? AND name = ? ORDER BY id DESC LIMIT 1`,
		userID, name)
	var q model.Quote
	var cid sql.NullInt64
	var qn sql.NullString
	err := row.Scan(
		&q.ID, &q.UserID, &q.Name, &cid,
		&q.ClientCompanyName, &q.ClientAddress, &q.ClientVatID, &q.ClientContactName, &q.ClientEmail, &q.ClientPhone,
		&qn, &q.Status, &q.Version, &q.VATRate, &q.CreatedAt, &q.TotalValue, &q.TotalValueWithVAT, &q.TotalMarkup,
	)
	q.ClientID = nullInt64Ptr(cid)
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
	if _, err := s.GetQuote(ctx, quoteID, userID); err != nil {
		return nil, err
	}

	rows, err := s.db.QueryContext(ctx,
		`SELECT id, quote_id, version, name, client_id,
		        COALESCE(client_company_name, ''), COALESCE(client_address, ''), COALESCE(client_vat_id, ''),
		        COALESCE(client_contact_name, ''), COALESCE(client_email, ''), COALESCE(client_phone, ''),
		        COALESCE(vat_rate, 23), total_value, total_value_with_vat, total_markup, created_at
		FROM quote_versions WHERE quote_id = ? ORDER BY version DESC`,
		quoteID)
	if err != nil {
		return nil, fmt.Errorf("error querying quote versions: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var versions []model.QuoteVersion
	for rows.Next() {
		var v model.QuoteVersion
		var cid sql.NullInt64
		if err := rows.Scan(
			&v.ID, &v.QuoteID, &v.Version, &v.Name, &cid,
			&v.ClientCompanyName, &v.ClientAddress, &v.ClientVatID, &v.ClientContactName, &v.ClientEmail, &v.ClientPhone,
			&v.VATRate, &v.TotalValue, &v.TotalValueWithVAT, &v.TotalMarkup, &v.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("error scanning quote version: %w", err)
		}
		v.ClientID = nullInt64Ptr(cid)
		versions = append(versions, v)
	}
	return versions, rows.Err()
}

func (s *SQLiteRecordStore) GetQuoteVersionItems(ctx context.Context, quoteID int, version int, userID int) (*model.QuoteVersion, []model.DBRecord, error) {
	if _, err := s.GetQuote(ctx, quoteID, userID); err != nil {
		return nil, nil, err
	}

	var v model.QuoteVersion
	var cid sql.NullInt64
	err := s.db.QueryRowContext(ctx,
		`SELECT id, quote_id, version, name, client_id,
		        COALESCE(client_company_name, ''), COALESCE(client_address, ''), COALESCE(client_vat_id, ''),
		        COALESCE(client_contact_name, ''), COALESCE(client_email, ''), COALESCE(client_phone, ''),
		        COALESCE(vat_rate, 23), total_value, total_value_with_vat, total_markup, created_at
		FROM quote_versions WHERE quote_id = ? AND version = ?`,
		quoteID, version).Scan(
		&v.ID, &v.QuoteID, &v.Version, &v.Name, &cid,
		&v.ClientCompanyName, &v.ClientAddress, &v.ClientVatID, &v.ClientContactName, &v.ClientEmail, &v.ClientPhone,
		&v.VATRate, &v.TotalValue, &v.TotalValueWithVAT, &v.TotalMarkup, &v.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil, fmt.Errorf("quote version %d not found: %w", version, err)
		}
		return nil, nil, fmt.Errorf("error querying quote version: %w", err)
	}
	v.ClientID = nullInt64Ptr(cid)

	rows, err := s.db.QueryContext(ctx,
		"SELECT id, name, value, quantity, markup, comments, gwarancja, COALESCE(description, ''), COALESCE(link, '') FROM quote_version_items WHERE quote_version_id = ? ORDER BY id ASC",
		v.ID)
	if err != nil {
		return nil, nil, fmt.Errorf("error querying quote version items: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var items []model.DBRecord
	for rows.Next() {
		var rec model.DBRecord
		if err := rows.Scan(&rec.ID, &rec.Name, &rec.Value, &rec.Quantity, &rec.Markup, &rec.Comments, &rec.Gwarancja, &rec.Description, &rec.Link); err != nil {
			return nil, nil, fmt.Errorf("error scanning quote version item: %w", err)
		}
		items = append(items, rec)
	}
	return &v, items, rows.Err()
}

func verifyUserExistsTx(ctx context.Context, tx *sql.Tx, userID int) error {
	var exists int
	if err := tx.QueryRowContext(ctx, "SELECT 1 FROM users WHERE id = ?", userID).Scan(&exists); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("user %d: %w", userID, ErrUserNotFound)
		}
		return fmt.Errorf("error verifying target user %d: %w", userID, err)
	}
	return nil
}

func (s *SQLiteRecordStore) copyQuoteTx(ctx context.Context, tx *sql.Tx, quoteID int, newUserID int) (int64, error) {
	row := tx.QueryRowContext(ctx,
		`SELECT user_id, name, client_id,
		        COALESCE(client_company_name, ''), COALESCE(client_address, ''), COALESCE(client_vat_id, ''),
		        COALESCE(client_contact_name, ''), COALESCE(client_email, ''), COALESCE(client_phone, ''),
		        COALESCE(vat_rate, 23), total_value, total_value_with_vat, total_markup
		FROM quotes WHERE id = ?`, quoteID)
	var origOwnerID int
	var name string
	var origClientID sql.NullInt64
	var client model.ClientSnapshot
	var vatRate, total, totalVAT, totalMarkup float64
	err := row.Scan(
		&origOwnerID, &name, &origClientID,
		&client.CompanyName, &client.Address, &client.VatID, &client.ContactName, &client.Email, &client.Phone,
		&vatRate, &total, &totalVAT, &totalMarkup,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, fmt.Errorf("original quote %d: %w", quoteID, ErrQuoteNotFound)
		}
		return 0, fmt.Errorf("original quote not found: %w", err)
	}

	rows, err := tx.QueryContext(ctx,
		"SELECT name, value, quantity, markup, comments, gwarancja, COALESCE(description, ''), COALESCE(link, '') FROM quote_items WHERE quote_id = ? ORDER BY id ASC", quoteID)
	if err != nil {
		return 0, fmt.Errorf("error querying quote items: %w", err)
	}

	var items []model.DBRecord
	for rows.Next() {
		var rec model.DBRecord
		if err := rows.Scan(&rec.Name, &rec.Value, &rec.Quantity, &rec.Markup, &rec.Comments, &rec.Gwarancja, &rec.Description, &rec.Link); err != nil {
			s.logger.ErrorContext(ctx, "Error scanning quote item row", slog.Any("error", err))
			continue
		}
		items = append(items, rec)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return 0, fmt.Errorf("error iterating quote items: %w", err)
	}
	_ = rows.Close()

	// Preserve client_id only when duplicating within the same user's account.
	effectiveClientID := sql.NullInt64{}
	if origOwnerID == newUserID {
		effectiveClientID = origClientID
	}

	stmt, err := tx.PrepareContext(ctx,
		`INSERT INTO quotes(
			user_id, name, client_id, client_company_name, client_address, client_vat_id, client_contact_name, client_email, client_phone,
			quote_number, vat_rate, total_value, total_value_with_vat, total_markup
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return 0, fmt.Errorf("error preparing quote insert: %w", err)
	}
	defer func() { _ = stmt.Close() }()

	var res sql.Result
	for attempt := 0; attempt < MaxQuoteNumberAttempts; attempt++ {
		quoteNumber := model.GenerateQuoteNumber(newUserID, s.loc)
		res, err = stmt.ExecContext(ctx,
			newUserID, name, effectiveClientID,
			client.CompanyName, client.Address, client.VatID, client.ContactName, client.Email, client.Phone,
			quoteNumber, vatRate, total, totalVAT, totalMarkup)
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

	if err := insertQuoteItemsTx(ctx, tx, newQuoteID, items); err != nil {
		return 0, err
	}

	if err := insertQuoteVersionSnapshotTx(ctx, tx, newQuoteID, 1, name, effectiveClientID, client, vatRate, total, totalVAT, totalMarkup, nil, items); err != nil {
		return 0, err
	}

	return newQuoteID, nil
}

func (s *SQLiteRecordStore) CopyQuote(ctx context.Context, quoteID int, newUserID int) (int64, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("error starting transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if err := verifyUserExistsTx(ctx, tx, newUserID); err != nil {
		return 0, err
	}

	newQuoteID, err := s.copyQuoteTx(ctx, tx, quoteID, newUserID)
	if err != nil {
		return 0, err
	}

	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("error committing transaction: %w", err)
	}

	return newQuoteID, nil
}

// CopyQuotesTx atomically copies the given quotes to targetUserID.
func (s *SQLiteRecordStore) CopyQuotesTx(ctx context.Context, quoteIDs []int, targetUserID int) ([]int64, error) {
	ids := dedupePositiveIDs(quoteIDs)
	if len(ids) == 0 {
		return nil, fmt.Errorf("no valid quote IDs provided")
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("error starting copy transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if err := verifyUserExistsTx(ctx, tx, targetUserID); err != nil {
		return nil, err
	}

	created := make([]int64, 0, len(ids))
	for _, qid := range ids {
		newID, err := s.copyQuoteTx(ctx, tx, qid, targetUserID)
		if err != nil {
			return nil, err
		}
		created = append(created, newID)
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("error committing copy transaction: %w", err)
	}

	return created, nil
}

// TransferQuotesTx atomically reassigns ownership of the given quotes to targetUserID.
// Quotes already owned by targetUserID are skipped and counted in skippedSameOwner.
func (s *SQLiteRecordStore) TransferQuotesTx(ctx context.Context, quoteIDs []int, targetUserID int, clearShares bool) (transferred int, skippedSameOwner int, err error) {
	ids := dedupePositiveIDs(quoteIDs)
	if len(ids) == 0 {
		return 0, 0, fmt.Errorf("no valid quote IDs provided")
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, 0, fmt.Errorf("error starting transfer transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if err := verifyUserExistsTx(ctx, tx, targetUserID); err != nil {
		return 0, 0, err
	}

	for _, qid := range ids {
		var origOwnerID int
		if err := tx.QueryRowContext(ctx, "SELECT user_id FROM quotes WHERE id = ?", qid).Scan(&origOwnerID); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return 0, 0, fmt.Errorf("quote %d: %w", qid, ErrQuoteNotFound)
			}
			return 0, 0, fmt.Errorf("error querying quote %d: %w", qid, err)
		}

		if origOwnerID == targetUserID {
			skippedSameOwner++
			continue
		}

		// Preserve denormalized client_* snapshots while clearing foreign client_id links.
		if _, err := tx.ExecContext(ctx, "UPDATE quotes SET user_id = ?, client_id = NULL WHERE id = ?", targetUserID, qid); err != nil {
			return 0, 0, fmt.Errorf("error transferring quote %d: %w", qid, err)
		}
		if _, err := tx.ExecContext(ctx, "UPDATE quote_versions SET client_id = NULL WHERE quote_id = ?", qid); err != nil {
			return 0, 0, fmt.Errorf("error clearing client_id on quote %d versions: %w", qid, err)
		}

		if clearShares {
			if _, err := tx.ExecContext(ctx, "DELETE FROM quote_shares WHERE quote_id = ?", qid); err != nil {
				return 0, 0, fmt.Errorf("error clearing shares for quote %d: %w", qid, err)
			}
			if _, err := tx.ExecContext(ctx, "UPDATE draft_meta SET source_quote_id = 0 WHERE source_quote_id = ? AND user_id != ?", qid, targetUserID); err != nil {
				return 0, 0, fmt.Errorf("error clearing draft linkage for quote %d: %w", qid, err)
			}
		} else {
			if _, err := tx.ExecContext(ctx, "DELETE FROM quote_shares WHERE quote_id = ? AND shared_with_user_id = ?", qid, targetUserID); err != nil {
				return 0, 0, fmt.Errorf("error removing target user share for quote %d: %w", qid, err)
			}
			if _, err := tx.ExecContext(ctx, "UPDATE draft_meta SET source_quote_id = 0 WHERE user_id = ? AND source_quote_id = ?", origOwnerID, qid); err != nil {
				return 0, 0, fmt.Errorf("error clearing previous owner draft linkage for quote %d: %w", qid, err)
			}
		}

		transferred++
	}

	if err := tx.Commit(); err != nil {
		return 0, 0, fmt.Errorf("error committing transfer transaction: %w", err)
	}

	return transferred, skippedSameOwner, nil
}

// TransferQuote transfers a single quote to targetUserID, returning ErrSameQuoteOwner if it already belongs to them.
func (s *SQLiteRecordStore) TransferQuote(ctx context.Context, quoteID, targetUserID int, clearShares bool) error {
	transferred, skippedSameOwner, err := s.TransferQuotesTx(ctx, []int{quoteID}, targetUserID, clearShares)
	if err != nil {
		return err
	}
	if transferred == 0 && skippedSameOwner > 0 {
		return fmt.Errorf("quote %d: %w", quoteID, ErrSameQuoteOwner)
	}
	return nil
}

// AdminDeleteQuote deletes any user's quote and clears stale draft_meta source linkages.
func (s *SQLiteRecordStore) AdminDeleteQuote(ctx context.Context, quoteID int) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("error starting delete transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, "UPDATE draft_meta SET source_quote_id = 0 WHERE source_quote_id = ?", quoteID); err != nil {
		return fmt.Errorf("error clearing draft linkage for quote %d: %w", quoteID, err)
	}

	res, err := tx.ExecContext(ctx, "DELETE FROM quotes WHERE id = ?", quoteID)
	if err != nil {
		return fmt.Errorf("error deleting quote %d: %w", quoteID, err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("error checking rows affected deleting quote %d: %w", quoteID, err)
	}
	if affected == 0 {
		return fmt.Errorf("quote %d: %w", quoteID, ErrQuoteNotFound)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("error committing delete transaction: %w", err)
	}

	s.logger.InfoContext(ctx, "Admin deleted quote", slog.Int("quoteID", quoteID))
	return nil
}

func (s *SQLiteRecordStore) GetAllQuotes(ctx context.Context, userID int) ([]model.Quote, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT q.id, q.user_id, q.name, q.client_id,
		        COALESCE(q.client_company_name, ''), COALESCE(q.client_address, ''), COALESCE(q.client_vat_id, ''),
		        COALESCE(q.client_contact_name, ''), COALESCE(q.client_email, ''), COALESCE(q.client_phone, ''),
		        q.quote_number, COALESCE(NULLIF(q.status, ''), 'active'), COALESCE(q.version, 1), COALESCE(q.vat_rate, 23),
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
		var cid sql.NullInt64
		var qn sql.NullString
		if err := rows.Scan(
			&q.ID, &q.UserID, &q.Name, &cid,
			&q.ClientCompanyName, &q.ClientAddress, &q.ClientVatID, &q.ClientContactName, &q.ClientEmail, &q.ClientPhone,
			&qn, &q.Status, &q.Version, &q.VATRate, &q.CreatedAt, &q.TotalValue, &q.TotalValueWithVAT, &q.TotalMarkup, &q.ShareCount,
		); err != nil {
			s.logger.ErrorContext(ctx, "Error scanning a quote row", slog.Any("error", err))
			continue
		}
		q.ClientID = nullInt64Ptr(cid)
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
		"SELECT id, name, value, quantity, markup, comments, gwarancja, COALESCE(description, ''), COALESCE(link, '') FROM quote_items WHERE quote_id = ? ORDER BY id ASC", quoteID)
	if err != nil {
		return nil, fmt.Errorf("error querying quote items: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var records []model.DBRecord
	for rows.Next() {
		var rec model.DBRecord
		if err := rows.Scan(&rec.ID, &rec.Name, &rec.Value, &rec.Quantity, &rec.Markup, &rec.Comments, &rec.Gwarancja, &rec.Description, &rec.Link); err != nil {
			s.logger.ErrorContext(ctx, "Error scanning a quote item row", slog.Any("error", err))
			continue
		}
		records = append(records, rec)
	}
	return records, rows.Err()
}

func (s *SQLiteRecordStore) GetAllQuoteItemsByUser(ctx context.Context, userID int) (map[int][]model.DBRecord, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT qi.quote_id, qi.id, qi.name, qi.value, qi.quantity, qi.markup, qi.comments, qi.gwarancja, COALESCE(qi.description, ''), COALESCE(qi.link, '')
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
		if err := rows.Scan(&quoteID, &rec.ID, &rec.Name, &rec.Value, &rec.Quantity, &rec.Markup, &rec.Comments, &rec.Gwarancja, &rec.Description, &rec.Link); err != nil {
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
		`SELECT q.id, q.user_id, q.name, q.client_id,
		        COALESCE(q.client_company_name, ''), COALESCE(q.client_address, ''), COALESCE(q.client_vat_id, ''),
		        COALESCE(q.client_contact_name, ''), COALESCE(q.client_email, ''), COALESCE(q.client_phone, ''),
		        q.quote_number, COALESCE(NULLIF(q.status, ''), 'active'), COALESCE(q.version, 1), COALESCE(q.vat_rate, 23),
		        q.created_at, q.total_value, q.total_value_with_vat, q.total_markup,
		        (SELECT COUNT(*) FROM quote_shares qs WHERE qs.quote_id = q.id)
		FROM quotes q
		WHERE q.id = ? AND (q.user_id = ? OR EXISTS (SELECT 1 FROM quote_shares qs WHERE qs.quote_id = q.id AND qs.shared_with_user_id = ?))`,
		quoteID, userID, userID)
	var q model.Quote
	var cid sql.NullInt64
	var qn sql.NullString
	err := row.Scan(
		&q.ID, &q.UserID, &q.Name, &cid,
		&q.ClientCompanyName, &q.ClientAddress, &q.ClientVatID, &q.ClientContactName, &q.ClientEmail, &q.ClientPhone,
		&qn, &q.Status, &q.Version, &q.VATRate, &q.CreatedAt, &q.TotalValue, &q.TotalValueWithVAT, &q.TotalMarkup, &q.ShareCount,
	)
	q.ClientID = nullInt64Ptr(cid)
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
		`SELECT id, user_id, name, client_id,
		        COALESCE(client_company_name, ''), COALESCE(client_address, ''), COALESCE(client_vat_id, ''),
		        COALESCE(client_contact_name, ''), COALESCE(client_email, ''), COALESCE(client_phone, ''),
		        quote_number, COALESCE(NULLIF(status, ''), 'active'), COALESCE(version, 1), COALESCE(vat_rate, 23),
		        created_at, total_value, total_value_with_vat, total_markup
		FROM quotes ORDER BY created_at DESC`)
	if err != nil {
		return nil, fmt.Errorf("error querying all quotes: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var quotes []model.Quote
	for rows.Next() {
		var q model.Quote
		var cid sql.NullInt64
		var qn sql.NullString
		if err := rows.Scan(
			&q.ID, &q.UserID, &q.Name, &cid,
			&q.ClientCompanyName, &q.ClientAddress, &q.ClientVatID, &q.ClientContactName, &q.ClientEmail, &q.ClientPhone,
			&qn, &q.Status, &q.Version, &q.VATRate, &q.CreatedAt, &q.TotalValue, &q.TotalValueWithVAT, &q.TotalMarkup,
		); err != nil {
			s.logger.ErrorContext(ctx, "Error scanning an admin quote row", slog.Any("error", err))
			continue
		}
		q.ClientID = nullInt64Ptr(cid)
		q.QuoteNumber = qn.String
		quotes = append(quotes, q)
	}
	return quotes, rows.Err()
}

// GetAdminQuotes returns all quotes enriched with owner email, admin flag, share count, and item count.
func (s *SQLiteRecordStore) GetAdminQuotes(ctx context.Context) ([]model.AdminQuote, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT q.id, q.user_id, q.name, q.client_id,
		        COALESCE(q.client_company_name, ''), COALESCE(q.client_address, ''), COALESCE(q.client_vat_id, ''),
		        COALESCE(q.client_contact_name, ''), COALESCE(q.client_email, ''), COALESCE(q.client_phone, ''),
		        q.quote_number, COALESCE(NULLIF(q.status, ''), 'active'), COALESCE(q.version, 1), COALESCE(q.vat_rate, 23),
		        q.created_at, q.total_value, q.total_value_with_vat, q.total_markup,
		        (SELECT COUNT(*) FROM quote_shares qs WHERE qs.quote_id = q.id),
		        u.email, u.is_admin,
		        (SELECT COUNT(*) FROM quote_items qi WHERE qi.quote_id = q.id)
		FROM quotes q
		INNER JOIN users u ON u.id = q.user_id
		ORDER BY q.created_at DESC, q.id DESC`)
	if err != nil {
		return nil, fmt.Errorf("error querying admin quotes: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var quotes []model.AdminQuote
	for rows.Next() {
		var aq model.AdminQuote
		var cid sql.NullInt64
		var qn sql.NullString
		if err := rows.Scan(
			&aq.ID, &aq.UserID, &aq.Name, &cid,
			&aq.ClientCompanyName, &aq.ClientAddress, &aq.ClientVatID, &aq.ClientContactName, &aq.ClientEmail, &aq.ClientPhone,
			&qn, &aq.Status, &aq.Version, &aq.VATRate, &aq.CreatedAt, &aq.TotalValue, &aq.TotalValueWithVAT, &aq.TotalMarkup,
			&aq.ShareCount, &aq.OwnerEmail, &aq.OwnerIsAdmin, &aq.ItemCount,
		); err != nil {
			return nil, fmt.Errorf("error scanning admin quote row: %w", err)
		}
		aq.ClientID = nullInt64Ptr(cid)
		aq.QuoteNumber = qn.String
		quotes = append(quotes, aq)
	}
	return quotes, rows.Err()
}

// GetAdminStats returns aggregate counts and won-quote revenue across the entire system.
func (s *SQLiteRecordStore) GetAdminStats(ctx context.Context) (model.AdminStats, error) {
	var stats model.AdminStats
	if err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*), COALESCE(SUM(CASE WHEN is_admin != 0 THEN 1 ELSE 0 END), 0) FROM users`,
	).Scan(&stats.TotalUsers, &stats.AdminUsers); err != nil {
		return stats, fmt.Errorf("error querying user stats: %w", err)
	}

	if err := s.db.QueryRowContext(ctx,
		`SELECT
			COUNT(*),
			COALESCE(SUM(CASE WHEN COALESCE(NULLIF(status, ''), 'active') = 'active' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN COALESCE(NULLIF(status, ''), 'active') = 'won' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN COALESCE(NULLIF(status, ''), 'active') = 'archived' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN COALESCE(NULLIF(status, ''), 'active') = 'won' THEN COALESCE(total_value, 0) ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN COALESCE(NULLIF(status, ''), 'active') = 'won' THEN COALESCE(total_value_with_vat, 0) ELSE 0 END), 0)
		FROM quotes`,
	).Scan(
		&stats.TotalQuotes, &stats.ActiveQuotes, &stats.WonQuotes, &stats.ArchivedQuotes,
		&stats.WonRevenueNet, &stats.WonRevenueGross,
	); err != nil {
		return stats, fmt.Errorf("error querying quote stats: %w", err)
	}

	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM quote_shares").Scan(&stats.TotalShares); err != nil {
		return stats, fmt.Errorf("error querying share count: %w", err)
	}

	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM clients").Scan(&stats.TotalClients); err != nil {
		return stats, fmt.Errorf("error querying client count: %w", err)
	}

	return stats, nil
}
