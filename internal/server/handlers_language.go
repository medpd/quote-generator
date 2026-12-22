package server

import (
	"log/slog"
	"net/http"
	"net/url"
	"strings"

	"github.com/medpd/quote-generator/internal/i18n"
	"github.com/medpd/quote-generator/internal/model"
)

func (app *Application) languageHandler(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r, "/") {
		return
	}

	lang := strings.ToLower(strings.TrimSpace(r.FormValue("lang")))
	redirect := safeRedirectPath(r.FormValue("redirect"))
	if strings.TrimSpace(r.FormValue("redirect")) == "" {
		if ref := r.Referer(); ref != "" {
			if u, err := url.Parse(ref); err == nil {
				redirect = safeRedirectPath(u.RequestURI())
			}
		}
	}

	if app.bundle().IsSupported(lang) {
		app.setLangCookie(w, lang)

		if session, err := app.sessions.Get(r, "session-name"); err == nil {
			var userID int
			if id, ok := session.Values["user_id"].(int); ok && id > 0 {
				userID = id
			} else if u, ok := session.Values["user"].(*model.User); ok && u != nil && u.ID > 0 {
				userID = u.ID
			}
			if userID > 0 && app.store != nil {
				if err := app.store.SetSetting(r.Context(), "language", lang, userID); err != nil {
					app.logger.WarnContext(r.Context(), "Failed to persist user language preference", slog.Int("userID", userID), slog.String("lang", lang), slog.Any("error", err))
				}
			}
		}
	}

	http.Redirect(w, r, redirect, http.StatusSeeOther)
}

func safeRedirectPath(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || !strings.HasPrefix(raw, "/") || strings.HasPrefix(raw, "//") {
		return "/"
	}
	if strings.ContainsAny(raw, "\\\r\n") {
		return "/"
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "" || u.Host != "" || u.Opaque != "" {
		return "/"
	}
	if !strings.HasPrefix(u.Path, "/") || strings.HasPrefix(u.Path, "//") {
		return "/"
	}

	q := u.Query()
	q.Del("error")
	q.Del("message")
	u.RawQuery = q.Encode()
	u.Fragment = ""

	res := u.RequestURI()
	if res == "" || !strings.HasPrefix(res, "/") || strings.HasPrefix(res, "//") {
		return "/"
	}
	return res
}

func editorJSConfig(loc *i18n.Localizer) map[string]any {
	cfg := loc.JSFormatConfig()
	cfg["strings"] = map[string]string{
		"invalidGross":           loc.T("js.invalid_gross"),
		"invalidNet":             loc.T("js.invalid_net"),
		"valueRequired":          loc.T("js.value_required"),
		"reorderSaved":           loc.T("js.reorder_saved"),
		"reorderFailed":          loc.T("js.reorder_failed"),
		"importConfirm":          loc.T("js.import_confirm"),
		"importConfirmCount":     loc.T("js.import_confirm_count"),
		"importLayoutKalkulator": loc.T("js.import_layout_kalkulator"),
		"importLayoutTable":      loc.T("js.import_layout_table"),
		"importLayoutNone":       loc.T("js.import_layout_none"),
		"importSkippedTitle":     loc.T("js.import_skipped_title"),
		"importSkippedRow":       loc.T("js.import_skipped_row"),
		"importSkippedMore":      loc.T("js.import_skipped_more"),
		"importLoading":          loc.T("js.import_loading"),
		"importImporting":        loc.T("js.import_importing"),
		"importReadError":        loc.T("js.import_read_error"),
		"importReadFailed":       loc.T("js.import_read_failed"),
		"importSaveError":        loc.T("js.import_save_error"),
		"importSaveFailed":       loc.T("js.import_save_failed"),
		"importSheetCount":       loc.T("js.import_sheet_count"),
		"importSuccess":          loc.T("js.import_success"),
		"importDefaultFile":      loc.T("js.import_default_file"),
	}
	return cfg
}

func printJSConfig(loc *i18n.Localizer) map[string]any {
	cfg := loc.JSFormatConfig()
	cfg["strings"] = map[string]string{
		"pageCounterPrefix": loc.T("print.page_counter_prefix"),
		"pageCounterOf":     loc.T("print.page_counter_of"),
		"pageCounterProbe":  loc.T("print.page_counter_probe"),
	}
	return cfg
}
