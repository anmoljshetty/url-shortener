package store

import (
	"context"
	"errors"
)

// ErrNotFound is returned when a short code does not exist in storage.
// Defining a store-level error prevents SQL details (like sql.ErrNoRows)
// from leaking into the HTTP handler layer.
var ErrNotFound = errors.New("url not found")

// URLStore abstracts URL persistence so HTTP handlers do not depend on a
// specific database implementation (making swaps and unit tests easy).
type URLStore interface {
	Save(ctx context.Context, originalURL string) (string, error)
	FindByCode(ctx context.Context, code string) (string, error)
}
