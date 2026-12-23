package server

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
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
	req.AddCookie(&http.Cookie{Name: sessionName, Value: "garbage"})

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
	attachSession(req, app, u)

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

func TestLimitRequestBody(t *testing.T) {
	routeLimits := map[string]int64{
		"/upload": 32,
	}
	mw := limitRequestBody(10, routeLimits)

	readHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, err := io.ReadAll(r.Body)
		if err != nil {
			var maxErr *http.MaxBytesError
			if errors.As(err, &maxErr) {
				http.Error(w, "too large", http.StatusRequestEntityTooLarge)
				return
			}
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusOK)
	})
	h := mw(readHandler)

	t.Run("rejects default route exceeding Content-Length", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/form", strings.NewReader("0123456789a"))
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != http.StatusRequestEntityTooLarge {
			t.Errorf("status = %d, want %d", w.Code, http.StatusRequestEntityTooLarge)
		}
	})

	t.Run("enforces MaxBytesError when Content-Length is unknown", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/form", io.NopCloser(strings.NewReader("0123456789a")))
		req.ContentLength = -1
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != http.StatusRequestEntityTooLarge {
			t.Errorf("status = %d, want %d", w.Code, http.StatusRequestEntityTooLarge)
		}
	})

	t.Run("allows override route up to override limit", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/upload", strings.NewReader(strings.Repeat("x", 24)))
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Errorf("status = %d, want 200", w.Code)
		}
	})

	t.Run("caps override route above override limit via handler MaxBytesError", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/upload", strings.NewReader(strings.Repeat("x", 40)))
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != http.StatusRequestEntityTooLarge {
			t.Errorf("status = %d, want %d", w.Code, http.StatusRequestEntityTooLarge)
		}
	})

	t.Run("does not short-circuit override route before handler runs", func(t *testing.T) {
		called := false
		jsonHandler := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			called = true
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "custom"})
		}))
		req := httptest.NewRequest(http.MethodPost, "/upload", strings.NewReader(strings.Repeat("x", 40)))
		w := httptest.NewRecorder()
		jsonHandler.ServeHTTP(w, req)
		if !called {
			t.Error("expected override route handler to be called so it can return localized JSON")
		}
		if w.Code != http.StatusBadRequest {
			t.Errorf("status = %d, want 400", w.Code)
		}
	})
}

func TestRequestIDMiddleware(t *testing.T) {
	var gotCtxID string
	h := requestIDMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotCtxID = requestIDFromContext(r.Context())
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)

	headerID := w.Header().Get("X-Request-ID")
	if len(headerID) != 32 {
		t.Fatalf("X-Request-ID len = %d (%q), want 32", len(headerID), headerID)
	}
	if _, err := hex.DecodeString(headerID); err != nil {
		t.Fatalf("X-Request-ID %q is not valid hex: %v", headerID, err)
	}
	if gotCtxID != headerID {
		t.Errorf("context request_id = %q, want header %q", gotCtxID, headerID)
	}
}

func TestRecoverPanic(t *testing.T) {
	t.Run("recovers panic and logs structured fields", func(t *testing.T) {
		var buf bytes.Buffer
		logger := wrapLoggerWithRequestID(slog.New(slog.NewJSONHandler(&buf, nil)))
		app := &Application{logger: logger}

		panicHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			panic("boom")
		})
		h := requestIDMiddleware(app.accessLog(app.recoverPanic(panicHandler)))

		req := httptest.NewRequest(http.MethodGet, "/explode", nil)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)

		if w.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want 500", w.Code)
		}
		out := buf.String()
		reqID := w.Header().Get("X-Request-ID")
		for _, want := range []string{`"HTTP handler panic"`, `"boom"`, `"stack"`, reqID} {
			if !strings.Contains(out, want) {
				t.Errorf("log output missing %q: %s", want, out)
			}
		}
	})

	t.Run("re-panics http.ErrAbortHandler", func(t *testing.T) {
		app := &Application{}
		abortHandler := app.recoverPanic(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			panic(http.ErrAbortHandler)
		}))

		defer func() {
			rec := recover()
			if rec != http.ErrAbortHandler {
				t.Fatalf("recovered = %v, want http.ErrAbortHandler", rec)
			}
		}()

		req := httptest.NewRequest(http.MethodGet, "/abort", nil)
		abortHandler.ServeHTTP(httptest.NewRecorder(), req)
	})
}

func TestAccessLog(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelInfo}))
	app := &Application{logger: logger}

	okHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("hello"))
	})
	errHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "fail", http.StatusInternalServerError)
	})

	t.Run("logs method path status bytes request_id and omits query string", func(t *testing.T) {
		buf.Reset()
		h := requestIDMiddleware(app.accessLog(okHandler))
		req := httptest.NewRequest(http.MethodGet, "/quotes?secret=should-not-log", nil)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)

		out := buf.String()
		reqID := w.Header().Get("X-Request-ID")
		for _, want := range []string{`"GET"`, `"/quotes"`, `"status":200`, `"bytes":5`, reqID} {
			if !strings.Contains(out, want) {
				t.Errorf("log missing %q: %s", want, out)
			}
		}
		if strings.Contains(out, "should-not-log") {
			t.Errorf("access log leaked query string: %s", out)
		}
	})

	t.Run("logs /health 200 at debug level", func(t *testing.T) {
		buf.Reset()
		h := requestIDMiddleware(app.accessLog(okHandler))
		req := httptest.NewRequest(http.MethodGet, "/health", nil)
		h.ServeHTTP(httptest.NewRecorder(), req)
		if buf.Len() != 0 {
			t.Errorf("expected no Info log for /health 200, got: %s", buf.String())
		}

		var dbgBuf bytes.Buffer
		dbgApp := &Application{logger: slog.New(slog.NewJSONHandler(&dbgBuf, &slog.HandlerOptions{Level: slog.LevelDebug}))}
		requestIDMiddleware(dbgApp.accessLog(okHandler)).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/health", nil))
		if !strings.Contains(dbgBuf.String(), `"level":"DEBUG"`) {
			t.Errorf("expected Debug log for /health 200, got: %s", dbgBuf.String())
		}
	})

	t.Run("logs 500 at error level", func(t *testing.T) {
		buf.Reset()
		h := requestIDMiddleware(app.accessLog(errHandler))
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/boom", nil))
		if !strings.Contains(buf.String(), `"level":"ERROR"`) {
			t.Errorf("expected Error log for 500, got: %s", buf.String())
		}
	})
}

func TestRequestIDLogHandler(t *testing.T) {
	var buf bytes.Buffer
	logger := wrapLoggerWithRequestID(slog.New(slog.NewJSONHandler(&buf, nil)))
	ctx := context.WithValue(context.Background(), requestIDContextKey, "abc123")

	logger.InfoContext(ctx, "auto attached")
	if count := strings.Count(buf.String(), `"request_id"`); count != 1 {
		t.Errorf("expected 1 request_id field, got %d: %s", count, buf.String())
	}
	if !strings.Contains(buf.String(), `"request_id":"abc123"`) {
		t.Errorf("missing expected request_id value: %s", buf.String())
	}

	buf.Reset()
	logger.InfoContext(ctx, "explicit id", slog.String("request_id", "override"))
	if count := strings.Count(buf.String(), `"request_id"`); count != 1 {
		t.Errorf("expected no duplicate request_id field, got %d: %s", count, buf.String())
	}
	if !strings.Contains(buf.String(), `"request_id":"override"`) {
		t.Errorf("expected explicit request_id to be preserved: %s", buf.String())
	}
}
