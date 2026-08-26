package main

import (
	"context"
	"database/sql"
	"log/slog"
	"net/http"
	"time"

	"github.com/gorilla/mux"
)

func NewRouter(db *sql.DB) *mux.Router {
	r := mux.NewRouter()
	r.Use(loggingMiddleware)
	r.Use(timeoutMiddleware(5 * time.Second))

	r.HandleFunc("/health", handleHealth).Methods("GET")
	r.HandleFunc("/tasks", handleCreateTask(db)).Methods("POST")
	r.HandleFunc("/tasks", handleGetTasks(db)).Methods("GET")
	r.HandleFunc("/tasks/{id:[0-9]+}", handleGetTask(db)).Methods("GET")
	r.HandleFunc("/tasks/{id:[0-9]+}", handleUpdateTask(db)).Methods("PUT")
	r.HandleFunc("/tasks/{id:[0-9]+}", handleDeleteTask(db)).Methods("DELETE")
	r.HandleFunc("/tags", handleCreateTag(db)).Methods("POST")
	r.HandleFunc("/tags", handleGetTags(db)).Methods("GET")
	r.HandleFunc("/stats", handleGetStats(db)).Methods("GET")
	return r
}

func timeoutMiddleware(d time.Duration) mux.MiddlewareFunc {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx, cancel := context.WithTimeout(r.Context(), d)
			defer cancel()
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func loggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(sw, r)
		slog.Info("request",
			"method", r.Method,
			"path", r.URL.Path,
			"status", sw.status,
			"duration_ms", time.Since(start).Milliseconds(),
		)
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(status int) {
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}
