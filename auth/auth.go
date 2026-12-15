package auth

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/scenery/mediax/config"
)

const AuthCookieName = "session"

type SessionData struct {
	Authenticated bool
	ExpiresAt     time.Time
}

// In-memory session storage
var sessions = make(map[string]SessionData)
var sessionsMutex sync.Mutex
var devNoAuth bool

func SetDevMode(enabled bool) {
	devNoAuth = enabled
}

func IsDevMode() bool {
	return devNoAuth
}

func CreateSession(w http.ResponseWriter) error {
	token, err := generateSessionToken()
	if err != nil {
		return fmt.Errorf("failed to generate session token: %w", err)
	}

	expiresAt := time.Now().Add(config.App.SessionTimeout)

	sessionsMutex.Lock()
	now := time.Now()
	for k, s := range sessions {
		if now.After(s.ExpiresAt) {
			delete(sessions, k)
		}
	}
	sessions[token] = SessionData{
		Authenticated: true,
		ExpiresAt:     expiresAt,
	}
	sessionsMutex.Unlock()

	cookie := &http.Cookie{
		Name:     AuthCookieName,
		Value:    token,
		Path:     cookiePath(),
		Expires:  expiresAt,
		HttpOnly: true,
		Secure:   config.App.Server.UseHTTPS,
		SameSite: http.SameSiteStrictMode,
	}
	http.SetCookie(w, cookie)
	return nil
}

func DeleteSession(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie(AuthCookieName)
	if err == nil {
		token := cookie.Value
		sessionsMutex.Lock()
		delete(sessions, token)
		sessionsMutex.Unlock()
	} else {
		log.Println("No auth cookie found in request to delete session.")
	}

	clearClientCookie(w)
}

func IsAuthenticated(r *http.Request) bool {
	if devNoAuth {
		return true
	}

	cookie, err := r.Cookie(AuthCookieName)
	if err != nil {
		return false
	}

	token := cookie.Value

	sessionsMutex.Lock()
	session, ok := sessions[token]
	if ok && time.Now().After(session.ExpiresAt) {
		delete(sessions, token)
		ok = false
	}
	sessionsMutex.Unlock()
	if !ok {
		return false
	}

	return session.Authenticated
}

func generateSessionToken() (string, error) {
	tokenBytes := make([]byte, 32)
	_, err := rand.Read(tokenBytes)
	if err != nil {
		return "", fmt.Errorf("failed to generate session token: %w", err)
	}
	return base64.URLEncoding.EncodeToString(tokenBytes), nil
}

func clearClientCookie(w http.ResponseWriter) {
	cookie := &http.Cookie{
		Name:     AuthCookieName,
		Value:    "",
		Path:     cookiePath(),
		Expires:  time.Now().Add(-time.Hour),
		HttpOnly: true,
		Secure:   config.App.Server.UseHTTPS,
		SameSite: http.SameSiteStrictMode,
	}
	http.SetCookie(w, cookie)
}

func cookiePath() string {
	if config.App.Server.BaseURL == "" {
		return "/"
	}
	return config.App.Server.BaseURL
}
