package k6script

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestBuildScriptLoginAuth(t *testing.T) {
	cfg := Config{
		Name:    "t",
		BaseURL: "http://127.0.0.1:8017/",
		Auth: Auth{
			Mode: AuthLogin, LoginMethod: "POST", LoginPath: "/api/v1/login",
			LoginBody: "email={{email}}&password={{password}}", LoginTokenKey: "access_token", LoginPrefix: "Bearer ",
			ExtraHeaders: "X-API-Key: abc123\nnot-a-header",
		},
		Endpoints: []Endpoint{
			{Method: "GET", Path: "/api/v1/users", Auth: "inherit", Expect: 200, Weight: 2},
			{Method: "GET", Path: "/dashboard", Auth: "inherit", Expect: 200},
		},
		Scenario: Scenario{
			Executor: ConstantVUs, VUs: 3, Duration: "10s",
			ThinkMin: 0.5, ThinkMax: 1,
		},
		Thresholds: Thresholds{P95ms: 500, FailRatePct: 1, ChecksMinPct: 99},
	}
	b, err := Build(7, cfg)
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	for _, want := range []string{
		"run #7", `"executor": "constant-vus"`, `"p(95)<500"`,
		`AUTH.mode === 'login'`, `"tokenKey": "access_token"`,
		`'Authorization'] = (l.prefix || 'Bearer ') + tok`,
		"/api/v1/users", "/dashboard",
		`"X-API-Key": "abc123"`,
		"handleSummary", "fill(ep.path, ctx, true)",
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
	cfg := Config{
		Name: "t", BaseURL: "http://x",
		Endpoints: []Endpoint{
			{Method: "GET", Path: "/a", Auth: "bearer", Expect: 200},
			{Method: "GET", Path: "/b", Auth: "", Expect: 200},
		},
		Scenario: Scenario{Executor: ConstantVUs, VUs: 1, Duration: "5s"},
	}
	b, err := Build(1, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Count(string(b), `"auth": "inherit"`); got != 2 {
		t.Errorf("legacy auth values should normalize to inherit, got %d", got)
	}
}

func TestBuildScriptNoAuth(t *testing.T) {
	cfg := Config{
		Name: "t", BaseURL: "http://x",
		Endpoints: []Endpoint{{Method: "GET", Path: "/up", Auth: "none", Expect: 200}},
		Scenario:  Scenario{Executor: ConstantArrivalRate, Rate: 100, Duration: "5s"},
	}
	b, err := Build(1, cfg)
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

func TestBuildScriptSkipsLoginWhenNoEndpointInherits(t *testing.T) {
	cfg := Config{
		Name: "t", BaseURL: "http://x",
		Auth:      Auth{Mode: AuthLogin, LoginPath: "/login", LoginTokenKey: "access_token"},
		Endpoints: []Endpoint{{Method: "GET", Path: "/healthz", Auth: "none", Expect: 200}},
		Scenario:  Scenario{Executor: SharedIterations, VUs: 1, Iterations: 1},
	}
	if cfg.UsesAuth() {
		t.Fatal("UsesAuth should be false when every endpoint is public")
	}
	b, err := Build(1, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "const AUTH = {\n  \"mode\": \"none\"\n}") {
		t.Errorf("login should be skipped:\n%s", b)
	}
}

func TestBuildScriptSessionAuth(t *testing.T) {
	cfg := Config{
		Name: "t", BaseURL: "http://x",
		Auth: Auth{
			Mode: AuthSession, SessionLoginPage: "/login", SessionCSRFField: "_token",
			SessionLoginPath: "/login", SessionBody: "email={{email}}&password={{password}}&_token={{csrf}}",
			SessionCookie: "sess",
		},
		Endpoints: []Endpoint{{Method: "GET", Path: "/dashboard", Auth: "inherit", Expect: 200}},
		Scenario:  Scenario{Executor: ConstantVUs, VUs: 1, Duration: "5s"},
	}
	b, err := Build(2, cfg)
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

func TestBuildScriptPlaceholdersAndVariables(t *testing.T) {
	cfg := Config{
		Name: "chatbot", BaseURL: "https://chatbot.example",
		Variables: []string{"widget_token"},
		Endpoints: []Endpoint{{
			Method: "POST", Path: "/api/widget/{{widget_token}}/chat", Auth: "none", Expect: 200,
			Body: `{"message": "hi {{iter}}", "visitor_id": "lt-{{vu}}", "req": "{{uuid}}"}`,
		}},
		Scenario: Scenario{Executor: ConstantVUs, VUs: 2, Duration: "5s"},
	}
	b, err := Build(3, cfg)
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	for _, want := range []string{
		`const VARS = [
  "widget_token"
]`,
		"__ENV['LT_VAR_' + name.toUpperCase()]",
		"case 'vu': return String(ctx ? ctx.vu : 0);",
		"case 'iter': return String(ctx ? ctx.iter : 0);",
		"case 'uuid':",
		"const ctx = { vu: __VU, iter: __ITER, uuid: uuidv4() };",
		"encodeURIComponent(VAR_VALUES[name])",
		// the templated path is the metric tag, so the token never reaches reports
		"tags: { name: ep.method + ' ' + ep.path }",
		`/api/widget/{{widget_token}}/chat`,
		`lt-{{vu}}`,
	} {
		if !strings.Contains(s, want) {
			t.Errorf("script missing %q", want)
		}
	}
	if got := VarEnv("widget_token"); got != "LT_VAR_WIDGET_TOKEN" {
		t.Errorf("VarEnv = %q", got)
	}
}

func TestValidateVariable(t *testing.T) {
	for _, ok := range []string{"widget_token", "a", "tenant2"} {
		if err := ValidateVariable(ok); err != nil {
			t.Errorf("%q: %v", ok, err)
		}
	}
	for _, bad := range []string{"", "Widget", "2x", "vu", "uuid", "email", "has-dash"} {
		if err := ValidateVariable(bad); err == nil {
			t.Errorf("%q should be rejected", bad)
		}
	}
	if _, err := Build(1, Config{BaseURL: "http://x", Variables: []string{"iter"},
		Endpoints: []Endpoint{{Method: "GET", Path: "/"}}, Scenario: Scenario{Executor: SharedIterations}}); err == nil {
		t.Error("Build should reject a reserved variable name")
	}
}

func TestExpandEndpointsRejectsBadPath(t *testing.T) {
	if _, err := ExpandEndpoints([]Endpoint{{Method: "GET", Path: "api/v1"}}); err == nil {
		t.Fatal("expected error for path without leading slash")
	}
	if _, err := ExpandEndpoints(nil); err == nil {
		t.Fatal("expected error for empty selection")
	}
}

func TestBuildOptionsAdvanced(t *testing.T) {
	opts, err := BuildOptions(Scenario{Executor: RampingVUs, Stages: []Stage{{Duration: "10s", Target: 5}}},
		Thresholds{P95ms: 300, P99ms: 900}, []string{"GET /api/v1/users"})
	if err != nil {
		t.Fatal(err)
	}
	scens, ok := opts["scenarios"].(map[string]any)
	if !ok {
		t.Fatalf("scenarios missing: %v", opts)
	}
	load, ok := scens["load"].(map[string]any)
	if !ok || load["executor"] != RampingVUs {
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
	if got := th["http_reqs{name:GET /api/v1/users}"].([]string); got[0] != SentinelCountThreshold {
		t.Fatalf("count sentinel wrong: %v", got)
	}
	if got := th["http_req_failed{name:GET /api/v1/users}"].([]string); got[0] != SentinelFailedThreshold {
		t.Fatalf("failed sentinel wrong: %v", got)
	}
}

func TestBuildOptionsSharedIterations(t *testing.T) {
	opts, err := BuildOptions(Scenario{Executor: SharedIterations, VUs: 1, Iterations: 5}, Thresholds{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	load := opts["scenarios"].(map[string]any)["load"].(map[string]any)
	if load["iterations"] != int64(5) || load["vus"] != int64(1) || load["maxDuration"] != "10m" {
		t.Fatalf("shared iterations wrong: %v", load)
	}
	if _, ok := opts["thresholds"]; ok {
		t.Fatal("no thresholds expected")
	}
}

func TestParseExtraHeaders(t *testing.T) {
	h := ParseExtraHeaders("X-API-Key: abc\nBad-Line\n  A :  b  \n\n")
	if h["X-API-Key"] != "abc" || h["A"] != "b" || len(h) != 2 {
		t.Fatalf("headers wrong: %v", h)
	}
}

// TestGeneratedScriptParsesInK6 compiles the script with the real k6 binary
// (k6 inspect) when it is installed, so template mistakes surface as JS
// syntax errors here rather than mid-run.
func TestGeneratedScriptParsesInK6(t *testing.T) {
	k6, err := exec.LookPath("k6")
	if err != nil {
		t.Skip("k6 not installed")
	}
	cfg := Config{
		Name: "inspect", BaseURL: "http://127.0.0.1:1",
		Auth:      Auth{Mode: AuthLogin, LoginPath: "/login", LoginBody: `{"email":"{{email}}"}`, LoginTokenKey: "data.token"},
		Variables: []string{"widget_token"},
		Endpoints: []Endpoint{
			{Method: "GET", Path: "/a/{{widget_token}}", Auth: "inherit", Expect: 200},
			{Method: "POST", Path: "/b", Auth: "none", Expect: 201, Body: `{"v":"{{vu}}-{{iter}}-{{uuid}}"}`},
		},
		Scenario:        Scenario{Executor: RampingVUs, Stages: []Stage{{Duration: "5s", Target: 2}}},
		Thresholds:      Thresholds{P95ms: 100, FailRatePct: 1},
		AdvancedOptions: `{"noConnectionReuse": true}`,
	}
	b, err := Build(9, cfg)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "run.js")
	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(k6, "inspect", path).CombinedOutput()
	if err != nil {
		t.Fatalf("k6 inspect failed: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "noConnectionReuse") {
		t.Errorf("advanced options not merged:\n%s", out)
	}
}
