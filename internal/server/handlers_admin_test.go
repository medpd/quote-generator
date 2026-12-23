package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/medpd/quote-generator/internal/model"
	storePkg "github.com/medpd/quote-generator/internal/store"
)

func TestAdminHandler_Authenticated(t *testing.T) {
	app, store := newTestServer(t)
	u := seedUser(t, store, "admin1@test.com", "pass", true)
	handler := app.routes()

	req := httptest.NewRequest(http.MethodGet, "/admin/", nil)
	attachSession(req, app, u)

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", w.Code, http.StatusOK)
	}
}

func TestAdminRoutes_NonAdmin_403(t *testing.T) {
	app, store := newTestServer(t)
	ctx := context.Background()

	if err := store.CreateUserAdmin(ctx, "nonadmin@test.com", "pass", false); err != nil {
		t.Fatalf("CreateUserAdmin: %v", err)
	}
	u, _ := store.GetUserByEmail(ctx, "nonadmin@test.com")
	handler := app.routes()

	adminRoutes := []string{
		"/admin/",
		"/admin/users",
		"/admin/quotes",
	}
	for _, route := range adminRoutes {
		t.Run(route, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, route, nil)
			attachSession(req, app, u)

			w := httptest.NewRecorder()
			handler.ServeHTTP(w, req)

			if w.Code != http.StatusForbidden {
				t.Errorf("GET %s: status = %d, want %d", route, w.Code, http.StatusForbidden)
			}
		})
	}
}

func TestAdminRoutes_Unauthenticated_302(t *testing.T) {
	app, _ := newTestServer(t)
	handler := app.routes()

	adminRoutes := []string{
		"/admin/",
		"/admin/users",
		"/admin/quotes",
	}
	for _, route := range adminRoutes {
		t.Run(route, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, route, nil)

			w := httptest.NewRecorder()
			handler.ServeHTTP(w, req)

			if w.Code != http.StatusFound {
				t.Errorf("GET %s: status = %d, want %d (redirect to /login)", route, w.Code, http.StatusFound)
			}
		})
	}
}

func TestAdminUsersHandler(t *testing.T) {
	app, store := newTestServer(t)
	u := seedUser(t, store, "admin2@test.com", "pass", true)
	handler := app.routes()

	req := httptest.NewRequest(http.MethodGet, "/admin/users", nil)
	attachSession(req, app, u)

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", w.Code, http.StatusOK)
	}
}

func TestAdminDeleteUserHandler_Success(t *testing.T) {
	app, store := newTestServer(t)
	admin := seedUser(t, store, "adm_del@test.com", "pass", true)
	target := seedUser(t, store, "target@test.com", "pass", false)
	handler := app.routes()

	req := httptest.NewRequest(http.MethodPost, "/admin/users/delete", strings.NewReader("user_id="+strconv.Itoa(target.ID)))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	attachSession(req, app, admin)

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusSeeOther {
		t.Errorf("status = %d, want redirect", w.Code)
	}

	_, err := store.GetUserByID(context.Background(), target.ID)
	if err == nil {
		t.Error("target user should be deleted")
	}
}

func TestAdminDeleteUserHandler_CannotDeleteSelf(t *testing.T) {
	app, store := newTestServer(t)
	admin := seedUser(t, store, "adm_self@test.com", "pass", true)
	handler := app.routes()

	req := httptest.NewRequest(http.MethodPost, "/admin/users/delete", strings.NewReader("user_id="+strconv.Itoa(admin.ID)))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	attachSession(req, app, admin)

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusSeeOther {
		t.Errorf("status = %d, want redirect", w.Code)
	}

	_, err := store.GetUserByID(context.Background(), admin.ID)
	if err != nil {
		t.Error("admin should not be able to delete themselves")
	}
}

func TestAdminResetPasswordHandler_Success(t *testing.T) {
	app, store := newTestServer(t)
	admin := seedUser(t, store, "adm_rp@test.com", "pass", true)
	target := seedUser(t, store, "rp_target@test.com", "pass", false)
	handler := app.routes()

	req := httptest.NewRequest(http.MethodPost, "/admin/users/reset-password", strings.NewReader("user_id="+strconv.Itoa(target.ID)+"&new_password=newpass123"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	attachSession(req, app, admin)

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusSeeOther {
		t.Errorf("status = %d, want redirect", w.Code)
	}
}

func TestAdminCreateUserHandler_GET(t *testing.T) {
	app, store := newTestServer(t)
	u := seedUser(t, store, "adm_cr@test.com", "pass", true)
	handler := app.routes()

	req := httptest.NewRequest(http.MethodGet, "/admin/users/create", nil)
	attachSession(req, app, u)

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", w.Code, http.StatusOK)
	}
}

func TestAdminCreateUserHandler_POST_Success(t *testing.T) {
	app, store := newTestServer(t)
	admin := seedUser(t, store, "adm_cr2@test.com", "pass", true)
	handler := app.routes()

	req := httptest.NewRequest(http.MethodPost, "/admin/users/create", strings.NewReader("email=newadmin@test.com&password=pass1234&is_admin=on"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	attachSession(req, app, admin)

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusSeeOther {
		t.Errorf("status = %d, want redirect", w.Code)
	}

	u, err := store.GetUserByEmail(context.Background(), "newadmin@test.com")
	if err != nil {
		t.Fatalf("created user should exist: %v", err)
	}
	if !u.IsAdmin {
		t.Error("created user should be admin")
	}
	footer, err := store.GetSetting(context.Background(), "quote_footer", u.ID)
	if err != nil || footer == "" {
		t.Errorf("admin-created user should have default settings seeded, got quote_footer=%q err=%v", footer, err)
	}
}

func TestAdminCreateUserHandler_POST_DuplicateEmail(t *testing.T) {
	app, store := newTestServer(t)
	admin := seedUser(t, store, "adm_dup@test.com", "pass", true)
	seedUser(t, store, "existing_user@test.com", "pass", false)
	handler := app.routes()

	req := httptest.NewRequest(http.MethodPost, "/admin/users/create", strings.NewReader("email=existing_user@test.com&password=pass1234"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	attachSession(req, app, admin)

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusSeeOther)
	}
	loc, err := url.Parse(w.Header().Get("Location"))
	if err != nil {
		t.Fatalf("parse Location: %v", err)
	}
	if loc.Path != "/admin/users/create" {
		t.Errorf("redirect path = %q, want /admin/users/create", loc.Path)
	}
	wantErr := app.bundle().Localizer(app.fallbackLang(), app.loc).T("auth.error_email_exists")
	if got := loc.Query().Get("error"); got != wantErr {
		t.Errorf("error query = %q, want %q", got, wantErr)
	}
}

func TestAdminCreateUserHandler_GET_ShowsErrorQuery(t *testing.T) {
	app, store := newTestServer(t)
	u := seedUser(t, store, "adm_cr_err@test.com", "pass", true)
	handler := app.routes()

	req := httptest.NewRequest(http.MethodGet, "/admin/users/create?error=Email+already+exists", nil)
	attachSession(req, app, u)

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
	}
	if !strings.Contains(w.Body.String(), "Email already exists") {
		t.Error("GET /admin/users/create should render error query parameter")
	}
}

func TestAdminAllQuotesHandler(t *testing.T) {
	app, store := newTestServer(t)
	admin := seedUser(t, store, "adm_q@test.com", "pass", true)
	handler := app.routes()

	if _, err := store.CreateQuoteTx(context.Background(), storePkg.QuoteSaveInput{
		UserID:      admin.ID,
		Name:        "Admin Quote",
		VATRate:     model.DefaultVATRate,
		TotalValue:  100,
		TotalVAT:    123,
		TotalMarkup: 0,
	}); err != nil {
		t.Fatalf("CreateQuoteTx: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/admin/quotes", nil)
	attachSession(req, app, admin)

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", w.Code, http.StatusOK)
	}
}

func TestAdminImportQuoteHandler_Success(t *testing.T) {
	app, store := newTestServer(t)
	admin := seedUser(t, store, "adm_imp@test.com", "pass", true)
	other := seedUser(t, store, "other@test.com", "pass", false)
	handler := app.routes()

	items := []model.DBRecord{{Name: "Imported", Value: "100", Quantity: 1, Markup: "0"}}
	qid := seedQuote(t, store, other.ID, "Original Quote", items)

	req := httptest.NewRequest(http.MethodPost, "/admin/quotes/import", strings.NewReader("quote_id="+strconv.Itoa(int(qid))))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	attachSession(req, app, admin)

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusSeeOther {
		t.Errorf("status = %d, want redirect", w.Code)
	}

	adminQuotes, _ := store.GetAllQuotes(context.Background(), admin.ID)
	found := false
	for _, q := range adminQuotes {
		if q.Name == "Original Quote" {
			found = true
		}
	}
	if !found {
		t.Error("admin should have imported copy of the quote")
	}
}

func TestAdminToggleAdminHandler_Success(t *testing.T) {
	app, store := newTestServer(t)
	admin := seedUser(t, store, "adm_ta@test.com", "pass", true)
	target := seedUser(t, store, "ta_target@test.com", "pass", false)
	handler := app.routes()

	req := httptest.NewRequest(http.MethodPost, "/admin/users/toggle-admin", strings.NewReader("user_id="+strconv.Itoa(target.ID)))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	attachSession(req, app, admin)

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusSeeOther {
		t.Errorf("status = %d, want redirect", w.Code)
	}

	u, _ := store.GetUserByID(context.Background(), target.ID)
	if !u.IsAdmin {
		t.Error("target should now be admin after toggle")
	}
}

func TestAdminToggleAdminHandler_CannotToggleSelf(t *testing.T) {
	app, store := newTestServer(t)
	admin := seedUser(t, store, "adm_ta2@test.com", "pass", true)
	handler := app.routes()

	req := httptest.NewRequest(http.MethodPost, "/admin/users/toggle-admin", strings.NewReader("user_id="+strconv.Itoa(admin.ID)))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	attachSession(req, app, admin)

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusSeeOther {
		t.Errorf("status = %d, want redirect", w.Code)
	}
}

func TestAdminToggleRegistrationHandler(t *testing.T) {
	app, store := newTestServer(t)
	admin := seedUser(t, store, "adm_tr@test.com", "pass", true)
	handler := app.routes()

	// Close registration
	req := httptest.NewRequest(http.MethodPost, "/admin/users/toggle-registration", nil)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	attachSession(req, app, admin)

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusSeeOther {
		t.Errorf("status = %d, want redirect", w.Code)
	}

	open, _ := store.IsRegistrationOpen(context.Background())
	if open {
		t.Error("registration should be closed")
	}
}

func TestAdminHandler_UnknownPathReturns404(t *testing.T) {
	app, store := newTestServer(t)
	u := seedUser(t, store, "admin404@test.com", "pass", true)
	handler := app.routes()

	req := httptest.NewRequest(http.MethodGet, "/admin/does-not-exist", nil)
	attachSession(req, app, u)

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("status = %d, want %d", w.Code, http.StatusNotFound)
	}
}
