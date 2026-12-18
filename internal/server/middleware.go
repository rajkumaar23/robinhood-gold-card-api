package server

import (
	"log"
	"net/http"
	"runtime/debug"
	"slices"
	"time"

	"github.com/rajkumaar23/robinhood-gold-card-api/internal/config"
)

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func loggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		log.Printf("%s %s %d %s", r.Method, r.URL.Path, rec.status, time.Since(start))
	})
}

func recoveryMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if err := recover(); err != nil {
				log.Printf("panic: %v\n%s", err, debug.Stack())
				jsonError(w, "internal server error", http.StatusInternalServerError)
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// maxRequestBodyBytes caps request bodies on the data routes — they are
// small JSON documents; anything larger is abusive.
const maxRequestBodyBytes = 1 << 20 // 1 MiB

// corsAllowed reports whether r's Origin is permitted under cfg.
func corsAllowed(r *http.Request, cfg config.CORS) bool {
	if cfg.AllowAll {
		return true
	}
	origin := r.Header.Get("Origin")
	return origin != "" && slices.Contains(cfg.AllowedOrigins, origin)
}

// writeCORSHeaders sets the CORS response headers when r's Origin is allowed
// and reports whether it was. With no configuration it emits nothing — the
// secure default, since the intended clients are scripts and monitors, not
// browsers.
func writeCORSHeaders(w http.ResponseWriter, r *http.Request, cfg config.CORS) bool {
	if !corsAllowed(r, cfg) {
		return false
	}
	if cfg.AllowAll {
		w.Header().Set("Access-Control-Allow-Origin", "*")
	} else {
		w.Header().Set("Access-Control-Allow-Origin", r.Header.Get("Origin"))
		w.Header().Set("Vary", "Origin")
	}
	return true
}

// corsMiddleware adds CORS headers to responses for allowed origins.
func corsMiddleware(cfg config.CORS) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			writeCORSHeaders(w, r, cfg)
			next.ServeHTTP(w, r)
		})
	}
}

// maxBytesMiddleware caps the request body size; oversize bodies make the
// JSON decoder fail, which the handlers translate into 413.
func maxBytesMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, maxRequestBodyBytes)
		next.ServeHTTP(w, r)
	})
}
