// Package config loads runtime configuration from environment variables.
package config

import "os"

// Config holds all runtime configuration. There are no config files or CLI
// flags: everything is sourced from the environment (see Load).
type Config struct {
	// Port is the TCP port the HTTP server binds to.
	Port string
}

// Load reads configuration from the environment.
//
// PORT — unset or empty falls back to "8080".
//
// TZ is deliberately not read here: Go's time package reads it directly, and
// the binary embeds the tzdata database (blank import in cmd/robinhood-api).
func Load() Config {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	return Config{Port: port}
}
