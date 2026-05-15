// Command server is the demo HTTP API for queryhelper.
//
// One endpoint, GET /tasks, returns a paginated list backed by an
// in-memory dataset. Hit it with combinations like:
//
//	curl 'http://localhost:8080/tasks'
//	curl 'http://localhost:8080/tasks?page=2&page_size=5'
//	curl 'http://localhost:8080/tasks?search=red'
//	curl 'http://localhost:8080/tasks?status=active'
//	curl 'http://localhost:8080/tasks?status=active,pending&order=-created_at'
//
// Bad input gets a 400; unknown filter or order fields get a 400 with
// "unknown field" — the allowlist on Config makes that the easy path.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	qh "github.com/PS-safe/queryhelper"
	"github.com/PS-safe/queryhelper/slice"
)

type Task struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Body      string    `json:"body"`
	Status    string    `json:"status"`
	AuthorID  string    `json:"author_id"`
	CreatedAt time.Time `json:"created_at"`
}

var taskConfig = qh.Config{
	SearchableFields: []string{"title", "body"},
	FilterableFields: []string{"status", "author_id"},
	OrderableFields:  []string{"created_at", "title", "status"},
	DefaultPageSize:  10,
	MaxPageSize:      100,
	DefaultOrder:     []qh.OrderBy{{Field: "created_at", Desc: true}},
}

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	backend := slice.NewWithReflection(seedTasks())

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(200) })
	mux.HandleFunc("GET /tasks", listTasks(backend, logger))

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	addr := ":" + port
	logger.Info("listening", "addr", addr, "items", len(seedTasks()))

	srv := &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go func() { <-ctx.Done(); _ = srv.Shutdown(context.Background()) }()
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		logger.Error("server", "err", err)
		os.Exit(1)
	}
}

func listTasks(backend qh.Backend[Task], logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		spec, err := qh.Parse(r.URL.Query(), taskConfig)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		page, err := backend.Apply(r.Context(), spec, taskConfig)
		if err != nil {
			logger.Error("apply spec", "err", err)
			http.Error(w, "internal", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(page)
	}
}

func seedTasks() []Task {
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	rows := []struct{ title, body, status, author string }{
		{"Set up DNS", "Cloudflare + Vercel domain", "active", "u1"},
		{"Ship auth v0", "Argon2id, opaque sessions", "active", "u1"},
		{"Wire mailer into auth", "Email verify + reset", "active", "u2"},
		{"Write password-reset post", "Blog about session revocation", "pending", "u2"},
		{"Brevo domain verify", "Move off email-only sender", "pending", "u1"},
		{"Refactor portfolio nav", "Bigger hit area on mobile", "archived", "u3"},
		{"Add SES backend to mailer", "Once domain is verified", "pending", "u2"},
		{"Tilt animation polish", "Dial 6° → 4° if it feels gimmicky", "active", "u1"},
		{"OAuth providers", "Google + GitHub before WebAuthn", "pending", "u1"},
		{"Webhookd DLQ", "Dead-letter with replay", "pending", "u3"},
		{"Update CV", "List the research libs in skills", "archived", "u1"},
		{"Schedule talk pitch", "5-min internal demo", "pending", "u2"},
	}
	out := make([]Task, len(rows))
	for i, r := range rows {
		out[i] = Task{
			ID:        fmt.Sprintf("t_%02d", i+1),
			Title:     r.title,
			Body:      r.body,
			Status:    r.status,
			AuthorID:  r.author,
			CreatedAt: base.Add(time.Duration(i) * 24 * time.Hour),
		}
	}
	return out
}
