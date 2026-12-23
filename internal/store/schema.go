package store

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"log/slog"
	"os"

	"github.com/medpd/quote-generator/internal/model"
)

func (s *SQLiteRecordStore) Init(ctx context.Context) error {
	createUsersTableSQL := `CREATE TABLE IF NOT EXISTS users (
		"id" INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
		"email" TEXT NOT NULL UNIQUE,
		"password_hash" TEXT NOT NULL,
		"is_admin" INTEGER NOT NULL DEFAULT 0
	);`

	createRecordsTableSQL := `CREATE TABLE IF NOT EXISTS records (
        "id" INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
		"user_id" INTEGER NOT NULL,
        "name" TEXT,
        "value" TEXT,
        "quantity" INTEGER NOT NULL DEFAULT 1 CHECK(quantity > 0),
        "markup" TEXT NOT NULL DEFAULT '0.0',
        "comments" TEXT,
        "gwarancja" TEXT DEFAULT '',
        "position" INTEGER NOT NULL DEFAULT 0,
		FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE
    );`

	createSettingsTableSQL := `CREATE TABLE IF NOT EXISTS settings (
        "id" INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
		"user_id" INTEGER NOT NULL,
        "key" TEXT NOT NULL,
        "value" TEXT NOT NULL,
		UNIQUE(user_id, key),
		FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE
    );`
	createQuotesTableSQL := `CREATE TABLE IF NOT EXISTS quotes (
        "id" INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
		"user_id" INTEGER NOT NULL,
        "name" TEXT NOT NULL,
        "client_company_name" TEXT,
        "quote_number" TEXT,
        "status" TEXT NOT NULL DEFAULT 'active',
        "version" INTEGER NOT NULL DEFAULT 1,
        "vat_rate" REAL NOT NULL DEFAULT 23,
        "created_at" DATETIME DEFAULT CURRENT_TIMESTAMP,
        "total_value" REAL,
        "total_value_with_vat" REAL,
        "total_markup" REAL DEFAULT 0.0,
		FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE
    );`

	createQuoteItemsTableSQL := `CREATE TABLE IF NOT EXISTS quote_items (
        "id" INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
        "quote_id" INTEGER NOT NULL,
        "name" TEXT,
        "value" TEXT,
        "quantity" INTEGER NOT NULL DEFAULT 1,
        "markup" TEXT NOT NULL DEFAULT '0.0',
        "comments" TEXT,
        "gwarancja" TEXT DEFAULT '',
        FOREIGN KEY (quote_id) REFERENCES quotes (id) ON DELETE CASCADE
    );`

	createQuoteVersionsTableSQL := `CREATE TABLE IF NOT EXISTS quote_versions (
		"id" INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
		"quote_id" INTEGER NOT NULL,
		"version" INTEGER NOT NULL,
		"name" TEXT NOT NULL,
		"client_company_name" TEXT,
		"vat_rate" REAL NOT NULL DEFAULT 23,
		"total_value" REAL,
		"total_value_with_vat" REAL,
		"total_markup" REAL DEFAULT 0.0,
		"created_at" DATETIME DEFAULT CURRENT_TIMESTAMP,
		UNIQUE(quote_id, version),
		FOREIGN KEY (quote_id) REFERENCES quotes (id) ON DELETE CASCADE
	);`

	createQuoteVersionItemsTableSQL := `CREATE TABLE IF NOT EXISTS quote_version_items (
		"id" INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
		"quote_version_id" INTEGER NOT NULL,
		"name" TEXT,
		"value" TEXT,
		"quantity" INTEGER NOT NULL DEFAULT 1,
		"markup" TEXT NOT NULL DEFAULT '0.0',
		"comments" TEXT,
		"gwarancja" TEXT DEFAULT '',
		FOREIGN KEY (quote_version_id) REFERENCES quote_versions (id) ON DELETE CASCADE
	);`

	createDraftMetaTableSQL := `CREATE TABLE IF NOT EXISTS draft_meta (
		"user_id" INTEGER NOT NULL PRIMARY KEY,
		"source_quote_id" INTEGER NOT NULL DEFAULT 0,
		"quote_name" TEXT NOT NULL DEFAULT '',
		"client_company_name" TEXT NOT NULL DEFAULT '',
		"vat_rate" REAL DEFAULT NULL,
		FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE
	);`

	createAppSettingsTableSQL := `CREATE TABLE IF NOT EXISTS app_settings (
		"key" TEXT NOT NULL PRIMARY KEY,
		"value" TEXT NOT NULL
	);`

	createActivityLogTableSQL := `CREATE TABLE IF NOT EXISTS activity_log (
		"id" INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
		"user_id" INTEGER NOT NULL,
		"action" TEXT NOT NULL,
		"detail" TEXT,
		"created_at" DATETIME DEFAULT CURRENT_TIMESTAMP,
		FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE
	);`

	createActivityLogIndexSQL := `CREATE INDEX IF NOT EXISTS idx_activity_log_user
		ON activity_log (user_id, id DESC);`

	createQuoteSharesTableSQL := `CREATE TABLE IF NOT EXISTS quote_shares (
		"id" INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
		"quote_id" INTEGER NOT NULL,
		"shared_with_user_id" INTEGER NOT NULL,
		"shared_by_user_id" INTEGER NOT NULL,
		"permission" TEXT NOT NULL DEFAULT 'view' CHECK(permission IN ('view', 'edit')),
		"created_at" DATETIME DEFAULT CURRENT_TIMESTAMP,
		UNIQUE(quote_id, shared_with_user_id),
		FOREIGN KEY (quote_id) REFERENCES quotes (id) ON DELETE CASCADE,
		FOREIGN KEY (shared_with_user_id) REFERENCES users (id) ON DELETE CASCADE,
		FOREIGN KEY (shared_by_user_id) REFERENCES users (id) ON DELETE CASCADE
	);`

	createQuoteSharesRecipientIndexSQL := `CREATE INDEX IF NOT EXISTS idx_quote_shares_recipient
		ON quote_shares (shared_with_user_id, created_at DESC);`

	createQuoteSharesQuoteIndexSQL := `CREATE INDEX IF NOT EXISTS idx_quote_shares_quote
		ON quote_shares (quote_id);`

	tablesSQL := []string{
		createUsersTableSQL,
		createRecordsTableSQL,
		createSettingsTableSQL,
		createQuotesTableSQL,
		createQuoteItemsTableSQL,
		createQuoteVersionsTableSQL,
		createQuoteVersionItemsTableSQL,
		createDraftMetaTableSQL,
		createAppSettingsTableSQL,
		createActivityLogTableSQL,
		createActivityLogIndexSQL,
		createQuoteSharesTableSQL,
		createQuoteSharesRecipientIndexSQL,
		createQuoteSharesQuoteIndexSQL,
	}

	for _, sqlStmt := range tablesSQL {
		_, err := s.db.ExecContext(ctx, sqlStmt)
		if err != nil {
			return fmt.Errorf("could not create table with statement [%s]: %w", sqlStmt, err)
		}
	}

	_, err := s.db.ExecContext(ctx, "ALTER TABLE users ADD COLUMN is_admin INTEGER NOT NULL DEFAULT 0;")
	if err != nil {
		s.logger.InfoContext(ctx, "Could not add is_admin column, likely because it already exists.", slog.Any("error", err))
	}

	_, err = s.db.ExecContext(ctx, "ALTER TABLE quotes ADD COLUMN quote_number TEXT;")
	if err != nil {
		s.logger.InfoContext(ctx, "Could not add quote_number column, likely because it already exists.", slog.Any("error", err))
	}

	_, err = s.db.ExecContext(ctx, "ALTER TABLE records ADD COLUMN gwarancja TEXT DEFAULT '';")
	if err != nil {
		s.logger.InfoContext(ctx, "Could not add gwarancja column to records, likely because it already exists.", slog.Any("error", err))
	}

	_, err = s.db.ExecContext(ctx, "ALTER TABLE quote_items ADD COLUMN gwarancja TEXT DEFAULT '';")
	if err != nil {
		s.logger.InfoContext(ctx, "Could not add gwarancja column to quote_items, likely because it already exists.", slog.Any("error", err))
	}

	_, err = s.db.ExecContext(ctx, "ALTER TABLE records ADD COLUMN position INTEGER NOT NULL DEFAULT 0;")
	if err != nil {
		s.logger.InfoContext(ctx, "Could not add position column to records, likely because it already exists.", slog.Any("error", err))
	}

	_, err = s.db.ExecContext(ctx, "ALTER TABLE quotes ADD COLUMN status TEXT NOT NULL DEFAULT 'active';")
	if err != nil {
		s.logger.InfoContext(ctx, "Could not add status column to quotes, likely because it already exists.", slog.Any("error", err))
	}

	_, err = s.db.ExecContext(ctx, "ALTER TABLE quotes ADD COLUMN version INTEGER NOT NULL DEFAULT 1;")
	if err != nil {
		s.logger.InfoContext(ctx, "Could not add version column to quotes, likely because it already exists.", slog.Any("error", err))
	}

	_, err = s.db.ExecContext(ctx, "ALTER TABLE quotes ADD COLUMN vat_rate REAL NOT NULL DEFAULT 23;")
	if err != nil {
		s.logger.InfoContext(ctx, "Could not add vat_rate column to quotes, likely because it already exists.", slog.Any("error", err))
	}

	_, err = s.db.ExecContext(ctx, "ALTER TABLE quote_versions ADD COLUMN vat_rate REAL NOT NULL DEFAULT 23;")
	if err != nil {
		s.logger.InfoContext(ctx, "Could not add vat_rate column to quote_versions, likely because it already exists.", slog.Any("error", err))
	}

	_, err = s.db.ExecContext(ctx, "ALTER TABLE draft_meta ADD COLUMN vat_rate REAL DEFAULT NULL;")
	if err != nil {
		s.logger.InfoContext(ctx, "Could not add vat_rate column to draft_meta, likely because it already exists.", slog.Any("error", err))
	}

	createQuoteNumberIndexSQL := `CREATE UNIQUE INDEX IF NOT EXISTS idx_quotes_quote_number
		ON quotes (quote_number)
		WHERE quote_number IS NOT NULL AND quote_number != '';`
	if _, err := s.db.ExecContext(ctx, createQuoteNumberIndexSQL); err != nil {
		return fmt.Errorf("could not create unique quote_number index: %w", err)
	}

	s.logger.InfoContext(ctx, "Database tables initialized successfully")
	return nil
}

func generateRandomPassword(numBytes int) (string, error) {
	b := make([]byte, numBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func (s *SQLiteRecordStore) SeedDefaultAdmin(ctx context.Context) error {
	var adminCount int
	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM users WHERE is_admin = 1").Scan(&adminCount); err != nil {
		return fmt.Errorf("could not check existing admin users: %w", err)
	}
	if adminCount > 0 {
		s.logger.InfoContext(ctx, "Admin user already exists, skipping default admin seed")
		return nil
	}

	adminEmail := model.NormalizeEmail(os.Getenv("DEFAULT_ADMIN_EMAIL"))
	if adminEmail == "" {
		adminEmail = "admin@example.com"
	}
	adminPassword := os.Getenv("DEFAULT_ADMIN_PASSWORD")
	generated := false
	if adminPassword == "" {
		var err error
		adminPassword, err = generateRandomPassword(15)
		if err != nil {
			return fmt.Errorf("could not generate random admin password: %w", err)
		}
		generated = true
	}

	s.logger.InfoContext(ctx, "Creating default admin user", slog.String("email", adminEmail))
	if err := s.CreateUserAdmin(ctx, adminEmail, adminPassword, true); err != nil {
		return fmt.Errorf("could not create default admin user: %w", err)
	}

	user, err := s.GetUserByEmail(ctx, adminEmail)
	if err != nil {
		return fmt.Errorf("could not retrieve default admin user after creation: %w", err)
	}

	s.SeedDefaultSettings(ctx, user.ID)

	if generated {
		s.logger.WarnContext(
			ctx,
			"DEFAULT_ADMIN_PASSWORD not set; generated one-time initial admin password (change it immediately after login)",
			slog.String("email", adminEmail),
			slog.String("password", adminPassword),
		)
	} else {
		s.logger.InfoContext(ctx, "Default admin user created successfully", slog.String("email", adminEmail))
	}
	return nil
}
