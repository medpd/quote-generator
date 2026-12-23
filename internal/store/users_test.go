package store

import (
	"context"
	"errors"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"github.com/medpd/quote-generator/internal/model"
)

func TestCreateUserAndGetByEmail(t *testing.T) {
	store := newTestDB(t)
	ctx := context.Background()

	u := seedUser(t, store, "alice@test.com", "pass123", false)

	got, err := store.GetUserByEmail(ctx, "alice@test.com")
	if err != nil {
		t.Fatalf("GetUserByEmail: %v", err)
	}
	if got.Email != "alice@test.com" {
		t.Errorf("email = %q, want alice@test.com", got.Email)
	}
	if got.ID != u.ID {
		t.Errorf("ID = %d, want %d", got.ID, u.ID)
	}
}

func TestCreateUserFirstIsAdmin(t *testing.T) {
	store := newTestDB(t)
	ctx := context.Background()

	err := store.CreateUser(ctx, "first@test.com", "pass")
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}

	u, err := store.GetUserByEmail(ctx, "first@test.com")
	if err != nil {
		t.Fatal(err)
	}
	if !u.IsAdmin {
		t.Error("first user should be admin")
	}

	// Second user should not be admin
	err = store.CreateUser(ctx, "second@test.com", "pass")
	if err != nil {
		t.Fatal(err)
	}
	u2, err := store.GetUserByEmail(ctx, "second@test.com")
	if err != nil {
		t.Fatal(err)
	}
	if u2.IsAdmin {
		t.Error("second user should not be admin")
	}
}

func TestCreateUserDuplicateEmail(t *testing.T) {
	store := newTestDB(t)
	ctx := context.Background()

	if err := store.CreateUser(ctx, "dup@test.com", "pass1"); err != nil {
		t.Fatal(err)
	}
	err := store.CreateUser(ctx, "dup@test.com", "pass2")
	if !errors.Is(err, ErrEmailExists) {
		t.Errorf("CreateUser duplicate err = %v, want ErrEmailExists", err)
	}

	err = store.CreateUserAdmin(ctx, "dup@test.com", "pass3", false)
	if !errors.Is(err, ErrEmailExists) {
		t.Errorf("CreateUserAdmin duplicate err = %v, want ErrEmailExists", err)
	}
}

func TestGetUserByID(t *testing.T) {
	store := newTestDB(t)
	ctx := context.Background()

	u := seedUser(t, store, "bob@test.com", "pass", false)

	got, err := store.GetUserByID(ctx, u.ID)
	if err != nil {
		t.Fatalf("GetUserByID: %v", err)
	}
	if got.Email != "bob@test.com" {
		t.Errorf("email = %q, want bob@test.com", got.Email)
	}
}

func TestGetUserByID_NotFound(t *testing.T) {
	store := newTestDB(t)
	ctx := context.Background()

	_, err := store.GetUserByID(ctx, 9999)
	if err == nil {
		t.Error("expected error for nonexistent user")
	}
}

func TestChangePassword(t *testing.T) {
	store := newTestDB(t)
	ctx := context.Background()

	u := seedUser(t, store, "pw@test.com", "oldpass", false)

	err := store.ChangePassword(ctx, u.ID, "oldpass", "newpass")
	if err != nil {
		t.Fatalf("ChangePassword: %v", err)
	}

	// Old password should fail
	user, _ := store.GetUserByID(ctx, u.ID)
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte("oldpass")); err == nil {
		t.Error("old password should no longer work")
	}
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte("newpass")); err != nil {
		t.Error("new password should work")
	}
}

func TestChangePasswordWrongCurrent(t *testing.T) {
	store := newTestDB(t)
	ctx := context.Background()

	u := seedUser(t, store, "pw2@test.com", "correct", false)

	err := store.ChangePassword(ctx, u.ID, "wrong", "newpass")
	if err == nil {
		t.Error("expected error for wrong current password")
	}
}

func TestGetAllUsers(t *testing.T) {
	store := newTestDB(t)
	ctx := context.Background()

	seedUser(t, store, "a@test.com", "pass", false)
	seedUser(t, store, "b@test.com", "pass", false)

	users, err := store.GetAllUsers(ctx)
	if err != nil {
		t.Fatalf("GetAllUsers: %v", err)
	}
	if len(users) < 2 {
		t.Errorf("expected >=2 users, got %d", len(users))
	}
}

func TestDeleteUser(t *testing.T) {
	store := newTestDB(t)
	ctx := context.Background()

	u := seedUser(t, store, "del@test.com", "pass", false)

	if err := store.DeleteUser(ctx, u.ID); err != nil {
		t.Fatalf("DeleteUser: %v", err)
	}

	_, err := store.GetUserByID(ctx, u.ID)
	if err == nil {
		t.Error("expected error for deleted user")
	}
}

func TestSetUserPassword(t *testing.T) {
	store := newTestDB(t)
	ctx := context.Background()

	u := seedUser(t, store, "setpw@test.com", "old", false)

	if err := store.SetUserPassword(ctx, u.ID, "brandnew"); err != nil {
		t.Fatalf("SetUserPassword: %v", err)
	}

	user, _ := store.GetUserByID(ctx, u.ID)
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte("brandnew")); err != nil {
		t.Error("SetUserPassword should allow login with new password")
	}
}

func TestCreateUserAdmin(t *testing.T) {
	store := newTestDB(t)
	ctx := context.Background()

	if err := store.CreateUserAdmin(ctx, "adm@test.com", "pass", true); err != nil {
		t.Fatalf("CreateUserAdmin: %v", err)
	}
	u, _ := store.GetUserByEmail(ctx, "adm@test.com")
	if !u.IsAdmin {
		t.Error("CreateUserAdmin with isAdmin=true should set admin flag")
	}

	if err := store.CreateUserAdmin(ctx, "nonadm@test.com", "pass", false); err != nil {
		t.Fatal(err)
	}
	u2, _ := store.GetUserByEmail(ctx, "nonadm@test.com")
	if u2.IsAdmin {
		t.Error("CreateUserAdmin with isAdmin=false should not set admin flag")
	}
}

func TestUpdateUserAdmin(t *testing.T) {
	store := newTestDB(t)
	ctx := context.Background()

	u := seedUser(t, store, "upd@test.com", "pass", false)

	u.IsAdmin = true
	if err := store.UpdateUserAdmin(ctx, *u); err != nil {
		t.Fatalf("UpdateUserAdmin: %v", err)
	}

	got, _ := store.GetUserByID(ctx, u.ID)
	if !got.IsAdmin {
		t.Error("UpdateUserAdmin should set admin flag")
	}
}

func TestUsersIsolation(t *testing.T) {
	store := newTestDB(t)
	ctx := context.Background()

	u1 := seedUser(t, store, "user1@test.com", "pass", false)
	u2 := seedUser(t, store, "user2@test.com", "pass", false)

	seedRecord(t, store, u1.ID, "Private Item", "100", 1, "0")

	records, err := store.GetAll(ctx, u2.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 0 {
		t.Errorf("user2 should not see user1's records, got %d", len(records))
	}
}

func TestGetAdminUsers(t *testing.T) {
	store := newTestDB(t)
	ctx := context.Background()

	admin := seedUser(t, store, "au_admin@test.com", "pass", true)
	member := seedUser(t, store, "au_member@test.com", "pass", false)

	qid := int(seedQuote(t, store, member.ID, "Member Quote", nil))
	if _, err := store.ShareQuote(ctx, qid, member.ID, admin.ID, model.SharePermissionView); err != nil {
		t.Fatalf("ShareQuote: %v", err)
	}
	if _, err := store.CreateClient(ctx, member.ID, model.Client{CompanyName: "Client One"}); err != nil {
		t.Fatalf("CreateClient: %v", err)
	}

	users, err := store.GetAdminUsers(ctx)
	if err != nil {
		t.Fatalf("GetAdminUsers: %v", err)
	}
	if len(users) != 2 {
		t.Fatalf("expected 2 users, got %d", len(users))
	}
	for _, u := range users {
		if u.ID == member.ID {
			if u.QuoteCount != 1 || u.ClientCount != 1 || u.SharedWithCount != 0 {
				t.Errorf("member counts mismatch: %+v", u)
			}
		}
		if u.ID == admin.ID {
			if !u.IsAdmin || u.QuoteCount != 0 || u.SharedWithCount != 1 {
				t.Errorf("admin counts mismatch: %+v", u)
			}
		}
	}
}
