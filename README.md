# LoadTest Studio (Laravel Go)

One load-testing cockpit for every project: point it at any HTTP app, pick
endpoints from a **profile**, choose a load shape, hit *Start*, watch k6 run
live, and get a self-contained **HTML report** for every run.

Built on [Laravel for Go](https://laravel.com/go/docs) (beta, `go.laravel.com`
v0.2.0) with its default Inertia + React + TypeScript + Tailwind frontend and
SQLite. [k6](https://grafana.com/docs/k6/) does all load generation; the app is
the script generator, job runner, report renderer and run history.

---

## Setup

Requirements: Go 1.27+, Node 22.18+/24+, k6 (`brew install k6`), and the
Laravel CLI (`curl -fsSL https://laravel.com/install.sh | sh`).

```sh
cp .env.example .env          # SQLite, port 8018, K6_BIN
laravel key:generate          # writes APP_KEY into .env (never commit it)
npm install
laravel migrate               # creates storage/database.sqlite
laravel db:seed               # example profiles (no secrets)
laravel dev                   # web server + queue worker + Vite
```

Open http://localhost:8018. `laravel dev` rebuilds the server and the queue
worker when a `.go` file or `.env` changes — that restart also kills a running
test (it is marked *failed: interrupted*), so don't edit Go code mid-run.

Without the CLI, every command also works as `go run . <command>`.

### Try it

Dashboard → **loadtest-studio → Smoke** → *Start test*. That profile targets
the studio's own `/up`, so it works on a fresh install and shows the whole
flow: queued → running (live log + progress) → passed → embedded report.

---

## Concepts

| Thing | What it is |
|---|---|
| **Profile** | One project under test: base URL, auth setup (never secrets), run-time variables, notes. |
| **Endpoint** | One request of a profile: method, path, body, `auth` (`inherit` or `none`), expected status, weight, group. |
| **Suite** | A named load shape + thresholds: `smoke` (1 VU, each endpoint once), `load` (ramp 0→10 VUs), `stress` (50 req/s), `soak` (10 VUs × 30 min). Everything is editable per run ("custom"). |
| **Run** | One k6 execution: a snapshot of the config, status, timings, summary metrics and report path. |

Statuses: `queued` → `running` → `passed` (k6 exit 0) / `breached`
(thresholds missed, exit 99 — report still written) / `failed` (k6 could not
run, or the worker died) / `cancelled`.

### Placeholders

Paths and bodies may contain:

| Placeholder | Value |
|---|---|
| `{{vu}}` | the virtual user number (1…N) — e.g. `"visitor_id": "lt-{{vu}}"` makes every VU a different visitor |
| `{{iter}}` | the VU's iteration counter (0…) |
| `{{uuid}}` | a fresh UUID v4 per request |
| `{{email}}`, `{{password}}` | the run's credentials (login/session bodies) |
| `{{<variable>}}` | a profile **run variable**, e.g. `{{widget_token}}` |

Run variables are declared on the profile (`widget_token`, `tenant_id`, …),
asked for when a run starts, and reach k6 only as `LT_VAR_<NAME>` env vars.
Metric names keep the templated path (`GET /api/widget/{{widget_token}}/config`),
so variable values never show up in metrics or reports.

### Authentication

- **none** — requests go out as-is.
- **token** — a static `Authorization` header value entered at run time.
- **login** — one request (any method/path/body) in k6 `setup()`; the token is
  read from a JSON path (`access_token`, `data.token`, …) and sent with a
  prefix (`Bearer `).
- **session** — classic form login with optional CSRF field and a session
  cookie.

Login happens **exactly once per run in `setup()`** and the token/cookie is
shared by every VU. Logging in per VU would load-test the login rate limiter
instead of the app. If none of a run's selected endpoints uses `inherit`, the
login is skipped entirely.

---

## How a run works

1. *New test* validates the selection, snapshots the config into the `runs`
   table (**without secrets**) and dispatches the `RunLoadTest` queued job.
2. Secrets (email, password, token, run variables) stay in the web process's
   memory under a random one-time key; the job payload carries only that key.
   The worker fetches them once from `GET /internal/vault/{key}`, which only
   answers loopback callers and forgets the secrets after the first read (or
   after 30 minutes). If the web server restarted in between, the run fails
   with "missing run secrets" — just start it again.
3. The job writes `scripts/run-<id>.js` (self-contained; secrets are read from
   `__ENV`), runs `k6 run` with a minimal environment (the worker's own env —
   `APP_KEY`, `DATABASE_URL` — is not passed on), streams output to
   `logs/run-<id>.log`, and heartbeats every 5 s.
4. When k6 exits, `reports/run-<id>.json` (k6 `handleSummary`) is rendered to
   `reports/run-<id>.html`, key metrics are stored on the run, and the status
   is set from the exit code.
5. **Cancel** sends k6 an interrupt (it stops gracefully and still writes a
   partial report), and kills it if it is still running 10 s later. A queued
   run is cancelled on the spot.

Only one run may be queued or running at a time — two simultaneous tests would
contaminate each other's numbers.

---

## Console

```sh
laravel loadtest:run                                   # list profiles
laravel loadtest:run --profile=loadtest-studio         # smoke by default
laravel loadtest:run --profile=pc131-chatbot --suite=smoke --public-only
laravel loadtest:run --profile=pc131-chatbot --suite=load --group="Merchant dashboard"
```

Options: `--suite` (smoke, load, stress, soak), `--group`, `--endpoints=1,2,3`,
`--public-only`, `--base-url`, `--auth`. The command runs in the foreground
(no queue), streams k6's output, and exits 0 (passed), 99 (breached),
130 (Ctrl+C — k6 is stopped) or 1.

Secrets come from the environment — `EMAIL`, `PASSWORD`, `AUTH_TOKEN`,
`LT_VAR_<NAME>` (e.g. `LT_VAR_WIDGET_TOKEN`) — then the profile's saved
secrets (see below), or are prompted for without echo. Avoid passing them as flags (they would show up in `ps` and shell history).

---

## Import a profile with its secrets (one click)

To start runs without typing anything, put a profile file in `profiles/`:

```sh
cp profiles/pc131-chatbot.example.json profiles/pc131-chatbot.json
# fill in "secrets": email, password, widget_token
```

Then **Profiles → Import pc131-chatbot.json** (or `laravel loadtest:import`).
The import creates the profile or replaces it by name — settings, the whole
endpoint list and the saved secrets; run history is kept. On *New test* the
secret fields then show "saved" and can stay empty (typing a value overrides
it for that run).

- `profiles/*.json` is gitignored; only `*.example.json` is committed.
- Secret keys: `email`, `password`, `token` (static Authorization header) or
  any of the profile's `variables`.
- Saved secrets are stored **encrypted with `APP_KEY`** in the `profiles`
  table and are never sent to the browser. If `APP_KEY` changes, re-import.
- Each run still gets them only through the in-memory vault and the k6
  process env — never in the run row, script, log or report.

## Seeded profiles

| Profile | Target | Notes |
|---|---|---|
| `loadtest-studio` | `http://localhost:8018` | the studio's own `/up` — safe demo target |
| `vuexy-go` | `http://127.0.0.1:8017` | the old stdlib studio's default catalog: Vuexy Go starter's safe READ routes (JWT login via `/api/v1/login`; web pages need session auth). Login throttle: 10 attempts / 5 min. |
| `pc131-chatbot` | `https://chatbot.local.root2tech.com` | pc131 SiteAgent (FastAPI behind Nginx Proxy Manager on the homelab): `/healthz`, widget config, merchant reads (`/api/auth/me`, overview, analytics, agents, conversations, leads, notifications, kb). |

**pc131-chatbot:**
- Always test through the local Nginx Proxy Manager hostname above, **never
  the public Cloudflare domain**.
- The widget token (`widget_token`) and the merchant login are entered at run
  time and are never seeded.
- **No endpoint calls the LLM.** Every endpoint is a GET (health, widget
  config, merchant reads); checked against the pc131 backend, none of them
  reaches the LLM or embeddings. Widget chat (`POST /api/widget/{token}/chat`)
  is left out on purpose: it calls the LLM and is rate limited to **20
  msgs/min per IP per agent**, so testing it needs a dedicated test agent and a
  fake LLM — that work belongs in the pc131-chatbot repo.

Re-running `laravel db:seed` only adds missing profiles; it never overwrites
edits.

Write endpoints are not seeded on purpose. Add them by hand only against
disposable test data — every hit replays the body.

---

## Safety

- The UI listens on **127.0.0.1 only**: `bootstrap/app.go` forces a loopback
  `SERVER_HOST` even if `.env` says otherwise. It can generate load against
  any URL — only point it at machines you own. If you ever expose it, put
  authentication in front.
- Passwords, tokens and run variables are never written to runs, scripts,
  logs or reports — only to the k6 process environment. The only place they
  are kept is a profile's saved secrets, encrypted with `APP_KEY`, when you
  import a profile file.
- Do not commit `.env`, `storage/database.sqlite`, `profiles/*.json`,
  `logs/`, `reports/` or `scripts/` (all gitignored). Reports contain target URLs and response timings.

---

## Reading results

- **p95 / p99** — 95/99 % of requests finished within this time. The first
  sustained rise as load grows is the edge of capacity, well before errors.
- **Failed** (`http_req_failed`) should stay ~0 %. 429s usually mean a rate
  limit (login, widget chat), not an app failure.
- **Dropped** iterations in arrival-rate runs: the target (or the generator)
  can't keep up.
- Per-endpoint rows come from k6 `{name:…}` submetrics; the script adds
  never-failing sentinel thresholds to make k6 record them, and the report
  hides those from the threshold table.
- Latency is measured from the generator machine: compare runs on the same
  setup; treat numbers as baselines, not production SLOs. Watch the target's
  side too (CPU, DB, Redis, workers) to find the real bottleneck.

---

## Development

```sh
go test ./...          # script generator, report, vault, feature + job tests (job tests run real k6 if installed)
go vet ./...
npm run check          # Vite Plus lint + format + types
npm run build          # production assets → public/build
go build -o loadtest-studio .   # single binary (migrations, seeders, views embedded)
```

The binary needs `public/` and `storage/` beside it (or `APP_BASE_PATH`), plus
`k6` on `PATH` or `K6_BIN`. Run `./loadtest-studio serve` and
`./loadtest-studio queue:work` (or start with `laravel dev` while developing).

### Layout

```
pc134-load-test/
├── actions/            NewRun / RunConfig / ExecuteRun / RequestCancel, suites
├── jobs/               RunLoadTest (queued job: secrets from vault → ExecuteRun)
├── commands/           loadtest:run, loadtest:import
├── profiles/           profile import files (*.example.json committed, the rest gitignored)
├── handlers/           dashboard, runs, runcancellations, runartifacts, profiles, profileimports, endpoints, vaultsecrets
├── models/             Profile, Endpoint, Run
├── database/           migrations + profile seeders
├── support/k6script/   k6 script generator (ported from the stdlib studio, with tests)
├── support/k6report/   summary JSON → HTML report (ported, with tests)
├── support/vault/      in-memory one-time secret store
├── resources/js/       Inertia React pages (Dashboard, Runs/*, Profiles/*)
└── tests/feature/      HTTP, command and job tests
```
