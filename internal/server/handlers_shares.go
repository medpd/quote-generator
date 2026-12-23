package server

import (
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/medpd/quote-generator/internal/model"
	"github.com/medpd/quote-generator/internal/store"
)

func (app *Application) shareQuoteHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user := currentUser(r)
	loc := app.localizer(r)

	switch r.Method {
	case http.MethodGet:
		quoteID, err := strconv.Atoi(r.URL.Query().Get("id"))
		if err != nil || quoteID <= 0 {
			http.Error(w, "Invalid Quote ID", http.StatusBadRequest)
			return
		}

		quote, err := app.store.GetOwnedQuote(ctx, quoteID, user.ID)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				http.Error(w, "Quote not found", http.StatusNotFound)
				return
			}
			app.logger.ErrorContext(ctx, "Failed to fetch quote for sharing", slog.Int("quoteID", quoteID), slog.Any("error", err))
			http.Error(w, "Could not load quote", http.StatusInternalServerError)
			return
		}

		shares, err := app.store.GetQuoteShares(ctx, quoteID, user.ID)
		if err != nil {
			app.logger.ErrorContext(ctx, "Failed to fetch quote shares", slog.Int("quoteID", quoteID), slog.Any("error", err))
			http.Error(w, "Could not load quote shares", http.StatusInternalServerError)
			return
		}

		data := QuoteSharePageData{
			BasePageData: app.basePageData(r, loc, user),
			Quote:        quote,
			Shares:       shares,
			Error:        r.URL.Query().Get("error"),
			Message:      r.URL.Query().Get("message"),
		}
		app.render(w, r, "quote_share.html", data)

	case http.MethodPost:
		quoteID, err := parseFormID(r, "quote_id")
		if err != nil {
			redirectFlash(w, r, "error", "/quotes", loc.T("quotes.error_invalid_id"))
			return
		}

		shareURL := fmt.Sprintf("/share-quote?id=%d", quoteID)
		quote, err := app.store.GetOwnedQuote(ctx, quoteID, user.ID)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				redirectFlash(w, r, "error", "/quotes", loc.T("quotes.error_not_found"))
				return
			}
			app.logger.ErrorContext(ctx, "Failed to verify quote ownership for sharing", slog.Int("quoteID", quoteID), slog.Any("error", err))
			redirectFlash(w, r, "error", "/quotes", loc.T("share.error_share_failed"))
			return
		}

		email := model.NormalizeEmail(r.FormValue("email"))
		if email == "" {
			redirectFlash(w, r, "error", shareURL, loc.T("share.error_email_required"))
			return
		}

		permission := strings.TrimSpace(r.FormValue("permission"))
		if !model.IsValidSharePermission(permission) {
			redirectFlash(w, r, "error", shareURL, loc.T("share.error_invalid_permission"))
			return
		}

		recipient, err := app.store.GetUserByEmail(ctx, email)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				redirectFlash(w, r, "error", shareURL, loc.T("share.error_user_not_found"))
				return
			}
			app.logger.ErrorContext(ctx, "Failed to look up share recipient", slog.String("email", email), slog.Any("error", err))
			redirectFlash(w, r, "error", shareURL, loc.T("share.error_share_failed"))
			return
		}

		if recipient.ID == user.ID {
			redirectFlash(w, r, "error", shareURL, loc.T("share.error_cannot_share_self"))
			return
		}

		updated, err := app.store.ShareQuote(ctx, quoteID, user.ID, recipient.ID, permission)
		if err != nil {
			if errors.Is(err, store.ErrShareSelf) {
				redirectFlash(w, r, "error", shareURL, loc.T("share.error_cannot_share_self"))
				return
			}
			if errors.Is(err, sql.ErrNoRows) {
				redirectFlash(w, r, "error", "/quotes", loc.T("quotes.error_not_found"))
				return
			}
			app.logger.ErrorContext(ctx, "Failed to share quote", slog.Int("quoteID", quoteID), slog.Int("recipientID", recipient.ID), slog.Any("error", err))
			redirectFlash(w, r, "error", shareURL, loc.T("share.error_share_failed"))
			return
		}

		permLabel := loc.SharePermissionLabel(permission)
		detail := fmt.Sprintf("%s → %s (%s)", quote.Name, recipient.Email, permLabel)
		if err := app.store.LogActivity(ctx, user.ID, model.ActionShareQuote, detail); err != nil {
			app.logger.WarnContext(ctx, "activity log failed", "err", err)
		}

		app.logger.InfoContext(ctx, "Quote shared", slog.Int("quoteID", quoteID), slog.Int("recipientID", recipient.ID), slog.String("permission", permission), slog.Bool("updated", updated))
		if updated {
			redirectFlash(w, r, "message", shareURL, loc.Tf("share.updated_success", recipient.Email, permLabel))
			return
		}
		redirectFlash(w, r, "message", shareURL, loc.Tf("share.shared_success", recipient.Email, permLabel))

	default:
		http.Error(w, loc.T("error.method_not_allowed"), http.StatusMethodNotAllowed)
	}
}

func (app *Application) unshareQuoteHandler(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r, "/quotes") {
		return
	}
	ctx := r.Context()
	user := currentUser(r)
	loc := app.localizer(r)

	quoteID, err := parseFormID(r, "quote_id")
	if err != nil {
		redirectFlash(w, r, "error", "/quotes", loc.T("quotes.error_invalid_id"))
		return
	}
	shareURL := fmt.Sprintf("/share-quote?id=%d", quoteID)

	targetUserID, err := parseFormID(r, "target_user_id")
	if err != nil {
		redirectFlash(w, r, "error", shareURL, loc.T("share.error_invalid_user_id"))
		return
	}

	quote, err := app.store.GetOwnedQuote(ctx, quoteID, user.ID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			redirectFlash(w, r, "error", "/quotes", loc.T("quotes.error_not_found"))
			return
		}
		app.logger.ErrorContext(ctx, "Failed to verify quote ownership for unshare", slog.Int("quoteID", quoteID), slog.Any("error", err))
		redirectFlash(w, r, "error", shareURL, loc.T("share.error_revoke_failed"))
		return
	}

	targetEmail, err := app.store.UnshareQuote(ctx, quoteID, user.ID, targetUserID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			redirectFlash(w, r, "error", shareURL, loc.T("share.error_user_not_found"))
			return
		}
		app.logger.ErrorContext(ctx, "Failed to revoke quote share", slog.Int("quoteID", quoteID), slog.Int("targetUserID", targetUserID), slog.Any("error", err))
		redirectFlash(w, r, "error", shareURL, loc.T("share.error_revoke_failed"))
		return
	}

	detail := fmt.Sprintf("%s ← %s", quote.Name, targetEmail)
	if err := app.store.LogActivity(ctx, user.ID, model.ActionUnshareQuote, detail); err != nil {
		app.logger.WarnContext(ctx, "activity log failed", "err", err)
	}

	app.logger.InfoContext(ctx, "Quote share revoked", slog.Int("quoteID", quoteID), slog.Int("targetUserID", targetUserID))
	redirectFlash(w, r, "message", shareURL, loc.Tf("share.revoked_success", targetEmail))
}

func (app *Application) leaveSharedQuoteHandler(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r, "/quotes?scope=shared") {
		return
	}
	ctx := r.Context()
	user := currentUser(r)
	loc := app.localizer(r)

	quoteID, err := parseFormID(r, "quote_id")
	if err != nil {
		redirectFlash(w, r, "error", "/quotes?scope=shared", loc.T("quotes.error_invalid_id"))
		return
	}

	if err := app.store.LeaveSharedQuote(ctx, quoteID, user.ID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			redirectFlash(w, r, "error", "/quotes?scope=shared", loc.T("quotes.error_not_found"))
			return
		}
		app.logger.ErrorContext(ctx, "Failed to leave shared quote", slog.Int("quoteID", quoteID), slog.Any("error", err))
		redirectFlash(w, r, "error", "/quotes?scope=shared", loc.T("share.error_leave_failed"))
		return
	}

	app.logger.InfoContext(ctx, "User left shared quote", slog.Int("quoteID", quoteID), slog.Int("userID", user.ID))
	redirectFlash(w, r, "message", "/quotes?scope=shared", loc.T("share.left_success"))
}
