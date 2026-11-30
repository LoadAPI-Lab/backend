package main

import (
	"context"
	"log"
	"net/http"
	"strings"
	"sync/atomic"
	"time"
)

const (
	maxUsers          = 100_000
	userSummaryEvery  = 5 * time.Second
	userSummaryLatest = 3
)

type user struct {
	ID    int64  `json:"id"`
	Email string `json:"email"`
	Name  string `json:"name,omitempty"`
}

type userStore struct {
	byEmail *boundedMap[string, user]
	lastID  atomic.Int64
}

type createUserRequest struct {
	Email string `json:"email"`
	Name  string `json:"name"`
}

func newUserStore() *userStore {
	return &userStore{byEmail: newBoundedMap[string, user](maxUsers)}
}

func (s *userStore) handleCreate(w http.ResponseWriter, r *http.Request) {
	var req createUserRequest
	if !readJSON(w, r, &req) {
		return
	}
	email := strings.ToLower(strings.TrimSpace(req.Email))
	if !strings.Contains(email, "@") {
		writeError(w, http.StatusBadRequest, "email is required and must contain @")
		return
	}

	u := user{ID: s.lastID.Add(1), Email: email, Name: req.Name}
	if !s.byEmail.Add(email, u) {
		writeError(w, http.StatusConflict, "user with this email already exists")
		return
	}
	writeJSON(w, http.StatusCreated, dataResponse{Data: u})
}

func (s *userStore) logSummary(ctx context.Context, every time.Duration) {
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	last := 0
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			total, latest := s.byEmail.Latest(userSummaryLatest)
			if total == last {
				continue
			}
			log.Printf("users: total=%d (%+d), latest: %s", total, total-last, strings.Join(latest, ", "))
			last = total
		}
	}
}
