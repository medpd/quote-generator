package server

import (
	"net/http"

	"github.com/medpd/quote-generator/internal/importer"
)

func (app *Application) routes() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("/login", app.rateLimitAuthPost(app.loginHandler))
	mux.HandleFunc("/signup", app.rateLimitAuthPost(app.signupHandler))
	mux.HandleFunc("/logout", app.logoutHandler)
	mux.HandleFunc("/language", app.languageHandler)
	mux.HandleFunc("/health", app.healthHandler)
	mux.HandleFunc("/favicon.ico", faviconHandler)
	mux.HandleFunc("/static/app.css", appCSSHandler)

	mux.Handle("/", app.requireLogin(http.HandlerFunc(app.dashboardHandler)))
	mux.Handle("/new", app.requireLogin(http.HandlerFunc(app.indexHandler)))
	mux.Handle("/add", app.requireLogin(http.HandlerFunc(app.addHandler)))
	mux.Handle("/edit", app.requireLogin(http.HandlerFunc(app.editHandler)))
	mux.Handle("/update", app.requireLogin(http.HandlerFunc(app.updateHandler)))
	mux.Handle("/delete", app.requireLogin(http.HandlerFunc(app.deleteHandler)))
	mux.Handle("/reorder", app.requireLogin(http.HandlerFunc(app.reorderHandler)))
	mux.Handle("/clear-draft", app.requireLogin(http.HandlerFunc(app.clearDraftHandler)))
	mux.Handle("/draft-vat", app.requireLogin(http.HandlerFunc(app.draftVATHandler)))
	mux.Handle("/import/template.xlsx", app.requireLogin(http.HandlerFunc(app.importTemplateHandler)))
	mux.Handle("/import/preview", app.requireLogin(http.HandlerFunc(app.importPreviewHandler)))
	mux.Handle("/import/excel", app.requireLogin(http.HandlerFunc(app.importConfirmHandler)))
	mux.Handle("/settings", app.requireLogin(http.HandlerFunc(app.settingsHandler)))
	mux.Handle(
		"/settings/change-password",
		app.requireLogin(http.HandlerFunc(app.settingsChangePasswordHandler)),
	)
	mux.Handle("/save-quote", app.requireLogin(http.HandlerFunc(app.saveQuoteHandler)))
	mux.Handle("/clients", app.requireLogin(http.HandlerFunc(app.clientsHandler)))
	mux.Handle("/clients/create", app.requireLogin(http.HandlerFunc(app.createClientHandler)))
	mux.Handle("/clients/update", app.requireLogin(http.HandlerFunc(app.updateClientHandler)))
	mux.Handle("/clients/delete", app.requireLogin(http.HandlerFunc(app.deleteClientHandler)))
	mux.Handle("/clients/start-quote", app.requireLogin(http.HandlerFunc(app.startQuoteForClientHandler)))
	mux.Handle("/clients/import-legacy", app.requireLogin(http.HandlerFunc(app.importLegacyClientsHandler)))
	mux.Handle("/quotes", app.requireLogin(http.HandlerFunc(app.quotesHandler)))
	mux.Handle("/load-quote", app.requireLogin(http.HandlerFunc(app.loadQuoteHandler)))
	mux.Handle("/delete-quote", app.requireLogin(http.HandlerFunc(app.deleteQuoteHandler)))
	mux.Handle(
		"/duplicate-quote",
		app.requireLogin(http.HandlerFunc(app.duplicateQuoteHandler)),
	)
	mux.Handle("/quote-status", app.requireLogin(http.HandlerFunc(app.updateQuoteStatusHandler)))
	mux.Handle("/quote-versions", app.requireLogin(http.HandlerFunc(app.quoteVersionsHandler)))
	mux.Handle("/share-quote", app.requireLogin(http.HandlerFunc(app.shareQuoteHandler)))
	mux.Handle("/unshare-quote", app.requireLogin(http.HandlerFunc(app.unshareQuoteHandler)))
	mux.Handle("/leave-shared-quote", app.requireLogin(http.HandlerFunc(app.leaveSharedQuoteHandler)))
	mux.Handle("/print-quote", app.requireLogin(http.HandlerFunc(app.printQuoteHandler)))
	mux.Handle("/print-quote-alt", app.requireLogin(http.HandlerFunc(app.printQuoteAltHandler)))
	mux.Handle("/pdf-quote", app.requireLogin(http.HandlerFunc(app.pdfPreviewHandler)))
	mux.Handle("/export-quote-pdf", app.requireLogin(http.HandlerFunc(app.exportQuotePDFHandler)))
	mux.Handle("/export-quote-excel", app.requireLogin(http.HandlerFunc(app.exportQuoteExcelHandler)))
	mux.Handle(
		"/export-quotes-csv",
		app.requireLogin(http.HandlerFunc(app.exportQuotesCSVHandler)),
	)

	adminMux := http.NewServeMux()
	adminMux.HandleFunc("/users", app.adminUsersHandler)
	adminMux.HandleFunc("/users/delete", app.adminDeleteUserHandler)
	adminMux.HandleFunc("/users/reset-password", app.adminResetPasswordHandler)
	adminMux.HandleFunc("/users/create", app.adminCreateUserHandler)
	adminMux.HandleFunc("/users/toggle-admin", app.adminToggleAdminHandler)
	adminMux.HandleFunc("/users/toggle-registration", app.adminToggleRegistrationHandler)
	adminMux.HandleFunc("/quotes", app.adminAllQuotesHandler)
	adminMux.HandleFunc("/quotes/import", app.adminImportQuoteHandler)
	adminMux.HandleFunc("/quotes/transfer", app.adminTransferQuoteHandler)
	adminMux.HandleFunc("/quotes/copy", app.adminCopyQuoteHandler)
	adminMux.HandleFunc("/quotes/delete", app.adminDeleteQuoteHandler)
	adminMux.HandleFunc("/", app.adminHandler)

	adminHandler := http.StripPrefix("/admin", adminMux)
	mux.Handle("/admin/", app.requireLogin(app.requireAdmin(adminHandler)))

	routeBodyLimits := map[string]int64{
		"/import/preview": importer.MaxExcelUploadBytes,
		"/import/excel":   importConfirmMaxBodyBytes,
	}

	return requestIDMiddleware(
		app.accessLog(
			app.recoverPanic(
				securityHeaders(
					requireSameOrigin(
						limitRequestBody(defaultMaxBodyBytes, routeBodyLimits)(mux),
					),
				),
			),
		),
	)
}
