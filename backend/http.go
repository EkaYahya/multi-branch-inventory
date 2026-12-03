package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"time"
)

type server struct {
	db     *sql.DB
	secret []byte
}

type apiError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

const (
	warehouseAdmin = "warehouse_admin"
	branchStaff    = "branch_staff"
)

func newServer(db *sql.DB, secret string) http.Handler {
	s := &server{db: db, secret: []byte(secret)}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.health)
	mux.HandleFunc("POST /api/auth/login", s.login)
	mux.HandleFunc("GET /api/auth/me", s.authenticated(s.me))
	mux.HandleFunc("GET /api/stock", s.authenticated(s.stock))
	mux.HandleFunc("GET /api/transfers", s.authenticated(s.transfers))
	mux.HandleFunc("POST /api/transfers", s.authenticated(s.createTransfer))
	mux.HandleFunc("GET /api/transfers/{id}", s.authenticated(s.transfer))
	mux.HandleFunc("POST /api/transfers/{id}/{action}", s.authenticated(s.actOnTransfer))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		mux.ServeHTTP(w, r)
	})
}

func (s *server) health(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := s.db.PingContext(ctx); err != nil {
		writeError(w, http.StatusServiceUnavailable, "database_unavailable", "Database belum siap.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func decodeJSON(w http.ResponseWriter, r *http.Request, value any) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(value); err == nil {
		if err := decoder.Decode(new(any)); errors.Is(err, io.EOF) {
			return true
		}
	}
	writeError(w, http.StatusBadRequest, "invalid_request", "Format data permintaan tidak valid.")
	return false
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		log.Printf("write response: %v", err)
	}
}

func writeError(w http.ResponseWriter, status int, code string, message string) {
	writeJSON(w, status, apiError{Code: code, Message: message})
}

func internalError(w http.ResponseWriter, err error) {
	log.Printf("request failed: %v", err)
	writeError(w, http.StatusInternalServerError, "internal_error", "Terjadi kesalahan pada server.")
}

func forbidden(w http.ResponseWriter) {
	writeError(w, http.StatusForbidden, "forbidden", "Anda tidak memiliki izin untuk tindakan ini.")
}

func notFound(w http.ResponseWriter) {
	writeError(w, http.StatusNotFound, "not_found", "Transfer tidak ditemukan.")
}
