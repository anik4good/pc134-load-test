// Package web serves the LoadTest Studio UI: dashboard, new-test form, run
// detail with live log, endpoint catalog, and the per-run HTML reports.
package web

import (
	"io/fs"
	"log"
	"net/http"
	"strconv"

	"loadtest-studio/internal/catalog"
	"loadtest-studio/internal/runner"
	"loadtest-studio/internal/store"
)

// Deps are the collaborators the handlers need.
type Deps struct {
	Store     *store.Store
	Catalog   *catalog.Catalog
	Runner    *runner.Runner
	K6Version string
}

// New builds the HTTP handler for the UI.
func New(d Deps) http.Handler {
	h := &handlers{d: d}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", h.dashboard)
	mux.HandleFunc("GET /run/new", h.newForm)
	mux.HandleFunc("POST /run/new", h.newSubmit)
	mux.HandleFunc("GET /runs", h.history)
	mux.HandleFunc("GET /runs/{id}", h.runDetail)
	mux.HandleFunc("POST /runs/{id}/cancel", h.runCancel)
	mux.HandleFunc("GET /api/runs/{id}", h.runStatus)
	mux.HandleFunc("GET /runs/{id}/log", h.runLog)
	mux.HandleFunc("GET /runs/{id}/script", h.runScript)
	mux.HandleFunc("GET /reports/{file}", h.reportFile)
	mux.HandleFunc("GET /catalog", h.catalogForm)
	mux.HandleFunc("POST /catalog", h.catalogSave)

	sub, err := fs.Sub(staticFS, "static")
	if err != nil {
		log.Fatalf("static fs: %v", err)
	}
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(http.FS(sub))))

	return logRequests(mux)
}

func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r)
		log.Printf("%s %s", r.Method, r.URL.Path)
	})
}

func pathID(r *http.Request) int {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		return 0
	}
	return id
}
