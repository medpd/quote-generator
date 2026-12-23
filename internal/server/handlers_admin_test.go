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

func TestAdminQuoteMutationRoutes_Authz(t *testing.T) {
	app, store := newTestServer(t)
	ctx := context.Background()
	if err := store.CreateUserAdmin(ctx, "member_authz@test.com", "pass", false); err != nil {
		t.Fatalf("CreateUserAdmin: %v", err)
	}
	member, err := store.GetUserByEmail(ctx, "member_authz@test.com")
	if err != nil {
		t.Fatalf("GetUserByEmail: %v", err)
	}
	handler := app.routes()

	routes := []string{
		"/admin/quotes/transfer",
		"/admin/quotes/copy",
		"/admin/quotes/delete",
	}
	for _, route := range routes {
		t.Run("unauthenticated_"+route, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, route, strings.NewReader("quote_id=1&target_user_id=1"))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, req)
			if w.Code != http.StatusFound {
				t.Errorf("POST %s unauthenticated: status = %d, want %d", route, w.Code, http.StatusFound)
			}
		})
		t.Run("nonadmin_"+route, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, route, strings.NewReader("quote_id=1&target_user_id=1"))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			attachSession(req, app, member)
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, req)
			if w.Code != http.StatusForbidden {
				t.Errorf("POST %s nonadmin: status = %d, want %d", route, w.Code, http.StatusForbidden)
			}
		})
	}
}

func TestAdminTransferQuoteHandler_ToSelf(t *testing.T) {
	app, store := newTestServer(t)
	admin := seedUser(t, store, "adm_take@test.com", "pass", true)
	other := seedUser(t, store, "other_take@test.com", "pass", false)
	handler := app.routes()

	qid := int(seedQuote(t, store, other.ID, "Taken Quote", []model.DBRecord{{Name: "Item", Value: "100", Quantity: 1, Markup: "0"}}))

	form := url.Values{
		"quote_id":       {strconv.Itoa(qid)},
		"target_user_id": {strconv.Itoa(admin.ID)},
		"return_to":      {"/admin/quotes?owner=others"},
	}
	req := httptest.NewRequest(http.MethodPost, "/admin/quotes/transfer", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	attachSession(req, app, admin)

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusSeeOther)
	}
	loc, _ := url.Parse(w.Header().Get("Location"))
	if loc.Path != "/admin/quotes" || loc.Query().Get("owner") != "others" || loc.Query().Get("message") == "" {
		t.Errorf("unexpected Location: %s", w.Header().Get("Location"))
	}

	if _, err := store.GetOwnedQuote(context.Background(), qid, admin.ID); err != nil {
		t.Fatalf("admin should now own quote %d: %v", qid, err)
	}
}

func TestAdminTransferQuoteHandler_BetweenUsers(t *testing.T) {
	app, store := newTestServer(t)
	ctx := context.Background()
	admin := seedUser(t, store, "adm_bt@test.com", "pass", true)
	userA := seedUser(t, store, "usera_bt@test.com", "pass", false)
	userB := seedUser(t, store, "userb_bt@test.com", "pass", false)
	userC := seedUser(t, store, "userc_bt@test.com", "pass", false)
	handler := app.routes()

	qid := int(seedQuote(t, store, userA.ID, "Handover Quote", nil))
	if _, err := store.ShareQuote(ctx, qid, userA.ID, userC.ID, model.SharePermissionView); err != nil {
		t.Fatalf("ShareQuote: %v", err)
	}

	// Keep existing shares when clear_shares is omitted.
	form := url.Values{
		"quote_id":       {strconv.Itoa(qid)},
		"target_user_id": {strconv.Itoa(userB.ID)},
	}
	req := httptest.NewRequest(http.MethodPost, "/admin/quotes/transfer", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	attachSession(req, app, admin)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusSeeOther)
	}
	if _, err := store.GetOwnedQuote(ctx, qid, userB.ID); err != nil {
		t.Fatalf("userB should own quote after transfer: %v", err)
	}
	if shares, err := store.GetQuoteShares(ctx, qid, userB.ID); err != nil || len(shares) != 1 {
		t.Errorf("expected 1 preserved share, got %+v err=%v", shares, err)
	}

	// Clear existing shares when clear_shares=on.
	form2 := url.Values{
		"quote_id":       {strconv.Itoa(qid)},
		"target_user_id": {strconv.Itoa(userA.ID)},
		"clear_shares":   {"on"},
	}
	req2 := httptest.NewRequest(http.MethodPost, "/admin/quotes/transfer", strings.NewReader(form2.Encode()))
	req2.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	attachSession(req2, app, admin)
	w2 := httptest.NewRecorder()
	handler.ServeHTTP(w2, req2)

	if w2.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d", w2.Code, http.StatusSeeOther)
	}
	if shares, err := store.GetQuoteShares(ctx, qid, userA.ID); err != nil || len(shares) != 0 {
		t.Errorf("expected 0 shares after clear_shares=on, got %+v err=%v", shares, err)
	}
}

func TestAdminTransferQuoteHandler_Bulk(t *testing.T) {
	app, store := newTestServer(t)
	ctx := context.Background()
	admin := seedUser(t, store, "adm_blk@test.com", "pass", true)
	u1 := seedUser(t, store, "u1_blk@test.com", "pass", false)
	u2 := seedUser(t, store, "u2_blk@test.com", "pass", false)
	handler := app.routes()

	q1 := int(seedQuote(t, store, u1.ID, "Bulk 1", nil))
	q2 := int(seedQuote(t, store, u2.ID, "Bulk 2", nil))
	qAlready := int(seedQuote(t, store, admin.ID, "Bulk Already", nil))

	form := url.Values{
		"quote_ids":      {strconv.Itoa(q1), strconv.Itoa(q2), strconv.Itoa(qAlready)},
		"target_user_id": {strconv.Itoa(admin.ID)},
	}
	req := httptest.NewRequest(http.MethodPost, "/admin/quotes/transfer", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	attachSession(req, app, admin)

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusSeeOther)
	}
	loc, _ := url.Parse(w.Header().Get("Location"))
	if loc.Query().Get("message") == "" {
		t.Errorf("expected success message for partial bulk transfer, got %s", w.Header().Get("Location"))
	}
	for _, id := range []int{q1, q2, qAlready} {
		if _, err := store.GetOwnedQuote(ctx, id, admin.ID); err != nil {
			t.Errorf("admin should own quote %d: %v", id, err)
		}
	}
}

func TestAdminTransferQuoteHandler_Errors(t *testing.T) {
	app, store := newTestServer(t)
	admin := seedUser(t, store, "adm_terr@test.com", "pass", true)
	handler := app.routes()
	qid := int(seedQuote(t, store, admin.ID, "Owned By Admin", nil))

	// Non-POST redirects cleanly.
	reqGet := httptest.NewRequest(http.MethodGet, "/admin/quotes/transfer", nil)
	attachSession(reqGet, app, admin)
	wGet := httptest.NewRecorder()
	handler.ServeHTTP(wGet, reqGet)
	if wGet.Code != http.StatusSeeOther {
		t.Errorf("GET transfer status = %d, want %d", wGet.Code, http.StatusSeeOther)
	}

	cases := []struct {
		name string
		form url.Values
	}{
		{"no_quotes", url.Values{"target_user_id": {strconv.Itoa(admin.ID)}}},
		{"invalid_target", url.Values{"quote_id": {strconv.Itoa(qid)}, "target_user_id": {"abc"}}},
		{"missing_target", url.Values{"quote_id": {strconv.Itoa(qid)}, "target_user_id": {"99999"}}},
		{"missing_quote", url.Values{"quote_id": {"99999"}, "target_user_id": {strconv.Itoa(admin.ID)}}},
		{"already_owned", url.Values{"quote_id": {strconv.Itoa(qid)}, "target_user_id": {strconv.Itoa(admin.ID)}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/admin/quotes/transfer", strings.NewReader(tc.form.Encode()))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			attachSession(req, app, admin)
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, req)
			if w.Code != http.StatusSeeOther {
				t.Fatalf("status = %d, want %d", w.Code, http.StatusSeeOther)
			}
			loc, _ := url.Parse(w.Header().Get("Location"))
			if loc.Query().Get("error") == "" {
				t.Errorf("expected error flash query param, got %s", w.Header().Get("Location"))
			}
		})
	}
}

func TestAdminCopyQuoteHandler_ToSelfAndOtherUser(t *testing.T) {
	app, store := newTestServer(t)
	ctx := context.Background()
	admin := seedUser(t, store, "adm_cpy@test.com", "pass", true)
	u1 := seedUser(t, store, "u1_cpy@test.com", "pass", false)
	u2 := seedUser(t, store, "u2_cpy@test.com", "pass", false)
	handler := app.routes()

	q1 := int(seedQuote(t, store, u1.ID, "Copy Alpha", []model.DBRecord{{Name: "A", Value: "10", Quantity: 1, Markup: "0"}}))
	q2 := int(seedQuote(t, store, u1.ID, "Copy Beta", []model.DBRecord{{Name: "B", Value: "20", Quantity: 1, Markup: "0"}}))

	// Single copy to self (omitting target_user_id defaults to admin).
	reqSelf := httptest.NewRequest(http.MethodPost, "/admin/quotes/copy", strings.NewReader("quote_id="+strconv.Itoa(q1)))
	reqSelf.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	attachSession(reqSelf, app, admin)
	wSelf := httptest.NewRecorder()
	handler.ServeHTTP(wSelf, reqSelf)
	if wSelf.Code != http.StatusSeeOther {
		t.Fatalf("copy self status = %d, want %d", wSelf.Code, http.StatusSeeOther)
	}
	adminQuotes, _ := store.GetAllQuotes(ctx, admin.ID)
	if len(adminQuotes) != 1 || adminQuotes[0].Name != "Copy Alpha" {
		t.Errorf("admin should have copy of Copy Alpha, got %+v", adminQuotes)
	}

	// Bulk copy to u2.
	formBulk := url.Values{
		"quote_ids":      {strconv.Itoa(q1), strconv.Itoa(q2)},
		"target_user_id": {strconv.Itoa(u2.ID)},
	}
	reqBulk := httptest.NewRequest(http.MethodPost, "/admin/quotes/copy", strings.NewReader(formBulk.Encode()))
	reqBulk.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	attachSession(reqBulk, app, admin)
	wBulk := httptest.NewRecorder()
	handler.ServeHTTP(wBulk, reqBulk)
	if wBulk.Code != http.StatusSeeOther {
		t.Fatalf("bulk copy status = %d, want %d", wBulk.Code, http.StatusSeeOther)
	}
	u2Quotes, _ := store.GetAllQuotes(ctx, u2.ID)
	if len(u2Quotes) != 2 {
		t.Errorf("u2 should have 2 copied quotes, got %d", len(u2Quotes))
	}
	// Original owner still retains both originals.
	u1Quotes, _ := store.GetAllQuotes(ctx, u1.ID)
	if len(u1Quotes) != 2 {
		t.Errorf("u1 should still retain 2 original quotes, got %d", len(u1Quotes))
	}
}

func TestAdminDeleteQuoteHandler(t *testing.T) {
	app, store := newTestServer(t)
	ctx := context.Background()
	admin := seedUser(t, store, "adm_qdel@test.com", "pass", true)
	other := seedUser(t, store, "oth_qdel@test.com", "pass", false)
	handler := app.routes()

	qid := int(seedQuote(t, store, other.ID, "Delete Target", nil))

	req := httptest.NewRequest(http.MethodPost, "/admin/quotes/delete", strings.NewReader("quote_id="+strconv.Itoa(qid)))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	attachSession(req, app, admin)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	if w.Code != http.StatusSeeOther {
		t.Fatalf("delete status = %d, want %d", w.Code, http.StatusSeeOther)
	}
	if _, err := store.GetQuote(ctx, qid, other.ID); err == nil {
		t.Error("quote should be deleted")
	}

	// Deleting missing quote flashes an error.
	req2 := httptest.NewRequest(http.MethodPost, "/admin/quotes/delete", strings.NewReader("quote_id="+strconv.Itoa(qid)))
	req2.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	attachSession(req2, app, admin)
	w2 := httptest.NewRecorder()
	handler.ServeHTTP(w2, req2)
	loc, _ := url.Parse(w2.Header().Get("Location"))
	if loc.Query().Get("error") == "" {
		t.Errorf("expected error flash deleting nonexistent quote, got %s", w2.Header().Get("Location"))
	}
}

func TestAdminAllQuotesHandler_FiltersAndOwnerEmail(t *testing.T) {
	app, store := newTestServer(t)
	ctx := context.Background()
	admin := seedUser(t, store, "adm_flt@test.com", "pass", true)
	alice := seedUser(t, store, "alice_flt@test.com", "pass", false)
	handler := app.routes()

	qAdmin := int(seedQuote(t, store, admin.ID, "AdminAlpha", nil))
	qAliceWon := int(seedQuote(t, store, alice.ID, "AliceWonOffer", nil))
	_ = qAdmin
	if err := store.UpdateQuoteStatus(ctx, qAliceWon, alice.ID, model.QuoteStatusWon); err != nil {
		t.Fatalf("UpdateQuoteStatus: %v", err)
	}

	cases := []struct {
		query   string
		want    []string
		notWant []string
	}{
		{"", []string{"AdminAlpha", "AliceWonOffer", "alice_flt@test.com", "adm_flt@test.com"}, nil},
		{"?owner=mine", []string{"AdminAlpha"}, []string{"AliceWonOffer"}},
		{"?owner=others", []string{"AliceWonOffer", "alice_flt@test.com"}, []string{"AdminAlpha"}},
		{"?owner=" + strconv.Itoa(alice.ID), []string{"AliceWonOffer"}, []string{"AdminAlpha"}},
		{"?status=won", []string{"AliceWonOffer"}, []string{"AdminAlpha"}},
		{"?q=AliceWon", []string{"AliceWonOffer"}, []string{"AdminAlpha"}},
	}

	for _, tc := range cases {
		t.Run("query_"+tc.query, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/admin/quotes"+tc.query, nil)
			attachSession(req, app, admin)
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, req)
			if w.Code != http.StatusOK {
				t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
			}
			body := w.Body.String()
			for _, s := range tc.want {
				if !strings.Contains(body, s) {
					t.Errorf("GET /admin/quotes%s: expected body to contain %q", tc.query, s)
				}
			}
			for _, s := range tc.notWant {
				if strings.Contains(body, s) {
					t.Errorf("GET /admin/quotes%s: expected body NOT to contain %q", tc.query, s)
				}
			}
		})
	}
}

func TestAdminUsersHandler_FiltersAndQuoteCounts(t *testing.T) {
	app, store := newTestServer(t)
	admin := seedUser(t, store, "adm_uf@test.com", "pass", true)
	member := seedUser(t, store, "mem_uf@test.com", "pass", false)
	seedQuote(t, store, member.ID, "Member Quote", nil)
	handler := app.routes()

	reqAdmin := httptest.NewRequest(http.MethodGet, "/admin/users?role=admin", nil)
	attachSession(reqAdmin, app, admin)
	wAdmin := httptest.NewRecorder()
	handler.ServeHTTP(wAdmin, reqAdmin)
	if wAdmin.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", wAdmin.Code, http.StatusOK)
	}
	if !strings.Contains(wAdmin.Body.String(), "adm_uf@test.com") || strings.Contains(wAdmin.Body.String(), "mem_uf@test.com") {
		t.Error("role=admin filter did not filter users correctly")
	}

	reqMem := httptest.NewRequest(http.MethodGet, "/admin/users?role=user&q=mem_uf", nil)
	attachSession(reqMem, app, admin)
	wMem := httptest.NewRecorder()
	handler.ServeHTTP(wMem, reqMem)
	if wMem.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", wMem.Code, http.StatusOK)
	}
	body := wMem.Body.String()
	if !strings.Contains(body, "mem_uf@test.com") || strings.Contains(body, "adm_uf@test.com") {
		t.Error("role=user&q=mem_uf filter did not filter users correctly")
	}
	if !strings.Contains(body, "/admin/quotes?owner="+strconv.Itoa(member.ID)) {
		t.Error("expected user row to link to /admin/quotes?owner=<id>")
	}
}

func TestAdminOverviewHandler_StatsAndCurrentPath(t *testing.T) {
	app, store := newTestServer(t)
	ctx := context.Background()
	admin := seedUser(t, store, "adm_ov@test.com", "pass", true)
	other := seedUser(t, store, "oth_ov@test.com", "pass", false)
	qID, err := store.CreateQuoteTx(ctx, storePkg.QuoteSaveInput{
		UserID:      other.ID,
		Name:        "OverviewOffer",
		VATRate:     23,
		TotalValue:  500,
		TotalVAT:    615,
		TotalMarkup: 50,
	})
	if err != nil {
		t.Fatalf("CreateQuoteTx: %v", err)
	}
	if err := store.UpdateQuoteStatus(ctx, int(qID), other.ID, model.QuoteStatusWon); err != nil {
		t.Fatalf("UpdateQuoteStatus: %v", err)
	}
	handler := app.routes()

	req := httptest.NewRequest(http.MethodGet, "/admin/", nil)
	attachSession(req, app, admin)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
	}
	body := w.Body.String()
	if !strings.Contains(body, "OverviewOffer") || !strings.Contains(body, "oth_ov@test.com") {
		t.Error("overview should display recent quote and owner email")
	}
	if !strings.Contains(body, `name="redirect" value="/admin/"`) {
		t.Error("language switcher redirect should preserve /admin/ path")
	}
}
