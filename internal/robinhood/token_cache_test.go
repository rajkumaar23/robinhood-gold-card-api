package robinhood

import (
	"sync"
	"testing"
	"time"
)

func TestTokenCacheSetGet(t *testing.T) {
	c := NewTokenCache(8)

	if _, ok := c.Get("u@example.com"); ok {
		t.Fatal("Get on empty cache returned a token")
	}

	c.Set("u@example.com", "tok", time.Now().Add(time.Hour))
	got, ok := c.Get("u@example.com")
	if !ok || got != "tok" {
		t.Fatalf("Get = (%q, %v), want (tok, true)", got, ok)
	}
}

func TestTokenCacheExpired(t *testing.T) {
	c := NewTokenCache(8)
	c.Set("u@example.com", "tok", time.Now().Add(-time.Second))

	if _, ok := c.Get("u@example.com"); ok {
		t.Fatal("Get returned an expired token")
	}
}

func TestTokenCacheInvalidate(t *testing.T) {
	c := NewTokenCache(8)
	c.Set("u@example.com", "tok", time.Now().Add(time.Hour))
	c.Invalidate("u@example.com")

	if _, ok := c.Get("u@example.com"); ok {
		t.Fatal("Get returned a token after Invalidate")
	}
}

func TestTokenCacheEvictsOverCap(t *testing.T) {
	c := NewTokenCache(2)
	now := time.Now()
	c.Set("a", "ta", now.Add(time.Minute))
	c.Set("b", "tb", now.Add(2*time.Minute))
	c.Set("c", "tc", now.Add(3*time.Minute)) // over cap: "a" (soonest expiry) must go

	if _, ok := c.Get("a"); ok {
		t.Error("cache kept the soonest-expiring entry over its cap")
	}
	if _, ok := c.Get("b"); !ok {
		t.Error("cache evicted an entry it should have kept")
	}
	if _, ok := c.Get("c"); !ok {
		t.Error("cache evicted the entry just added")
	}
}

func TestTokenCacheEvictsExpiredFirst(t *testing.T) {
	c := NewTokenCache(2)
	now := time.Now()
	c.Set("old", "to", now.Add(-time.Minute)) // already expired
	c.Set("fresh", "tf", now.Add(time.Hour))
	c.Set("newest", "tn", now.Add(2*time.Hour)) // over cap

	if _, ok := c.Get("old"); ok {
		t.Error("cache kept an expired entry over its cap")
	}
	for _, u := range []string{"fresh", "newest"} {
		if _, ok := c.Get(u); !ok {
			t.Errorf("cache evicted unexpired entry %q", u)
		}
	}
}

func TestTokenCacheConcurrentUse(t *testing.T) {
	c := NewTokenCache(64)
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			u := "u" + string(rune('a'+i%8))
			for j := 0; j < 100; j++ {
				c.Set(u, "tok", time.Now().Add(time.Hour))
				c.Get(u)
				if j%10 == 0 {
					c.Invalidate(u)
				}
			}
		}(i)
	}
	wg.Wait()
}
