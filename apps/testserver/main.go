package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

const addr = ":8080"

func main() {
	cfg, err := loadConfig()
	if err != nil {
		log.Fatalf("invalid configuration: %v", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	users := newUserStore()
	server := &http.Server{
		Addr:              addr,
		Handler:           newHandler(newTraffic(cfg.stallEvery, cfg.stallFor), users),
		ReadHeaderTimeout: 10 * time.Second,
	}

	go users.logSummary(ctx, userSummaryEvery)

	shutdownDone := make(chan struct{})
	go func() {
		defer close(shutdownDone)
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			log.Printf("shutdown: %v", err)
		}
	}()

	if cfg.stallEvery > 0 {
		log.Printf("stall mode: at the end of every %s the server freezes for %s", cfg.stallEvery, cfg.stallFor)
	}
	log.Printf("test server listening on %s", addr)
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
	<-shutdownDone
}

func newHandler(traffic *traffic, users *userStore) http.Handler {
	sessions := newSessions()
	tasks := newTaskStore()

	mux := http.NewServeMux()

	mux.HandleFunc("GET /fixed", handleFixed)
	mux.HandleFunc("GET /status/{code}", handleStatus)
	mux.HandleFunc("GET /flaky", handleFlaky)

	mux.HandleFunc("POST /auth/login", sessions.handleLogin)
	mux.Handle("POST /tasks", sessions.requireAuth(tasks.handleCreate))
	mux.Handle("GET /tasks/{id}", sessions.requireAuth(tasks.handleGet))
	mux.Handle("PATCH /tasks/{id}", sessions.requireAuth(tasks.handleUpdate))
	mux.Handle("DELETE /tasks/{id}", sessions.requireAuth(tasks.handleDelete))

	mux.HandleFunc("POST /users", users.handleCreate)

	mux.HandleFunc("GET /admin/stats", traffic.handleStats)
	mux.HandleFunc("POST /admin/reset", traffic.handleReset)
	mux.HandleFunc("GET /openapi.yaml", handleOpenAPI)

	return traffic.middleware(mux)
}
