// Package config loads runtime configuration from environment variables.
package config

import (
	"os"
	"strings"
)

// CORS controls cross-origin access to the API.
type CORS struct {
	// AllowedOrigins is the list of exact Origin values permitted to call
	// the API. Empty when CORS is disabled or AllowAll is set.
	AllowedOrigins []string
	// AllowAll is true when CORS_ALLOWED_ORIGINS contains "*".
	AllowAll bool
}

// Config holds all runtime configuration. There are no config files or CLI
// flags: everything is sourced from the environment (see Load).
type Config struct {
	// Port is the TCP port the HTTP server binds to.
	Port string
	// CORS is the cross-origin policy for the data routes.
	CORS CORS
}

// Load reads configuration from the environment.
//
// PORT — unset or empty falls back to "8080".
//
// CORS_ALLOWED_ORIGINS — comma-separated list of allowed Origin values.
// "*" permits any origin; unset or empty disables CORS headers entirely
// (the secure default — browsers cannot call the API cross-origin, which is
// fine because the intended clients are scripts and monitors).
//
// TZ is deliberately not read here: Go's time package reads it directly, and
// the binary embeds the tzdata database (blank import in cmd/robinhood-api).
func Load() Config {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	var cors CORS
	if raw := strings.TrimSpace(os.Getenv("CORS_ALLOWED_ORIGINS")); raw != "" {
		for _, o := range strings.Split(raw, ",") {
			o = strings.TrimSpace(o)
			switch {
			case o == "":
			case o == "*":
				cors.AllowAll = true
			default:
				cors.AllowedOrigins = append(cors.AllowedOrigins, o)
			}
		}
	}

	return Config{Port: port, CORS: cors}
}
