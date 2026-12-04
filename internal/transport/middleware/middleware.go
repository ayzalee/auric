// Package middleware holds HTTP middleware for the transport layer:
// request logging, panic recovery, request-body size limits and bearer
// token auth. All middleware is plain net/http: each function wraps an
// http.Handler and returns an http.Handler.
package middleware

import (
	"log/slog"
	"net/http"
	"runtime/debug"
	"time"

	"auric/internal/platform/security"
)

// DefaultMaxBytes is the request-body limit applied to API routes
// (1 MiB). The transport contract fixes this at 1MB.
const DefaultMaxBytes = 1 << 20

// Middleware wraps an http.Handler.
type Middleware func(http.Handler) http.Handler

// Chain applies middleware in order: the first middleware in the list
// is the outermost wrapper.
func Chain(h http.Handler, mws ...Middleware) http.Handler {
	for i := len(mws) - 1; i >= 0; i-- {
		h = mws[i](h)
	}
	return h
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

// Logging logs one line per request: method, path, status and duration.
// The status defaults to 200 when the handler writes a body without an
// explicit WriteHeader call.
func Logging(log *slog.Logger) Middleware {
	if log == nil {
		log = slog.Default()
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
			next.ServeHTTP(rec, r)
			log.Info("http request",
				"method", r.Method,
				"path", r.URL.Path,
				"status", rec.status,
				"duration", time.Since(start),
			)
		})
	}
}

// Recovery converts a handler panic into a 500 response and logs the
// panic with a stack trace. The server keeps running.
func Recovery(log *slog.Logger) Middleware {
	if log == nil {
		log = slog.Default()
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				if rec := recover(); rec != nil {
					log.Error("http handler panicked",
						"method", r.Method,
						"path", r.URL.Path,
						"panic", rec,
						"stack", string(debug.Stack()),
					)
					http.Error(w, "internal server error", http.StatusInternalServerError)
				}
			}()
			next.ServeHTTP(w, r)
		})
	}
}

// MaxBytes rejects request bodies larger than n bytes with 413. It
// first rejects requests whose declared Content-Length already exceeds
// n (so the 413 is deterministic), then enforces the limit while the
// body is read via http.MaxBytesHandler for chunked or undeclared
// bodies. Apply it to API routes only; the status page and health
// endpoints take no body.
func MaxBytes(n int64) Middleware {
	return func(next http.Handler) http.Handler {
		limited := http.MaxBytesHandler(next, n)
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.ContentLength > n {
				http.Error(w, "http: request body too large", http.StatusRequestEntityTooLarge)
				return
			}
			limited.ServeHTTP(w, r)
		})
	}
}

// Auth enforces bearer-token auth when a token is configured. When
// token is empty, auth is disabled and every request passes through.
// Requests without a valid "Authorization: Bearer <token>" header get
// 401 with a JSON error body.
func Auth(token string) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if token == "" {
				next.ServeHTTP(w, r)
				return
			}
			if !security.ValidateToken(token, security.BearerToken(r)) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = w.Write([]byte(`{"error":"unauthorized"}` + "\n"))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
