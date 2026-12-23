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
)

func postForm(t *testing.T, handler http.Handler, app *Application, user *model.User, path string, form url.Values) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if user != nil {
		attachSession(req, app, user)
	}
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	return w
}

func getPage(t *testing.T, handler http.Handler, app *Application, user *model.User, path string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	if user != nil {
		attachSession(req, app, user)
	}
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	return w
}

func TestShareRoutes_AuthRequired(t *testing.T) {
	app, _ := newTestServer(t)
	handler := app.routes()

	for _, tc := range []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/share-quote?id=1"},
		{http.MethodPost, "/share-quote"},
		{http.MethodPost, "/unshare-quote"},
		{http.MethodPost, "/leave-shared-quote"},
	} {
		req := httptest.NewRequest(tc.method, tc.path, nil)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		if w.Code != http.StatusFound || w.Header().Get("Location") != "/login" {
			t.Errorf("%s %s unauth = (%d, %q), want (302, /login)", tc.method, tc.path, w.Code, w.Header().Get("Location"))
		}
	}
}

func TestShareQuoteHandler_ManagementAndValidation(t *testing.T) {
	app, s := newTestServer(t)
	ctx := context.Background()
	owner := seedUser(t, s, "sh_owner@test.com", "pass1234", false)
	peer := seedUser(t, s, "sh_peer@test.com", "pass1234", false)
	handler := app.routes()

	qid := int(seedQuote(t, s, owner.ID, "Offer Shared", []model.DBRecord{
		{Name: "Server", Value: "1000.00", Quantity: 1, Markup: "10.00"},
	}))
	qidStr := strconv.Itoa(qid)

	// GET validation & authorization.
	if w := getPage(t, handler, app, owner, "/share-quote?id=abc"); w.Code != http.StatusBadRequest {
		t.Errorf("GET invalid id = %d, want 400", w.Code)
	}
	if w := getPage(t, handler, app, peer, "/share-quote?id="+qidStr); w.Code != http.StatusNotFound {
		t.Errorf("GET non-owner = %d, want 404", w.Code)
	}
	if w := getPage(t, handler, app, owner, "/share-quote?id="+qidStr); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "Offer Shared") {
		t.Errorf("GET owner = %d, want 200 containing quote name", w.Code)
	}

	// Unsupported HTTP method -> 405.
	reqDel := httptest.NewRequest(http.MethodDelete, "/share-quote?id="+qidStr, nil)
	attachSession(reqDel, app, owner)
	wDel := httptest.NewRecorder()
	handler.ServeHTTP(wDel, reqDel)
	if wDel.Code != http.StatusMethodNotAllowed {
		t.Errorf("DELETE /share-quote = %d, want 405", wDel.Code)
	}

	// Validation errors on POST /share-quote.
	for _, tc := range []struct {
		name string
		form url.Values
		want string
	}{
		{"empty email", url.Values{"quote_id": {qidStr}, "email": {""}, "permission": {"view"}}, "error="},
		{"unknown user", url.Values{"quote_id": {qidStr}, "email": {"missing@test.com"}, "permission": {"view"}}, "error="},
		{"self share", url.Values{"quote_id": {qidStr}, "email": {owner.Email}, "permission": {"view"}}, "error="},
		{"invalid permission", url.Values{"quote_id": {qidStr}, "email": {peer.Email}, "permission": {"owner"}}, "error="},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := postForm(t, handler, app, owner, "/share-quote", tc.form)
			if w.Code != http.StatusSeeOther || !strings.Contains(w.Header().Get("Location"), tc.want) {
				t.Errorf("%s got (%d, %q), want 303 containing %q", tc.name, w.Code, w.Header().Get("Location"), tc.want)
			}
		})
	}

	// Non-owner POST rejected.
	wNonOwner := postForm(t, handler, app, peer, "/share-quote", url.Values{
		"quote_id": {qidStr}, "email": {owner.Email}, "permission": {"edit"},
	})
	if wNonOwner.Code != http.StatusSeeOther || !strings.HasPrefix(wNonOwner.Header().Get("Location"), "/quotes?error=") {
		t.Errorf("non-owner POST /share-quote = (%d, %q), want /quotes?error=...", wNonOwner.Code, wNonOwner.Header().Get("Location"))
	}

	// Create view share (with uppercase email to test normalization), then upgrade to edit.
	wCreate := postForm(t, handler, app, owner, "/share-quote", url.Values{
		"quote_id": {qidStr}, "email": {"  SH_PEER@TEST.COM "}, "permission": {"view"},
	})
	if wCreate.Code != http.StatusSeeOther || !strings.HasPrefix(wCreate.Header().Get("Location"), "/share-quote?id="+qidStr+"&message=") {
		t.Fatalf("create share = (%d, %q)", wCreate.Code, wCreate.Header().Get("Location"))
	}

	wUpgrade := postForm(t, handler, app, owner, "/share-quote", url.Values{
		"quote_id": {qidStr}, "email": {peer.Email}, "permission": {"edit"},
	})
	if wUpgrade.Code != http.StatusSeeOther || !strings.Contains(wUpgrade.Header().Get("Location"), "Zaktualizowano") {
		t.Fatalf("upgrade share = (%d, %q)", wUpgrade.Code, wUpgrade.Header().Get("Location"))
	}

	shares, err := s.GetQuoteShares(ctx, qid, owner.ID)
	if err != nil || len(shares) != 1 || shares[0].Permission != model.SharePermissionEdit {
		t.Fatalf("shares = (%+v, %v), want 1 edit share", shares, err)
	}

	// Verify GET /share-quote renders recipient email and owner quotes page shows Shared(1) badge.
	if w := getPage(t, handler, app, owner, "/share-quote?id="+qidStr); !strings.Contains(w.Body.String(), peer.Email) {
		t.Error("share page should list recipient email")
	}
	if w := getPage(t, handler, app, owner, "/quotes"); !strings.Contains(w.Body.String(), "Udostępniona (1)") {
		t.Error("/quotes should display shared badge for owner")
	}
}

func TestQuoteSharing_EndToEndViewAndEditFlows(t *testing.T) {
	app, s := newTestServer(t)
	ctx := context.Background()
	owner := seedUser(t, s, "e2e_owner@test.com", "pass1234", false)
	viewer := seedUser(t, s, "e2e_viewer@test.com", "pass1234", false)
	editor := seedUser(t, s, "e2e_editor@test.com", "pass1234", false)
	handler := app.routes()

	if err := s.SetSetting(ctx, "your_company_name", "Firma Autora Sp. z o.o.", owner.ID); err != nil {
		t.Fatalf("SetSetting owner company: %v", err)
	}
	if err := s.SetSetting(ctx, "your_company_name", "Firma Widza S.A.", viewer.ID); err != nil {
		t.Fatalf("SetSetting viewer company: %v", err)
	}
	if err := s.SetSetting(ctx, "default_pdf_layout", "classic", viewer.ID); err != nil {
		t.Fatalf("SetSetting viewer layout: %v", err)
	}

	qid := int(seedQuote(t, s, owner.ID, "Shared Proposal", []model.DBRecord{
		{Name: "Switch 48p", Value: "100.00", Quantity: 1, Markup: "0.00"},
	}))
	qidStr := strconv.Itoa(qid)

	if _, err := s.ShareQuote(ctx, qid, owner.ID, viewer.ID, model.SharePermissionView); err != nil {
		t.Fatalf("ShareQuote viewer: %v", err)
	}
	if _, err := s.ShareQuote(ctx, qid, owner.ID, editor.ID, model.SharePermissionEdit); err != nil {
		t.Fatalf("ShareQuote editor: %v", err)
	}

	// Dashboard shows shared quotes link for viewer.
	wDash := getPage(t, handler, app, viewer, "/")
	if wDash.Code != http.StatusOK || !strings.Contains(wDash.Body.String(), "/quotes?scope=shared") {
		t.Errorf("viewer dashboard missing shared quotes link: status=%d", wDash.Code)
	}

	// View-only user sees quote in /quotes?scope=shared and status filter works.
	wShared := getPage(t, handler, app, viewer, "/quotes?scope=shared")
	if wShared.Code != http.StatusOK || !strings.Contains(wShared.Body.String(), "Shared Proposal") || !strings.Contains(wShared.Body.String(), owner.Email) {
		t.Fatalf("viewer /quotes?scope=shared missing shared quote")
	}
	if !strings.Contains(wShared.Body.String(), "/pdf-quote?id="+qidStr) {
		t.Errorf("viewer /quotes?scope=shared missing /pdf-quote link")
	}
	if strings.Contains(wShared.Body.String(), "/print-quote?id=") || strings.Contains(wShared.Body.String(), "/print-quote-alt?id=") {
		t.Errorf("viewer /quotes?scope=shared should not render legacy print buttons")
	}
	wSharedWon := getPage(t, handler, app, viewer, "/quotes?scope=shared&status=won")
	if strings.Contains(wSharedWon.Body.String(), "Shared Proposal") {
		t.Error("active shared quote should not appear under ?scope=shared&status=won")
	}

	// View-only user prints classic & alt using OWNER's company info.
	for _, printPath := range []string{"/print-quote?id=" + qidStr, "/print-quote-alt?id=" + qidStr} {
		wPrint := getPage(t, handler, app, viewer, printPath)
		if wPrint.Code != http.StatusOK {
			t.Fatalf("viewer GET %s = %d, want 200", printPath, wPrint.Code)
		}
		body := wPrint.Body.String()
		if !strings.Contains(body, "Firma Autora Sp. z o.o.") || strings.Contains(body, "Firma Widza S.A.") {
			t.Errorf("viewer GET %s should render owner's company info, not viewer's", printPath)
		}
	}

	// View-only user exports PDF using owner's company info and viewer's preferred layout (classic -> OFERTA).
	wPDF := getPage(t, handler, app, viewer, "/export-quote-pdf?id="+qidStr)
	if wPDF.Code != http.StatusOK {
		t.Fatalf("viewer GET /export-quote-pdf = %d, want 200", wPDF.Code)
	}
	pdfText := extractServerPDFText(wPDF.Body.Bytes())
	if !strings.Contains(pdfText, "Firma Autora") || !strings.Contains(pdfText, "OFERTA") {
		t.Errorf("viewer PDF should include owner company and viewer default classic layout:\n%s", pdfText)
	}

	// View-only user can browse /quote-versions (with owner attribution).
	wVer := getPage(t, handler, app, viewer, "/quote-versions?id="+qidStr)
	if wVer.Code != http.StatusOK || !strings.Contains(wVer.Body.String(), owner.Email) || !strings.Contains(wVer.Body.String(), "/quotes?scope=shared") {
		t.Errorf("viewer /quote-versions missing owner attribution or shared back link")
	}

	// View-only user is blocked from load, status update, delete, share, and unshare.
	wLoadRO := postForm(t, handler, app, viewer, "/load-quote", url.Values{"quote_id": {qidStr}, "redirect_scope": {"shared"}})
	if wLoadRO.Code != http.StatusSeeOther || !strings.HasPrefix(wLoadRO.Header().Get("Location"), "/quotes?scope=shared&error=") {
		t.Errorf("viewer load-quote = (%d, %q)", wLoadRO.Code, wLoadRO.Header().Get("Location"))
	}
	wStatusRO := postForm(t, handler, app, viewer, "/quote-status", url.Values{"quote_id": {qidStr}, "status": {"won"}, "redirect_scope": {"shared"}})
	if wStatusRO.Code != http.StatusSeeOther || !strings.HasPrefix(wStatusRO.Header().Get("Location"), "/quotes?scope=shared&error=") {
		t.Errorf("viewer quote-status = (%d, %q)", wStatusRO.Code, wStatusRO.Header().Get("Location"))
	}
	postForm(t, handler, app, viewer, "/delete-quote", url.Values{"quote_id": {qidStr}})
	if _, err := s.GetOwnedQuote(ctx, qid, owner.ID); err != nil {
		t.Fatal("viewer must not delete owner's quote")
	}
	if w := getPage(t, handler, app, viewer, "/share-quote?id="+qidStr); w.Code != http.StatusNotFound {
		t.Errorf("viewer GET /share-quote = %d, want 404", w.Code)
	}
	wUnshRO := postForm(t, handler, app, viewer, "/unshare-quote", url.Values{"quote_id": {qidStr}, "target_user_id": {strconv.Itoa(editor.ID)}})
	if wUnshRO.Code != http.StatusSeeOther || !strings.HasPrefix(wUnshRO.Header().Get("Location"), "/quotes?error=") {
		t.Errorf("viewer unshare-quote = (%d, %q)", wUnshRO.Code, wUnshRO.Header().Get("Location"))
	}

	// View-only user duplicates shared quote into own quotes.
	wDup := postForm(t, handler, app, viewer, "/duplicate-quote", url.Values{"quote_id": {qidStr}})
	if wDup.Code != http.StatusSeeOther || !strings.Contains(wDup.Header().Get("Location"), "Skopiowano") {
		t.Errorf("viewer duplicate-quote = (%d, %q)", wDup.Code, wDup.Header().Get("Location"))
	}
	viewerOwned, _ := s.GetAllQuotes(ctx, viewer.ID)
	if len(viewerOwned) != 1 || viewerOwned[0].Name != "Shared Proposal" {
		t.Errorf("viewer should now own a copy of Shared Proposal, got %+v", viewerOwned)
	}

	// Editor loads shared quote -> /new banner shows owner email.
	wLoadEd := postForm(t, handler, app, editor, "/load-quote", url.Values{"quote_id": {qidStr}, "redirect_scope": {"shared"}})
	if wLoadEd.Code != http.StatusSeeOther || wLoadEd.Header().Get("Location") != "/new" {
		t.Fatalf("editor load-quote = (%d, %q)", wLoadEd.Code, wLoadEd.Header().Get("Location"))
	}
	wNew := getPage(t, handler, app, editor, "/new")
	if wNew.Code != http.StatusOK || !strings.Contains(wNew.Body.String(), "Edytujesz udostępnioną ofertę") || !strings.Contains(wNew.Body.String(), owner.Email) {
		t.Errorf("editor /new missing shared editing banner with owner email")
	}

	// Editor saves same name -> creates v2 preserving owner & redirecting to /quotes?scope=shared.
	wSaveV2 := postForm(t, handler, app, editor, "/save-quote", url.Values{"quote_name": {"Shared Proposal"}, "client_company_name": {"TestClient"}})
	if wSaveV2.Code != http.StatusSeeOther || !strings.HasPrefix(wSaveV2.Header().Get("Location"), "/quotes?scope=shared&message=") {
		t.Fatalf("editor save v2 = (%d, %q)", wSaveV2.Code, wSaveV2.Header().Get("Location"))
	}
	updatedQ, err := s.GetOwnedQuote(ctx, qid, owner.ID)
	if err != nil || updatedQ.Version != 2 || updatedQ.UserID != owner.ID {
		t.Fatalf("quote after editor save = (%+v, %v), want owner=%d v2", updatedQ, err, owner.ID)
	}

	// Editor loads again and saves with a NEW name -> creates editor's own quote.
	postForm(t, handler, app, editor, "/load-quote", url.Values{"quote_id": {qidStr}, "redirect_scope": {"shared"}})
	wSaveNew := postForm(t, handler, app, editor, "/save-quote", url.Values{"quote_name": {"My Own Fork"}, "client_company_name": {"MyClient"}})
	if wSaveNew.Code != http.StatusSeeOther || wSaveNew.Header().Get("Location") != "/quotes" {
		t.Fatalf("editor save renamed = (%d, %q), want /quotes", wSaveNew.Code, wSaveNew.Header().Get("Location"))
	}
	editorOwned, _ := s.GetAllQuotes(ctx, editor.ID)
	if len(editorOwned) != 1 || editorOwned[0].Name != "My Own Fork" {
		t.Errorf("editor own quotes = %+v, want [My Own Fork]", editorOwned)
	}

	// Editor updates status preserving scope=shared.
	wStatusEd := postForm(t, handler, app, editor, "/quote-status", url.Values{
		"quote_id": {qidStr}, "status": {"won"}, "redirect_scope": {"shared"}, "redirect_status": {"active"},
	})
	if wStatusEd.Code != http.StatusSeeOther || !strings.HasPrefix(wStatusEd.Header().Get("Location"), "/quotes?scope=shared&status=active&message=") {
		t.Errorf("editor quote-status = (%d, %q)", wStatusEd.Code, wStatusEd.Header().Get("Location"))
	}

	// Editor blocked from delete and share management.
	postForm(t, handler, app, editor, "/delete-quote", url.Values{"quote_id": {qidStr}})
	if _, err := s.GetOwnedQuote(ctx, qid, owner.ID); err != nil {
		t.Fatal("editor must not delete owner's quote")
	}
	if w := getPage(t, handler, app, editor, "/share-quote?id="+qidStr); w.Code != http.StatusNotFound {
		t.Errorf("editor GET /share-quote = %d, want 404", w.Code)
	}

	// Mid-edit permission downgrade to view blocks saving a new version.
	postForm(t, handler, app, editor, "/load-quote", url.Values{"quote_id": {qidStr}, "redirect_scope": {"shared"}})
	if _, err := s.ShareQuote(ctx, qid, owner.ID, editor.ID, model.SharePermissionView); err != nil {
		t.Fatalf("downgrade editor to view: %v", err)
	}
	wRevoked := postForm(t, handler, app, editor, "/save-quote", url.Values{"quote_name": {"Shared Proposal"}, "client_company_name": {"TestClient"}})
	if wRevoked.Code != http.StatusSeeOther || !strings.HasPrefix(wRevoked.Header().Get("Location"), "/new?error=") {
		t.Errorf("downgraded editor save = (%d, %q), want /new?error=...", wRevoked.Code, wRevoked.Header().Get("Location"))
	}

	// Restore edit, archive quote -> saving new version is blocked.
	_, _ = s.ShareQuote(ctx, qid, owner.ID, editor.ID, model.SharePermissionEdit)
	_ = s.UpdateQuoteStatus(ctx, qid, owner.ID, model.QuoteStatusArchived)
	wArch := postForm(t, handler, app, editor, "/save-quote", url.Values{"quote_name": {"Shared Proposal"}, "client_company_name": {"TestClient"}})
	if wArch.Code != http.StatusSeeOther || !strings.HasPrefix(wArch.Header().Get("Location"), "/new?error=") {
		t.Errorf("archived shared save = (%d, %q), want /new?error=...", wArch.Code, wArch.Header().Get("Location"))
	}

	// Owner unshares viewer -> immediate 404 on print, PDF, and versions.
	wUnsh := postForm(t, handler, app, owner, "/unshare-quote", url.Values{
		"quote_id": {qidStr}, "target_user_id": {strconv.Itoa(viewer.ID)},
	})
	if wUnsh.Code != http.StatusSeeOther || !strings.HasPrefix(wUnsh.Header().Get("Location"), "/share-quote?id="+qidStr+"&message=") {
		t.Fatalf("owner unshare viewer = (%d, %q)", wUnsh.Code, wUnsh.Header().Get("Location"))
	}
	for _, path := range []string{"/print-quote?id=" + qidStr, "/pdf-quote?id=" + qidStr, "/export-quote-pdf?id=" + qidStr, "/quote-versions?id=" + qidStr} {
		if w := getPage(t, handler, app, viewer, path); w.Code != http.StatusNotFound {
			t.Errorf("revoked viewer GET %s = %d, want 404", path, w.Code)
		}
	}

	// Editor leaves shared quote -> owner's quote unaffected, editor loses access.
	wLeave := postForm(t, handler, app, editor, "/leave-shared-quote", url.Values{"quote_id": {qidStr}})
	if wLeave.Code != http.StatusSeeOther || !strings.HasPrefix(wLeave.Header().Get("Location"), "/quotes?scope=shared&message=") {
		t.Fatalf("editor leave-shared-quote = (%d, %q)", wLeave.Code, wLeave.Header().Get("Location"))
	}
	if _, err := s.GetOwnedQuote(ctx, qid, owner.ID); err != nil {
		t.Fatal("leaving shared quote must not delete owner's quote")
	}
	if w := getPage(t, handler, app, editor, "/print-quote?id="+qidStr); w.Code != http.StatusNotFound {
		t.Errorf("editor after leave GET /print-quote = %d, want 404", w.Code)
	}
}
