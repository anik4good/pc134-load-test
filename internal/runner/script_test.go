package runner

import (
	"strings"
	"testing"

	"loadtest-studio/internal/store"
)

func TestBuildScriptLoginAuth(t *testing.T) {
	cfg := store.Config{
		Name:    "t",
		BaseURL: "http://127.0.0.1:8017/",
		Email:   "admin@test.com",
		Mode:    "custom",
		Auth: &store.AuthConfig{
			Mode: "login", LoginMethod: "POST", LoginPath: "/api/v1/login",
			LoginBody: "email={{email}}&password={{password}}", LoginTokenKey: "access_token", LoginPrefix: "Bearer ",
			ExtraHeaders: "X-API-Key: abc123\nnot-a-header",
		},
		Endpoints: []store.Endpoint{
			{Method: "GET", Path: "/api/v1/users", Auth: "inherit", Expect: 200, Weight: 2},
			{Method: "GET", Path: "/dashboard", Auth: "inherit", Expect: 200},
		},
		Scenario: &store.Scenario{
			Executor: "constant-vus", VUs: 3, Duration: "10s",
			ThinkMin: 0.5, ThinkMax: 1,
		},
		Thresholds: &store.Thresholds{P95ms: 500, FailRatePct: 1, ChecksMinPct: 99},
	}
	b, err := buildScript(7, cfg, cfg.Scenario, cfg.Thresholds)
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	for _, want := range []string{
		"run #7", `"executor": "constant-vus"`, `"p(95)<500"`,
		`AUTH.mode === 'login'`, `"tokenKey": "access_token"`,
		`'Authorization'] = (l.prefix || 'Bearer ') + tok`,
		// weight 2 ⇒ the users endpoint appears twice in the pool
		"/api/v1/users", "/dashboard",
		// extra headers parsed; malformed line skipped
		`"X-API-Key": "abc123"`,
		"handleSummary", "BASE + ep.path",
		// placeholders survive into the generated script (filled from env at runtime)
		"{{email}}", "{{password}}",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("generated script missing %q", want)
		}
	}
	if got := strings.Count(s, `"/api/v1/users"`); got != 2 {
		t.Errorf("weight expansion: users appears %d times, want 2", got)
	}
}

func TestBuildScriptLegacyAuthNormalization(t *testing.T) {
	cfg := store.Config{
		Name: "t", BaseURL: "http://x", Mode: "custom",
		Endpoints: []store.Endpoint{
			{Method: "GET", Path: "/a", Auth: "bearer", Expect: 200},
			{Method: "GET", Path: "/b", Auth: "", Expect: 200},
		},
		Scenario: &store.Scenario{Executor: "constant-vus", VUs: 1, Duration: "5s"},
	}
	b, err := buildScript(1, cfg, cfg.Scenario, nil)
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	if !strings.Contains(s, `"auth": "inherit"`) || strings.Count(s, `"auth": "inherit"`) != 2 {
		t.Errorf("legacy auth values should normalize to inherit:\n%s", s)
	}
}

func TestBuildScriptNoAuth(t *testing.T) {
	cfg := store.Config{
		Name: "t", BaseURL: "http://x", Mode: "custom",
		Endpoints: []store.Endpoint{{Method: "GET", Path: "/up", Auth: "none", Expect: 200}},
		Scenario: &store.Scenario{
			Executor: "constant-arrival-rate", Rate: 100, Duration: "5s",
		},
	}
	b, err := buildScript(1, cfg, cfg.Scenario, nil)
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	if !strings.Contains(s, `"mode": "none"`) {
		t.Error("auth mode none not set")
	}
	if !strings.Contains(s, `"rate": 100`) {
		t.Error("arrival rate not set")
	}
}

func TestBuildScriptSessionAuth(t *testing.T) {
	cfg := store.Config{
		Name: "t", BaseURL: "http://x", Mode: "custom",
		Auth: &store.AuthConfig{
			Mode: "session", SessionLoginPage: "/login", SessionCSRFField: "_token",
			SessionLoginPath: "/login", SessionBody: "email={{email}}&password={{password}}&_token={{csrf}}",
			SessionCookie: "sess",
		},
		Endpoints: []store.Endpoint{{Method: "GET", Path: "/dashboard", Auth: "inherit", Expect: 200}},
		Scenario:  &store.Scenario{Executor: "constant-vus", VUs: 1, Duration: "5s"},
	}
	b, err := buildScript(2, cfg, cfg.Scenario, nil)
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	for _, want := range []string{
		`AUTH.mode === 'session'`, `"csrfField": "_token"`, `"cookie": "sess"`,
		"{{csrf}}", "cookieJar().set(BASE",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("session script missing %q", want)
		}
	}
}

func TestExpandEndpointsRejectsBadPath(t *testing.T) {
	if _, err := expandEndpoints([]store.Endpoint{{Method: "GET", Path: "api/v1"}}); err == nil {
		t.Fatal("expected error for path without leading slash")
	}
	if _, err := expandEndpoints(nil); err == nil {
		t.Fatal("expected error for empty selection")
	}
}

func TestBuildOptionsAdvanced(t *testing.T) {
	opts, err := buildOptions(store.Scenario{Executor: "ramping-vus", Stages: []store.Stage{{Duration: "10s", Target: 5}}},
		&store.Thresholds{P95ms: 300, P99ms: 900}, []string{"GET /api/v1/users"})
	if err != nil {
		t.Fatal(err)
	}
	scens, ok := opts["scenarios"].(map[string]any)
	if !ok {
		t.Fatalf("scenarios missing: %v", opts)
	}
	load, ok := scens["load"].(map[string]any)
	if !ok || load["executor"] != "ramping-vus" {
		t.Fatalf("load scenario wrong: %v", scens)
	}
	th, ok := opts["thresholds"].(map[string]any)
	if !ok {
		t.Fatal("thresholds missing")
	}
	dur := th["http_req_duration"].([]string)
	if len(dur) != 2 || dur[0] != "p(95)<300" || dur[1] != "p(99)<900" {
		t.Fatalf("duration thresholds wrong: %v", dur)
	}
	sentinel := th["http_req_duration{name:GET /api/v1/users}"].([]string)
	if len(sentinel) != 1 || sentinel[0] != SentinelThreshold {
		t.Fatalf("sentinel threshold wrong: %v", sentinel)
	}
}

func TestParseExtraHeaders(t *testing.T) {
	h := parseExtraHeaders(&store.AuthConfig{ExtraHeaders: "X-API-Key: abc\nBad-Line\n  A :  b  \n\n"})
	if h["X-API-Key"] != "abc" || h["A"] != "b" || len(h) != 2 {
		t.Fatalf("headers wrong: %v", h)
	}
}
