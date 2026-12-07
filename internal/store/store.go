// Package store persists run history and the per-run configuration as a JSON
// file under data/. It is deliberately dependency-free: a local tool, one
// writer (the server process), guarded by a mutex.
package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Run statuses.
const (
	StatusPending     = "pending"
	StatusRunning     = "running"
	StatusCompleted   = "completed"   // k6 exit 0
	StatusBreached    = "breached"    // k6 exit 99: thresholds failed, summary still written
	StatusFailed      = "failed"      // k6 crashed / could not run
	StatusCanceled    = "canceled"    // killed from the UI
	StatusInterrupted = "interrupted" // server restarted mid-run
)

// Stage is one ramping-vus stage.
type Stage struct {
	Duration string `json:"duration"`
	Target   int64  `json:"target"`
}

// Endpoint is one request definition inside a custom run (also the catalog row).
type Endpoint struct {
	Method string `json:"method"`
	Path   string `json:"path"`
	Auth   string `json:"auth"` // inherit (run-level auth) | none (public)
	Body   string `json:"body,omitempty"`
	Expect int    `json:"expect"`
	Weight int    `json:"weight,omitempty"` // default 1
	Group  string `json:"group,omitempty"`  // catalog grouping only
	Desc   string `json:"desc,omitempty"`   // catalog note
}

// NormalizeAuth maps legacy Go-specific auth values to the universal ones.
func (e *Endpoint) NormalizeAuth() {
	if e.Auth == "bearer" || e.Auth == "session" || e.Auth == "" {
		e.Auth = "inherit"
	}
	if e.Auth != "none" {
		e.Auth = "inherit"
	}
}

// Scenario is the executor configuration of a custom run.
type Scenario struct {
	Executor     string  `json:"executor"` // ramping-vus | constant-vus | constant-arrival-rate
	VUs          int64   `json:"vus"`
	Duration     string  `json:"duration"`
	Rate         int64   `json:"rate"`
	PreAllocated int64   `json:"preAllocated"`
	MaxVUs       int64   `json:"maxVUs"`
	Stages       []Stage `json:"stages"`
	ThinkMin     float64 `json:"thinkMin"`
	ThinkMax     float64 `json:"thinkMax"`
}

// Thresholds are the pass/fail guards of a custom run.
type Thresholds struct {
	P95ms        int64   `json:"p95ms"`
	P99ms        int64   `json:"p99ms"`
	FailRatePct  float64 `json:"failRatePct"`  // max % of failed requests
	ChecksMinPct float64 `json:"checksMinPct"` // min % of passed checks
}

// AuthConfig is the run-level, app-agnostic authentication setup that the
// generated script applies to every endpoint marked "inherit".
type AuthConfig struct {
	Mode string `json:"mode"` // none | token | login | session

	// token: a static Authorization header value, e.g. "Bearer eyJ..." or
	// "Api-Key ...". Secret: kept in memory only, like the password.
	TokenValue string `json:"-"`
	TokenSet   bool   `json:"tokenSet"`

	// login: one request, then take the token out of the JSON response.
	LoginMethod   string `json:"loginMethod,omitempty"` // GET/POST
	LoginPath     string `json:"loginPath,omitempty"`
	LoginBody     string `json:"loginBody,omitempty"`     // raw: JSON if it starts with {, else form-encoded
	LoginTokenKey string `json:"loginTokenKey,omitempty"` // dot path into the JSON response, e.g. data.token
	LoginPrefix   string `json:"loginPrefix,omitempty"`   // Authorization scheme, default "Bearer "

	// session: classic form+cookie login (Laravel/Django/Rails style).
	SessionLoginPage string `json:"sessionLoginPage,omitempty"` // optional: GET this first (for CSRF)
	SessionCSRFField string `json:"sessionCsrfField,omitempty"` // optional: hidden input name; value replaces {{csrf}}
	SessionLoginPath string `json:"sessionLoginPath,omitempty"`
	SessionBody      string `json:"sessionBody,omitempty"`
	SessionCookie    string `json:"sessionCookie,omitempty"` // cookie to capture and reuse

	// ExtraHeaders sent on every request, one per line: "Name: value".
	ExtraHeaders string `json:"extraHeaders,omitempty"`
}

// Config is everything needed to reproduce a run. Password is carried in
// memory only (json:"-") so it never lands in runs.json, reports, or the UI.
type Config struct {
	Name        string `json:"name"`
	BaseURL     string `json:"baseUrl"`
	Email       string `json:"email,omitempty"`
	Password    string `json:"-"`
	HasPassword bool   `json:"hasPassword"`
	Mode        string `json:"mode"` // preset | custom
	Preset      string `json:"preset,omitempty"`

	Auth            *AuthConfig `json:"auth,omitempty"`
	Scenario        *Scenario   `json:"scenario,omitempty"`
	Thresholds      *Thresholds `json:"thresholds,omitempty"`
	Endpoints       []Endpoint  `json:"endpoints,omitempty"`
	AdvancedOptions string      `json:"advancedOptions,omitempty"`
	RememberEndpoint bool       `json:"rememberEndpoint,omitempty"`
}

// Run is one k6 execution.
type Run struct {
	ID         int       `json:"id"`
	Status     string    `json:"status"`
	ExitCode   int       `json:"exitCode"`
	Error      string    `json:"error,omitempty"`
	CreatedAt  time.Time `json:"createdAt"`
	StartedAt  time.Time `json:"startedAt,omitempty"`
	FinishedAt time.Time `json:"finishedAt,omitempty"`
	Config     Config    `json:"config"`

	ScriptPath  string `json:"scriptPath"`
	LogPath     string `json:"logPath"`
	SummaryPath string `json:"summaryPath"`
	ReportPath  string `json:"reportPath"`
}

// Elapsed of a finished run.
func (r *Run) Elapsed() time.Duration {
	if r.StartedAt.IsZero() {
		return 0
	}
	end := r.FinishedAt
	if end.IsZero() {
		end = time.Now()
	}
	return end.Sub(r.StartedAt)
}

// ElapsedStr is the template-friendly wall time ("" before start).
func (r *Run) ElapsedStr() string {
	if r.StartedAt.IsZero() {
		return ""
	}
	return r.Elapsed().Round(time.Second).String()
}

// Terminal reports whether the run will not change state anymore.
func (r *Run) Terminal() bool {
	switch r.Status {
	case StatusCompleted, StatusBreached, StatusFailed, StatusCanceled, StatusInterrupted:
		return true
	}
	return false
}

// ErrNotFound is returned for unknown run ids.
var ErrNotFound = errors.New("run not found")

// Store is the JSON-file-backed run history.
type Store struct {
	mu   sync.Mutex
	path string
	runs []*Run
	next int
}

// Open loads (or initializes) the run store under dir.
func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	s := &Store{path: filepath.Join(dir, "runs.json")}
	b, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, &s.runs); err != nil {
		return nil, fmt.Errorf("parse %s: %w", s.path, err)
	}
	for _, r := range s.runs {
		if r.ID > s.next {
			s.next = r.ID
		}
		// A server restart orphans anything that was mid-flight.
		if !r.Terminal() {
			r.Status = StatusInterrupted
			if !r.StartedAt.IsZero() {
				r.FinishedAt = time.Now()
			}
		}
	}
	return s, s.save()
}

// Create allocates and persists a new pending run.
func (s *Store) Create(cfg Config, paths func(id int) (script, log, summary, report string)) (*Run, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.next++
	id := s.next
	script, log, summary, report := paths(id)
	r := &Run{
		ID:          id,
		Status:      StatusPending,
		CreatedAt:   time.Now(),
		Config:      cfg,
		ScriptPath:  script,
		LogPath:     log,
		SummaryPath: summary,
		ReportPath:  report,
	}
	s.runs = append(s.runs, r)
	return r, s.save()
}

// Get returns a copy of one run.
func (s *Store) Get(id int) (*Run, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := s.byID(id)
	if r == nil {
		return nil, ErrNotFound
	}
	cp := *r
	return &cp, nil
}

// List returns all runs, newest first.
func (s *Store) List() []*Run {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]*Run, 0, len(s.runs))
	for i := len(s.runs) - 1; i >= 0; i-- {
		cp := *s.runs[i]
		out = append(out, &cp)
	}
	return out
}

// Active returns the run currently marked running, if any.
func (s *Store) Active() *Run {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := len(s.runs) - 1; i >= 0; i-- {
		if s.runs[i].Status == StatusRunning || s.runs[i].Status == StatusPending {
			cp := *s.runs[i]
			return &cp
		}
	}
	return nil
}

// Update mutates one run under the store lock and persists.
func (s *Store) Update(id int, fn func(r *Run)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := s.byID(id)
	if r == nil {
		return ErrNotFound
	}
	fn(r)
	return s.save()
}

func (s *Store) byID(id int) *Run {
	for _, r := range s.runs {
		if r.ID == id {
			return r
		}
	}
	return nil
}

func (s *Store) save() error {
	b, err := json.MarshalIndent(s.runs, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}
