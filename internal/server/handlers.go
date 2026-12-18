package server

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/rajkumaar23/robinhood-gold-card-api/internal/robinhood"
)

// handleHealth is a liveness/readiness probe: no auth, no request body, no
// upstream dependencies. Returns 200 as long as the process is serving.
func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	jsonOK(w, map[string]string{"status": "ok"})
}

// handlePreflight answers browser CORS preflight requests for the data routes.
func (s *Server) handlePreflight(w http.ResponseWriter, r *http.Request) {
	if writeCORSHeaders(w, r, s.cors) {
		w.Header().Set("Access-Control-Allow-Methods", "POST")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		w.Header().Set("Access-Control-Max-Age", "600")
	}
	w.WriteHeader(http.StatusNoContent)
}

// decodeJSON decodes the request body into dst, answering with a JSON error
// on failure. Bodies blocked by maxBytesMiddleware map to 413; malformed
// JSON maps to 400. It reports whether decoding succeeded.
func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			jsonError(w, "request body too large (max 1 MiB)", http.StatusRequestEntityTooLarge)
		} else {
			jsonError(w, "invalid request body: "+err.Error(), http.StatusBadRequest)
		}
		return false
	}
	return true
}

func (s *Server) handleBalance(w http.ResponseWriter, r *http.Request) {
	var creds robinhood.Credentials
	if !decodeJSON(w, r, &creds) {
		return
	}
	if err := creds.Validate(); err != nil {
		jsonError(w, err.Error(), http.StatusBadRequest)
		return
	}

	balance, err := s.rh.Balance(r.Context(), creds)
	if err != nil {
		jsonError(w, err.Error(), http.StatusBadGateway)
		return
	}

	jsonOK(w, map[string]any{"balance": balance})
}

func (s *Server) handleTransactions(w http.ResponseWriter, r *http.Request) {
	var req robinhood.TransactionRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if err := req.Credentials.Validate(); err != nil {
		jsonError(w, err.Error(), http.StatusBadRequest)
		return
	}
	req.ApplyDefaults()

	txs, err := s.rh.Transactions(r.Context(), req)
	if err != nil {
		jsonError(w, err.Error(), http.StatusBadGateway)
		return
	}

	jsonOK(w, txs)
}
