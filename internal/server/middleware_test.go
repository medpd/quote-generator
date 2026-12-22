package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/medpd/quote-generator/internal/model"
)

func TestRequireLogin_Unauthenticated(t *testing.T) {
	app, _ := newTestServer(t)

	called := false
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
	})

	handler := app.requireLogin(inner)
	req := httptest.NewRequest(http.MethodGet, "/protected", nil)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if called {
		t.Error("inner handler should not be called for unauthenticated request")
	}
	if w.Code != http.StatusFound {
		t.Errorf("status = %d, want %d", w.Code, http.StatusFound)
	}
	if loc := w.Header().Get("Location"); loc != "/login" {
		t.Errorf("Location = %q, want /login", loc)
	}
}

func TestRequireLogin_Authenticated(t *testing.T) {
	app, store := newTestServer(t)
	u := seedUser(t, store, "auth@test.com", "pass", false)

	req := httptest.NewRequest(http.MethodGet, "/protected", nil)
	attachSession(req, app, u)

	var gotUser *model.User
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUser = currentUser(r)
		w.WriteHeader(http.StatusOK)
	})

	handler := app.requireLogin(inner)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", w.Code, http.StatusOK)
	}
	if gotUser == nil || gotUser.ID != u.ID {
		t.Errorf("user in context = %v, want user with ID %d", gotUser, u.ID)
	}
}

func TestRequireLogin_InvalidSession(t *testing.T) {
	app, _ := newTestServer(t)

	req := httptest.NewRequest(http.MethodGet, "/protected", nil)
	// Add a garbage session cookie
	req.AddCookie(&http.Cookie{Name: "session-name", Value: "garbage"})

	called := false
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
	})

	handler := app.requireLogin(inner)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if called {
		t.Error("inner handler should not be called for invalid session")
	}
	if w.Code != http.StatusFound {
		t.Errorf("status = %d, want %d (redirect to /login)", w.Code, http.StatusFound)
	}
}

func TestRequireAdmin_NonAdmin(t *testing.T) {
	app, store := newTestServer(t)
	ctx := context.Background()
	// CreateUser auto-grants admin to the first user, so use CreateUserAdmin with isAdmin=false
	err := store.CreateUserAdmin(ctx, "nonadmin@test.com", "pass", false)
	if err != nil {
		t.Fatal(err)
	}
	u, err := store.GetUserByEmail(ctx, "nonadmin@test.com")
	if err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodGet, "/admin/page", nil)
	w := httptest.NewRecorder()
	session, _ := app.sessions.Get(req, "session-name")
	session.Values["user"] = u
	if err := session.Save(req, w); err != nil {
		t.Fatalf("session.Save: %v", err)
	}
	for _, c := range w.Result().Cookies() {
		req.AddCookie(c)
	}

	called := false
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
	})

	handler := app.requireLogin(app.requireAdmin(inner))
	w2 := httptest.NewRecorder()
	handler.ServeHTTP(w2, req)

	if called {
		t.Error("inner handler should not be called for non-admin")
	}
	if w2.Code != http.StatusForbidden {
		t.Errorf("status = %d, want %d", w2.Code, http.StatusForbidden)
	}
}

func TestRequireAdmin_Admin(t *testing.T) {
	app, store := newTestServer(t)
	u := seedUser(t, store, "admin@test.com", "pass", true)

	req := httptest.NewRequest(http.MethodGet, "/admin/page", nil)
	attachSession(req, app, u)

	called := false
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	})

	handler := app.requireLogin(app.requireAdmin(inner))
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if !called {
		t.Error("inner handler should be called for admin")
	}
	if w.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", w.Code, http.StatusOK)
	}
}

func TestRequireAdmin_NoUser(t *testing.T) {
	app, _ := newTestServer(t)

	req := httptest.NewRequest(http.MethodGet, "/admin/page", nil)

	called := false
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
	})

	// requireAdmin without requireLogin first — no user in context
	handler := app.requireAdmin(inner)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if called {
		t.Error("inner handler should not be called without user in context")
	}
	if w.Code != http.StatusForbidden {
		t.Errorf("status = %d, want %d", w.Code, http.StatusForbidden)
	}
}

func TestRequireSameOrigin(t *testing.T) {
	okHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	h := requireSameOrigin(okHandler)

	t.Run("blocks cross-site Sec-Fetch-Site POST", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "http://example.com/add", nil)
		req.Header.Set("Sec-Fetch-Site", "cross-site")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != http.StatusForbidden {
			t.Errorf("status = %d, want 403", w.Code)
		}
	})

	t.Run("allows same-origin Sec-Fetch-Site POST", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "http://example.com/add", nil)
		req.Header.Set("Sec-Fetch-Site", "same-origin")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Errorf("status = %d, want 200", w.Code)
		}
	})

	t.Run("blocks mismatched Origin POST", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "http://example.com/add", nil)
		req.Header.Set("Origin", "https://evil.test")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != http.StatusForbidden {
			t.Errorf("status = %d, want 403", w.Code)
		}
	})

	t.Run("allows GET even with cross-site header", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "http://example.com/", nil)
		req.Header.Set("Sec-Fetch-Site", "cross-site")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Errorf("status = %d, want 200", w.Code)
		}
	})
}

func TestSecurityHeaders(t *testing.T) {
	okHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	h := securityHeaders(okHandler)

	req := httptest.NewRequest(http.MethodGet, "http://example.com/", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)

	want := map[string]string{
		"X-Content-Type-Options": "nosniff",
		"X-Frame-Options":        "DENY",
		"Referrer-Policy":        "strict-origin-when-cross-origin",
	}
	for k, v := range want {
		if got := w.Header().Get(k); got != v {
			t.Errorf("header %s = %q, want %q", k, got, v)
		}
	}
}

func TestAuthRateLimiter(t *testing.T) {
	app, _ := newTestServer(t)
	app.authLimiter = newAuthRateLimiter(2, time.Minute)
	h := app.rateLimitAuthPost(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	for i := 1; i <= 2; i++ {
		req := httptest.NewRequest(http.MethodPost, "/login", nil)
		req.RemoteAddr = "192.0.2.10:12345"
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("attempt %d status = %d, want 200", i, w.Code)
		}
	}

	// Third POST from same IP is blocked
	req := httptest.NewRequest(http.MethodPost, "/login", nil)
	req.RemoteAddr = "192.0.2.10:54321"
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != http.StatusTooManyRequests {
		t.Errorf("3rd attempt status = %d, want 429", w.Code)
	}

	// GET requests are not rate-limited
	getReq := httptest.NewRequest(http.MethodGet, "/login", nil)
	getReq.RemoteAddr = "192.0.2.10:54321"
	getW := httptest.NewRecorder()
	h.ServeHTTP(getW, getReq)
	if getW.Code != http.StatusOK {
		t.Errorf("GET status = %d, want 200", getW.Code)
	}
}
