package store

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"time"

	"github.com/medpd/quote-generator/internal/model"
)

const latestSchemaVersion = 3

type migration struct {
	version int
	name    string
	apply   func(ctx context.Context, tx *sql.Tx) error
}

var schemaMigrations = []migration{
	{
		version: 1,
		name:    "reconcile_legacy_schema_and_backfill_versions",
		apply:   migrateV1ReconcileAndBackfill,
	},
	{
		version: 2,
		name:    "add_client_directory_and_snapshots",
		apply:   migrateV2ClientDirectory,
	},
	{
		version: 3,
		name:    "add_item_description_and_link",
		apply:   migrateV3ItemDescriptionAndLink,
	},
}

func (s *SQLiteRecordStore) runMigrations(ctx context.Context) error {
	var currentVersion int
	if err := s.db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&currentVersion); err != nil {
		return fmt.Errorf("could not read schema user_version: %w", err)
	}

	if currentVersion >= latestSchemaVersion {
		return nil
	}

	for _, m := range schemaMigrations {
		if m.version <= currentVersion {
			continue
		}

		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return fmt.Errorf("could not begin migration v%d (%s): %w", m.version, m.name, err)
		}

		if err := m.apply(ctx, tx); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("migration v%d (%s) failed: %w", m.version, m.name, err)
		}

		if _, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", m.version)); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("could not update schema user_version to %d: %w", m.version, err)
		}

		if err := tx.Commit(); err != nil {
			return fmt.Errorf("could not commit migration v%d (%s): %w", m.version, m.name, err)
		}

		s.logger.InfoContext(ctx, "Applied database migration", slog.Int("version", m.version), slog.String("name", m.name))
	}

	return nil
}

func hasColumn(ctx context.Context, tx *sql.Tx, table, column string) (bool, error) {
	rows, err := tx.QueryContext(ctx, fmt.Sprintf("PRAGMA table_info(%s)", table))
	if err != nil {
		return false, fmt.Errorf("inspect table %s: %w", table, err)
	}
	defer func() { _ = rows.Close() }()

	for rows.Next() {
		var (
			cid        int
			name       string
			colType    string
			notNull    int
			defaultVal sql.NullString
			pk         int
		)
		if err := rows.Scan(&cid, &name, &colType, &notNull, &defaultVal, &pk); err != nil {
			return false, fmt.Errorf("scan table_info(%s): %w", table, err)
		}
		if name == column {
			return true, nil
		}
	}
	if err := rows.Err(); err != nil {
		return false, fmt.Errorf("iterate table_info(%s): %w", table, err)
	}
	return false, nil
}

func ensureColumn(ctx context.Context, tx *sql.Tx, table, column, definition string) error {
	exists, err := hasColumn(ctx, tx, table, column)
	if err != nil {
		return err
	}
	if exists {
		return nil
	}
	stmt := fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s %s", table, column, definition)
	if _, err := tx.ExecContext(ctx, stmt); err != nil {
		return fmt.Errorf("add column %s.%s: %w", table, column, err)
	}
	return nil
}

func migrateV1ReconcileAndBackfill(ctx context.Context, tx *sql.Tx) error {
	cols := []struct {
		table  string
		column string
		def    string
	}{
		{"users", "is_admin", "INTEGER NOT NULL DEFAULT 0"},
		{"quotes", "quote_number", "TEXT"},
		{"records", "gwarancja", "TEXT DEFAULT ''"},
		{"quote_items", "gwarancja", "TEXT DEFAULT ''"},
		{"records", "position", "INTEGER NOT NULL DEFAULT 0"},
		{"quotes", "status", "TEXT NOT NULL DEFAULT 'active'"},
		{"quotes", "version", "INTEGER NOT NULL DEFAULT 1"},
		{"quotes", "vat_rate", "REAL NOT NULL DEFAULT 23"},
		{"quote_versions", "vat_rate", "REAL NOT NULL DEFAULT 23"},
		{"draft_meta", "vat_rate", "REAL DEFAULT NULL"},
	}
	for _, c := range cols {
		if err := ensureColumn(ctx, tx, c.table, c.column, c.def); err != nil {
			return err
		}
	}

	indexes := []string{
		`CREATE INDEX IF NOT EXISTS idx_activity_log_user ON activity_log (user_id, id DESC);`,
		`CREATE INDEX IF NOT EXISTS idx_quote_shares_recipient ON quote_shares (shared_with_user_id, created_at DESC);`,
		`CREATE INDEX IF NOT EXISTS idx_quote_shares_quote ON quote_shares (quote_id);`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_quotes_quote_number ON quotes (quote_number) WHERE quote_number IS NOT NULL AND quote_number != '';`,
	}
	for _, stmt := range indexes {
		if _, err := tx.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("create index [%s]: %w", stmt, err)
		}
	}

	normalizations := []string{
		`UPDATE quotes SET status = 'active' WHERE status IS NULL OR status = '';`,
		`UPDATE quotes SET version = 1 WHERE version IS NULL OR version < 1;`,
		`UPDATE quotes SET vat_rate = 23 WHERE vat_rate IS NULL;`,
		`UPDATE quotes SET client_company_name = '' WHERE client_company_name IS NULL;`,
		`UPDATE quote_versions SET vat_rate = 23 WHERE vat_rate IS NULL;`,
		`UPDATE quote_versions SET client_company_name = '' WHERE client_company_name IS NULL;`,
	}
	for _, stmt := range normalizations {
		if _, err := tx.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("normalize legacy data [%s]: %w", stmt, err)
		}
	}

	return backfillMissingQuoteVersionsTx(ctx, tx)
}

func backfillMissingQuoteVersionsTx(ctx context.Context, tx *sql.Tx) error {
	type legacyQuote struct {
		id                int64
		version           int
		name              string
		clientCompanyName string
		vatRate           float64
		totalValue        sql.NullFloat64
		totalValueWithVAT sql.NullFloat64
		totalMarkup       sql.NullFloat64
		createdAt         sql.NullTime
	}

	rows, err := tx.QueryContext(ctx, `
		SELECT q.id, COALESCE(q.version, 1), q.name, COALESCE(q.client_company_name, ''),
		       COALESCE(q.vat_rate, 23), q.total_value, q.total_value_with_vat, q.total_markup, q.created_at
		FROM quotes q
		WHERE NOT EXISTS (
			SELECT 1 FROM quote_versions qv
			WHERE qv.quote_id = q.id AND qv.version = COALESCE(q.version, 1)
		)
		ORDER BY q.id ASC`)
	if err != nil {
		return fmt.Errorf("query quotes missing version snapshots: %w", err)
	}

	var toBackfill []legacyQuote
	for rows.Next() {
		var lq legacyQuote
		if err := rows.Scan(
			&lq.id, &lq.version, &lq.name, &lq.clientCompanyName,
			&lq.vatRate, &lq.totalValue, &lq.totalValueWithVAT, &lq.totalMarkup, &lq.createdAt,
		); err != nil {
			_ = rows.Close()
			return fmt.Errorf("scan legacy quote: %w", err)
		}
		if lq.version < 1 {
			lq.version = 1
		}
		toBackfill = append(toBackfill, lq)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return fmt.Errorf("iterate legacy quotes: %w", err)
	}
	_ = rows.Close()

	for _, lq := range toBackfill {
		itemRows, err := tx.QueryContext(ctx,
			"SELECT COALESCE(name, ''), COALESCE(value, '0'), COALESCE(quantity, 1), COALESCE(markup, '0.0'), COALESCE(comments, ''), COALESCE(gwarancja, '') FROM quote_items WHERE quote_id = ? ORDER BY id ASC",
			lq.id)
		if err != nil {
			return fmt.Errorf("query items for legacy quote %d: %w", lq.id, err)
		}

		var items []model.DBRecord
		for itemRows.Next() {
			var rec model.DBRecord
			if err := itemRows.Scan(&rec.Name, &rec.Value, &rec.Quantity, &rec.Markup, &rec.Comments, &rec.Gwarancja); err != nil {
				_ = itemRows.Close()
				return fmt.Errorf("scan item for legacy quote %d: %w", lq.id, err)
			}
			items = append(items, rec)
		}
		if err := itemRows.Err(); err != nil {
			_ = itemRows.Close()
			return fmt.Errorf("iterate items for legacy quote %d: %w", lq.id, err)
		}
		_ = itemRows.Close()

		var createdAtPtr *time.Time
		if lq.createdAt.Valid {
			ts := lq.createdAt.Time
			createdAtPtr = &ts
		}

		var res sql.Result
		if createdAtPtr != nil {
			res, err = tx.ExecContext(ctx,
				"INSERT INTO quote_versions(quote_id, version, name, client_company_name, vat_rate, total_value, total_value_with_vat, total_markup, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)",
				lq.id, lq.version, lq.name, lq.clientCompanyName, lq.vatRate,
				lq.totalValue.Float64, lq.totalValueWithVAT.Float64, lq.totalMarkup.Float64, *createdAtPtr)
		} else {
			res, err = tx.ExecContext(ctx,
				"INSERT INTO quote_versions(quote_id, version, name, client_company_name, vat_rate, total_value, total_value_with_vat, total_markup) VALUES (?, ?, ?, ?, ?, ?, ?, ?)",
				lq.id, lq.version, lq.name, lq.clientCompanyName, lq.vatRate,
				lq.totalValue.Float64, lq.totalValueWithVAT.Float64, lq.totalMarkup.Float64)
		}
		if err != nil {
			return fmt.Errorf("insert backfilled quote_version for quote %d: %w", lq.id, err)
		}

		versionID, err := res.LastInsertId()
		if err != nil {
			return fmt.Errorf("get backfilled quote_version ID for quote %d: %w", lq.id, err)
		}

		if len(items) > 0 {
			stmt, err := tx.PrepareContext(ctx,
				"INSERT INTO quote_version_items(quote_version_id, name, value, quantity, markup, comments, gwarancja) VALUES (?, ?, ?, ?, ?, ?, ?)")
			if err != nil {
				return fmt.Errorf("prepare backfilled version item insert: %w", err)
			}
			for _, item := range items {
				if _, err := stmt.ExecContext(ctx, versionID, item.Name, item.Value, item.Quantity, item.Markup, item.Comments, item.Gwarancja); err != nil {
					_ = stmt.Close()
					return fmt.Errorf("insert backfilled version item for quote %d: %w", lq.id, err)
				}
			}
			_ = stmt.Close()
		}
	}

	return nil
}

func migrateV2ClientDirectory(ctx context.Context, tx *sql.Tx) error {
	createClientsSQL := `CREATE TABLE IF NOT EXISTS clients (
		"id" INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
		"user_id" INTEGER NOT NULL,
		"company_name" TEXT NOT NULL,
		"address" TEXT NOT NULL DEFAULT '',
		"vat_id" TEXT NOT NULL DEFAULT '',
		"contact_name" TEXT NOT NULL DEFAULT '',
		"email" TEXT NOT NULL DEFAULT '',
		"phone" TEXT NOT NULL DEFAULT '',
		"notes" TEXT NOT NULL DEFAULT '',
		"created_at" DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
		"updated_at" DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
		FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE
	);`
	if _, err := tx.ExecContext(ctx, createClientsSQL); err != nil {
		return fmt.Errorf("create clients table: %w", err)
	}

	if _, err := tx.ExecContext(ctx,
		`CREATE INDEX IF NOT EXISTS idx_clients_user_name ON clients (user_id, company_name COLLATE NOCASE);`); err != nil {
		return fmt.Errorf("create idx_clients_user_name: %w", err)
	}

	snapshotCols := []struct {
		column string
		def    string
	}{
		{"client_id", "INTEGER DEFAULT NULL REFERENCES clients(id) ON DELETE SET NULL"},
		{"client_address", "TEXT NOT NULL DEFAULT ''"},
		{"client_vat_id", "TEXT NOT NULL DEFAULT ''"},
		{"client_contact_name", "TEXT NOT NULL DEFAULT ''"},
		{"client_email", "TEXT NOT NULL DEFAULT ''"},
		{"client_phone", "TEXT NOT NULL DEFAULT ''"},
	}
	for _, table := range []string{"quotes", "quote_versions", "draft_meta"} {
		for _, col := range snapshotCols {
			if err := ensureColumn(ctx, tx, table, col.column, col.def); err != nil {
				return err
			}
		}
	}

	if _, err := tx.ExecContext(ctx,
		`CREATE INDEX IF NOT EXISTS idx_quotes_user_client ON quotes (user_id, client_id);`); err != nil {
		return fmt.Errorf("create idx_quotes_user_client: %w", err)
	}

	if _, err := tx.ExecContext(ctx, `DELETE FROM settings WHERE key = 'client_company_name';`); err != nil {
		return fmt.Errorf("remove obsolete client_company_name setting: %w", err)
	}

	return nil
}

func migrateV3ItemDescriptionAndLink(ctx context.Context, tx *sql.Tx) error {
	for _, table := range []string{"records", "quote_items", "quote_version_items"} {
		for _, col := range []string{"description", "link"} {
			if err := ensureColumn(ctx, tx, table, col, "TEXT NOT NULL DEFAULT ''"); err != nil {
				return err
			}
		}
	}
	return nil
}
