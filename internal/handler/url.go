package handler

import (
	"encoding/json"
	"log"
	"net/http"
	"strconv"
	"sync"
)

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
		http.Error(w, "invalid JSON body", http.StatusBadRequest)
		return
	}
	if req.URL == "" {
		http.Error(w, "url is required", http.StatusBadRequest)
		return
	}

	// Lock exclusively while mutating counter and map so two concurrent
	// POST /shorten requests never get the same counter or corrupt the map.
	h.mu.Lock()
	h.counter++
	code := strconv.FormatUint(h.counter, 10)
	h.urls[code] = req.URL
	h.mu.Unlock()

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	if err := json.NewEncoder(w).Encode(shortenResponse{Code: code}); err != nil {
		log.Printf("failed to encode shorten response: %v", err)
	}
}

func (h *URLHandler) Redirect(w http.ResponseWriter, r *http.Request) {
	code := r.PathValue("code")

	// RLock lets multiple concurrent GET /{code} requests read at the same time,
	// blocking only while a POST /shorten holds the write lock.
	h.mu.RLock()
	originalURL, ok := h.urls[code]
	h.mu.RUnlock()

	if !ok {
		http.NotFound(w, r)
		return
	}

	// 302 (Found) prevents browsers from permanently caching the redirect,
	// so future clicks still hit our server.
	http.Redirect(w, r, originalURL, http.StatusFound)
}