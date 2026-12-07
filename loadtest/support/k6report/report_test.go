package k6report

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestBuildModel(t *testing.T) {
	raw := k6Summary{Metrics: map[string]k6Metric{
		"http_reqs":         {Values: map[string]float64{"count": 100, "rate": 10}},
		"http_req_duration": {Values: map[string]float64{"avg": 5, "p(95)": 50, "p(99)": 90, "max": 200}},
		"http_req_failed": {Values: map[string]float64{"rate": 0.01},
			Thresholds: map[string]struct {
				OK bool `json:"ok"`
			}{"rate<0.01": {OK: true}},
		},
		"checks":             {Values: map[string]float64{"rate": 0.995}},
		"dropped_iterations": {Values: map[string]float64{"count": 3}},
		`http_req_duration{name:GET /api/v1/users}`: {Values: map[string]float64{"avg": 4, "p(90)": 20, "p(95)": 60, "p(99)": 100, "max": 150}},
		`http_reqs{name:GET /api/v1/users}`: {Values: map[string]float64{"count": 70, "rate": 7},
			Thresholds: map[string]struct {
				OK bool `json:"ok"`
			}{"count>=0": {OK: true}}},
		`http_req_failed{name:GET /api/v1/users}`:   {Values: map[string]float64{"rate": 0.02}},
		`http_req_duration{name:GET /dashboard}`:    {Values: map[string]float64{"avg": 6, "p(95)": 40, "p(99)": 80, "max": 120}},
		`http_reqs{name:GET /dashboard}`:            {Values: map[string]float64{"count": 30, "rate": 3}},
		"http_req_duration{expected_response:true}": {Values: map[string]float64{"avg": 5, "p(95)": 50, "p(99)": 90, "max": 200}},
	}}
	m := buildModel(raw)
	if m.Reqs != 100 || m.RPS != 10 {
		t.Fatalf("totals wrong: %+v", m)
	}
	if m.P95Ms != 50 || m.P99Ms != 90 {
		t.Fatalf("percentiles wrong: %v %v", m.P95Ms, m.P99Ms)
	}
	if m.FailPct != 1 || m.ChecksPct != 99.5 || m.Dropped != 3 {
		t.Fatalf("rates wrong: %+v", m)
	}
	if len(m.Thresholds) != 1 {
		t.Fatalf("sentinel thresholds should be filtered: %+v", m.Thresholds)
	}
	if len(m.Endpoints) != 2 {
		t.Fatalf("endpoint rows = %d, want 2", len(m.Endpoints))
	}
	// sorted by p95 desc: users (60ms) before dashboard (40ms)
	if m.Endpoints[0].Name != "GET /api/v1/users" || m.Endpoints[0].P95Ms != 60 || m.Endpoints[0].Reqs != 70 {
		t.Fatalf("row0 wrong: %+v", m.Endpoints[0])
	}
	if m.Endpoints[0].Bar != 100 || m.Endpoints[1].Bar != 67 {
		t.Fatalf("bars wrong: %v %v", m.Endpoints[0].Bar, m.Endpoints[1].Bar)
	}
}

func TestRender(t *testing.T) {
	dir := t.TempDir()
	summary := filepath.Join(dir, "s.json")
	html := filepath.Join(dir, "r.html")
	os.WriteFile(summary, []byte(`{"metrics":{"http_reqs":{"values":{"count":5,"rate":5}},"http_req_duration":{"values":{"avg":0.002,"p(95)":0.01,"p(99)":0.02,"max":0.03}},"checks":{"values":{"rate":1}},"http_req_failed":{"values":{"rate":0},"thresholds":{"rate<0.01":{"ok":true}}}}}`), 0o644)

	run := RunInfo{ID: 3, Name: "demo", Target: "http://127.0.0.1:8017", Profile: "vuexy-go", Suite: "smoke",
		K6Version: "vTest", StartedAt: time.Now().Add(-time.Minute), Elapsed: time.Minute}
	m, err := Render(summary, html, run)
	if err != nil {
		t.Fatal(err)
	}
	if m.Reqs != 5 || !m.AllPassed {
		t.Fatalf("returned model wrong: %+v", m)
	}
	b, err := os.ReadFile(html)
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	for _, want := range []string{"Run #3", "demo", "smoke", "5.00/s", "thresholds passed", "LoadTest Studio", "vuexy-go", "vTest"} {
		if !strings.Contains(s, want) {
			t.Errorf("report missing %q", want)
		}
	}
}

func TestSubTagName(t *testing.T) {
	if v, ok := subTagName(`http_req_duration{name:GET /a,b=x}`, "http_req_duration{name:"); !ok || v != "GET /a" {
		t.Fatalf("got %q %v", v, ok)
	}
	if _, ok := subTagName("http_reqs", "http_req_duration{name:"); ok {
		t.Fatal("should not match")
	}
}
