// Package security holds small authentication helpers shared by the
// transport layer. It has no dependency on HTTP handlers: the middleware
// package extracts credentials from requests and calls ValidateToken.
package security

import (
	"crypto/subtle"
	"net/http"
	"strings"
)

// ValidateToken reports whether supplied is an acceptable bearer token
// for the configured token.
//
//   - When configured is empty, auth is disabled and every request is
//     accepted (callers must log a warning at startup in that case).
//   - Otherwise supplied must equal configured, compared in constant
//     time so a wrong token of any length costs the same as a right one.
func ValidateToken(configured, supplied string) bool {
	if configured == "" {
		return true
	}
	if supplied == "" {
		return false
	}
	// subtle.ConstantTimeCompare returns 0 when the lengths differ.
	return subtle.ConstantTimeCompare([]byte(configured), []byte(supplied)) == 1
}

// BearerToken extracts the token from an "Authorization: Bearer <token>"
// header. It returns "" when the header is absent or malformed.
func BearerToken(r *http.Request) string {
	h := r.Header.Get("Authorization")
	if h == "" {
		return ""
	}
	const prefix = "Bearer "
	if !strings.HasPrefix(h, prefix) {
		return ""
	}
	return strings.TrimSpace(strings.TrimPrefix(h, prefix))
}
