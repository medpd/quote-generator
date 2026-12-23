package store

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"golang.org/x/crypto/bcrypt"

	"github.com/medpd/quote-generator/internal/model"
)

// ErrEmailExists is returned when creating a user whose email is already registered.
var ErrEmailExists = errors.New("store: email already exists")

// wrapUserUniqueErr maps a UNIQUE constraint violation on users.email to ErrEmailExists.
func wrapUserUniqueErr(err error) error {
	if err == nil {
		return nil
	}
	if IsUniqueConstraintErr(err) {
		return fmt.Errorf("%w: %w", ErrEmailExists, err)
	}
	return err
}

func (s *SQLiteRecordStore) CreateUser(ctx context.Context, email, password string) error {
	email = model.NormalizeEmail(email)
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("could not begin transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var userCount int
	err = tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM users").Scan(&userCount)
	if err != nil {
		return fmt.Errorf("could not count users: %w", err)
	}

	isAdmin := 0
	if userCount == 0 {
		isAdmin = 1
		s.logger.InfoContext(ctx, "First user registered. Granting admin privileges.", slog.String("email", email))
	}

	if _, err = tx.ExecContext(ctx, "INSERT INTO users (email, password_hash, is_admin) VALUES (?, ?, ?)", email, string(hashedPassword), isAdmin); err != nil {
		return wrapUserUniqueErr(err)
	}
	return tx.Commit()
}

func (s *SQLiteRecordStore) GetUserByEmail(ctx context.Context, email string) (*model.User, error) {
	email = model.NormalizeEmail(email)
	u := &model.User{}
	err := s.db.QueryRowContext(ctx, "SELECT id, email, password_hash, is_admin FROM users WHERE email = ?", email).Scan(&u.ID, &u.Email, &u.PasswordHash, &u.IsAdmin)
	if err != nil {
		return nil, err
	}
	return u, nil
}

func (s *SQLiteRecordStore) GetUserByID(ctx context.Context, id int) (*model.User, error) {
	u := &model.User{}
	err := s.db.QueryRowContext(ctx, "SELECT id, email, password_hash, is_admin FROM users WHERE id = ?", id).Scan(&u.ID, &u.Email, &u.PasswordHash, &u.IsAdmin)
	if err != nil {
		return nil, err
	}
	return u, nil
}

func (s *SQLiteRecordStore) ChangePassword(ctx context.Context, userID int, currentPassword, newPassword string) error {
	user, err := s.GetUserByID(ctx, userID)
	if err != nil {
		return fmt.Errorf("user not found: %w", err)
	}
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(currentPassword)); err != nil {
		return fmt.Errorf("current password is incorrect")
	}
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("error hashing password: %w", err)
	}
	_, err = s.db.ExecContext(ctx, "UPDATE users SET password_hash = ? WHERE id = ?", string(hashedPassword), userID)
	return err
}

func (s *SQLiteRecordStore) GetAllUsers(ctx context.Context) ([]model.User, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT id, email, is_admin FROM users ORDER BY id ASC")
	if err != nil {
		return nil, fmt.Errorf("error querying users: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var users []model.User
	for rows.Next() {
		var u model.User
		if err := rows.Scan(&u.ID, &u.Email, &u.IsAdmin); err != nil {
			s.logger.ErrorContext(ctx, "Error scanning a user row", slog.Any("error", err))
			continue
		}
		users = append(users, u)
	}
	return users, rows.Err()
}

func (s *SQLiteRecordStore) DeleteUser(ctx context.Context, userID int) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM users WHERE id = ?", userID)
	if err != nil {
		return fmt.Errorf("error deleting user %d: %w", userID, err)
	}
	s.logger.InfoContext(ctx, "Deleted user", slog.Int("userID", userID))
	return nil
}

func (s *SQLiteRecordStore) SetUserPassword(ctx context.Context, userID int, password string) error {
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, "UPDATE users SET password_hash = ? WHERE id = ?", string(hashedPassword), userID)
	return err
}

func (s *SQLiteRecordStore) CreateUserAdmin(ctx context.Context, email, password string, isAdmin bool) error {
	email = model.NormalizeEmail(email)
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	adminFlag := 0
	if isAdmin {
		adminFlag = 1
	}
	_, err = s.db.ExecContext(ctx, "INSERT INTO users (email, password_hash, is_admin) VALUES (?, ?, ?)", email, string(hashedPassword), adminFlag)
	return wrapUserUniqueErr(err)
}

func (s *SQLiteRecordStore) UpdateUserAdmin(ctx context.Context, user model.User) error {
	isAdminFlag := 0
	if user.IsAdmin {
		isAdminFlag = 1
	}
	_, err := s.db.ExecContext(ctx, "UPDATE users SET email = ?, is_admin = ? WHERE id = ?", user.Email, isAdminFlag, user.ID)
	return wrapUserUniqueErr(err)
}

func (s *SQLiteRecordStore) GetAdminUsers(ctx context.Context) ([]model.AdminUser, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT u.id, u.email, u.is_admin,
		        (SELECT COUNT(*) FROM quotes q WHERE q.user_id = u.id),
		        (SELECT COUNT(*) FROM clients c WHERE c.user_id = u.id),
		        (SELECT COUNT(*) FROM quote_shares qs WHERE qs.shared_with_user_id = u.id)
		FROM users u
		ORDER BY u.id ASC`)
	if err != nil {
		return nil, fmt.Errorf("error querying admin users: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var users []model.AdminUser
	for rows.Next() {
		var u model.AdminUser
		if err := rows.Scan(&u.ID, &u.Email, &u.IsAdmin, &u.QuoteCount, &u.ClientCount, &u.SharedWithCount); err != nil {
			return nil, fmt.Errorf("error scanning admin user row: %w", err)
		}
		users = append(users, u)
	}
	return users, rows.Err()
}
