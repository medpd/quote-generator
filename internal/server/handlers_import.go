package server

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/medpd/quote-generator/internal/importer"
	"github.com/medpd/quote-generator/internal/model"
	"github.com/medpd/quote-generator/internal/store"
)

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func (app *Application) importTemplateHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
		return
	}

	data, err := importer.GenerateTemplate()
	if err != nil {
		app.logger.ErrorContext(r.Context(), "Failed to generate Excel template", slog.Any("error", err))
		http.Error(w, "Nie udało się wygenerować szablonu Excel", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", `attachment; filename="szablon-oferty.xlsx"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (app *Application) importPreviewHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "Metoda niedozwolona"})
		return
	}

	ctx := r.Context()
	user := currentUser(r)

	r.Body = http.MaxBytesReader(w, r.Body, importer.MaxExcelUploadBytes)
	if err := r.ParseMultipartForm(importer.MaxExcelUploadBytes); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Plik jest za duży (maks. 10 MB) lub uszkodzony"})
		return
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Wybierz plik Excel (.xlsx lub .xlsm)"})
		return
	}
	defer func() { _ = file.Close() }()

	ext := strings.ToLower(filepath.Ext(header.Filename))
	if ext != ".xlsx" && ext != ".xlsm" {
		if ext == ".xls" {
			writeJSON(w, http.StatusBadRequest, map[string]string{
				"error": "Stary format .xls nie jest obsługiwany — zapisz plik w Excelu jako .xlsx lub .xlsm",
			})
			return
		}
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Obsługiwane są wyłącznie pliki .xlsx i .xlsm"})
		return
	}

	data, err := io.ReadAll(io.LimitReader(file, importer.MaxExcelUploadBytes+1))
	if err != nil {
		app.logger.WarnContext(ctx, "Failed reading uploaded Excel file", slog.Any("error", err))
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Nie udało się odczytać przesłanego pliku"})
		return
	}
	if int64(len(data)) > importer.MaxExcelUploadBytes {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Plik jest za duży (maks. 10 MB)"})
		return
	}

	vatRatePct := app.activeDraftVATRate(ctx, user.ID)
	preview, err := importer.ParseWorkbook(data, header.Filename, vatRatePct)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusOK, preview)
}

type importConfirmPayload struct {
	Filename     string `json:"filename"`
	Sheet        string `json:"sheet"`
	ReplaceDraft bool   `json:"replace_draft"`
	Items        []struct {
		Name      string  `json:"name"`
		ValueNet  float64 `json:"value_net"`
		Quantity  int     `json:"quantity"`
		Markup    float64 `json:"markup"`
		Gwarancja string  `json:"gwarancja"`
		Comments  string  `json:"comments"`
	} `json:"items"`
}

func (app *Application) importConfirmHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "Metoda niedozwolona"})
		return
	}

	ctx := r.Context()
	user := currentUser(r)

	r.Body = http.MaxBytesReader(w, r.Body, 2<<20)
	var payload importConfirmPayload
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Nieprawidłowe dane importu"})
		return
	}

	if len(payload.Items) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Wybierz co najmniej jedną pozycję do zaimportowania"})
		return
	}
	if len(payload.Items) > importer.MaxImportRows {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": fmt.Sprintf("Można zaimportować maksymalnie %d pozycji naraz", importer.MaxImportRows),
		})
		return
	}

	batch := make([]store.BatchRecordInput, 0, len(payload.Items))
	for i, it := range payload.Items {
		name := importer.SanitizeField(it.Name, 500)
		if name == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{
				"error": fmt.Sprintf("Pozycja #%d ma pustą nazwę", i+1),
			})
			return
		}
		if math.IsNaN(it.ValueNet) || math.IsInf(it.ValueNet, 0) || it.ValueNet <= 0 || math.Round(it.ValueNet*100) < 1 {
			writeJSON(w, http.StatusBadRequest, map[string]string{
				"error": fmt.Sprintf("Pozycja %q ma nieprawidłową cenę netto", name),
			})
			return
		}
		if it.Quantity <= 0 {
			writeJSON(w, http.StatusBadRequest, map[string]string{
				"error": fmt.Sprintf("Pozycja %q ma nieprawidłową ilość", name),
			})
			return
		}
		if math.IsNaN(it.Markup) || math.IsInf(it.Markup, 0) || it.Markup < 0 {
			writeJSON(w, http.StatusBadRequest, map[string]string{
				"error": fmt.Sprintf("Pozycja %q ma ujemną lub nieprawidłową marżę", name),
			})
			return
		}

		valueRounded := math.Round(it.ValueNet*100) / 100
		markupRounded := math.Round(it.Markup*100) / 100
		batch = append(batch, store.BatchRecordInput{
			Name:      name,
			Value:     fmt.Sprintf("%.2f", valueRounded),
			Quantity:  it.Quantity,
			Markup:    fmt.Sprintf("%.2f", markupRounded),
			Gwarancja: importer.SanitizeField(it.Gwarancja, 120),
			Comments:  importer.SanitizeField(it.Comments, 2000),
		})
	}

	if err := app.store.CreateBatchTx(ctx, user.ID, batch, payload.ReplaceDraft); err != nil {
		app.logger.ErrorContext(ctx, "Failed to import Excel records", slog.Int("userID", user.ID), slog.Any("error", err))
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Nie udało się zapisać zaimportowanych pozycji"})
		return
	}

	sourceLabel := filepath.Base(strings.TrimSpace(payload.Filename))
	if sourceLabel == "" || sourceLabel == "." {
		sourceLabel = "plik Excel"
	}
	detail := fmt.Sprintf("%s (%d poz.)", sourceLabel, len(batch))
	if err := app.store.LogActivity(ctx, user.ID, model.ActionImport, detail); err != nil {
		app.logger.WarnContext(ctx, "activity log failed", "err", err)
	}

	app.logger.InfoContext(ctx, "Imported records from Excel",
		slog.Int("userID", user.ID),
		slog.String("filename", sourceLabel),
		slog.String("sheet", payload.Sheet),
		slog.Bool("replaceDraft", payload.ReplaceDraft),
		slog.Int("count", len(batch)))

	writeJSON(w, http.StatusOK, map[string]any{
		"status":   "ok",
		"imported": len(batch),
	})
}
