package auth

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"log"
	"net/http"
	"strings"

	"github.com/scenery/mediax/config"
	"github.com/scenery/mediax/handlers"
	"github.com/scenery/mediax/helpers"
	"github.com/scenery/mediax/version"
)

func SecurityHeadersMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; form-action 'self'; img-src 'self' data: https:; script-src 'sha256-osjxnKEPL/pQJbFk1dKsF7PYFmTyMWGmVSiL9inhxJY=' 'unsafe-hashes'; style-src 'self';")
		next.ServeHTTP(w, r)
	})
}

func AuthMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if IsAuthenticated(r) {
			next.ServeHTTP(w, r)
		} else {
			http.Redirect(w, r, helpers.WithBaseURL("/login"), http.StatusFound)
		}
	})
}

const BearerTokenPrefix = "Bearer "

func decodeHashedAPIKey(expectedHashedKey string) []byte {
	expectedHashedKeyBytes, err := base64.StdEncoding.DecodeString(expectedHashedKey)
	if err != nil {
		log.Fatalf("Error: Invalid Base64 encoding for api_key '%s': %v", expectedHashedKey, err)
	}
	return expectedHashedKeyBytes
}

func isValidAPIToken(token string, expectedHashedKeyBytes []byte) bool {
	if len(expectedHashedKeyBytes) == 0 || token == "" {
		return false
	}
	hasher := sha256.New()
	hasher.Write([]byte(token))
	incomingHashBytes := hasher.Sum(nil)

	return len(incomingHashBytes) == len(expectedHashedKeyBytes) &&
		subtle.ConstantTimeCompare(incomingHashBytes, expectedHashedKeyBytes) == 1
}

func APIAuthMiddleware(expectedHashedKey string) func(http.Handler) http.Handler {
	expectedHashedKeyBytes := decodeHashedAPIKey(expectedHashedKey)

	if expectedHashedKey == "" || len(expectedHashedKeyBytes) == 0 {
		log.Println("Info: API Key is not configured. All API requests will be denied with 403.")
		return func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				handlers.HandleAPIError(w, http.StatusForbidden, "API Unavailable")
				return
			})
		}
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var token string
			authHeader := r.Header.Get("Authorization")
			if strings.HasPrefix(authHeader, BearerTokenPrefix) {
				token = strings.TrimPrefix(authHeader, BearerTokenPrefix)
			} else {
				log.Printf("API auth failed: Token missing")
				handlers.HandleAPIError(w, http.StatusUnauthorized, "Authentication Failed")
				return
			}

			if !isValidAPIToken(token, expectedHashedKeyBytes) {
				log.Printf("API auth failed: Invalid token hash mismatch")
				handlers.HandleAPIError(w, http.StatusForbidden, "Authentication Failed")
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

func SessionOrAPIAuthMiddleware(expectedHashedKey string) func(http.Handler) http.Handler {
	expectedHashedKeyBytes := decodeHashedAPIKey(expectedHashedKey)

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if IsAuthenticated(r) {
				next.ServeHTTP(w, r)
				return
			}

			authHeader := r.Header.Get("Authorization")
			if strings.HasPrefix(authHeader, BearerTokenPrefix) {
				token := strings.TrimPrefix(authHeader, BearerTokenPrefix)
				if isValidAPIToken(token, expectedHashedKeyBytes) {
					next.ServeHTTP(w, r)
					return
				}
			}

			http.Error(w, "403 Forbidden", http.StatusForbidden)
		})
	}
}

func CacheControlMiddleware(next http.Handler) http.Handler {
	staticCacheControl := fmt.Sprintf("public, max-age=%d", config.CacheControl)
	if version.Version == "dev" || IsDevMode() {
		staticCacheControl = "no-cache"
	}
	privateCacheControl := fmt.Sprintf("private, max-age=%d", config.CacheControl)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet || r.Method == http.MethodHead {
			if strings.HasPrefix(r.URL.Path, "/static/") {
				w.Header().Set("Cache-Control", staticCacheControl)
			} else if strings.HasPrefix(r.URL.Path, "/images/") {
				w.Header().Set("Cache-Control", privateCacheControl)
			}
		}
		next.ServeHTTP(w, r)
	})
}
