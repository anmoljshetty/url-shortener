package handler

import (
	"encoding/json"
	"log"
	"net/http"
)

type errorResponse struct {
	Error string `json:"error"`
}

// WriteJSON marshals v to JSON first (as RAW bytes in computer),
// so we can still return a 500 error if serialization fails,
// before any status code or headers are sent.
func WriteJSON(w http.ResponseWriter, status int, v any) {
	data, err := json.Marshal(v)
	if err != nil {
		log.Printf("failed to marshal JSON response: %v", err)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"error":"internal server error"}` + "\n"))
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if _, err := w.Write(append(data, '\n')); err != nil {
		log.Printf("failed to write JSON response: %v", err)
	}
}

// WriteError sends a consistent JSON error payload for all error responses.
func WriteError(w http.ResponseWriter, status int, message string) {
	WriteJSON(w, status, errorResponse{Error: message})
}

// RequireMethod ensures a route only accepts the expected HTTP method,
// returning 405 Method Not Allowed in our consistent JSON error format.
func RequireMethod(method string, next http.HandlerFunc) http.HandlerFunc {
	// This is a closure function (remembers 'next', even after returning)
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != method {
			w.Header().Set("Allow", method)
			WriteError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		next(w, r)
	}
}

// NotFound handles unmatched paths with a JSON 404 instead of ServeMux's plain text 404.
func NotFound(w http.ResponseWriter, r *http.Request) {
	WriteError(w, http.StatusNotFound, "not found")
}
