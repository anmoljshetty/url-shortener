package handler

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
)

const maxURLLength = 2048

// We use an RWMutex because Go maps are not safe for concurrent access,
// and reads (redirects) happen much more often than writes (shortens).
type URLHandler struct {
	mu      sync.RWMutex
	urls    map[string]string
	counter uint64
}

func NewURLHandler() *URLHandler {
	return &URLHandler{
		//mu is unlocked and counter is intialized to 0 here
		urls: make(map[string]string),
	}
}

// for encoding json to Go Struct
type shortenRequest struct {
	URL string `json:"url"`
}

// for decoding Go Struct to json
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

	// Lock exclusively while mutating counter and map so two concurrent
	// POST /shorten requests never get the same counter or corrupt the map.
	h.mu.Lock()
	h.counter++
	code := strconv.FormatUint(h.counter, 10)
	h.urls[code] = validURL
	h.mu.Unlock()

	WriteJSON(w, http.StatusCreated, shortenResponse{Code: code})
}

func (h *URLHandler) Redirect(w http.ResponseWriter, r *http.Request) {
	code := r.PathValue("code")

	// RLock lets multiple concurrent GET /{code} requests read at the same time,
	// blocking only while a POST /shorten holds the write lock.
	h.mu.RLock()
	originalURL, ok := h.urls[code]
	h.mu.RUnlock()

	if !ok {
		WriteError(w, http.StatusNotFound, "short URL not found")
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