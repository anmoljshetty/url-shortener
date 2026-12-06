package handler

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strings"

	"url-shortener/internal/store"
)

const maxURLLength = 2048

// URLHandler depends on the store.URLStore interface rather than a concrete DB
// so storage can be backed by Postgres, Redis+Postgres, or a mock in tests.
type URLHandler struct {
	store store.URLStore
}

func NewURLHandler(s store.URLStore) *URLHandler {
	return &URLHandler{store: s}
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

	code, err := h.store.Save(r.Context(), validURL)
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

	originalURL, err := h.store.FindByCode(r.Context(), code)
	if errors.Is(err, store.ErrNotFound) {
		WriteError(w, http.StatusNotFound, "short URL not found")
		return
	}
	if err != nil {
		log.Printf("failed to look up code %q: %v", code, err)
		WriteError(w, http.StatusInternalServerError, "failed to look up short URL")
		return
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