// Package server exposes the Robinhood client over HTTP.
package server

import (
	"context"
	"net/http"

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
	rh RobinhoodAPI
}

// New returns a Server backed by rh.
func New(rh RobinhoodAPI) *Server {
	return &Server{rh: rh}
}

// Handler builds the route table wrapped in the middleware chain.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", s.handleHealth)
	mux.Handle("POST /balance", s.protect(s.handleBalance))
	mux.Handle("POST /transactions", s.protect(s.handleTransactions))
	return recoveryMiddleware(loggingMiddleware(mux))
}

// protect applies the CORS middleware to a data route.
func (s *Server) protect(next http.HandlerFunc) http.Handler {
	return corsMiddleware(next)
}
