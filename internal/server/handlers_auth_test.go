package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"
)

func TestLoginHandler_GET(t *testing.T) {
	app, _ := newTestServer(t)
	req := httptest.NewRequest(http.MethodGet, "/login", nil)
	w := httptest.NewRecorder()
	app.loginHandler(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", w.Code, http.StatusOK)
	}
	if !strings.Contains(w.Body.String(), "login") {
		t.Error("login page should contain 'login' text")
	}
}

func TestLoginHandler_POST_Valid(t *testing.T) {
	app, store := newTestServer(t)
	seedUser(t, store, "login@test.com", "secret123", false)

	form := strings.NewReader("email=login@test.com&password=secret123")
	req := httptest.NewRequest(http.MethodPost, "/login", form)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	app.loginHandler(w, req)

	if w.Code != http.StatusFound {
		t.Errorf("status = %d, want %d", w.Code, http.StatusFound)
	}
	if loc := w.Header().Get("Location"); loc != "/" {
		t.Errorf("Location = %q, want /", loc)
	}
	cookies := w.Result().Cookies()
	hasSession := false
	for _, c := range cookies {
		if c.Name == sessionName {
			hasSession = true
		}
	}
	if !hasSession {
		t.Error("expected session cookie to be set")
	}
}

func TestLoginHandler_POST_InvalidEmail(t *testing.T) {
	app, store := newTestServer(t)
	seedUser(t, store, "exists@test.com", "pass", false)

	form := strings.NewReader("email=nonexistent@test.com&password=wrong")
	req := httptest.NewRequest(http.MethodPost, "/login", form)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	app.loginHandler(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("status = %d, want %d (should re-render form with error)", w.Code, http.StatusOK)
	}
	if !strings.Contains(w.Body.String(), "Nieprawidłowy adres e-mail lub hasło") {
		t.Error("expected Polish invalid credentials error message")
	}
}

func TestLoginHandler_POST_WrongPassword(t *testing.T) {
	app, store := newTestServer(t)
	seedUser(t, store, "pwtest@test.com", "correct", false)

	form := strings.NewReader("email=pwtest@test.com&password=wrong")
	req := httptest.NewRequest(http.MethodPost, "/login", form)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	app.loginHandler(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", w.Code, http.StatusOK)
	}
	if !strings.Contains(w.Body.String(), "Nieprawidłowy adres e-mail lub hasło") {
		t.Error("expected Polish invalid credentials error message")
	}
}

func TestSignupHandler_GET(t *testing.T) {
	app, _ := newTestServer(t)
	req := httptest.NewRequest(http.MethodGet, "/signup", nil)
	w := httptest.NewRecorder()
	app.signupHandler(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", w.Code, http.StatusOK)
	}
}

func TestSignupHandler_POST_Success(t *testing.T) {
	app, store := newTestServer(t)
	// Need a first user so CreateUser doesn't auto-admin
	if err := store.CreateUserAdmin(context.Background(), "existing@test.com", "pass", true); err != nil {
		t.Fatalf("CreateUserAdmin: %v", err)
	}

	form := strings.NewReader("email=newuser@test.com&password=pass1234")
	req := httptest.NewRequest(http.MethodPost, "/signup", form)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	app.signupHandler(w, req)

	if w.Code != http.StatusFound {
		t.Errorf("status = %d, want %d", w.Code, http.StatusFound)
	}
	if loc := w.Header().Get("Location"); loc != "/login" {
		t.Errorf("Location = %q, want /login", loc)
	}

	u, err := store.GetUserByEmail(context.Background(), "newuser@test.com")
	if err != nil {
		t.Fatalf("user should exist after signup: %v", err)
	}
	if u.IsAdmin {
		t.Error("regular signup user should not be admin")
	}
}

func TestSignupHandler_POST_DuplicateEmail(t *testing.T) {
	app, store := newTestServer(t)
	seedUser(t, store, "dup@test.com", "pass", false)

	form := strings.NewReader("email=dup@test.com&password=pass1234")
	req := httptest.NewRequest(http.MethodPost, "/signup", form)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	app.signupHandler(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", w.Code, http.StatusOK)
	}
	if !strings.Contains(w.Body.String(), "już istnieje") {
		t.Error("expected Polish duplicate email error")
	}
}

func TestSignupHandler_POST_EmptyFields(t *testing.T) {
	app, _ := newTestServer(t)

	form := strings.NewReader("email=&password=")
	req := httptest.NewRequest(http.MethodPost, "/signup", form)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	app.signupHandler(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", w.Code, http.StatusOK)
	}
	if !strings.Contains(w.Body.String(), "wymagane") {
		t.Error("expected Polish required fields error message")
	}
}

func TestSignupHandler_RegistrationClosed(t *testing.T) {
	app, store := newTestServer(t)
	ctx := context.Background()

	if err := store.SetRegistrationOpen(ctx, false); err != nil {
		t.Fatalf("SetRegistrationOpen: %v", err)
	}

	form := strings.NewReader("email=closed@test.com&password=pass1234")
	req := httptest.NewRequest(http.MethodPost, "/signup", form)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	app.signupHandler(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", w.Code, http.StatusOK)
	}
	if !strings.Contains(w.Body.String(), "wyłączona") {
		t.Error("expected Polish registration closed error")
	}
}

func TestLogoutHandler(t *testing.T) {
	app, _ := newTestServer(t)

	t.Run("GET redirects without clearing session", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/logout", nil)
		w := httptest.NewRecorder()
		app.logoutHandler(w, req)

		if w.Code != http.StatusSeeOther {
			t.Errorf("status = %d, want %d", w.Code, http.StatusSeeOther)
		}
	})

	t.Run("POST logs out and redirects to login", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/logout", nil)
		w := httptest.NewRecorder()
		app.logoutHandler(w, req)

		if w.Code != http.StatusFound {
			t.Errorf("status = %d, want %d", w.Code, http.StatusFound)
		}
		if loc := w.Header().Get("Location"); loc != "/login" {
			t.Errorf("Location = %q, want /login", loc)
		}
	})
}

func TestLoginHandler_CookieDoesNotExposePasswordHash(t *testing.T) {
	app, store := newTestServer(t)
	u := seedUser(t, store, "cookie@test.com", "secret123", false)

	form := strings.NewReader("email=COOKIE@TEST.COM&password=secret123")
	req := httptest.NewRequest(http.MethodPost, "/login", form)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	app.loginHandler(w, req)

	if w.Code != http.StatusFound {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusFound)
	}

	req2 := httptest.NewRequest(http.MethodGet, "/", nil)
	for _, c := range w.Result().Cookies() {
		req2.AddCookie(c)
	}
	sess, err := app.sessions.Get(req2, sessionName)
	if err != nil {
		t.Fatalf("decode session: %v", err)
	}
	if _, exists := sess.Values["user"]; exists {
		t.Error("session cookie must not store full User struct with PasswordHash")
	}
	if gotID, ok := sess.Values["user_id"].(int); !ok || gotID != u.ID {
		t.Errorf("session user_id = %v, want %d", sess.Values["user_id"], u.ID)
	}
}

func TestSignupHandler_ShortPasswordRejected(t *testing.T) {
	app, _ := newTestServer(t)

	form := strings.NewReader("email=short@test.com&password=123")
	req := httptest.NewRequest(http.MethodPost, "/signup", form)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	app.signupHandler(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", w.Code, http.StatusOK)
	}
	if !strings.Contains(w.Body.String(), "co najmniej 8 znaków") {
		t.Error("expected Polish password length error")
	}
}

func TestDummyPasswordHash_UsesDefaultCost(t *testing.T) {
	hash := dummyPasswordHash()
	cost, err := bcrypt.Cost(hash)
	if err != nil {
		t.Fatalf("bcrypt.Cost: %v", err)
	}
	if cost != bcrypt.DefaultCost {
		t.Errorf("dummy hash cost = %d, want %d", cost, bcrypt.DefaultCost)
	}
	if err := bcrypt.CompareHashAndPassword(hash, []byte("wrong")); err == nil {
		t.Error("expected dummy hash comparison with arbitrary password to fail")
	}
}
