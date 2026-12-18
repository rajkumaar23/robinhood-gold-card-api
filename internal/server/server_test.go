package server_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rajkumaar23/robinhood-gold-card-api/internal/config"
	"github.com/rajkumaar23/robinhood-gold-card-api/internal/robinhood"
	"github.com/rajkumaar23/robinhood-gold-card-api/internal/server"
)

// stubAPI is a test double for the Robinhood client.
type stubAPI struct {
	balance float64
	balErr  error
	txs     []robinhood.Transaction
	txErr   error
}

func (s *stubAPI) Balance(ctx context.Context, creds robinhood.Credentials) (float64, error) {
	return s.balance, s.balErr
}

func (s *stubAPI) Transactions(ctx context.Context, req robinhood.TransactionRequest) ([]robinhood.Transaction, error) {
	return s.txs, s.txErr
}

const fullCreds = `{"username":"u@example.com","password":"***","device_token":"d","client_id":"c","credit_customer_id":"cc"}`

func newRequest(method, target, body string, headers map[string]string) *http.Request {
	r := httptest.NewRequest(method, target, strings.NewReader(body))
	for k, v := range headers {
		r.Header.Set(k, v)
	}
	return r
}

func do(h http.Handler, r *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}

func TestHealthOK(t *testing.T) {
	h := server.New(&stubAPI{}, config.CORS{}).Handler()
	rec := do(h, newRequest(http.MethodGet, "/health", "", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if body["status"] != "ok" {
		t.Errorf("status = %q, want ok", body["status"])
	}
}

func TestBalanceMissingCredentials(t *testing.T) {
	h := server.New(&stubAPI{}, config.CORS{}).Handler()
	rec := do(h, newRequest(http.MethodPost, "/balance", `{}`, nil))

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
	var body map[string]string
	json.Unmarshal(rec.Body.Bytes(), &body)
	if body["error"] != "missing username" {
		t.Errorf("error = %q, want %q", body["error"], "missing username")
	}
}

func TestBalanceOK(t *testing.T) {
	h := server.New(&stubAPI{balance: 148.09}, config.CORS{}).Handler()
	rec := do(h, newRequest(http.MethodPost, "/balance", fullCreds, nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	var body map[string]float64
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if body["balance"] != 148.09 {
		t.Errorf("balance = %v, want 148.09", body["balance"])
	}
}

func TestBalanceUpstreamError(t *testing.T) {
	h := server.New(&stubAPI{balErr: fmt.Errorf("login failed: status 401")}, config.CORS{}).Handler()
	rec := do(h, newRequest(http.MethodPost, "/balance", fullCreds, nil))

	if rec.Code != http.StatusBadGateway {
		t.Fatalf("status = %d, want 502", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "login failed") {
		t.Errorf("body = %q, want it to mention the upstream failure", rec.Body.String())
	}
}

func TestBalanceBodyTooLarge(t *testing.T) {
	h := server.New(&stubAPI{}, config.CORS{}).Handler()
	// A JSON string longer than the 1 MiB cap; the decoder must fail with
	// http.MaxBytesError, which the handler maps to 413.
	big := `{"username":"` + strings.Repeat("x", 2<<20) + `"`
	rec := do(h, newRequest(http.MethodPost, "/balance", big, nil))

	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want 413", rec.Code)
	}
}

func TestTransactionsOK(t *testing.T) {
	stub := &stubAPI{txs: []robinhood.Transaction{{
		Date: "2026-03-13", Description: "MERCH SEATTLE WA", Amount: 5.53,
		Type: "withdrawal", Status: "POSTED", Visibility: "VISIBLE",
	}}}
	h := server.New(stub, config.CORS{}).Handler()
	rec := do(h, newRequest(http.MethodPost, "/transactions", fullCreds, nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	var body []robinhood.Transaction
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if len(body) != 1 || body[0].Description != "MERCH SEATTLE WA" {
		t.Errorf("body = %v, want one transaction", body)
	}
}

func TestWrongMethodRejected(t *testing.T) {
	h := server.New(&stubAPI{}, config.CORS{}).Handler()
	rec := do(h, newRequest(http.MethodGet, "/balance", "", nil))

	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want 405", rec.Code)
	}
}

func TestCORSDisabledByDefault(t *testing.T) {
	h := server.New(&stubAPI{}, config.CORS{}).Handler()
	rec := do(h, newRequest(http.MethodPost, "/balance", fullCreds, map[string]string{
		"Origin": "https://evil.example",
	}))

	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Errorf("Access-Control-Allow-Origin = %q, want none by default", got)
	}
}

func TestCORSAllowAll(t *testing.T) {
	h := server.New(&stubAPI{}, config.CORS{AllowAll: true}).Handler()
	rec := do(h, newRequest(http.MethodPost, "/balance", fullCreds, map[string]string{
		"Origin": "https://any.example",
	}))

	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "*" {
		t.Errorf("Access-Control-Allow-Origin = %q, want *", got)
	}
}

func TestCORSExactOrigin(t *testing.T) {
	cfg := config.CORS{AllowedOrigins: []string{"https://app.example"}}
	h := server.New(&stubAPI{}, cfg).Handler()

	rec := do(h, newRequest(http.MethodPost, "/balance", fullCreds, map[string]string{
		"Origin": "https://app.example",
	}))
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "https://app.example" {
		t.Errorf("allowed origin: ACAO = %q, want echo", got)
	}
	if got := rec.Header().Get("Vary"); got != "Origin" {
		t.Errorf("Vary = %q, want Origin", got)
	}

	rec = do(h, newRequest(http.MethodPost, "/balance", fullCreds, map[string]string{
		"Origin": "https://other.example",
	}))
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Errorf("disallowed origin: ACAO = %q, want none", got)
	}
}

func TestCORSPreflight(t *testing.T) {
	cfg := config.CORS{AllowedOrigins: []string{"https://app.example"}}
	h := server.New(&stubAPI{}, cfg).Handler()

	rec := do(h, newRequest(http.MethodOptions, "/balance", "", map[string]string{
		"Origin": "https://app.example",
	}))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204", rec.Code)
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "https://app.example" {
		t.Errorf("ACAO = %q, want echo", got)
	}
	if got := rec.Header().Get("Access-Control-Allow-Methods"); got != "POST" {
		t.Errorf("Allow-Methods = %q, want POST", got)
	}
	if got := rec.Header().Get("Access-Control-Allow-Headers"); got != "Content-Type" {
		t.Errorf("Allow-Headers = %q, want Content-Type", got)
	}

	// Disallowed origin: still 204, but no CORS headers.
	rec = do(h, newRequest(http.MethodOptions, "/balance", "", map[string]string{
		"Origin": "https://other.example",
	}))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204", rec.Code)
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Errorf("disallowed preflight: ACAO = %q, want none", got)
	}
}
