// Package report turns k6's handleSummary JSON into a self-contained HTML
// report (no CDN, no JS build — pure HTML/CSS with CSS bar charts), written
// next to the raw JSON under reports/.
package k6report

import (
	"encoding/json"
	"fmt"
	"html/template"
	"math"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
)

// k6Metric is one entry of the handleSummary data.metrics map.
type k6Metric struct {
	Type       string             `json:"type"`
	Contains   string             `json:"contains"`
	Values     map[string]float64 `json:"values"`
	Thresholds map[string]struct {
		OK bool `json:"ok"`
	} `json:"thresholds,omitempty"`
}

type k6Summary struct {
	Metrics map[string]k6Metric `json:"metrics"`
}

// EndpointRow is the per-request-name breakdown shown in the report table.
type EndpointRow struct {
	Name    string  `json:"name"`
	Reqs    int64   `json:"reqs"`
	RPS     float64 `json:"rps"`
	AvgMs   float64 `json:"avgMs"`
	P90Ms   float64 `json:"p90Ms"`
	P95Ms   float64 `json:"p95Ms"`
	P99Ms   float64 `json:"p99Ms"`
	MaxMs   float64 `json:"maxMs"`
	FailPct float64 `json:"failPct"` // failed rate, %
	Bar     float64 `json:"bar"`     // 0..100, relative p95 for the CSS bar
}

// ThRow is one threshold row (metric + expression + pass/fail).
type ThRow struct {
	Metric string `json:"metric"`
	Rule   string `json:"rule"`
	OK     bool   `json:"ok"`
}

// Model is everything the report template renders.
type Model struct {
	RunID     int64  `json:"runId"`
	Name      string `json:"name"`
	Target    string `json:"target"`
	Mode      string `json:"mode"`
	Preset    string `json:"preset"`
	K6Version string `json:"k6Version"`
	Started   string `json:"started"`
	Duration  string `json:"duration"`

	Reqs      int64   `json:"reqs"`
	RPS       float64 `json:"rps"`
	AvgMs     float64 `json:"avgMs"`
	P95Ms     float64 `json:"p95Ms"`
	P99Ms     float64 `json:"p99Ms"`
	MaxMs     float64 `json:"maxMs"`
	FailPct   float64 `json:"failPct"`
	ChecksPct float64 `json:"checksPct"`
	Dropped   int64   `json:"dropped"`
	DataInMB  float64 `json:"dataInMB"`
	DataOutMB float64 `json:"dataOutMB"`
	VUMax     int64   `json:"vuMax"`
	Iters     int64   `json:"iters"`

	Thresholds []ThRow       `json:"thresholds"`
	Endpoints  []EndpointRow `json:"endpoints"`
	AllPassed  bool          `json:"allPassed"`
}

// RunInfo is the run metadata printed in the report header.
type RunInfo struct {
	ID        int64
	Name      string
	Target    string
	Profile   string
	Suite     string
	K6Version string
	StartedAt time.Time
	Elapsed   time.Duration
}

// Render parses summaryPath (k6 handleSummary JSON), writes a standalone HTML
// report to reportPath, and returns the computed model (stored on the run as
// its summary).
func Render(summaryPath, reportPath string, r RunInfo) (*Model, error) {
	m, err := Load(summaryPath)
	if err != nil {
		return nil, err
	}
	m.RunID = r.ID
	m.Name = r.Name
	m.Target = r.Target
	m.Mode = r.Profile
	m.Preset = r.Suite
	m.K6Version = r.K6Version
	if !r.StartedAt.IsZero() {
		m.Started = r.StartedAt.Format("2006-01-02 15:04:05")
	}
	m.Duration = r.Elapsed.Round(time.Second).String()

	f, err := os.Create(reportPath)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if err := reportTmpl.Execute(f, m); err != nil {
		return nil, err
	}
	return m, nil
}

// Load parses a k6 handleSummary JSON file into the report model.
func Load(summaryPath string) (*Model, error) {
	b, err := os.ReadFile(summaryPath)
	if err != nil {
		return nil, err
	}
	var raw k6Summary
	if err := json.Unmarshal(b, &raw); err != nil {
		return nil, fmt.Errorf("parse k6 summary: %w", err)
	}
	return buildModel(raw), nil
}

// sentinelRules are the never-breaching per-endpoint probes the script adds
// only so k6 records {name:...} submetrics; they are not real assertions.
var sentinelRules = map[string]bool{"p(95)<3600000": true, "count>=0": true, "rate>=0": true}

func buildModel(raw k6Summary) *Model {
	m := &Model{}
	g := func(name string) k6Metric { return raw.Metrics[name] }

	if v := g("http_reqs"); v.Values != nil {
		m.Reqs = int64(v.Values["count"])
		m.RPS = v.Values["rate"]
	}
	if v := g("http_req_duration"); v.Values != nil {
		// k6 trend values for duration metrics are already in milliseconds.
		m.AvgMs = v.Values["avg"]
		m.P95Ms = v.Values["p(95)"]
		m.P99Ms = v.Values["p(99)"]
		m.MaxMs = v.Values["max"]
	}
	if v := g("http_req_failed"); v.Values != nil {
		m.FailPct = v.Values["rate"] * 100
	}
	if v := g("checks"); v.Values != nil {
		m.ChecksPct = v.Values["rate"] * 100
	}
	if v := g("dropped_iterations"); v.Values != nil {
		m.Dropped = int64(v.Values["count"])
	}
	if v := g("data_received"); v.Values != nil {
		m.DataInMB = v.Values["count"] / 1024 / 1024
	}
	if v := g("data_sent"); v.Values != nil {
		m.DataOutMB = v.Values["count"] / 1024 / 1024
	}
	if v := g("vus_max"); v.Values != nil {
		m.VUMax = int64(v.Values["value"])
	}
	if v := g("iterations"); v.Values != nil {
		m.Iters = int64(v.Values["count"])
	}

	// Thresholds, global first then any submetric, sorted for stable output.
	// Sentinel per-endpoint probes (p(95)<3600000) exist only to make k6
	// record {name:...} submetrics — they are not real assertions, so skip
	// them here; their data powers the per-endpoint table below.
	names := make([]string, 0, len(raw.Metrics))
	for name := range raw.Metrics {
		if len(raw.Metrics[name].Thresholds) > 0 {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	m.AllPassed = true
	for _, name := range names {
		rules := raw.Metrics[name].Thresholds
		keys := make([]string, 0, len(rules))
		for k := range rules {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			if strings.Contains(name, "{name:") && sentinelRules[k] {
				continue
			}
			m.Thresholds = append(m.Thresholds, ThRow{Metric: name, Rule: k, OK: rules[k].OK})
			if !rules[k].OK {
				m.AllPassed = false
			}
		}
	}
	if len(m.Thresholds) == 0 {
		// "No thresholds configured" is distinct from "all passed".
		m.AllPassed = false
	}

	// Per-endpoint breakdown from the {name:...} submetrics.
	type row struct {
		ep  *EndpointRow
		p95 float64
	}
	var rows []row
	byName := map[string]*EndpointRow{}
	add := func(name string) *EndpointRow {
		if r, ok := byName[name]; ok {
			return r
		}
		r := &EndpointRow{Name: name}
		byName[name] = r
		return r
	}
	for name, metric := range raw.Metrics {
		if tag, ok := subTagName(name, "http_req_duration{name:"); ok {
			r := add(tag)
			r.AvgMs = metric.Values["avg"]
			r.P90Ms = metric.Values["p(90)"]
			r.P95Ms = metric.Values["p(95)"]
			r.P99Ms = metric.Values["p(99)"]
			r.MaxMs = metric.Values["max"]
			rows = append(rows, row{r, r.P95Ms})
			continue
		}
		if tag, ok := subTagName(name, "http_reqs{name:"); ok {
			r := add(tag)
			r.Reqs = int64(metric.Values["count"])
			r.RPS = metric.Values["rate"]
			continue
		}
		if tag, ok := subTagName(name, "http_req_failed{name:"); ok {
			r := add(tag)
			r.FailPct = metric.Values["rate"] * 100
		}
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].p95 > rows[j].p95 })
	var maxP95 float64
	for _, rw := range rows {
		maxP95 = math.Max(maxP95, rw.p95)
	}
	for _, rw := range rows {
		if maxP95 > 0 {
			rw.ep.Bar = math.Round(rw.ep.P95Ms / maxP95 * 100)
		}
		m.Endpoints = append(m.Endpoints, *rw.ep)
	}
	return m
}

// subTagName extracts the tag value from a submetric key like
// `http_req_duration{name:GET /api/v1/users}`.
func subTagName(name, prefix string) (string, bool) {
	if !strings.HasPrefix(name, prefix) {
		return "", false
	}
	inner := name[len(prefix):]
	if !strings.HasSuffix(inner, "}") {
		return "", false
	}
	inner = strings.TrimSuffix(inner, "}")
	// Keys can carry several tags; take everything up to the first comma as
	// our single `name` tag (paths never contain commas).
	if i := strings.Index(inner, ","); i >= 0 {
		inner = inner[:i]
	}
	return inner, true
}

func f(v float64, digits int) string {
	return strconv.FormatFloat(v, 'f', digits, 64)
}

var reportTmpl = template.Must(template.New("report").Funcs(template.FuncMap{
	"f":   f,
	"pct": func(v float64) string { return f(v, 2) + "%" },
	"ms":  func(v float64) string { return f(v, or0(v)) + " ms" },
	"mb":  func(v float64) string { return f(v, 1) + " MB" },
}).Parse(reportHTML))

// or0 picks display precision: sub-ms values get 3 digits, the rest 1.
func or0(v float64) int {
	if v < 1 {
		return 3
	}
	return 1
}

const reportHTML = `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>Run #{{.RunID}} — {{.Name}} · LoadTest Studio report</title>
<style>
  :root { --ok:#2e7d32; --fail:#c62828; --line:#e5e7eb; --ink:#111827; --mut:#6b7280; }
  * { box-sizing:border-box; }
  body { font:14px/1.55 -apple-system,BlinkMacSystemFont,"Segoe UI",Roboto,sans-serif; color:var(--ink); margin:0; background:#f8fafc; }
  .wrap { max-width:980px; margin:0 auto; padding:32px 20px 64px; }
  h1 { font-size:22px; margin:0 0 4px; }
  h2 { font-size:15px; margin:32px 0 10px; text-transform:uppercase; letter-spacing:.06em; color:var(--mut); }
  .meta { color:var(--mut); margin-bottom:20px; }
  .meta code { background:#eef2f7; padding:1px 6px; border-radius:4px; }
  .cards { display:grid; grid-template-columns:repeat(auto-fit,minmax(140px,1fr)); gap:10px; }
  .card { background:#fff; border:1px solid var(--line); border-radius:10px; padding:12px 14px; }
  .card .k { color:var(--mut); font-size:12px; }
  .card .v { font-size:20px; font-weight:650; margin-top:2px; }
  table { border-collapse:collapse; width:100%; background:#fff; border:1px solid var(--line); border-radius:10px; overflow:hidden; }
  th,td { text-align:left; padding:8px 12px; border-bottom:1px solid var(--line); font-variant-numeric:tabular-nums; }
  th { background:#f1f5f9; font-size:12px; text-transform:uppercase; letter-spacing:.04em; color:var(--mut); }
  tr:last-child td { border-bottom:0; }
  td.num, th.num { text-align:right; }
  .chip { display:inline-block; padding:2px 10px; border-radius:999px; font-size:12px; font-weight:600; }
  .chip.ok { background:#e5f4e8; color:var(--ok); }
  .chip.fail { background:#fdecea; color:var(--fail); }
  .bar { background:#eef2f7; border-radius:4px; height:10px; position:relative; min-width:120px; }
  .bar i { position:absolute; inset:0 auto 0 0; background:#6366f1; border-radius:4px; }
  .foot { margin-top:28px; color:var(--mut); font-size:12px; }
  .verdict { margin:18px 0; font-size:15px; }
</style>
</head>
<body>
<div class="wrap">
  <h1>{{.Name}} <span class="chip {{if .AllPassed}}ok{{else}}{{if .Thresholds}}fail{{else}}ok{{end}}{{end}}">{{if .AllPassed}}thresholds passed{{else}}{{if .Thresholds}}thresholds breached{{else}}no thresholds{{end}}{{end}}</span></h1>
  <div class="meta">
    run #{{.RunID}} · profile {{.Mode}}{{if .Preset}} · suite {{.Preset}}{{end}} · target <code>{{.Target}}</code> · started {{.Started}} · wall {{.Duration}} · k6 {{.K6Version}}
  </div>

  <h2>Totals</h2>
  <div class="cards">
    <div class="card"><div class="k">Requests</div><div class="v">{{.Reqs}}</div></div>
    <div class="card"><div class="k">Throughput</div><div class="v">{{f .RPS 2}}/s</div></div>
    <div class="card"><div class="k">Failed</div><div class="v" {{if gt .FailPct 0.0}}style="color:var(--fail)"{{end}}>{{pct .FailPct}}</div></div>
    <div class="card"><div class="k">Checks</div><div class="v">{{pct .ChecksPct}}</div></div>
    <div class="card"><div class="k">Avg</div><div class="v">{{ms .AvgMs}}</div></div>
    <div class="card"><div class="k">p95</div><div class="v">{{ms .P95Ms}}</div></div>
    <div class="card"><div class="k">p99</div><div class="v">{{ms .P99Ms}}</div></div>
    <div class="card"><div class="k">Max</div><div class="v">{{ms .MaxMs}}</div></div>
    <div class="card"><div class="k">Iterations</div><div class="v">{{.Iters}}</div></div>
    <div class="card"><div class="k">Max VUs</div><div class="v">{{.VUMax}}</div></div>
    <div class="card"><div class="k">Dropped</div><div class="v" {{if gt .Dropped 0}}style="color:var(--fail)"{{end}}>{{.Dropped}}</div></div>
    <div class="card"><div class="k">Data in / out</div><div class="v" style="font-size:14px">{{mb .DataInMB}} / {{mb .DataOutMB}}</div></div>
  </div>

  {{if .Thresholds}}
  <h2>Thresholds</h2>
  <table>
    <tr><th>Metric</th><th>Rule</th><th>Result</th></tr>
    {{range .Thresholds}}
    <tr><td><code>{{.Metric}}</code></td><td><code>{{.Rule}}</code></td>
        <td><span class="chip {{if .OK}}ok{{else}}fail{{end}}">{{if .OK}}pass{{else}}FAIL{{end}}</span></td></tr>
    {{end}}
  </table>
  {{end}}

  {{if .Endpoints}}
  <h2>Per endpoint</h2>
  <table>
    <tr><th>Request</th><th class="num">Reqs</th><th class="num">RPS</th><th class="num">Avg</th><th class="num">p95</th><th class="num">p99</th><th class="num">Max</th><th class="num">Failed</th><th>p95 (relative)</th></tr>
    {{range .Endpoints}}
    <tr>
      <td><code>{{.Name}}</code></td>
      <td class="num">{{.Reqs}}</td>
      <td class="num">{{f .RPS 2}}</td>
      <td class="num">{{ms .AvgMs}}</td>
      <td class="num">{{ms .P95Ms}}</td>
      <td class="num">{{ms .P99Ms}}</td>
      <td class="num">{{ms .MaxMs}}</td>
      <td class="num">{{pct .FailPct}}</td>
      <td><div class="bar"><i style="width:{{.Bar}}%"></i></div></td>
    </tr>
    {{end}}
  </table>
  {{end}}

  <p class="foot">Generated by LoadTest Studio from k6's handleSummary JSON. Latency values are end-to-end request time from the generator machine — treat them as comparable across runs on the same setup, not as absolute production SLOs.</p>
</div>
</body>
</html>
`
