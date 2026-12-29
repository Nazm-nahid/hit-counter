package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

const createTable = `
CREATE TABLE IF NOT EXISTS hit_counter (
	endpoint TEXT PRIMARY KEY,
	hits     BIGINT NOT NULL
)`

// A single atomic statement, so concurrent requests never lose a hit.
const incrementHits = `
INSERT INTO hit_counter (endpoint, hits) VALUES ($1, 1)
ON CONFLICT (endpoint) DO UPDATE SET hits = hit_counter.hits + 1
RETURNING hits`

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		return errors.New("DATABASE_URL is required")
	}
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	db, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		return err
	}
	defer db.Close()

	if _, err := db.Exec(ctx, createTable); err != nil {
		return err
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /hits", hitHandler(db))

	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}

	serveErr := make(chan error, 1)
	go func() { serveErr <- srv.ListenAndServe() }()
	log.Printf("listening on :%s", port)

	select {
	case err := <-serveErr:
		return err
	case <-ctx.Done():
	}

	log.Print("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}

func hitHandler(db *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()

		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")

		var hits int64
		if err := db.QueryRow(ctx, incrementHits, r.URL.Path).Scan(&hits); err != nil {
			log.Printf("increment hits: %v", err)
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]string{"error": "could not record hit"})
			return
		}
		json.NewEncoder(w).Encode(map[string]int64{"hits": hits})
	}
}
