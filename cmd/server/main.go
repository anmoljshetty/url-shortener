package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"url-shortener/internal/handler"
)

func main() {
	urlHandler := handler.NewURLHandler()

	// NewServeMux creates an isolated router instead of relying on the global
	// http.DefaultServeMux (which third-party imports could accidentally register on).
	mux := http.NewServeMux()
	mux.HandleFunc("/health", handler.RequireMethod(http.MethodGet, healthHandler))
	mux.HandleFunc("/shorten", handler.RequireMethod(http.MethodPost, urlHandler.Shorten))
	mux.HandleFunc("/{code}", handler.RequireMethod(http.MethodGet, urlHandler.Redirect))
	mux.HandleFunc("/", handler.NotFound)

	srv := &http.Server{
		Addr:    ":8080",
		Handler: mux,
		// Protects against attacks where a client sends headers very slowly.
		ReadHeaderTimeout: 5 * time.Second,
	}


	//signal.NotifyContext attaches a listener to the OS for signals (SIGINT / SIGTERM)
	//ctx will notify when ctrl+c is pressed and stop will disconnect the listeners
	//we can finish current requests instead of dropping them mid-response.
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	// Buffered channel
	serverErr := make(chan error, 1)

	go func() {
		log.Printf("server listening on %s", srv.Addr)
		// ListenAndServe blocks until the server stops,so we implement this in a go-routine
		// we dont consider normal server shutdowns here
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErr <- err
		}
	}()

	// Wait until either the server crashes OR we receive a shutdown signal.
	// it blocks the code after it
	select {
	case err := <-serverErr:
		log.Fatalf("server error: %v", err)
	case <-ctx.Done():
		log.Println("shutdown signal received, draining active requests...")
	}

	// Restore default signal behavior so a second Ctrl+C forces an immediate exit if needed.
	// basically removes listener on ctrl+c
	stop()

	// Give active requests up to 5 seconds to finish before forcing shutdown.
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	//if no users are there or 5 sec is complete,then it will shutdown
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Fatalf("graceful shutdown failed: %v", err)
	}

	log.Println("server stopped cleanly")
}

func healthHandler(w http.ResponseWriter, r *http.Request) {
	// Headers must be set before WriteHeader or Write, because those send the status line.
	// Order matters
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	if _, err := w.Write([]byte(`{"status":"ok"}` + "\n")); err != nil {
		log.Printf("failed to write health response: %v", err)
	}
}
