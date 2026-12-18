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
// do not re-login. It is bounded: the cache is keyed by caller-supplied
// usernames, so it must not grow without limit. Safe for concurrent use.
type TokenCache struct {
	mu         sync.Mutex
	tokens     map[string]cachedToken
	maxEntries int
}

// NewTokenCache returns an empty cache holding at most maxEntries tokens.
func NewTokenCache(maxEntries int) *TokenCache {
	return &TokenCache{tokens: make(map[string]cachedToken), maxEntries: maxEntries}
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

// Set stores token for username, expiring at expiresAt, evicting entries
// when the cache is over its cap.
func (c *TokenCache) Set(username, token string, expiresAt time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.tokens[username] = cachedToken{token: token, expiresAt: expiresAt}
	c.evictLocked()
}

// Invalidate removes any cached token for username.
func (c *TokenCache) Invalidate(username string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.tokens, username)
}

// evictLocked bounds the cache: expired entries go first, then the
// soonest-expiring entries until the cap is met. Call with mu held.
func (c *TokenCache) evictLocked() {
	if len(c.tokens) <= c.maxEntries {
		return
	}
	now := time.Now()
	for u, ct := range c.tokens {
		if now.After(ct.expiresAt) {
			delete(c.tokens, u)
		}
	}
	for len(c.tokens) > c.maxEntries {
		var victim string
		var victimExp time.Time
		first := true
		for u, ct := range c.tokens {
			if first || ct.expiresAt.Before(victimExp) {
				victim, victimExp, first = u, ct.expiresAt, false
			}
		}
		delete(c.tokens, victim)
	}
}
