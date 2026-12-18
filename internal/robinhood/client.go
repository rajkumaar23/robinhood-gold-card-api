// Package robinhood is a client for the Robinhood Gold Card credit API.
//
// The endpoints, auth flow, and GraphQL queries were reverse engineered from
// the Robinhood iOS app; the client replays the app's own calls.
package robinhood

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const baseURL = "https://api.robinhood.com/creditcard"

const (
	// clientTimeout bounds every round trip to Robinhood so a hung upstream
	// can never pin a request goroutine indefinitely.
	clientTimeout = 30 * time.Second
	// maxCachedTokens bounds the in-memory session-token cache; it is keyed
	// by caller-supplied usernames, so it must not grow without limit.
	maxCachedTokens = 128
	// maxErrorBodyBytes caps how much of an upstream error body is read into
	// error messages.
	maxErrorBodyBytes = 4096
	// maxResponseBytes caps how much of an upstream success body is decoded.
	maxResponseBytes = 10 << 20 // 10 MiB
)

// Credentials are the Robinhood session credentials required on every API
// call. They are supplied per request by the caller and never stored.
type Credentials struct {
	Username         string `json:"username"`
	Password         string `json:"password"`
	DeviceToken      string `json:"device_token"`
	ClientID         string `json:"client_id"`
	CreditCustomerID string `json:"credit_customer_id"`
}

// Validate reports the first missing credential field.
func (c Credentials) Validate() error {
	switch {
	case c.Username == "":
		return fmt.Errorf("missing username")
	case c.Password == "":
		return fmt.Errorf("missing password")
	case c.DeviceToken == "":
		return fmt.Errorf("missing device_token")
	case c.ClientID == "":
		return fmt.Errorf("missing client_id")
	case c.CreditCustomerID == "":
		return fmt.Errorf("missing credit_customer_id")
	}
	return nil
}

// Transaction is a single credit-card transaction, mapped from Robinhood's
// GraphQL response shape.
type Transaction struct {
	Date        string  `json:"date"`
	Description string  `json:"description"`
	Amount      float64 `json:"amount"`
	Type        string  `json:"type"`
	Status      string  `json:"status"`
	Visibility  string  `json:"visibility"`
}

// TransactionRequest is the input for Transactions.
type TransactionRequest struct {
	Credentials
	Limit         int    `json:"limit"`
	SortField     string `json:"sort_field"`
	SortAscending bool   `json:"sort_ascending"`
}

// ApplyDefaults fills unset fields with the mobile app's defaults.
func (t *TransactionRequest) ApplyDefaults() {
	if t.Limit == 0 {
		t.Limit = 50
	}
	if t.SortField == "" {
		t.SortField = "TIME"
	}
}

// Client talks to the Robinhood credit-card API. Safe for concurrent use.
type Client struct {
	http   *http.Client
	tokens *TokenCache
}

// NewClient returns a Client ready for use.
func NewClient() *Client {
	return &Client{
		http:   &http.Client{Timeout: clientTimeout},
		tokens: NewTokenCache(maxCachedTokens),
	}
}

// Balance returns the current statement balance in dollars.
func (c *Client) Balance(ctx context.Context, creds Credentials) (float64, error) {
	token, err := c.getToken(ctx, creds)
	if err != nil {
		return 0, fmt.Errorf("login failed: %w", err)
	}

	type balanceResponse struct {
		Data struct {
			CreditAccount struct {
				Balances struct {
					CurrentMicro float64 `json:"currentMicro"`
				} `json:"balances"`
			} `json:"creditAccount"`
		} `json:"data"`
	}

	var result balanceResponse
	if err := c.graphql(ctx, creds, token, `
		query BalanceQuery($creditCustomerId: String!) {
			creditAccount(q: {creditCustomerId: $creditCustomerId}) {
				balances { currentMicro }
			}
		}`, "BalanceQuery", map[string]any{"creditCustomerId": creds.CreditCustomerID}, &result); err != nil {
		return 0, fmt.Errorf("balance query failed: %w", err)
	}

	return result.Data.CreditAccount.Balances.CurrentMicro / 1_000_000, nil
}

// Transactions returns recent transactions for the account, newest first by
// default.
func (c *Client) Transactions(ctx context.Context, req TransactionRequest) ([]Transaction, error) {
	token, err := c.getToken(ctx, req.Credentials)
	if err != nil {
		return nil, fmt.Errorf("login failed: %w", err)
	}

	type txResponse struct {
		Data struct {
			TransactionSearch struct {
				Items []struct {
					AmountMicro       float64 `json:"amountMicro"`
					Flow              string  `json:"flow"`
					Visibility        string  `json:"visibility"`
					TransactionStatus string  `json:"transactionStatus"`
					TransactionAt     int64   `json:"transactionAt"`
					MerchantDetails   struct {
						RawMerchantName string `json:"rawMerchantName"`
						Locality        string `json:"locality"`
						Subdivision     string `json:"subdivision"`
					} `json:"merchantDetails"`
				} `json:"items"`
			} `json:"transactionSearch"`
		} `json:"data"`
	}

	var result txResponse
	if err := c.graphql(ctx, req.Credentials, token, `
		query TransactionListQuery($q: TransactionSearchRequest!) {
			transactionSearch(q: $q) {
				items {
					amountMicro flow transactionStatus transactionAt visibility
					merchantDetails { rawMerchantName locality subdivision }
				}
			}
		}`, "TransactionListQuery", map[string]any{
		"q": map[string]any{
			"creditCustomerId": req.CreditCustomerID,
			"filters":          map[string]any{"values": []string{}},
			"sortDetails":      map[string]any{"field": req.SortField, "ascending": req.SortAscending},
			"limit":            req.Limit,
		},
	}, &result); err != nil {
		return nil, fmt.Errorf("transactions query failed: %w", err)
	}

	txs := make([]Transaction, 0, len(result.Data.TransactionSearch.Items))
	for _, item := range result.Data.TransactionSearch.Items {
		desc := strings.TrimSpace(strings.Join([]string{
			item.MerchantDetails.RawMerchantName,
			item.MerchantDetails.Locality,
			item.MerchantDetails.Subdivision,
		}, " "))

		txType := "deposit"
		if item.Flow == "OUTBOUND" {
			txType = "withdrawal"
		}

		txs = append(txs, Transaction{
			Date:        time.UnixMilli(item.TransactionAt).Local().Format("2006-01-02"),
			Description: desc,
			Amount:      item.AmountMicro / 1_000_000,
			Type:        txType,
			Status:      item.TransactionStatus,
			Visibility:  item.Visibility,
		})
	}
	return txs, nil
}

// --- auth + transport helpers ---

func (c *Client) getToken(ctx context.Context, creds Credentials) (string, error) {
	if token, ok := c.tokens.Get(creds.Username); ok {
		return token, nil
	}
	return c.login(ctx, creds)
}

// jwtExpiry extracts the exp claim from a JWT without verifying the signature.
// Falls back to the provided fallback duration if parsing fails.
//
// The token itself is never used for authentication here — only its expiry is
// read, as a cache heuristic for when to re-login.
func jwtExpiry(tokenStr string, fallback time.Duration) time.Time {
	p := jwt.NewParser()
	claims := jwt.MapClaims{}
	// ParseUnverified skips signature verification — we only need the exp claim.
	if _, _, err := p.ParseUnverified(tokenStr, claims); err == nil {
		if exp, err := claims.GetExpirationTime(); err == nil && exp != nil {
			return exp.Time
		}
	}
	return time.Now().Add(fallback)
}

func (c *Client) login(ctx context.Context, creds Credentials) (string, error) {
	body, _ := json.Marshal(map[string]string{
		"grant_type":     "password",
		"username":       creds.Username,
		"password":       creds.Password,
		"scope":          "credit-card",
		"client_id":      creds.ClientID,
		"device_token":   creds.DeviceToken,
		"device_label":   "iPhone - iPhone 16",
		"challenge_type": "sms",
	})

	loginReq, _ := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/auth/login", bytes.NewReader(body))
	loginReq.Header.Set("Content-Type", "application/json")
	loginReq.Header.Set("User-Agent", "Robinhood Credit Card/1.84.0 (iOS 26.0.1;)")
	loginReq.Header.Set("X-X1-Client", fmt.Sprintf("mobile-app-rh@1.84.0@%s", creds.DeviceToken))

	resp, err := c.http.Do(loginReq)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorBodyBytes))
		return "", fmt.Errorf("status %d: %s", resp.StatusCode, b)
	}

	var result struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxResponseBytes)).Decode(&result); err != nil {
		return "", err
	}
	expiresAt := jwtExpiry(result.AccessToken, time.Duration(result.ExpiresIn)*time.Second)
	c.tokens.Set(creds.Username, result.AccessToken, expiresAt)
	return result.AccessToken, nil
}

func (c *Client) graphql(ctx context.Context, creds Credentials, token, query, operation string, variables map[string]any, out any) error {
	body, _ := json.Marshal(map[string]any{
		"query":         query,
		"operationName": operation,
		"variables":     variables,
	})

	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/graphql", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("User-Agent", "Robinhood Credit Card/1.84.0 (iOS 26.0.1;)")
	req.Header.Set("X-X1-Client", fmt.Sprintf("mobile-app-rh@1.84.0@%s", creds.DeviceToken))

	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusUnauthorized {
		c.tokens.Invalidate(creds.Username)
	}
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorBodyBytes))
		return fmt.Errorf("status %d: %s", resp.StatusCode, b)
	}

	return json.NewDecoder(io.LimitReader(resp.Body, maxResponseBytes)).Decode(out)
}
