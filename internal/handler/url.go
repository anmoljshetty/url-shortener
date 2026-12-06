package handler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	"url-shortener/internal/cache"
	"url-shortener/internal/store"
)

const (
	maxURLLength = 2048
	cacheTimeout = 1 * time.Second
	dbTimeout    = 3 * time.Second
)

// URLHandler depends on store.URLStore and cache.URLCache interfaces rather than
// concrete implementations so Postgres, Redis, or mocks can be swapped easily.
type URLHandler struct {
	store store.URLStore
	cache cache.URLCache
}

func NewURLHandler(s store.URLStore, c cache.URLCache) *URLHandler {
	return &URLHandler{store: s, cache: c}
}

// for decoding incoming JSON into a Go struct
type shortenRequest struct {
	URL string `json:"url"`
}

// for encoding outgoing Go struct into JSON
type shortenResponse struct {
	Code string `json:"code"`
}

func (h *URLHandler) Shorten(w http.ResponseWriter, r *http.Request) {
	var req shortenRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		WriteError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}

	validURL, err := validateURL(req.URL)
	if err != nil {
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	dbCtx, cancelDB := context.WithTimeout(r.Context(), dbTimeout)
	defer cancelDB()

	code, err := h.store.Save(dbCtx, validURL)
	if err != nil {
		// Log the internal DB error server-side, but return a generic 500 to clients.
		log.Printf("failed to save URL: %v", err)
		WriteError(w, http.StatusInternalServerError, "failed to shorten URL")
		return
	}

	WriteJSON(w, http.StatusCreated, shortenResponse{Code: code})
}

func (h *URLHandler) Redirect(w http.ResponseWriter, r *http.Request) {
	code := r.PathValue("code")

	// 1. Try the cache first (cache-aside). A short timeout ensures a slow or
	// unreachable Redis does not stall the redirect.
	cacheCtx, cancelCache := context.WithTimeout(r.Context(), cacheTimeout)
	defer cancelCache()

	cachedURL, err := h.cache.Get(cacheCtx, code)
	if err == nil {
		log.Printf("cache hit for code %q", code)
		http.Redirect(w, r, cachedURL, http.StatusFound)
		return
	}
	if errors.Is(err, cache.ErrCacheMiss) {
		log.Printf("cache miss for code %q", code)
	} else {
		// Never fail a redirect because of Redis; log and fall back to Postgres.
		log.Printf("cache get failed for code %q (falling back to db): %v", code, err)
	}

	// 2. On cache miss or cache error, look up the original URL in Postgres.
	dbCtx, cancelDB := context.WithTimeout(r.Context(), dbTimeout)
	defer cancelDB()

	originalURL, err := h.store.FindByCode(dbCtx, code)
	if errors.Is(err, store.ErrNotFound) {
		WriteError(w, http.StatusNotFound, "short URL not found")
		return
	}
	if err != nil {
		log.Printf("failed to look up code %q: %v", code, err)
		WriteError(w, http.StatusInternalServerError, "failed to look up short URL")
		return
	}

	// 3. Populate the cache for future reads. A failure here is logged, not fatal.
	setCtx, cancelSet := context.WithTimeout(r.Context(), cacheTimeout)
	defer cancelSet()

	if err := h.cache.Set(setCtx, code, originalURL); err != nil {
		log.Printf("cache set failed for code %q: %v", code, err)
	}

	// 302 (Found) prevents browsers from permanently caching the redirect,
	// so future clicks still hit our server.
	http.Redirect(w, r, originalURL, http.StatusFound)
}

func validateURL(raw string) (string, error) {
	cleaned := strings.TrimSpace(raw)
	if cleaned == "" {
		return "", errors.New("url is required")
	}
	if len(cleaned) > maxURLLength {
		return "", fmt.Errorf("url must be at most %d characters", maxURLLength)
	}
	if strings.ContainsAny(cleaned, " \t\n\r") {
		return "", errors.New("url must not contain whitespace")
	}

	parsed, err := url.Parse(cleaned)
	if err != nil {
		return "", errors.New("url is not valid")
	}
	// Reject non-web schemes like javascript:, data:, or file: to prevent XSS / open-redirect abuse.
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return "", errors.New("url scheme must be http or https")
	}
	if parsed.Hostname() == "" {
		return "", errors.New("url must include a valid host")
	}

	return cleaned, nil
}