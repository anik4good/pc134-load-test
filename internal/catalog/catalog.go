// Package catalog manages the endpoint library users pick custom runs from.
// It is seeded on first boot with the vuexy-go-starter's safe READ routes
// (taken from cmd/server/main.go); write/mutation routes are intentionally
// not seeded — add them by hand only against disposable test environments.
package catalog

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"

	"loadtest-studio/internal/store"
)

// Defaults are the pre-seeded endpoints (method, path, auth type).
func Defaults() []store.Endpoint {
	inherit := func(method, path, desc string) store.Endpoint {
		return store.Endpoint{Method: method, Path: path, Auth: "inherit", Expect: 200, Weight: 1, Group: "API /api/v1", Desc: desc}
	}
	session := func(method, path, group, desc string) store.Endpoint {
		return store.Endpoint{Method: method, Path: path, Auth: "inherit", Expect: 200, Weight: 1, Group: group, Desc: desc}
	}
	eps := []store.Endpoint{
		{Method: "GET", Path: "/up", Auth: "none", Expect: 200, Weight: 1, Group: "Public", Desc: "health check"},
		inherit("GET", "/api/v1/profile", "signed-in user payload"),
		inherit("GET", "/api/v1/users", "user catalog (heaviest API read)"),
		inherit("GET", "/api/v1/user/1", "user detail"),
		inherit("GET", "/api/v1/roles", "role catalog"),
		inherit("GET", "/api/v1/permissions", "permission catalog"),
		session("GET", "/dashboard", "Web pages", "admin dashboard (full render)"),
		session("GET", "/users", "Web pages", "users page"),
		session("GET", "/roles", "Web pages", "roles page"),
		session("GET", "/permission", "Web pages", "permissions page"),
		session("GET", "/companies", "Web pages", "companies page"),
		session("GET", "/billing", "Web pages", "billing page"),
		session("GET", "/profile", "Web pages", "own profile page"),
		session("GET", "/user/get-list", "Web AJAX", "DataTables server-side list"),
		session("GET", "/role/get-list", "Web AJAX", "roles DataTables list"),
		session("GET", "/permission/get-list", "Web AJAX", "permissions DataTables list"),
		session("GET", "/company/get-list", "Web AJAX", "companies DataTables list"),
		session("GET", "/notifications/unread-count", "Web AJAX", "bell polling"),
		session("GET", "/notifications/recent", "Web AJAX", "bell dropdown"),
		session("GET", "/activity/list", "Web AJAX", "activity trail"),
		session("GET", "/server-status/log", "Web AJAX", "server status request feed"),
	}
	return eps
}

// Catalog is the JSON-file-backed endpoint library.
type Catalog struct {
	mu   sync.Mutex
	path string
	eps  []store.Endpoint
}

// Open loads the catalog from dir, seeding it on first use.
func Open(dir string) (*Catalog, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	c := &Catalog{path: filepath.Join(dir, "catalog.json")}
	b, err := os.ReadFile(c.path)
	if errors.Is(err, os.ErrNotExist) {
		c.eps = Defaults()
		return c, c.save()
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, &c.eps); err != nil {
		return nil, err
	}
	return c, nil
}

// All returns the endpoints.
func (c *Catalog) All() []store.Endpoint {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]store.Endpoint, len(c.eps))
	copy(out, c.eps)
	return out
}

// Replace persists a full new list (the UI edits the table wholesale).
func (c *Catalog) Replace(eps []store.Endpoint) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.eps = eps
	return c.save()
}

func (c *Catalog) save() error {
	b, err := json.MarshalIndent(c.eps, "", "  ")
	if err != nil {
		return err
	}
	tmp := c.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, c.path)
}
