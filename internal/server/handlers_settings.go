package server

import (
	"log/slog"
	"net/http"
	"strings"

	"github.com/medpd/quote-generator/internal/model"
	"github.com/medpd/quote-generator/internal/pdf"
)

func (app *Application) settingsHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user := currentUser(r)
	loc := app.localizer(r)

	if r.Method == http.MethodPost {
		langRaw := strings.ToLower(strings.TrimSpace(r.FormValue("language")))
		yourCompanyName := r.FormValue("your_company_name")
		clientCompanyName := r.FormValue("client_company_name")
		yourCompanyAddress := r.FormValue("your_company_address")
		yourCompanyEmail := r.FormValue("your_company_email")
		yourCompanyPhone := r.FormValue("your_company_phone")
		yourCompanyVatID := r.FormValue("your_company_vat_id")
		quoteFooter := r.FormValue("quote_footer")
		quotePaymentDetails := r.FormValue("quote_payment_details")
		defaultVATRaw := strings.TrimSpace(r.FormValue("default_vat_rate"))

		if yourCompanyName == "" || clientCompanyName == "" {
			redirectFlash(w, r, "error", "/settings", loc.T("settings.error_company_required"))
			return
		}

		defaultVATValue := formatPercent(model.DefaultVATRate)
		if defaultVATRaw != "" {
			parsedVAT, err := model.ParseVATRate(defaultVATRaw)
			if err != nil {
				redirectFlash(w, r, "error", "/settings", localizeVATError(loc, err))
				return
			}
			defaultVATValue = formatPercent(parsedVAT)
		}

		settings := map[string]string{
			"your_company_name":     yourCompanyName,
			"client_company_name":   clientCompanyName,
			"your_company_address":  yourCompanyAddress,
			"your_company_email":    yourCompanyEmail,
			"your_company_phone":    yourCompanyPhone,
			"your_company_vat_id":   yourCompanyVatID,
			"quote_footer":          quoteFooter,
			"quote_payment_details": quotePaymentDetails,
			"default_vat_rate":      defaultVATValue,
		}
		defaultPDFLayoutRaw := strings.ToLower(strings.TrimSpace(r.FormValue("default_pdf_layout")))
		if defaultPDFLayoutRaw != "" {
			if parsed, ok := pdf.ParseLayout(defaultPDFLayoutRaw); ok {
				settings["default_pdf_layout"] = string(parsed)
			}
		}
		if langRaw != "" && app.bundle().IsSupported(langRaw) {
			settings["language"] = langRaw
			loc = app.bundle().Localizer(langRaw, app.loc)
			app.setLangCookie(w, langRaw)
		}

		oldDefaultVAT, _ := app.store.GetSetting(ctx, "default_vat_rate", user.ID)
		if oldDefaultVAT == "" {
			oldDefaultVAT = formatPercent(model.DefaultVATRate)
		}

		for key, value := range settings {
			if err := app.store.SetSetting(ctx, key, value, user.ID); err != nil {
				app.logger.ErrorContext(ctx, "Error saving setting", slog.String("key", key), slog.Any("error", err))
				http.Error(w, "Error saving settings", http.StatusInternalServerError)
				return
			}
		}

		if oldDefaultVAT != defaultVATValue {
			if err := app.store.ClearEmptyDraftVATRate(ctx, user.ID); err != nil {
				app.logger.WarnContext(ctx, "Failed to clear empty draft VAT override", slog.Any("error", err))
			}
		}

		redirectFlash(w, r, "message", "/settings", loc.T("settings.saved"))
		return
	}

	settings, err := app.store.GetAllSettings(ctx, user.ID)
	if err != nil {
		app.logger.ErrorContext(ctx, "Error loading settings", slog.Any("error", err))
		http.Error(w, "Error loading settings", http.StatusInternalServerError)
		return
	}

	defaultVAT := model.DefaultVATRate
	if raw := settings["default_vat_rate"]; raw != "" {
		if parsed, err := model.ParseVATRate(raw); err == nil {
			defaultVAT = parsed
		}
	}

	defaultPDFLayout, ok := pdf.ParseLayout(settings["default_pdf_layout"])
	if !ok {
		defaultPDFLayout = pdf.LayoutModern
	}

	data := SettingsData{
		BasePageData:        app.basePageData(r, loc, user),
		Language:            loc.Lang(),
		YourCompanyName:     settings["your_company_name"],
		ClientCompanyName:   settings["client_company_name"],
		YourCompanyAddress:  settings["your_company_address"],
		YourCompanyEmail:    settings["your_company_email"],
		YourCompanyPhone:    settings["your_company_phone"],
		YourCompanyVatID:    settings["your_company_vat_id"],
		QuoteFooter:         settings["quote_footer"],
		QuotePaymentDetails: settings["quote_payment_details"],
		DefaultVATRate:      loc.PercentValue(defaultVAT),
		DefaultPDFLayout:    string(defaultPDFLayout),
		Error:               r.URL.Query().Get("error"),
		Message:             r.URL.Query().Get("message"),
	}

	app.render(w, r, "settings.html", data)
}

func (app *Application) settingsChangePasswordHandler(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r, "/settings") {
		return
	}
	ctx := r.Context()
	user := currentUser(r)
	loc := app.localizer(r)

	currentPassword := r.FormValue("current_password")
	newPassword := r.FormValue("new_password")
	confirmPassword := r.FormValue("confirm_password")

	if currentPassword == "" || newPassword == "" {
		redirectFlash(w, r, "error", "/settings", loc.T("settings.error_password_required"))
		return
	}
	if newPassword != confirmPassword {
		redirectFlash(w, r, "error", "/settings", loc.T("settings.error_password_mismatch"))
		return
	}
	if msg := validatePasswordForLocale(newPassword, loc); msg != "" {
		redirectFlash(w, r, "error", "/settings", msg)
		return
	}

	if err := app.store.ChangePassword(ctx, user.ID, currentPassword, newPassword); err != nil {
		app.logger.ErrorContext(ctx, "Failed to change password", slog.Any("error", err))
		redirectFlash(w, r, "error", "/settings", loc.T("settings.error_password_change_failed"))
		return
	}

	redirectFlash(w, r, "message", "/settings", loc.T("settings.password_changed"))
}
