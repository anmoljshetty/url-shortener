package cache

import (
	"context"
	"errors"
)

// ErrCacheMiss is returned when a short code is not present in the cache.
// Distinguishing a normal miss from a cache error lets handlers fall back
// cleanly and log real failures separately from expected misses.
var ErrCacheMiss = errors.New("cache miss")

// URLCache abstracts short-code caching so HTTP handlers do not depend on
// Redis directly (making it easy to swap implementations or mock in tests).
type URLCache interface {
	Get(ctx context.Context, code string) (string, error)
	Set(ctx context.Context, code string, originalURL string) error
}
