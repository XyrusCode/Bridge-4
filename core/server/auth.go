package server

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// tokenWindow is the ±acceptance window for HMAC tokens.
// Clocks on LAN devices can diverge by minutes, so 5 min is generous but safe.
const tokenWindow = 5 * time.Minute

// GenerateToken produces a time-windowed HMAC token suitable for use as a
// Bearer token or as the password field in HTTP Basic Auth.
//
// Format: "<unix_timestamp>.<hex_HMAC_SHA256_signature>"
//
// The timestamp is embedded so the receiver can enforce the replay window
// without maintaining a nonce store.
func GenerateToken(secret string) string {
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	return ts + "." + sign(secret, ts)
}

// validateToken returns true if raw is a structurally valid token signed with
// secret and within the tokenWindow. It uses hmac.Equal to prevent timing attacks.
func validateToken(secret, raw string) bool {
	parts := strings.SplitN(raw, ".", 2)
	if len(parts) != 2 {
		return false
	}
	ts, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		return false
	}
	delta := time.Since(time.Unix(ts, 0))
	if delta > tokenWindow || delta < -tokenWindow {
		return false
	}
	return hmac.Equal([]byte(sign(secret, parts[0])), []byte(parts[1]))
}

func sign(secret, message string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(message))
	return hex.EncodeToString(mac.Sum(nil))
}

// basicAuthMiddleware wraps next with HMAC token authentication.
// It accepts two presentation styles so both native DAV clients and the
// Bridge-4 app can authenticate:
//
//   - Bearer <token>  — used by the Bridge-4 Android/desktop apps
//   - Basic Auth      — the password field must be a valid HMAC token;
//     this is how Windows Explorer and third-party WebDAV
//     clients (e.g. Solid Explorer) connect.
func basicAuthMiddleware(secret string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authHeader := r.Header.Get("Authorization")

		// --- Bearer token path ---
		if strings.HasPrefix(authHeader, "Bearer ") {
			token := strings.TrimPrefix(authHeader, "Bearer ")
			if validateToken(secret, token) {
				next.ServeHTTP(w, r)
				return
			}
		}

		// --- Basic Auth path (password = HMAC token) ---
		_, pass, ok := r.BasicAuth()
		if ok && validateToken(secret, pass) {
			next.ServeHTTP(w, r)
			return
		}

		// Trigger the browser/client credential dialog.
		w.Header().Set("WWW-Authenticate", `Basic realm="Bridge-4"`)
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
	})
}
