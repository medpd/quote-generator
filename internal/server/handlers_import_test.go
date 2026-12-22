package server

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/medpd/quote-generator/internal/importer"
)

func TestImportHandlers_PreviewConfirmAndTemplate(t *testing.T) {
	app, store := newTestServer(t)
	u := seedUser(t, store, "import@test.com", "pass", false)
	handler := app.routes()

	// 1. Download template
	tmplReq := httptest.NewRequest(http.MethodGet, "/import/template.xlsx", nil)
	attachSession(tmplReq, app, u)
	tmplW := httptest.NewRecorder()
	handler.ServeHTTP(tmplW, tmplReq)
	if tmplW.Code != http.StatusOK {
		t.Fatalf("GET /import/template.xlsx status = %d, want 200", tmplW.Code)
	}
	tmplBytes := tmplW.Body.Bytes()

	// 2. Upload template to /import/preview
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	part, err := mw.CreateFormFile("file", "moja-oferta.xlsx")
	if err != nil {
		t.Fatalf("CreateFormFile: %v", err)
	}
	_, _ = part.Write(tmplBytes)
	_ = mw.Close()

	prevReq := httptest.NewRequest(http.MethodPost, "/import/preview", &body)
	prevReq.Header.Set("Content-Type", mw.FormDataContentType())
	attachSession(prevReq, app, u)
	prevW := httptest.NewRecorder()
	handler.ServeHTTP(prevW, prevReq)
	if prevW.Code != http.StatusOK {
		t.Fatalf("POST /import/preview status = %d, body = %s", prevW.Code, prevW.Body.String())
	}

	var preview importer.WorkbookImportPreview
	if err := json.Unmarshal(prevW.Body.Bytes(), &preview); err != nil {
		t.Fatalf("decode preview JSON: %v", err)
	}
	if len(preview.Sheets) != 1 || len(preview.Sheets[0].Items) != 1 {
		t.Fatalf("unexpected preview: %+v", preview)
	}

	// Seed an existing record to verify append vs replace
	seedRecord(t, store, u.ID, "Existing Item", "50.00", 1, "0.00")

	// 3. Confirm import (append mode)
	confirmBody := `{"filename":"przykladowa-oferta.xlsx","sheet":"Kalkulator","replace_draft":false,"items":[{"name":"Serwer rack 2U","value_net":10000,"quantity":1,"markup":10,"gwarancja":"36 mies.","comments":"Rodzaj: Serwer"}]}`
	confReq := httptest.NewRequest(http.MethodPost, "/import/excel", strings.NewReader(confirmBody))
	confReq.Header.Set("Content-Type", "application/json")
	attachSession(confReq, app, u)
	confW := httptest.NewRecorder()
	handler.ServeHTTP(confW, confReq)
	if confW.Code != http.StatusOK {
		t.Fatalf("POST /import/excel append status = %d, body = %s", confW.Code, confW.Body.String())
	}

	records, err := store.GetAll(context.Background(), u.ID)
	if err != nil {
		t.Fatalf("GetAll: %v", err)
	}
	if len(records) != 2 {
		t.Fatalf("expected 2 records after append import, got %d", len(records))
	}
	if records[0].Name != "Existing Item" || records[1].Name != "Serwer rack 2U" || records[1].Value != "10000.00" || records[1].Markup != "10.00" {
		t.Errorf("unexpected records after append: %+v", records)
	}

	// 4. Confirm import (replace mode)
	replaceBody := `{"filename":"nowa.xlsx","sheet":"Oferta","replace_draft":true,"items":[{"name":"Switch 24p","value_net":1200.5,"quantity":2,"markup":10,"gwarancja":"24 mies.","comments":""}]}`
	repReq := httptest.NewRequest(http.MethodPost, "/import/excel", strings.NewReader(replaceBody))
	repReq.Header.Set("Content-Type", "application/json")
	attachSession(repReq, app, u)
	repW := httptest.NewRecorder()
	handler.ServeHTTP(repW, repReq)
	if repW.Code != http.StatusOK {
		t.Fatalf("POST /import/excel replace status = %d, body = %s", repW.Code, repW.Body.String())
	}

	recordsAfterReplace, _ := store.GetAll(context.Background(), u.ID)
	if len(recordsAfterReplace) != 1 || recordsAfterReplace[0].Name != "Switch 24p" || recordsAfterReplace[0].Value != "1200.50" {
		t.Errorf("unexpected records after replace: %+v", recordsAfterReplace)
	}

	// 5. Reject invalid import item (negative price)
	badReq := httptest.NewRequest(http.MethodPost, "/import/excel", strings.NewReader(`{"items":[{"name":"Bad","value_net":-10,"quantity":1,"markup":0}]}`))
	badReq.Header.Set("Content-Type", "application/json")
	attachSession(badReq, app, u)
	badW := httptest.NewRecorder()
	handler.ServeHTTP(badW, badReq)
	if badW.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for negative value_net, got %d", badW.Code)
	}

	// 6. Reject .xls extension in preview
	var xlsBody bytes.Buffer
	xlsMW := multipart.NewWriter(&xlsBody)
	xlsPart, _ := xlsMW.CreateFormFile("file", "legacy.xls")
	_, _ = xlsPart.Write([]byte{0xD0, 0xCF, 0x11, 0xE0})
	_ = xlsMW.Close()

	xlsReq := httptest.NewRequest(http.MethodPost, "/import/preview", &xlsBody)
	xlsReq.Header.Set("Content-Type", xlsMW.FormDataContentType())
	attachSession(xlsReq, app, u)
	xlsW := httptest.NewRecorder()
	handler.ServeHTTP(xlsW, xlsReq)
	if xlsW.Code != http.StatusBadRequest || !strings.Contains(xlsW.Body.String(), ".xls") {
		t.Errorf("expected 400 mentioning .xls, got %d: %s", xlsW.Code, xlsW.Body.String())
	}
}
