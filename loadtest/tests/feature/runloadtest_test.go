package feature_test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"app/actions"
	"app/jobs"
	"app/models"
	"app/services"
	"app/support/k6script"
	"app/tests"
)

// target is a tiny app under test that records what k6 sent it.
type target struct {
	mu      sync.Mutex
	paths   []string
	bodies  []string
	authHdr []string
}

func (tg *target) handler(w http.ResponseWriter, r *http.Request) {
	b := make([]byte, r.ContentLength)
	_, _ = r.Body.Read(b)
	tg.mu.Lock()
	tg.paths = append(tg.paths, r.URL.Path)
	tg.bodies = append(tg.bodies, string(b))
	tg.authHdr = append(tg.authHdr, r.Header.Get("Authorization"))
	tg.mu.Unlock()

	switch r.URL.Path {
	case "/login":
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token": "tok-123"}`))
	case "/slow":
		time.Sleep(200 * time.Millisecond)
	}
}

func newJobClient(t *testing.T) *laraveltest.Client {
	t.Helper()
	if _, err := exec.LookPath("k6"); err != nil {
		t.Skip("k6 not installed")
	}
	return tests.New(t, laraveltest.Env(map[string]string{"APP_BASE_PATH": t.TempDir()}))
}

func createProfile(t *testing.T, client *laraveltest.Client, baseURL string, eps ...models.Endpoint) models.Profile {
	t.Helper()
	ctx := client.Context()
	p := models.Profile{
		Name:      "target",
		BaseURL:   baseURL,
		Variables: db.JSON[[]string]{V: []string{"widget_token"}},
		Auth: db.JSON[k6script.Auth]{V: k6script.Auth{
			Mode: k6script.AuthLogin, LoginPath: "/login", LoginTokenKey: "access_token",
			LoginBody: `{"email":"{{email}}","password":"{{password}}"}`,
		}},
	}
	if err := model.Create(ctx, &p); err != nil {
		t.Fatal(err)
	}
	for _, ep := range eps {
		ep.ProfileID = p.ID
		if err := model.Create(ctx, &ep); err != nil {
			t.Fatal(err)
		}
	}
	return p
}

func TestTheJobRunsK6AndWritesTheReport(t *testing.T) {
	client := newJobClient(t)
	ctx := client.Context()
	tg := &target{}
	srv := httptest.NewServer(http.HandlerFunc(tg.handler))
	defer srv.Close()

	profile := createProfile(t, client, srv.URL,
		models.Endpoint{Method: "GET", Path: "/w/{{widget_token}}/config", Auth: "none", Expect: 200, Weight: 1},
		models.Endpoint{Method: "POST", Path: "/chat", Auth: "inherit", Expect: 200, Weight: 1,
			Body: `{"visitor_id": "lt-{{vu}}", "n": "{{iter}}", "id": "{{uuid}}"}`},
	)
	ids, _ := model.Query[models.Endpoint]().WhereEq("profile_id", profile.ID).Pluck[int64](ctx, "id")
	suite, _ := actions.FindSuite("smoke")
	suite.Scenario.Iterations = 6
	suite.Scenario.VUs = 2

	run, err := actions.NewRun(ctx, profile, actions.RunRequest{Suite: "smoke", EndpointIDs: ids, Scenario: suite.Scenario, Thresholds: suite.Thresholds})
	if err != nil {
		t.Fatal(err)
	}
	key := services.From(ctx).Vault.Put(map[string]string{"EMAIL": "e@x.test", "PASSWORD": "pw-secret", "LT_VAR_WIDGET_TOKEN": "w tok/1"})

	client.Attempt(jobs.RunLoadTest{RunID: run.ID, SecretsKey: key}).AssertSucceeded()

	run, _ = model.Find[models.Run](ctx, run.ID)
	if run.Status != models.RunPassed {
		t.Fatalf("status = %s (%s)", run.Status, run.Error)
	}
	if run.Summary == nil || run.Summary.V.Reqs < 6 || len(run.Summary.V.Endpoints) < 2 {
		t.Fatalf("summary = %+v", run.Summary)
	}
	report, err := os.ReadFile(filepath.Join(reportDir(t, client), run.HTMLPath()))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(report), "GET /w/{{widget_token}}/config") || strings.Contains(string(report), "w tok") {
		t.Fatal("report should name the templated path and never the token value")
	}

	tg.mu.Lock()
	defer tg.mu.Unlock()
	logins, chats := 0, 0
	visitors := map[string]bool{}
	for i, p := range tg.paths {
		switch {
		case p == "/login":
			logins++
			if !strings.Contains(tg.bodies[i], `"password":"pw-secret"`) {
				t.Errorf("login body = %s", tg.bodies[i])
			}
		case p == "/chat":
			chats++
			if tg.authHdr[i] != "Bearer tok-123" {
				t.Errorf("chat auth = %q", tg.authHdr[i])
			}
			if strings.Contains(tg.bodies[i], "{{") {
				t.Errorf("unfilled placeholder: %s", tg.bodies[i])
			}
			visitors[strings.Split(strings.Split(tg.bodies[i], `"visitor_id": "`)[1], `"`)[0]] = true
		case strings.HasPrefix(p, "/w/"):
			if p != "/w/w tok/1/config" {
				t.Errorf("widget path = %q (token should be URL-encoded into the path)", p)
			}
		}
	}
	if logins != 1 {
		t.Errorf("login ran %d times, want exactly once in setup()", logins)
	}
	if chats == 0 || len(visitors) < 2 {
		t.Errorf("chats=%d visitors=%v: each VU should be a different visitor", chats, visitors)
	}

	script, _ := os.ReadFile(filepath.Join(reportDir(t, client), run.ScriptPath()))
	if strings.Contains(string(script), "pw-secret") || strings.Contains(string(script), "w tok") {
		t.Fatal("secrets must never be written into the script")
	}
}

func TestCancellingARunningJobStopsK6WithAPartialReport(t *testing.T) {
	client := newJobClient(t)
	ctx := client.Context()
	srv := httptest.NewServer(http.HandlerFunc((&target{}).handler))
	defer srv.Close()

	profile := createProfile(t, client, srv.URL, models.Endpoint{Method: "GET", Path: "/slow", Auth: "none", Expect: 200, Weight: 1})
	ids, _ := model.Query[models.Endpoint]().WhereEq("profile_id", profile.ID).Pluck[int64](ctx, "id")
	run, err := actions.NewRun(ctx, profile, actions.RunRequest{
		EndpointIDs: ids,
		Scenario:    k6script.Scenario{Executor: k6script.ConstantVUs, VUs: 1, Duration: "60s"},
	})
	if err != nil {
		t.Fatal(err)
	}

	go func() {
		for range 100 {
			time.Sleep(200 * time.Millisecond)
			r, err := model.Find[models.Run](ctx, run.ID)
			if err == nil && r.Status == models.RunRunning {
				_ = actions.RequestCancel(ctx, &r)
				return
			}
		}
	}()

	started := time.Now()
	client.Attempt(jobs.RunLoadTest{RunID: run.ID}).AssertSucceeded()
	if took := time.Since(started); took > 20*time.Second {
		t.Fatalf("cancel took %s; k6 was not killed", took)
	}
	run, _ = model.Find[models.Run](ctx, run.ID)
	if run.Status != models.RunCancelled {
		t.Fatalf("status = %s (%s)", run.Status, run.Error)
	}
	if run.ReportPath == "" || run.Summary == nil || run.Summary.V.Reqs == 0 {
		t.Fatalf("a gracefully stopped run should still get a partial report: %+v", run.Summary)
	}
}

func TestAJobWithExpiredSecretsFailsClearly(t *testing.T) {
	client := newJobClient(t)
	ctx := client.Context()
	profile := createProfile(t, client, "http://127.0.0.1:1", models.Endpoint{Method: "GET", Path: "/w/{{widget_token}}", Auth: "none", Expect: 200, Weight: 1})
	ids, _ := model.Query[models.Endpoint]().WhereEq("profile_id", profile.ID).Pluck[int64](ctx, "id")
	run, err := actions.NewRun(ctx, profile, actions.RunRequest{EndpointIDs: ids, Scenario: k6script.Scenario{Executor: k6script.SharedIterations}})
	if err != nil {
		t.Fatal(err)
	}

	client.Attempt(jobs.RunLoadTest{RunID: run.ID, SecretsKey: "missing"}).AssertFailed()

	run, _ = model.Find[models.Run](ctx, run.ID)
	if run.Status != models.RunFailed || !strings.Contains(run.Error, "missing run secrets: widget_token") {
		t.Fatalf("run = %s %q", run.Status, run.Error)
	}
}

func reportDir(t *testing.T, client *laraveltest.Client) string {
	t.Helper()
	return config.From(client.Context()).App.BasePath
}
