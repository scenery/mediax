package routes

import (
	"log"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/scenery/mediax/auth"
	"github.com/scenery/mediax/config"
	"github.com/scenery/mediax/helpers"
)

const (
	maxLoginFailures = 5
	loginLockWindow  = 5 * time.Minute
)

type loginAttempt struct {
	failures  int
	lastFail  time.Time
	lockUntil time.Time
}

var (
	loginAttemptsMu sync.Mutex
	loginAttempts   = make(map[string]*loginAttempt)
)

func getClientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func isLoginRateLimited(ip string) bool {
	loginAttemptsMu.Lock()
	defer loginAttemptsMu.Unlock()

	now := time.Now()
	if attempt, ok := loginAttempts[ip]; ok {
		if now.Before(attempt.lockUntil) {
			return true
		}
		if now.Sub(attempt.lastFail) > loginLockWindow {
			delete(loginAttempts, ip)
		}
	}
	return false
}

func recordLoginFailure(ip string) {
	loginAttemptsMu.Lock()
	defer loginAttemptsMu.Unlock()

	now := time.Now()
	// 顺带清理长时间无活动的旧记录，防止内存增长
	if len(loginAttempts) > 1000 {
		for k, v := range loginAttempts {
			if now.Sub(v.lastFail) > loginLockWindow && now.After(v.lockUntil) {
				delete(loginAttempts, k)
			}
		}
	}

	attempt, ok := loginAttempts[ip]
	if !ok || now.Sub(attempt.lastFail) > loginLockWindow {
		attempt = &loginAttempt{}
		loginAttempts[ip] = attempt
	}
	attempt.failures++
	attempt.lastFail = now
	if attempt.failures >= maxLoginFailures {
		attempt.lockUntil = now.Add(loginLockWindow)
		attempt.failures = 0
	}
}

func clearLoginFailure(ip string) {
	loginAttemptsMu.Lock()
	delete(loginAttempts, ip)
	loginAttemptsMu.Unlock()
}

func handleLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		if auth.IsAuthenticated(r) {
			http.Redirect(w, r, helpers.WithBaseURL("/home"), http.StatusFound)
			return
		}
		renderLogin(w, nil)
	} else if r.Method == http.MethodPost {
		clientIP := getClientIP(r)
		if isLoginRateLimited(clientIP) {
			log.Printf("Login rate limited for IP '%s'.", clientIP)
			handleError(w, "Too many failed login attempts, please try again later", "login", http.StatusTooManyRequests)
			return
		}

		r.ParseForm()
		username := r.FormValue("username")
		password := r.FormValue("password")

		if username == config.App.User.Username && config.App.User.CheckPassword(password) {
			clearLoginFailure(clientIP)
			err := auth.CreateSession(w)
			if err != nil {
				log.Printf("Error creating session: %v", err)
				handleError(w, "Internal Server Error: Failed to create session", "login", http.StatusInternalServerError)
				return
			}
			http.Redirect(w, r, helpers.WithBaseURL("/home"), http.StatusFound)
		} else {
			recordLoginFailure(clientIP)
			log.Printf("Login failed for user '%s'.", username)
			handleError(w, "Invalid username or password", "login", http.StatusUnauthorized)
		}
	} else {
		handleError(w, "Method not allowed", "login", http.StatusMethodNotAllowed)
	}
}

func handleLogout(w http.ResponseWriter, r *http.Request) {
	auth.DeleteSession(w, r)
	http.Redirect(w, r, helpers.WithBaseURL("/login"), http.StatusFound)
}
