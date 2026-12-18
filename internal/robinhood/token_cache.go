package robinhood

import (
	"sync"
	"time"
)

type cachedToken struct {
	token     string
	expiresAt time.Time
}

// TokenCache stores per-username Robinhood session tokens so repeated calls
// do not re-login. It is safe for concurrent use.
type TokenCache struct {
	mu     sync.Mutex
	tokens map[string]cachedToken
}

// NewTokenCache returns an empty cache.
func NewTokenCache() *TokenCache {
	return &TokenCache{tokens: make(map[string]cachedToken)}
}

// Get returns a cached, unexpired token for username.
func (c *TokenCache) Get(username string) (string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if ct, ok := c.tokens[username]; ok && time.Now().Before(ct.expiresAt) {
		return ct.token, true
	}
	return "", false
}

// Set stores token for username, expiring at expiresAt.
func (c *TokenCache) Set(username, token string, expiresAt time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.tokens[username] = cachedToken{token: token, expiresAt: expiresAt}
}

// Invalidate removes any cached token for username.
func (c *TokenCache) Invalidate(username string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.tokens, username)
}
