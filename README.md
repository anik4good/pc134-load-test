# LoadTest Studio — k6 load testing for ANY application

A small Go web app that wraps the k6 CLI: point it at **any** HTTP application,
pick endpoints from a catalog, set the load profile in a form, hit *Start*,
watch progress live, and get a **saved HTML report** for every run. Plain k6
suites also live in `k6/` for terminal use — the GUI runs the same engine.

> k6 does all the actual load generation; the Go program is only the cockpit
> (script generator, process runner, report renderer, run history).
> One bundled suite is universal ("Smoke — any app"); the others target the
> Vuexy Go app specifically — for any other app use **Custom endpoints** with
> the universal Authentication section.

---

## Quick start (GUI)

```sh
brew install k6            # once (already done on this machine)

cd loadtest
make run                   # serves http://127.0.0.1:8018 (local-only bind)
```

Boot the app under test (`go run ./cmd/server` in `go_html_version/` on :8017),
open http://127.0.0.1:8018 and:

1. **New test → Target** — base URL + credentials. The password (and any
   static token) is never written to disk; it is passed to the k6 process
   environment only.
2. **Pick what to test** — either a bundled suite or select endpoints from the
   catalog (select-all supported).
3. **Authentication — any app** — four universal modes:
   - **None** — hit endpoints as-is.
   - **Static token** — paste a token; it is sent as `Authorization: <value>`
     (any scheme: `Bearer …`, `Api-Key …`).
   - **Login request** — one request (any method/path/body), then the token is
     extracted from any JSON path (`access_token`, `data.token`, …) and sent
     with your prefix. Bodies support `{{email}}`/`{{password}}` placeholders
     that are filled from the credentials at runtime — secrets never land in
     the generated script.
   - **Session (form + cookie)** — classic form login: optional login page +
     CSRF hidden-input name (its value replaces `{{csrf}}` in the body), POST
     credentials, capture any named session cookie and reuse it.
   - Plus **extra headers** (one per line) for API keys etc.
4. **Set the load profile** — ramping VUs, constant VUs, or constant arrival
   rate; think times; pass/fail thresholds (p95/p99/error rate/checks). The
   "advanced k6 options" JSON field accepts anything else k6 supports and is
   deep-merged over the generated options.
5. **Start** — the run page streams k6's output live with a progress bar; you
   can cancel mid-run.
6. When it settles, the run page embeds the **HTML report** — totals, latency
   percentiles, threshold verdicts, and a per-endpoint breakdown with relative
   p95 bars. Reports live in `reports/run-<id>.html` (self-contained, easy to
   share); raw summaries in `reports/run-<id>.json`.

Pages: dashboard (recent runs + quick suites), `/runs` (full history),
`/catalog` (manage the endpoint library), `/runs/<id>` (live view + report).

### The endpoint catalog

Pre-seeded with examples: the Vuexy Go app's safe READ routes, a public Next.js
app ("Life OS"), and the public `/up`. Rules:

- `auth: inherit` — the endpoint uses the run's authentication setup.
- `auth: none` — always requested without auth headers (public routes).
- **Write/mutation endpoints are not seeded on purpose.** Add them by hand only
  against disposable test data; the generated script will replay the body you
  configure for every hit.
- Edit freely in the UI; the list persists in `data/catalog.json`.

### How it deals with login throttles

Login routes are commonly rate-limited (the Go app: 10 attempts / 5 min per
email+IP) and all k6 VUs share one source IP, so every run logs in **exactly
once in `setup()`** and shares the token / session cookie across VUs. Never
move login into the default function — you would load-test the rate limiter
instead of the app.

---

## Quick start (CLI)

```sh
cd loadtest

k6 run k6/smoke.js      # 1 VU sanity pass — run this FIRST, always
k6 run k6/api-load.js   # API: ramps 0→25→50 VUs over ~3.5 min
k6 run k6/web-load.js   # Web: ramps 0→10→20 browsing users over ~3 min
k6 run k6/stress.js     # arrival-rate: 50→500 req/s — find the ceiling
```

Env overrides (same contract as the GUI):

```sh
BASE_URL=https://staging.example.com EMAIL=you@example.com PASSWORD=... k6 run k6/api-load.js
```

`k6/report.js` prints a compact stdout summary; when `REPORT_JSON=<path>` is
set it also writes the full machine-readable summary there (that is what the
GUI consumes). Without the env var the presets behave like plain k6 scripts.

---

## What each suite tests

| Suite | Type | Workload | Purpose |
|---|---|---|---|
| `smoke-any.js` | Correctness — **any app** | 1 VU, 1 pass | `/` must respond; common assets must not 500. Right first test for a new target. |
| `smoke.js` | Correctness — Go app | 1 VU, 1 pass | Go-app endpoint classes (JWT + CSRF login contract). |
| `api-load.js` | Expected load — Go app | 0→25→50 VUs | Weighted `/api/v1` reads with client think time. |
| `web-load.js` | Browser flow — Go app | 0→10→20 VUs | Real login + rendered pages + DataTables/bell AJAX, 1–3 s think time. |
| `stress.js` | Saturation — Go app | 50→500 req/s | Find where latency/errors degrade; no think time by design. |

Thresholds (pass/fail, CI-friendly): `smoke-any` tolerates missing
favicon/robots (rate<0.5); `api-load` p95<600ms & p99<1.2s & <1%
errors; `web-load` p95<1.2s overall, dashboard p95<1s; `stress` p95<1s & <5%
errors. k6 exits non-zero when a threshold breaches — the GUI marks such runs
**breached** (report is still generated).

---

## Reading results

- **p95 / p99** — 95/99% of requests finished within this time. Watch for the
  first sustained rise as load grows: that is the edge of capacity, well before
  hard failures.
- **`http_req_failed`** — should stay ~0%. 429s here usually mean you tripped a
  login rate limit (see above), not app failure.
- **`dropped_iterations`** — nonzero in arrival-rate runs means the target (or
  the generator) cannot keep up with the requested rate.
- Per-endpoint rows come from k6 `{name:...}` submetrics; the studio
  materializes them with sentinel thresholds (`p(95)<3600000`, never breached)
  that are filtered out of the threshold verdicts.
- Latency is measured from the generator machine — compare runs only on the
  same setup; treat local numbers as baselines, not production SLOs.

While a test runs, watch the app side too: `/server-status` (Super Admin) shows
live vitals + the per-request feed; check MySQL CPU/slow-query log and the Go
process (CPU/RSS/GC) for the real bottleneck.

---

## Layout

```
loadtest/
├── cmd/loadtest-ui/     GUI entry point (stdlib only, no deps)
├── internal/
│   ├── store/           run history (data/runs.json)
│   ├── catalog/         endpoint library (data/catalog.json)
│   ├── runner/          k6 orchestration + custom-script generation
│   ├── report/          k6 summary JSON → self-contained HTML report
│   └── web/             UI handlers + embedded templates/static
├── k6/                  the load tests (lib, presets, report helper)
├── scripts/             generated per-run scripts (runtime, gitignored)
├── reports/             run-<id>.html + run-<id>.json (runtime, gitignored)
├── logs/                k6 stdout/stderr per run (runtime, gitignored)
├── data/                runs.json + catalog.json (runtime, gitignored)
├── Makefile             run / build / test / vet / clean
└── README.md
```

`make build` produces a single static binary (`bin/loadtest-ui`); templates and
CSS/JS are embedded. Flags: `-addr 127.0.0.1:8018`, `-k6 /path/to/k6` (or
`K6_BIN` env). Unit tests: `make test`.

---

## Safety & troubleshooting

- The UI binds `127.0.0.1` by design. If you expose it, add auth in front — it
  can run arbitrary load against whatever `BASE_URL` it is given. Only point
  tests at machines you own.
- **Login fails / 429** — you exhausted the login throttle (10/5min). Wait five
  minutes or use a dedicated test account/IP.
- **401 or redirect to /login mid-run** — run `k6 run k6/smoke.js` first;
  check `BASE_URL`, credentials, and that the login page still contains
  `_token` and the cookie is still `vuexy_go_session`.
- **Report has no per-endpoint table** — the run's k6 predates the sentinel
  thresholds, or every request failed before a response arrived.
- **k6 NOT FOUND badge** — `brew install k6`, or start with `-k6 /path/to/k6`.
- Full HTTP-perspective methodology (real-user modelling, soak/spike testing,
  data volumes, write-endpoint rules) — see the git history of this file or the
  k6 docs at https://grafana.com/docs/k6/.
