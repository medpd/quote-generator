package server

import (
	"crypto/rand"
	"log/slog"
	"net/http"
	"os"
	"strings"

	"github.com/gorilla/sessions"

	"github.com/medpd/quote-generator/internal/model"
)

func currentUser(r *http.Request) *model.User {
	user, _ := r.Context().Value(userContextKey).(*model.User)
	return user
}

func newCookieStore(logger *slog.Logger) *sessions.CookieStore {
	sessionKey := os.Getenv("SESSION_KEY")
	var keyBytes []byte
	if sessionKey == "" {
		keyBytes = make([]byte, 32)
		if _, err := rand.Read(keyBytes); err != nil {
			logger.Error("Failed to generate random session key", slog.Any("error", err))
			os.Exit(1)
		}
		logger.Warn("SESSION_KEY environment variable not set; generated an ephemeral random key (sessions will reset on restart)")
	} else {
		keyBytes = []byte(sessionKey)
		if len(keyBytes) < 32 {
			logger.Warn("SESSION_KEY is less than 32 bytes; use a longer random key in production")
		}
	}

	cookieSecure := strings.EqualFold(os.Getenv("COOKIE_SECURE"), "true") || os.Getenv("COOKIE_SECURE") == "1"

	cookieStore := sessions.NewCookieStore(keyBytes)
	cookieStore.Options = &sessions.Options{
		Path:     "/",
		MaxAge:   0,
		HttpOnly: true,
		Secure:   cookieSecure,
		SameSite: http.SameSiteLaxMode,
	}

	return cookieStore
}
