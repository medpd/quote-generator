package server

import (
	"crypto/rand"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"sync"

	"github.com/gorilla/sessions"
	"golang.org/x/crypto/bcrypt"

	"github.com/medpd/quote-generator/internal/model"
)

// sessionName is the name of the signed session cookie.
const sessionName = "qg_session"

// dummyPasswordHash returns a bcrypt hash (at the same cost as real user
// hashes) used to keep login timing constant when an email is not registered.
var dummyPasswordHash = sync.OnceValue(func() []byte {
	h, err := bcrypt.GenerateFromPassword([]byte("timing-equalization-dummy"), bcrypt.DefaultCost)
	if err != nil {
		panic("generate dummy bcrypt hash: " + err.Error())
	}
	return h
})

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
