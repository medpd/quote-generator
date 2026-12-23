package server

import (
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/medpd/quote-generator/internal/i18n"
	"github.com/medpd/quote-generator/internal/model"
	"github.com/medpd/quote-generator/internal/store"
)

const maxAdminRecentQuotes = 8

func (app *Application) adminBasePageData(r *http.Request, loc *i18n.Localizer, user *model.User) BasePageData {
	base := app.basePageData(r, loc, user)
	if r != nil && r.URL != nil {
		raw := r.URL.RequestURI()
		if !strings.HasPrefix(raw, "/admin") {
			if !strings.HasPrefix(raw, "/") {
				raw = "/" + raw
			}
			raw = "/admin" + raw
		}
		base.CurrentPath = safeRedirectPath(raw)
	}
	return base
}

func adminReturnPath(raw, fallback string) string {
	if strings.TrimSpace(raw) == "" {
		return fallback
	}
	p := safeRedirectPath(raw)
	if p == "/admin" || strings.HasPrefix(p, "/admin/") || strings.HasPrefix(p, "/admin?") {
		return p
	}
	return fallback
}

func parseQuoteIDs(r *http.Request) []int {
	if err := r.ParseForm(); err != nil {
		return nil
	}
	seen := make(map[int]struct{})
	var ids []int
	addToken := func(tok string) {
		for _, part := range strings.Split(tok, ",") {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			id, err := strconv.Atoi(part)
			if err != nil || id <= 0 {
				continue
			}
			if _, ok := seen[id]; ok {
				continue
			}
			seen[id] = struct{}{}
			ids = append(ids, id)
		}
	}
	for _, v := range r.Form["quote_ids"] {
		addToken(v)
	}
	for _, v := range r.Form["quote_id"] {
		addToken(v)
	}
	return ids
}

func (app *Application) adminHandler(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	ctx := r.Context()
	user := currentUser(r)
	loc := app.localizer(r)

	stats, err := app.store.GetAdminStats(ctx)
	if err != nil {
		app.logger.ErrorContext(ctx, "Admin failed to load overview stats", slog.Any("error", err))
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}

	users, err := app.store.GetAdminUsers(ctx)
	if err != nil {
		app.logger.ErrorContext(ctx, "Admin failed to get admin users", slog.Any("error", err))
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}

	quotes, err := app.store.GetAdminQuotes(ctx)
	if err != nil {
		app.logger.ErrorContext(ctx, "Admin failed to get admin quotes", slog.Any("error", err))
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}
	if len(quotes) > maxAdminRecentQuotes {
		quotes = quotes[:maxAdminRecentQuotes]
	}

	registrationOpen, err := app.store.IsRegistrationOpen(ctx)
	if err != nil {
		app.logger.ErrorContext(ctx, "Admin failed to check registration status", slog.Any("error", err))
		registrationOpen = false
	}

	data := AdminPageData{
		BasePageData:     app.adminBasePageData(r, loc, user),
		ActiveTab:        "overview",
		CurrentUserID:    user.ID,
		CurrentUserEmail: user.Email,
		Stats:            stats,
		RegistrationOpen: registrationOpen,
		RecentQuotes:     quotes,
		Users:            users,
		Error:            r.URL.Query().Get("error"),
		Message:          r.URL.Query().Get("message"),
	}
	app.render(w, r, "admin.html", data)
}

func (app *Application) adminUsersHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user := currentUser(r)
	loc := app.localizer(r)

	allUsers, err := app.store.GetAdminUsers(ctx)
	if err != nil {
		app.logger.ErrorContext(ctx, "Admin failed to get all users", slog.Any("error", err))
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}

	totalCount := len(allUsers)
	adminCount := 0
	for _, u := range allUsers {
		if u.IsAdmin {
			adminCount++
		}
	}
	memberCount := totalCount - adminCount

	roleFilter := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("role")))
	if roleFilter != "admin" && roleFilter != "user" {
		roleFilter = ""
	}
	searchQuery := strings.TrimSpace(r.URL.Query().Get("q"))
	searchLower := strings.ToLower(searchQuery)

	filteredUsers := make([]model.AdminUser, 0, len(allUsers))
	for _, u := range allUsers {
		if roleFilter == "admin" && !u.IsAdmin {
			continue
		}
		if roleFilter == "user" && u.IsAdmin {
			continue
		}
		if searchLower != "" {
			matchesEmail := strings.Contains(strings.ToLower(u.Email), searchLower)
			matchesID := strconv.Itoa(u.ID) == searchQuery
			if !matchesEmail && !matchesID {
				continue
			}
		}
		filteredUsers = append(filteredUsers, u)
	}

	registrationOpen, err := app.store.IsRegistrationOpen(ctx)
	if err != nil {
		app.logger.ErrorContext(ctx, "Admin failed to check registration status", slog.Any("error", err))
		registrationOpen = false
	}

	data := AdminUsersData{
		BasePageData:     app.adminBasePageData(r, loc, user),
		ActiveTab:        "users",
		CurrentUserID:    user.ID,
		Users:            filteredUsers,
		TotalUsersCount:  totalCount,
		AdminUsersCount:  adminCount,
		MemberUsersCount: memberCount,
		RoleFilter:       roleFilter,
		SearchQuery:      searchQuery,
		Error:            r.URL.Query().Get("error"),
		Message:          r.URL.Query().Get("message"),
		RegistrationOpen: registrationOpen,
	}

	app.render(w, r, "admin_users.html", data)
}

func (app *Application) adminDeleteUserHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	loc := app.localizer(r)
	if !requirePost(w, r, "/admin/users") {
		return
	}
	returnTo := adminReturnPath(r.FormValue("return_to"), "/admin/users")

	userID, err := parseFormID(r, "user_id")
	if err != nil {
		redirectFlash(w, r, "error", returnTo, loc.T("admin_users.error_invalid_id"))
		return
	}

	loggedInUser := currentUser(r)
	if loggedInUser.ID == userID {
		redirectFlash(w, r, "error", returnTo, loc.T("admin_users.error_cannot_delete_self"))
		return
	}

	err = app.store.DeleteUser(ctx, userID)
	if err != nil {
		app.logger.ErrorContext(ctx, "Failed to delete user", slog.Int("userID", userID), slog.Any("error", err))
		redirectFlash(w, r, "error", returnTo, loc.T("admin_users.error_delete_failed"))
		return
	}

	redirectFlash(w, r, "message", returnTo, loc.T("admin_users.deleted"))
}

func (app *Application) adminResetPasswordHandler(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r, "/admin/users") {
		return
	}
	ctx := r.Context()
	loc := app.localizer(r)
	returnTo := adminReturnPath(r.FormValue("return_to"), "/admin/users")

	userID, err := parseFormID(r, "user_id")
	if err != nil {
		redirectFlash(w, r, "error", returnTo, loc.T("admin_users.error_invalid_id"))
		return
	}

	newPassword := r.FormValue("new_password")
	if msg := validatePasswordForLocale(newPassword, loc); msg != "" {
		redirectFlash(w, r, "error", returnTo, msg)
		return
	}

	err = app.store.SetUserPassword(ctx, userID, newPassword)
	if err != nil {
		app.logger.ErrorContext(ctx, "Failed to reset password", slog.Int("userID", userID), slog.Any("error", err))
		redirectFlash(w, r, "error", returnTo, loc.T("admin_users.error_reset_failed"))
		return
	}

	redirectFlash(w, r, "message", returnTo, loc.T("admin_users.password_reset"))
}

func (app *Application) adminCreateUserHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user := currentUser(r)
	loc := app.localizer(r)

	switch r.Method {
	case http.MethodGet:
		data := AdminPageData{
			BasePageData:     app.adminBasePageData(r, loc, user),
			ActiveTab:        "users",
			CurrentUserID:    user.ID,
			CurrentUserEmail: user.Email,
			Error:            r.URL.Query().Get("error"),
			Message:          r.URL.Query().Get("message"),
		}
		app.render(w, r, "admin_create_user.html", data)
	case http.MethodPost:
		email := model.NormalizeEmail(r.FormValue("email"))
		password := r.FormValue("password")
		isAdmin := r.FormValue("is_admin") == "on"
		rawReturnTo := strings.TrimSpace(r.FormValue("return_to"))

		errTarget := "/admin/users/create"
		okTarget := "/admin/users"
		if rawReturnTo != "" {
			dest := adminReturnPath(rawReturnTo, "/admin/users")
			errTarget = dest
			okTarget = dest
		}

		if email == "" || password == "" {
			redirectFlash(w, r, "error", errTarget, loc.T("auth.error_email_password_required"))
			return
		}

		if msg := validatePasswordForLocale(password, loc); msg != "" {
			redirectFlash(w, r, "error", errTarget, msg)
			return
		}

		if err := app.store.CreateUserAdmin(ctx, email, password, isAdmin); err != nil {
			app.logger.ErrorContext(ctx, "Admin failed to create user", slog.Any("error", err))
			if errors.Is(err, store.ErrEmailExists) {
				redirectFlash(w, r, "error", errTarget, loc.T("auth.error_email_exists"))
				return
			}
			redirectFlash(w, r, "error", errTarget, loc.T("admin_create.error_failed"))
			return
		}

		created, err := app.store.GetUserByEmail(ctx, email)
		if err != nil {
			app.logger.ErrorContext(ctx, "Could not retrieve user after admin creation", slog.Any("error", err))
		} else {
			app.store.SeedSettings(ctx, created.ID, app.defaultSettingsOverrides(loc))
		}

		redirectFlash(w, r, "message", okTarget, loc.T("admin_create.created"))
	default:
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
	}
}

func (app *Application) adminAllQuotesHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user := currentUser(r)
	loc := app.localizer(r)

	allQuotes, err := app.store.GetAdminQuotes(ctx)
	if err != nil {
		app.logger.ErrorContext(ctx, "Admin failed to get all quotes", slog.Any("error", err))
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}

	users, err := app.store.GetAdminUsers(ctx)
	if err != nil {
		app.logger.ErrorContext(ctx, "Admin failed to get users for quotes filter", slog.Any("error", err))
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}

	statusFilter := r.URL.Query().Get("status")
	if !model.IsValidQuoteStatus(statusFilter) {
		statusFilter = ""
	}

	ownerFilter := strings.TrimSpace(r.URL.Query().Get("owner"))
	if ownerFilter == "" {
		ownerFilter = strings.TrimSpace(r.URL.Query().Get("user_id"))
	}
	ownerFilterID := 0
	ownerFilterLabel := ""
	switch ownerFilter {
	case "", "mine", "others":
		// Supported preset filters.
	default:
		if parsed, convErr := strconv.Atoi(ownerFilter); convErr == nil && parsed > 0 {
			found := false
			for _, u := range users {
				if u.ID == parsed {
					ownerFilterID = parsed
					ownerFilterLabel = u.Email
					found = true
					break
				}
			}
			if !found {
				ownerFilter = ""
			}
		} else {
			ownerFilter = ""
		}
	}

	searchQuery := strings.TrimSpace(r.URL.Query().Get("q"))
	searchLower := strings.ToLower(searchQuery)

	var countAll, countActive, countWon, countArchived int
	filteredQuotes := make([]model.AdminQuote, 0, len(allQuotes))
	for _, q := range allQuotes {
		switch ownerFilter {
		case "mine":
			if q.UserID != user.ID {
				continue
			}
		case "others":
			if q.UserID == user.ID {
				continue
			}
		default:
			if ownerFilterID > 0 && q.UserID != ownerFilterID {
				continue
			}
		}

		if searchLower != "" {
			matches := strings.Contains(strings.ToLower(q.Name), searchLower) ||
				strings.Contains(strings.ToLower(q.QuoteNumber), searchLower) ||
				strings.Contains(strings.ToLower(q.ClientCompanyName), searchLower) ||
				strings.Contains(strings.ToLower(q.OwnerEmail), searchLower) ||
				strconv.Itoa(q.ID) == searchQuery
			if !matches {
				continue
			}
		}

		countAll++
		switch q.Status {
		case model.QuoteStatusWon:
			countWon++
		case model.QuoteStatusArchived:
			countArchived++
		default:
			countActive++
		}

		if statusFilter == "" || q.Status == statusFilter {
			filteredQuotes = append(filteredQuotes, q)
		}
	}

	data := AdminQuotesData{
		BasePageData:     app.adminBasePageData(r, loc, user),
		ActiveTab:        "quotes",
		CurrentUserID:    user.ID,
		CurrentUserEmail: user.Email,
		Quotes:           filteredQuotes,
		Users:            users,
		OwnerFilter:      ownerFilter,
		OwnerFilterLabel: ownerFilterLabel,
		StatusFilter:     statusFilter,
		SearchQuery:      searchQuery,
		CountAll:         countAll,
		CountActive:      countActive,
		CountWon:         countWon,
		CountArchived:    countArchived,
		TotalSystemCount: len(allQuotes),
		Error:            r.URL.Query().Get("error"),
		Message:          r.URL.Query().Get("message"),
	}

	app.render(w, r, "admin_quotes.html", data)
}

func (app *Application) adminTransferQuoteHandler(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r, "/admin/quotes") {
		return
	}
	ctx := r.Context()
	user := currentUser(r)
	loc := app.localizer(r)
	returnTo := adminReturnPath(r.FormValue("return_to"), "/admin/quotes")

	quoteIDs := parseQuoteIDs(r)
	if len(quoteIDs) == 0 {
		redirectFlash(w, r, "error", returnTo, loc.T("admin_quotes.error_no_quotes_selected"))
		return
	}

	targetUserID, err := parseFormID(r, "target_user_id")
	if err != nil {
		redirectFlash(w, r, "error", returnTo, loc.T("admin_users.error_invalid_id"))
		return
	}

	targetUser, err := app.store.GetUserByID(ctx, targetUserID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			redirectFlash(w, r, "error", returnTo, loc.T("admin_users.error_not_found"))
			return
		}
		app.logger.ErrorContext(ctx, "Admin failed to load transfer target user", slog.Int("targetUserID", targetUserID), slog.Any("error", err))
		redirectFlash(w, r, "error", returnTo, loc.T("admin_quotes.error_transfer_failed"))
		return
	}

	clearShares := r.FormValue("clear_shares") == "on"
	transferred, skipped, err := app.store.TransferQuotesTx(ctx, quoteIDs, targetUserID, clearShares)
	if err != nil {
		switch {
		case errors.Is(err, store.ErrUserNotFound):
			redirectFlash(w, r, "error", returnTo, loc.T("admin_users.error_not_found"))
		case errors.Is(err, store.ErrQuoteNotFound):
			redirectFlash(w, r, "error", returnTo, loc.T("quotes.error_not_found"))
		default:
			app.logger.ErrorContext(ctx, "Admin failed to transfer quotes",
				slog.Int("adminID", user.ID),
				slog.Int("targetUserID", targetUserID),
				slog.Any("quoteIDs", quoteIDs),
				slog.Bool("clearShares", clearShares),
				slog.Any("error", err),
			)
			redirectFlash(w, r, "error", returnTo, loc.T("admin_quotes.error_transfer_failed"))
		}
		return
	}

	if transferred == 0 && skipped > 0 {
		if len(quoteIDs) == 1 {
			redirectFlash(w, r, "error", returnTo, loc.Tf("admin_quotes.error_already_owned", targetUser.Email))
			return
		}
		redirectFlash(w, r, "error", returnTo, loc.Tf("admin_quotes.error_all_already_owned", targetUser.Email))
		return
	}

	app.logger.InfoContext(ctx, "Admin transferred quote ownership",
		slog.Int("adminID", user.ID),
		slog.Int("targetUserID", targetUserID),
		slog.Int("transferred", transferred),
		slog.Int("skipped", skipped),
		slog.Bool("clearShares", clearShares),
		slog.Any("quoteIDs", quoteIDs),
	)

	var msg string
	switch {
	case len(quoteIDs) == 1 && targetUserID == user.ID:
		msg = loc.Tf("admin_quotes.taken_single", quoteIDs[0])
	case len(quoteIDs) == 1:
		msg = loc.Tf("admin_quotes.transferred_single", quoteIDs[0], targetUser.Email)
	case skipped > 0:
		msg = loc.Tf("admin_quotes.transferred_bulk_partial", transferred, targetUser.Email, skipped)
	default:
		msg = loc.Tf("admin_quotes.transferred_bulk", transferred, targetUser.Email)
	}
	redirectFlash(w, r, "message", returnTo, msg)
}

func (app *Application) adminCopyQuoteHandler(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r, "/admin/quotes") {
		return
	}
	ctx := r.Context()
	user := currentUser(r)
	loc := app.localizer(r)
	returnTo := adminReturnPath(r.FormValue("return_to"), "/admin/quotes")

	quoteIDs := parseQuoteIDs(r)
	if len(quoteIDs) == 0 {
		redirectFlash(w, r, "error", returnTo, loc.T("admin_quotes.error_no_quotes_selected"))
		return
	}

	targetUserID := user.ID
	if strings.TrimSpace(r.FormValue("target_user_id")) != "" {
		parsedID, err := parseFormID(r, "target_user_id")
		if err != nil {
			redirectFlash(w, r, "error", returnTo, loc.T("admin_users.error_invalid_id"))
			return
		}
		targetUserID = parsedID
	}

	targetUser, err := app.store.GetUserByID(ctx, targetUserID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			redirectFlash(w, r, "error", returnTo, loc.T("admin_users.error_not_found"))
			return
		}
		app.logger.ErrorContext(ctx, "Admin failed to load copy target user", slog.Int("targetUserID", targetUserID), slog.Any("error", err))
		redirectFlash(w, r, "error", returnTo, loc.T("admin_quotes.error_copy_failed"))
		return
	}

	newIDs, err := app.store.CopyQuotesTx(ctx, quoteIDs, targetUserID)
	if err != nil {
		switch {
		case errors.Is(err, store.ErrUserNotFound):
			redirectFlash(w, r, "error", returnTo, loc.T("admin_users.error_not_found"))
		case errors.Is(err, store.ErrQuoteNotFound):
			redirectFlash(w, r, "error", returnTo, loc.T("quotes.error_not_found"))
		default:
			app.logger.ErrorContext(ctx, "Admin failed to copy quotes",
				slog.Int("adminID", user.ID),
				slog.Int("targetUserID", targetUserID),
				slog.Any("quoteIDs", quoteIDs),
				slog.Any("error", err),
			)
			redirectFlash(w, r, "error", returnTo, loc.T("admin_quotes.error_copy_failed"))
		}
		return
	}

	app.logger.InfoContext(ctx, "Admin copied quotes",
		slog.Int("adminID", user.ID),
		slog.Int("targetUserID", targetUserID),
		slog.Any("sourceQuoteIDs", quoteIDs),
		slog.Any("newQuoteIDs", newIDs),
	)

	var msg string
	switch {
	case len(newIDs) == 1 && targetUserID == user.ID:
		msg = loc.Tf("admin_quotes.copied_self_single", quoteIDs[0])
	case len(newIDs) == 1:
		msg = loc.Tf("admin_quotes.copied_single", quoteIDs[0], targetUser.Email)
	default:
		msg = loc.Tf("admin_quotes.copied_bulk", len(newIDs), targetUser.Email)
	}
	redirectFlash(w, r, "message", returnTo, msg)
}

func (app *Application) adminImportQuoteHandler(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r, "/admin/quotes") {
		return
	}
	ctx := r.Context()
	user := currentUser(r)
	loc := app.localizer(r)
	returnTo := adminReturnPath(r.FormValue("return_to"), "/admin/quotes")

	quoteID, err := parseFormID(r, "quote_id")
	if err != nil {
		redirectFlash(w, r, "error", returnTo, loc.T("quotes.error_invalid_id"))
		return
	}

	targetUserID := user.ID
	if strings.TrimSpace(r.FormValue("target_user_id")) != "" {
		parsedID, parseErr := parseFormID(r, "target_user_id")
		if parseErr != nil {
			redirectFlash(w, r, "error", returnTo, loc.T("admin_users.error_invalid_id"))
			return
		}
		targetUserID = parsedID
	}

	newQuoteID, err := app.store.CopyQuote(ctx, quoteID, targetUserID)
	if err != nil {
		switch {
		case errors.Is(err, store.ErrUserNotFound):
			redirectFlash(w, r, "error", returnTo, loc.T("admin_users.error_not_found"))
		case errors.Is(err, store.ErrQuoteNotFound):
			redirectFlash(w, r, "error", returnTo, loc.T("quotes.error_not_found"))
		default:
			app.logger.ErrorContext(ctx, "Admin failed to import quote", slog.Int("quoteID", quoteID), slog.Int("targetUserID", targetUserID), slog.Any("error", err))
			redirectFlash(w, r, "error", returnTo, loc.T("admin_quotes.error_import_failed"))
		}
		return
	}

	app.logger.InfoContext(ctx, "Admin imported quote", slog.Int("originalQuoteID", quoteID), slog.Int64("newQuoteID", newQuoteID), slog.Int("targetUserID", targetUserID), slog.Int("adminID", user.ID))
	redirectFlash(w, r, "message", returnTo, loc.T("admin_quotes.imported"))
}

func (app *Application) adminDeleteQuoteHandler(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r, "/admin/quotes") {
		return
	}
	ctx := r.Context()
	user := currentUser(r)
	loc := app.localizer(r)
	returnTo := adminReturnPath(r.FormValue("return_to"), "/admin/quotes")

	quoteID, err := parseFormID(r, "quote_id")
	if err != nil {
		redirectFlash(w, r, "error", returnTo, loc.T("quotes.error_invalid_id"))
		return
	}

	if err := app.store.AdminDeleteQuote(ctx, quoteID); err != nil {
		if errors.Is(err, store.ErrQuoteNotFound) {
			redirectFlash(w, r, "error", returnTo, loc.T("quotes.error_not_found"))
			return
		}
		app.logger.ErrorContext(ctx, "Admin failed to delete quote", slog.Int("quoteID", quoteID), slog.Int("adminID", user.ID), slog.Any("error", err))
		redirectFlash(w, r, "error", returnTo, loc.T("admin_quotes.error_delete_failed"))
		return
	}

	app.logger.InfoContext(ctx, "Admin deleted quote", slog.Int("quoteID", quoteID), slog.Int("adminID", user.ID))
	redirectFlash(w, r, "message", returnTo, loc.Tf("admin_quotes.deleted", quoteID))
}

func (app *Application) adminToggleAdminHandler(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r, "/admin/users") {
		return
	}
	ctx := r.Context()
	loc := app.localizer(r)
	returnTo := adminReturnPath(r.FormValue("return_to"), "/admin/users")

	userID, err := parseFormID(r, "user_id")
	if err != nil {
		redirectFlash(w, r, "error", returnTo, loc.T("admin_users.error_invalid_id"))
		return
	}

	loggedInUser := currentUser(r)
	if loggedInUser.ID == userID {
		redirectFlash(w, r, "error", returnTo, loc.T("admin_users.error_cannot_toggle_self"))
		return
	}

	userToUpdate, err := app.store.GetUserByID(ctx, userID)
	if err != nil {
		redirectFlash(w, r, "error", returnTo, loc.T("admin_users.error_not_found"))
		return
	}

	userToUpdate.IsAdmin = !userToUpdate.IsAdmin

	err = app.store.UpdateUserAdmin(ctx, *userToUpdate)
	if err != nil {
		app.logger.ErrorContext(ctx, "Failed to toggle admin status", slog.Int("userID", userID), slog.Any("error", err))
		redirectFlash(w, r, "error", returnTo, loc.T("admin_users.error_update_failed"))
		return
	}

	redirectFlash(w, r, "message", returnTo, loc.T("admin_users.admin_updated"))
}

func (app *Application) adminToggleRegistrationHandler(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r, "/admin/users") {
		return
	}
	ctx := r.Context()
	loc := app.localizer(r)
	returnTo := adminReturnPath(r.FormValue("return_to"), "/admin/users")

	open := r.FormValue("registration_open") == "on"
	err := app.store.SetRegistrationOpen(ctx, open)
	if err != nil {
		app.logger.ErrorContext(ctx, "Failed to toggle registration", slog.Any("error", err))
		redirectFlash(w, r, "error", returnTo, loc.T("admin_users.error_registration_failed"))
		return
	}

	msg := loc.T("admin_users.registration_disabled_msg")
	if open {
		msg = loc.T("admin_users.registration_enabled_msg")
	}
	redirectFlash(w, r, "message", returnTo, msg)
}
