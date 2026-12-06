package main

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	// Blank import registers the pgx driver with Go's standard database/sql package.
	_ "github.com/jackc/pgx/v5/stdlib"

	"url-shortener/internal/cache"
	"url-shortener/internal/handler"
	"url-shortener/internal/store"
	"url-shortener/migrations"
)

func main() {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = "postgres://postgres:postgres@localhost:5432/url_shortener?sslmode=disable"
	}

	// sql.Open creates a connection pool handle (*sql.DB), not a single connection.
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		log.Fatalf("failed to open database: %v", err)
	}
	defer db.Close()

	// Tune the built-in pool so we reuse connections instead of opening a new TCP/TLS
	// connection to PostgreSQL on every request.
	db.SetMaxOpenConns(25)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(5 * time.Minute)

	startupCtx, cancelStartup := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelStartup()

	// sql.Open is lazy; PingContext verifies Postgres is actually reachable right now.
	if err := db.PingContext(startupCtx); err != nil {
		log.Fatalf("failed to connect to database: %v", err)
	}

	if err := migrations.Run(startupCtx, db); err != nil {
		log.Fatalf("failed to run migrations: %v", err)
	}

	redisAddr := os.Getenv("REDIS_ADDR")
	if redisAddr == "" {
		redisAddr = "localhost:6379"
	}

	cacheTTL := 1 * time.Hour
	if ttlEnv := os.Getenv("CACHE_TTL"); ttlEnv != "" {
		parsedTTL, err := time.ParseDuration(ttlEnv)
		if err != nil || parsedTTL <= 0 {
			log.Fatalf("invalid CACHE_TTL %q (expected positive duration like 1h or 30m): %v", ttlEnv, err)
		}
		cacheTTL = parsedTTL
	}

	urlCache := cache.NewRedisCache(redisAddr, cacheTTL)
	defer urlCache.Close()

	// Redis is a cache, not the source of truth: warn if unreachable at startup
	// instead of crashing, so redirects can still fall back to Postgres.
	if err := urlCache.Ping(startupCtx); err != nil {
		log.Printf("warning: redis unavailable at %s (%v); redirects will fall back to postgres", redisAddr, err)
	} else {
		log.Printf("connected to redis at %s (ttl=%s)", redisAddr, cacheTTL)
	}

	urlStore := store.NewPostgresStore(db)
	urlHandler := handler.NewURLHandler(urlStore, urlCache)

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
