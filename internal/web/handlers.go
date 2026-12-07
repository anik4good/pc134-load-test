package web

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"loadtest-studio/internal/runner"
	"loadtest-studio/internal/store"
)

type handlers struct{ d Deps }

// page is the base payload every template receives.
type page struct {
	Title     string
	K6        string
	Active    *store.Run
	Flash     string
	OK        string
	Payload   any
}

func (h *handlers) base(w http.ResponseWriter, r *http.Request, title string) page {
	p := page{
		Title:  title,
		K6:     h.d.K6Version,
		Active: h.d.Store.Active(),
	}
	if e := r.URL.Query().Get("err"); e != "" {
		p.Flash = e
	}
	if o := r.URL.Query().Get("ok"); o != "" {
		p.OK = o
	}
	return p
}

// ---------- dashboard + history ----------

func (h *handlers) dashboard(w http.ResponseWriter, r *http.Request) {
	p := h.base(w, r, "Dashboard")
	p.Payload = struct {
		Runs    []*store.Run
		Presets []runner.Preset
	}{h.d.Store.List(), runner.Presets}
	render(w, "dashboard", p)
}

func (h *handlers) history(w http.ResponseWriter, r *http.Request) {
	p := h.base(w, r, "History")
	p.Payload = h.d.Store.List()
	render(w, "history", p)
}

// ---------- new run ----------

// newForm renders the form, optionally prefilled from a previous run (?from=).
func (h *handlers) newForm(w http.ResponseWriter, r *http.Request) {
	cfg := h.defaults()
	if from := r.URL.Query().Get("from"); from != "" {
		if id, err := strconv.Atoi(from); err == nil {
			if prev, err := h.d.Store.Get(id); err == nil {
				cfg = prev.Config // password never persisted; user re-enters it
				cfg.Password = ""
				cfg.HasPassword = false
				cfg.Name = cfg.Name + " (rerun)"
			}
		}
	}
	h.renderNew(w, r, cfg, "")
}

func (h *handlers) defaults() store.Config {
	return store.Config{
		Name:    "Ad-hoc test",
		BaseURL: "http://127.0.0.1:8017",
		Email:   "admin@test.com",
		Mode:    "custom",
		Auth: &store.AuthConfig{
			// Prefilled with the vuexy-go-starter contract: picking "login
			// request" auth against the Go app works with zero edits. The
			// {{email}}/{{password}} placeholders are substituted from env at
			// runtime, so credentials never land in the script file.
			Mode:          "login",
			LoginMethod:   "POST",
			LoginPath:     "/api/v1/login",
			LoginBody:     "email={{email}}&password={{password}}",
			LoginTokenKey: "access_token",
			LoginPrefix:   "Bearer ",
		},
		Scenario: &store.Scenario{
			Executor: "ramping-vus",
			Stages: []store.Stage{
				{Duration: "30s", Target: 10},
				{Duration: "1m", Target: 10},
				{Duration: "20s", Target: 0},
			},
			ThinkMin: 0.5,
			ThinkMax: 1.5,
		},
		Thresholds: &store.Thresholds{P95ms: 800, P99ms: 2000, FailRatePct: 1, ChecksMinPct: 99},
	}
}

// fillScenarioGuards ensures the form always renders against a present
// auth/scenario/thresholds (a preset rerun has none of them).
func (h *handlers) fillScenarioGuards(cfg *store.Config) {
	d := h.defaults()
	if cfg.Auth == nil {
		cfg.Auth = d.Auth
	}
	if cfg.Scenario == nil {
		cfg.Scenario = d.Scenario
	}
	if cfg.Thresholds == nil {
		cfg.Thresholds = d.Thresholds
	}
}

func (h *handlers) renderNew(w http.ResponseWriter, r *http.Request, cfg store.Config, errMsg string) {
	h.fillScenarioGuards(&cfg)
	p := h.base(w, r, "New test")
	if errMsg != "" {
		p.Flash = errMsg
	}
	p.Payload = struct {
		Cfg     store.Config
		Presets []runner.Preset
		Catalog []store.Endpoint
	}{
		cfg,
		runner.Presets,
		h.d.Catalog.All(),
	}
	render(w, "new", p)
}

func (h *handlers) newSubmit(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	f := r.PostForm
	cfg := store.Config{
		Name:     strings.TrimSpace(f.Get("name")),
		BaseURL:  strings.TrimSpace(f.Get("base_url")),
		Email:    strings.TrimSpace(f.Get("email")),
		Password: f.Get("password"),
		Mode:     f.Get("mode"),
		Preset:   f.Get("preset"),
		AdvancedOptions: strings.TrimSpace(f.Get("advanced")),
	}
	cfg.HasPassword = cfg.Password != ""
	if cfg.Name == "" {
		cfg.Name = "Untitled test"
	}

	if cfg.Mode == "preset" {
		run, err := h.d.Runner.Start(cfg)
		if err != nil {
			h.renderNew(w, r, cfg, err.Error())
			return
		}
		http.Redirect(w, r, fmt.Sprintf("/runs/%d", run.ID), http.StatusSeeOther)
		return
	}

	sc := &store.Scenario{
		Executor:     f.Get("executor"),
		VUs:          atoi64(f.Get("vus_count")),
		Duration:     f.Get("duration"),
		Rate:         atoi64(f.Get("rate")),
		PreAllocated: atoi64(f.Get("pre_alloc")),
		MaxVUs:       atoi64(f.Get("max_vus")),
		ThinkMin:     atof64(f.Get("think_min")),
		ThinkMax:     atof64(f.Get("think_max")),
	}
	for i, dur := range f["stage_dur"] {
		if i >= len(f["stage_target"]) {
			break
		}
		sc.Stages = append(sc.Stages, store.Stage{Duration: strings.TrimSpace(dur), Target: atoi64(f["stage_target"][i])})
	}
	th := &store.Thresholds{
		P95ms:        atoi64(f.Get("p95")),
		P99ms:        atoi64(f.Get("p99")),
		FailRatePct:  atof64(f.Get("fail_pct")),
		ChecksMinPct: atof64(f.Get("checks_pct")),
	}

	auth := &store.AuthConfig{
		Mode:             f.Get("auth_mode"),
		TokenValue:       f.Get("auth_token"),
		LoginMethod:      f.Get("login_method"),
		LoginPath:        f.Get("login_path"),
		LoginBody:        f.Get("login_body"),
		LoginTokenKey:    f.Get("login_token_key"),
		LoginPrefix:      f.Get("login_prefix"),
		SessionLoginPage: f.Get("session_login_page"),
		SessionCSRFField: f.Get("session_csrf_field"),
		SessionLoginPath: f.Get("session_login_path"),
		SessionBody:      f.Get("session_body"),
		SessionCookie:    f.Get("session_cookie"),
		ExtraHeaders:     f.Get("extra_headers"),
	}
	auth.TokenSet = auth.TokenValue != ""
	if auth.Mode != "none" && auth.Mode != "token" && auth.Mode != "login" && auth.Mode != "session" {
		auth.Mode = "none"
	}

	// Selected endpoints: checkbox values are indexes into the parallel arrays.
	methods, paths := f["ep_method"], f["ep_path"]
	auths, bodies := f["ep_auth"], f["ep_body"]
	expects, weights := f["ep_expect"], f["ep_weight"]
	var eps []store.Endpoint
	for _, si := range f["ep"] {
		i, err := strconv.Atoi(si)
		if err != nil || i >= len(paths) {
			continue
		}
		ep := store.Endpoint{
			Method: methods[i],
			Path:   strings.TrimSpace(paths[i]),
			Auth:   auths[i],
			Body:   bodies[i],
			Expect: int(atoi64(expects[i])),
			Weight: int(atoi64(weights[i])),
		}
		if ep.Expect == 0 {
			ep.Expect = 200
		}
		eps = append(eps, ep)
	}
	cfg.Endpoints = eps
	cfg.Auth, cfg.Scenario, cfg.Thresholds = auth, sc, th
	cfg.RememberEndpoint = f.Get("remember_endpoints") == "on"

	run, err := h.d.Runner.Start(cfg)
	if err != nil {
		h.renderNew(w, r, cfg, err.Error())
		return
	}
	http.Redirect(w, r, fmt.Sprintf("/runs/%d", run.ID), http.StatusSeeOther)
}

// ---------- run detail / artifacts ----------

func (h *handlers) runDetail(w http.ResponseWriter, r *http.Request) {
	id := pathID(r)
	run, err := h.d.Store.Get(id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	p := h.base(w, r, fmt.Sprintf("Run #%d", id))
	_, reportExists := os.Stat(run.ReportPath)
	p.Payload = struct {
		Run          *store.Run
		ReportExists bool
		LogTail      string
	}{run, reportExists == nil, tail(run.LogPath, 6000)}
	render(w, "run", p)
}

// runStatus is the poll endpoint: status, progress parsed from k6's own
// progress lines, and a fresh log tail while running.
func (h *handlers) runStatus(w http.ResponseWriter, r *http.Request) {
	run, err := h.d.Store.Get(pathID(r))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	tail := tail(run.LogPath, 6000)
	pct, elapsed, total := parseProgress(tail)
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{
		"id":       run.ID,
		"status":   run.Status,
		"elapsed":  run.Elapsed().Round(time.Second).String(),
		"progress": pct,
		"stage":    elapsed,
		"total":    total,
		"log_tail": tail,
	})
}

// parseProgress extracts the latest scenario progress from k6's status lines,
// e.g. `load [ 37% ] 4 VUs 04.5s/12s` → (37, "04.5s", "12s").
func parseProgress(logTail string) (pct int, elapsed, total string) {
	lines := strings.Split(logTail, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		line := lines[i]
		m := progressRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		pct, _ = strconv.Atoi(m[1])
		elapsed, total = m[2], m[3]
		return pct, elapsed, total
	}
	return 0, "", ""
}

var progressRe = regexp.MustCompile(`\[\s*(\d+)%\s*\].*?(\d[\dhms.]+)/(\d[\dhms.]+)\s*$`)

func (h *handlers) runCancel(w http.ResponseWriter, r *http.Request) {
	id := pathID(r)
	if err := h.d.Runner.Cancel(id); err != nil {
		http.Redirect(w, r, "/runs/"+strconv.Itoa(id)+"?err="+url.QueryEscape(err.Error()), http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/runs/"+strconv.Itoa(id), http.StatusSeeOther)
}

func (h *handlers) runLog(w http.ResponseWriter, r *http.Request) {
	run, err := h.d.Store.Get(pathID(r))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	b, err := os.ReadFile(run.LogPath)
	if err != nil {
		b = []byte("(no log yet)")
	}
	w.Write(b)
}

func (h *handlers) runScript(w http.ResponseWriter, r *http.Request) {
	run, err := h.d.Store.Get(pathID(r))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	b, err := os.ReadFile(run.ScriptPath)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	w.Write(b)
}

func (h *handlers) reportFile(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("file")
	// Only serve files we generated: run-<digits>.html
	if !strings.HasPrefix(name, "run-") || !strings.HasSuffix(name, ".html") {
		http.NotFound(w, r)
		return
	}
	idPart := strings.TrimSuffix(strings.TrimPrefix(name, "run-"), ".html")
	if _, err := strconv.Atoi(idPart); err != nil {
		http.NotFound(w, r)
		return
	}
	http.ServeFile(w, r, h.d.Runner.Root()+"/reports/"+name)
}

// ---------- catalog ----------

func (h *handlers) catalogForm(w http.ResponseWriter, r *http.Request) {
	p := h.base(w, r, "Endpoint catalog")
	eps := h.d.Catalog.All()
	sort.SliceStable(eps, func(i, j int) bool {
		if eps[i].Group != eps[j].Group {
			return eps[i].Group < eps[j].Group
		}
		return eps[i].Path < eps[j].Path
	})
	p.Payload = eps
	render(w, "catalog", p)
}

func (h *handlers) catalogSave(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	f := r.PostForm
	methods, paths := f["ep_method"], f["ep_path"]
	auths, bodies := f["ep_auth"], f["ep_body"]
	expects, weights := f["ep_expect"], f["ep_weight"]
	groups, descs, dels := f["ep_group"], f["ep_desc"], map[string]bool{}
	for _, d := range f["ep_del"] {
		dels[d] = true
	}

	var eps []store.Endpoint
	for i := range paths {
		if dels[strconv.Itoa(i)] {
			continue
		}
		ep := store.Endpoint{
			Method: methods[i],
			Path:   strings.TrimSpace(paths[i]),
			Auth:   auths[i],
			Body:   bodies[i],
			Expect: int(atoi64(expects[i])),
			Weight: int(atoi64(weights[i])),
			Group:  groups[i],
			Desc:   descs[i],
		}
		if ep.Path == "" {
			continue
		}
		ep.NormalizeAuth()
		if ep.Expect == 0 {
			ep.Expect = 200
		}
		if ep.Weight == 0 {
			ep.Weight = 1
		}
		eps = append(eps, ep)
	}
	if err := h.d.Catalog.Replace(eps); err != nil {
		http.Redirect(w, r, "/catalog?err="+url.QueryEscape(err.Error()), http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/catalog?ok=Saved", http.StatusSeeOther)
}

// ---------- helpers ----------

func tail(path string, max int) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	if len(b) > max {
		b = b[len(b)-max:]
	}
	return string(b)
}

func atoi64(s string) int64 {
	v, _ := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	return v
}

func atof64(s string) float64 {
	v, _ := strconv.ParseFloat(strings.TrimSpace(s), 64)
	return v
}
