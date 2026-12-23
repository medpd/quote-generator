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
	loc := app.localizer(r)
	if r.Method != http.MethodGet {
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
		return
	}

	data, err := importer.GenerateTemplateForLocale(loc)
	if err != nil {
		app.logger.ErrorContext(r.Context(), "Failed to generate Excel template", slog.Any("error", err))
		http.Error(w, loc.T("import.error_template_failed"), http.StatusInternalServerError)
		return
	}

	filename := loc.T("import.template_filename")
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (app *Application) importPreviewHandler(w http.ResponseWriter, r *http.Request) {
	loc := app.localizer(r)
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": loc.T("error.method_not_allowed")})
		return
	}

	ctx := r.Context()
	user := currentUser(r)

	r.Body = http.MaxBytesReader(w, r.Body, importer.MaxExcelUploadBytes)
	if err := r.ParseMultipartForm(importer.MaxExcelUploadBytes); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": loc.T("import.error_too_large_or_corrupt")})
		return
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": loc.T("import.error_choose_file")})
		return
	}
	defer func() { _ = file.Close() }()

	ext := strings.ToLower(filepath.Ext(header.Filename))
	if ext != ".xlsx" && ext != ".xlsm" {
		if ext == ".xls" {
			writeJSON(w, http.StatusBadRequest, map[string]string{
				"error": loc.T("import.error_legacy_xls"),
			})
			return
		}
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": loc.T("import.error_unsupported_ext")})
		return
	}

	data, err := io.ReadAll(io.LimitReader(file, importer.MaxExcelUploadBytes+1))
	if err != nil {
		app.logger.WarnContext(ctx, "Failed reading uploaded Excel file", slog.Any("error", err))
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": loc.T("import.error_read_failed")})
		return
	}
	if int64(len(data)) > importer.MaxExcelUploadBytes {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": loc.T("import.error_too_large")})
		return
	}

	vatRatePct := app.activeDraftVATRate(ctx, user.ID)
	preview, err := importer.ParseWorkbookForLocale(data, header.Filename, vatRatePct, loc)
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
		Name        string  `json:"name"`
		Description string  `json:"description"`
		ValueNet    float64 `json:"value_net"`
		Quantity    int     `json:"quantity"`
		Markup      float64 `json:"markup"`
		Gwarancja   string  `json:"gwarancja"`
		Link        string  `json:"link"`
		Comments    string  `json:"comments"`
	} `json:"items"`
}

func (app *Application) importConfirmHandler(w http.ResponseWriter, r *http.Request) {
	loc := app.localizer(r)
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": loc.T("error.method_not_allowed")})
		return
	}

	ctx := r.Context()
	user := currentUser(r)

	r.Body = http.MaxBytesReader(w, r.Body, importConfirmMaxBodyBytes)
	var payload importConfirmPayload
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": loc.T("import.error_invalid_data")})
		return
	}

	if len(payload.Items) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": loc.T("import.error_no_items")})
		return
	}
	if len(payload.Items) > importer.MaxImportRows {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": loc.Tf("import.error_max_rows", importer.MaxImportRows),
		})
		return
	}

	batch := make([]store.BatchRecordInput, 0, len(payload.Items))
	for i, it := range payload.Items {
		name := importer.SanitizeField(it.Name, 500)
		if name == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{
				"error": loc.Tf("import.error_empty_item_name", i+1),
			})
			return
		}
		if math.IsNaN(it.ValueNet) || math.IsInf(it.ValueNet, 0) || it.ValueNet <= 0 || math.Round(it.ValueNet*100) < 1 {
			writeJSON(w, http.StatusBadRequest, map[string]string{
				"error": loc.Tf("import.error_invalid_item_net", name),
			})
			return
		}
		if it.Quantity <= 0 {
			writeJSON(w, http.StatusBadRequest, map[string]string{
				"error": loc.Tf("import.error_invalid_item_qty", name),
			})
			return
		}
		if math.IsNaN(it.Markup) || math.IsInf(it.Markup, 0) || it.Markup < 0 {
			writeJSON(w, http.StatusBadRequest, map[string]string{
				"error": loc.Tf("import.error_invalid_item_markup", name),
			})
			return
		}
		link, err := model.NormalizeItemLink(it.Link)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{
				"error": loc.Tf("import.error_invalid_item_link", name),
			})
			return
		}

		valueRounded := math.Round(it.ValueNet*100) / 100
		markupRounded := math.Round(it.Markup*100) / 100
		batch = append(batch, store.BatchRecordInput{
			Name:        name,
			Description: model.NormalizeItemDescription(it.Description),
			Value:       fmt.Sprintf("%.2f", valueRounded),
			Quantity:    it.Quantity,
			Markup:      fmt.Sprintf("%.2f", markupRounded),
			Gwarancja:   importer.SanitizeField(it.Gwarancja, 120),
			Link:        link,
			Comments:    importer.SanitizeField(it.Comments, 2000),
		})
	}

	if err := app.store.CreateBatchTx(ctx, user.ID, batch, payload.ReplaceDraft); err != nil {
		app.logger.ErrorContext(ctx, "Failed to import Excel records", slog.Int("userID", user.ID), slog.Any("error", err))
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": loc.T("import.error_save_failed")})
		return
	}

	sourceLabel := filepath.Base(strings.TrimSpace(payload.Filename))
	if sourceLabel == "" || sourceLabel == "." {
		sourceLabel = loc.T("import.default_source_label")
	}
	detail := loc.Tf("activity.import_detail", sourceLabel, len(batch))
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
