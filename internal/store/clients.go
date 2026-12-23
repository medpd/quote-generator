package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/medpd/quote-generator/internal/model"
)

// ErrClientNameRequired is returned when attempting to save a client without a company name.
var ErrClientNameRequired = errors.New("client company name is required")

func escapeLikePattern(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(s)
}

func (s *SQLiteRecordStore) CreateClient(ctx context.Context, userID int, c model.Client) (int64, error) {
	companyName := strings.TrimSpace(c.CompanyName)
	if companyName == "" {
		return 0, ErrClientNameRequired
	}
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO clients(user_id, company_name, address, vat_id, contact_name, email, phone, notes)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		userID,
		companyName,
		strings.TrimSpace(c.Address),
		strings.TrimSpace(c.VatID),
		strings.TrimSpace(c.ContactName),
		strings.TrimSpace(c.Email),
		strings.TrimSpace(c.Phone),
		strings.TrimSpace(c.Notes),
	)
	if err != nil {
		return 0, fmt.Errorf("error creating client: %w", err)
	}
	return res.LastInsertId()
}

func (s *SQLiteRecordStore) UpdateClient(ctx context.Context, userID int, c model.Client) error {
	companyName := strings.TrimSpace(c.CompanyName)
	if companyName == "" {
		return ErrClientNameRequired
	}
	res, err := s.db.ExecContext(ctx,
		`UPDATE clients
		SET company_name = ?, address = ?, vat_id = ?, contact_name = ?, email = ?, phone = ?, notes = ?, updated_at = CURRENT_TIMESTAMP
		WHERE id = ? AND user_id = ?`,
		companyName,
		strings.TrimSpace(c.Address),
		strings.TrimSpace(c.VatID),
		strings.TrimSpace(c.ContactName),
		strings.TrimSpace(c.Email),
		strings.TrimSpace(c.Phone),
		strings.TrimSpace(c.Notes),
		c.ID,
		userID,
	)
	if err != nil {
		return fmt.Errorf("error updating client %d: %w", c.ID, err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("error checking rows affected for client %d: %w", c.ID, err)
	}
	if affected == 0 {
		return fmt.Errorf("client with ID %d not found: %w", c.ID, sql.ErrNoRows)
	}
	return nil
}

func (s *SQLiteRecordStore) DeleteClient(ctx context.Context, userID, clientID int) error {
	res, err := s.db.ExecContext(ctx, "DELETE FROM clients WHERE id = ? AND user_id = ?", clientID, userID)
	if err != nil {
		return fmt.Errorf("error deleting client %d: %w", clientID, err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("error checking rows affected deleting client %d: %w", clientID, err)
	}
	if affected == 0 {
		return fmt.Errorf("client with ID %d not found: %w", clientID, sql.ErrNoRows)
	}
	return nil
}

func (s *SQLiteRecordStore) GetClient(ctx context.Context, userID, clientID int) (*model.Client, error) {
	var c model.Client
	err := s.db.QueryRowContext(ctx,
		`SELECT c.id, c.user_id, c.company_name, c.address, c.vat_id, c.contact_name, c.email, c.phone, c.notes,
		        (SELECT COUNT(*) FROM quotes q WHERE q.user_id = c.user_id AND q.client_id = c.id),
		        c.created_at, c.updated_at
		FROM clients c
		WHERE c.id = ? AND c.user_id = ?`,
		clientID, userID,
	).Scan(
		&c.ID, &c.UserID, &c.CompanyName, &c.Address, &c.VatID, &c.ContactName,
		&c.Email, &c.Phone, &c.Notes, &c.QuoteCount, &c.CreatedAt, &c.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("client with ID %d not found: %w", clientID, err)
		}
		return nil, fmt.Errorf("error fetching client %d: %w", clientID, err)
	}
	return &c, nil
}

func (s *SQLiteRecordStore) ListClients(ctx context.Context, userID int, searchQuery string) ([]model.Client, error) {
	query := `SELECT c.id, c.user_id, c.company_name, c.address, c.vat_id, c.contact_name, c.email, c.phone, c.notes,
	                 (SELECT COUNT(*) FROM quotes q WHERE q.user_id = c.user_id AND q.client_id = c.id),
	                 c.created_at, c.updated_at
	          FROM clients c
	          WHERE c.user_id = ?`
	args := []any{userID}

	if q := strings.TrimSpace(searchQuery); q != "" {
		pattern := "%" + escapeLikePattern(q) + "%"
		query += ` AND (
			c.company_name LIKE ? ESCAPE '\' OR
			c.vat_id LIKE ? ESCAPE '\' OR
			c.contact_name LIKE ? ESCAPE '\' OR
			c.email LIKE ? ESCAPE '\' OR
			c.phone LIKE ? ESCAPE '\' OR
			c.address LIKE ? ESCAPE '\'
		)`
		args = append(args, pattern, pattern, pattern, pattern, pattern, pattern)
	}

	query += " ORDER BY c.company_name COLLATE NOCASE ASC, c.id ASC"

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("error listing clients: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var clients []model.Client
	for rows.Next() {
		var c model.Client
		if err := rows.Scan(
			&c.ID, &c.UserID, &c.CompanyName, &c.Address, &c.VatID, &c.ContactName,
			&c.Email, &c.Phone, &c.Notes, &c.QuoteCount, &c.CreatedAt, &c.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("error scanning client row: %w", err)
		}
		clients = append(clients, c)
	}
	return clients, rows.Err()
}

func (s *SQLiteRecordStore) SetDraftClient(ctx context.Context, userID int, snap model.ClientSnapshot) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO draft_meta(
			user_id, client_id, client_company_name, client_address, client_vat_id, client_contact_name, client_email, client_phone
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(user_id) DO UPDATE SET
			client_id = excluded.client_id,
			client_company_name = excluded.client_company_name,
			client_address = excluded.client_address,
			client_vat_id = excluded.client_vat_id,
			client_contact_name = excluded.client_contact_name,
			client_email = excluded.client_email,
			client_phone = excluded.client_phone`,
		userID,
		ptrToNullInt64(snap.ClientID),
		strings.TrimSpace(snap.CompanyName),
		strings.TrimSpace(snap.Address),
		strings.TrimSpace(snap.VatID),
		strings.TrimSpace(snap.ContactName),
		strings.TrimSpace(snap.Email),
		strings.TrimSpace(snap.Phone),
	)
	if err != nil {
		return fmt.Errorf("error setting draft client: %w", err)
	}
	return nil
}

func buildIgnoredClientSet(ignoredNames []string) map[string]struct{} {
	ignored := make(map[string]struct{}, len(ignoredNames))
	for _, name := range ignoredNames {
		norm := model.NormalizeClientName(name)
		if norm != "" {
			ignored[norm] = struct{}{}
		}
	}
	return ignored
}

func (s *SQLiteRecordStore) CountUnlinkedLegacyQuoteClients(ctx context.Context, userID int, ignoredNames []string) (int, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT DISTINCT TRIM(COALESCE(client_company_name, ''))
		FROM quotes
		WHERE user_id = ? AND client_id IS NULL AND TRIM(COALESCE(client_company_name, '')) != ''`,
		userID)
	if err != nil {
		return 0, fmt.Errorf("error counting unlinked legacy quote clients: %w", err)
	}
	defer func() { _ = rows.Close() }()

	ignored := buildIgnoredClientSet(ignoredNames)
	seen := make(map[string]struct{})
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return 0, fmt.Errorf("error scanning legacy client name: %w", err)
		}
		norm := model.NormalizeClientName(name)
		if norm == "" {
			continue
		}
		if _, skip := ignored[norm]; skip {
			continue
		}
		seen[norm] = struct{}{}
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	return len(seen), nil
}

// ImportClientsFromLegacyQuotesTx creates missing client profiles from distinct unlinked
// quote client_company_name values (skipping ignored placeholders) and links matching quotes.
func (s *SQLiteRecordStore) ImportClientsFromLegacyQuotesTx(ctx context.Context, userID int, ignoredNames []string) (created int, linked int, err error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, 0, fmt.Errorf("error starting legacy client import tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	type legacyQuoteRow struct {
		id   int
		name string
	}
	rows, err := tx.QueryContext(ctx,
		`SELECT id, COALESCE(client_company_name, '')
		FROM quotes
		WHERE user_id = ? AND client_id IS NULL
		ORDER BY id ASC`,
		userID)
	if err != nil {
		return 0, 0, fmt.Errorf("error querying legacy quote client names: %w", err)
	}
	var legacyQuotes []legacyQuoteRow
	for rows.Next() {
		var row legacyQuoteRow
		if err := rows.Scan(&row.id, &row.name); err != nil {
			_ = rows.Close()
			return 0, 0, fmt.Errorf("error scanning legacy quote client row: %w", err)
		}
		legacyQuotes = append(legacyQuotes, row)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return 0, 0, err
	}
	_ = rows.Close()

	if len(legacyQuotes) == 0 {
		return 0, 0, nil
	}

	type legacyGroup struct {
		norm        string
		displayName string
		quoteIDs    []int
	}
	ignored := buildIgnoredClientSet(ignoredNames)
	groupIndexByNorm := make(map[string]int)
	var groups []legacyGroup
	for _, row := range legacyQuotes {
		displayName := strings.TrimSpace(row.name)
		norm := model.NormalizeClientName(displayName)
		if norm == "" {
			continue
		}
		if _, skip := ignored[norm]; skip {
			continue
		}
		if idx, exists := groupIndexByNorm[norm]; exists {
			groups[idx].quoteIDs = append(groups[idx].quoteIDs, row.id)
		} else {
			groupIndexByNorm[norm] = len(groups)
			groups = append(groups, legacyGroup{
				norm:        norm,
				displayName: displayName,
				quoteIDs:    []int{row.id},
			})
		}
	}

	if len(groups) == 0 {
		return 0, 0, nil
	}

	existingRows, err := tx.QueryContext(ctx, "SELECT id, company_name FROM clients WHERE user_id = ?", userID)
	if err != nil {
		return 0, 0, fmt.Errorf("error querying existing clients: %w", err)
	}
	existingByNorm := make(map[string]int64)
	for existingRows.Next() {
		var id int64
		var name string
		if err := existingRows.Scan(&id, &name); err != nil {
			_ = existingRows.Close()
			return 0, 0, fmt.Errorf("error scanning existing client: %w", err)
		}
		norm := model.NormalizeClientName(name)
		if norm != "" {
			if _, exists := existingByNorm[norm]; !exists {
				existingByNorm[norm] = id
			}
		}
	}
	if err := existingRows.Err(); err != nil {
		_ = existingRows.Close()
		return 0, 0, err
	}
	_ = existingRows.Close()

	updateStmt, err := tx.PrepareContext(ctx,
		"UPDATE quotes SET client_id = ? WHERE id = ? AND user_id = ? AND client_id IS NULL")
	if err != nil {
		return 0, 0, fmt.Errorf("error preparing quote client link update: %w", err)
	}
	defer func() { _ = updateStmt.Close() }()

	for _, g := range groups {
		clientID, exists := existingByNorm[g.norm]
		if !exists {
			res, err := tx.ExecContext(ctx,
				"INSERT INTO clients(user_id, company_name) VALUES (?, ?)",
				userID, g.displayName)
			if err != nil {
				return 0, 0, fmt.Errorf("error inserting imported client %q: %w", g.displayName, err)
			}
			clientID, err = res.LastInsertId()
			if err != nil {
				return 0, 0, fmt.Errorf("error reading imported client ID for %q: %w", g.displayName, err)
			}
			existingByNorm[g.norm] = clientID
			created++
		}

		for _, qid := range g.quoteIDs {
			res, err := updateStmt.ExecContext(ctx, clientID, qid, userID)
			if err != nil {
				return 0, 0, fmt.Errorf("error linking quote %d to client %q: %w", qid, g.displayName, err)
			}
			affected, err := res.RowsAffected()
			if err == nil {
				linked += int(affected)
			}
		}
	}

	if err := tx.Commit(); err != nil {
		return 0, 0, fmt.Errorf("error committing legacy client import tx: %w", err)
	}
	return created, linked, nil
}
