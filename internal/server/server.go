// Package server exposes the Robinhood client over HTTP.
package server

import (
	"context"
	"net/http"

	"github.com/rajkumaar23/robinhood-gold-card-api/internal/config"
	"github.com/rajkumaar23/robinhood-gold-card-api/internal/robinhood"
)

// RobinhoodAPI is the slice of the Robinhood client the HTTP layer needs.
// *robinhood.Client implements it; tests substitute a stub.
type RobinhoodAPI interface {
	Balance(ctx context.Context, creds robinhood.Credentials) (float64, error)
	Transactions(ctx context.Context, req robinhood.TransactionRequest) ([]robinhood.Transaction, error)
}

// Server holds the HTTP layer's dependencies.
type Server struct {
	rh   RobinhoodAPI
	cors config.CORS
}

// New returns a Server backed by rh with the given CORS policy.
func New(rh RobinhoodAPI, cors config.CORS) *Server {
	return &Server{rh: rh, cors: cors}
}

// Handler builds the route table wrapped in the middleware chain.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", s.handleHealth)
	mux.Handle("POST /balance", s.protect(s.handleBalance))
	mux.Handle("POST /transactions", s.protect(s.handleTransactions))
	// Browsers send a preflight OPTIONS before a cross-origin POST with a
	// JSON content type; answer it without touching the data routes.
	mux.HandleFunc("OPTIONS /balance", s.handlePreflight)
	mux.HandleFunc("OPTIONS /transactions", s.handlePreflight)
	return recoveryMiddleware(loggingMiddleware(mux))
}

// protect applies the CORS and request-body-size middleware to a data route.
func (s *Server) protect(next http.HandlerFunc) http.Handler {
	return maxBytesMiddleware(corsMiddleware(s.cors)(next))
}
