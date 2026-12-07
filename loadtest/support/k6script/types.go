// Package k6script generates the self-contained k6 script for a run. Secrets
// (passwords, tokens, run-time variables) never appear in the script: it reads
// them from the k6 process environment.
package k6script

import "strings"

// Endpoint is one request definition of a run.
type Endpoint struct {
	Method string `json:"method"`
	Path   string `json:"path"`
	Auth   string `json:"auth"` // inherit (run-level auth) | none (public)
	Body   string `json:"body,omitempty"`
	Expect int    `json:"expect"`
	Weight int    `json:"weight,omitempty"`
	Group  string `json:"group,omitempty"`
	Desc   string `json:"desc,omitempty"`
}

// NormalizeAuth maps legacy/empty auth values to the universal ones.
func (e *Endpoint) NormalizeAuth() {
	if e.Auth != "none" {
		e.Auth = "inherit"
	}
}

// Stage is one ramping-vus stage.
type Stage struct {
	Duration string `json:"duration"`
	Target   int64  `json:"target"`
}

// Executors the generator supports.
const (
	RampingVUs          = "ramping-vus"
	ConstantVUs         = "constant-vus"
	ConstantArrivalRate = "constant-arrival-rate"
	SharedIterations    = "shared-iterations"
)

// Scenario is the executor configuration (the "load shape") of a run.
type Scenario struct {
	Executor     string  `json:"executor"`
	VUs          int64   `json:"vus"`
	Iterations   int64   `json:"iterations"`
	Duration     string  `json:"duration"`
	Rate         int64   `json:"rate"`
	PreAllocated int64   `json:"preAllocated"`
	MaxVUs       int64   `json:"maxVUs"`
	Stages       []Stage `json:"stages"`
	ThinkMin     float64 `json:"thinkMin"`
	ThinkMax     float64 `json:"thinkMax"`
}

// Thresholds are the pass/fail guards of a run.
type Thresholds struct {
	P95ms        int64   `json:"p95ms"`
	P99ms        int64   `json:"p99ms"`
	FailRatePct  float64 `json:"failRatePct"`
	ChecksMinPct float64 `json:"checksMinPct"`
}

// Auth modes.
const (
	AuthNone    = "none"
	AuthToken   = "token"
	AuthLogin   = "login"
	AuthSession = "session"
)

// Auth is the app-agnostic authentication setup applied to every endpoint
// marked "inherit". It carries no secrets: the static token, email, password
// and run variables reach k6 through env only.
type Auth struct {
	Mode string `json:"mode"`

	LoginMethod   string `json:"loginMethod,omitempty"`
	LoginPath     string `json:"loginPath,omitempty"`
	LoginBody     string `json:"loginBody,omitempty"`
	LoginTokenKey string `json:"loginTokenKey,omitempty"`
	LoginPrefix   string `json:"loginPrefix,omitempty"`

	SessionLoginPage string `json:"sessionLoginPage,omitempty"`
	SessionCSRFField string `json:"sessionCsrfField,omitempty"`
	SessionLoginPath string `json:"sessionLoginPath,omitempty"`
	SessionBody      string `json:"sessionBody,omitempty"`
	SessionCookie    string `json:"sessionCookie,omitempty"`

	ExtraHeaders string `json:"extraHeaders,omitempty"`
}

// Config is everything the generator needs for one run.
type Config struct {
	Name            string     `json:"name"`
	BaseURL         string     `json:"baseUrl"`
	Auth            Auth       `json:"auth"`
	Variables       []string   `json:"variables,omitempty"`
	Endpoints       []Endpoint `json:"endpoints"`
	Scenario        Scenario   `json:"scenario"`
	Thresholds      Thresholds `json:"thresholds"`
	AdvancedOptions string     `json:"advancedOptions,omitempty"`
}

// UsesAuth reports whether any endpoint inherits the run-level auth; when
// none does, the script skips login entirely.
func (c Config) UsesAuth() bool {
	if c.Auth.Mode == "" || c.Auth.Mode == AuthNone {
		return false
	}
	for _, ep := range c.Endpoints {
		if ep.Auth != "none" {
			return true
		}
	}
	return false
}

// VarEnv is the k6 env var that carries a run variable's value.
func VarEnv(name string) string {
	return "LT_VAR_" + strings.ToUpper(name)
}
