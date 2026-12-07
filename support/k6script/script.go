package k6script

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"text/template"
)

// Sentinel thresholds never breach; they exist only to make k6 record the
// per-endpoint {name:...} submetrics the report needs.
const (
	SentinelThreshold       = "p(95)<3600000"
	SentinelCountThreshold  = "count>=0"
	SentinelFailedThreshold = "rate>=0"
)

// ReservedPlaceholders are filled by the script itself and can't be used as
// run-variable names.
var ReservedPlaceholders = []string{"vu", "iter", "uuid", "email", "password", "csrf"}

var varName = regexp.MustCompile(`^[a-z][a-z0-9_]{0,39}$`)

// ValidateVariable checks a run-variable name (used as {{name}} in paths and
// bodies, passed to k6 as LT_VAR_NAME).
func ValidateVariable(name string) error {
	if !varName.MatchString(name) {
		return fmt.Errorf("variable %q must be lowercase letters, digits and _ (start with a letter)", name)
	}
	if slices.Contains(ReservedPlaceholders, name) {
		return fmt.Errorf("variable %q is a built-in placeholder", name)
	}
	return nil
}

type scriptData struct {
	RunID       int64
	Name        string
	BaseURL     string
	OptionsJSON string
	ExtraJSON   string
	EndpointsJS string
	AuthJS      string
	HeadersJS   string
	VarsJS      string
	ThinkMin    float64
	ThinkMax    float64
}

// Build renders the self-contained k6 script for a run.
func Build(id int64, cfg Config) ([]byte, error) {
	baseURL := strings.TrimRight(cfg.BaseURL, "/")
	for _, v := range cfg.Variables {
		if err := ValidateVariable(v); err != nil {
			return nil, err
		}
	}

	// k6 only records {name:...} submetrics when an option references them, so
	// every endpoint gets a sentinel threshold the report filters out again...
	seen := map[string]bool{}
	var names []string
	for _, ep := range cfg.Endpoints {
		if ep.Path == "" {
			continue
		}
		n := ep.Method + " " + ep.Path
		if !seen[n] {
			seen[n] = true
			names = append(names, n)
		}
	}

	opts, err := BuildOptions(cfg.Scenario, cfg.Thresholds, names)
	if err != nil {
		return nil, err
	}
	optsJSON, err := marshalIndent(opts)
	if err != nil {
		return nil, err
	}

	extra := map[string]any{}
	if strings.TrimSpace(cfg.AdvancedOptions) != "" {
		if err := json.Unmarshal([]byte(cfg.AdvancedOptions), &extra); err != nil {
			return nil, fmt.Errorf("advanced options is not valid JSON: %w", err)
		}
	}
	extraJSON, err := marshalIndent(extra)
	if err != nil {
		return nil, err
	}

	eps, err := ExpandEndpoints(cfg.Endpoints)
	if err != nil {
		return nil, err
	}
	epsJSON, err := marshalIndent(eps)
	if err != nil {
		return nil, err
	}

	auth := cfg.Auth
	if !cfg.UsesAuth() {
		auth = Auth{Mode: AuthNone, ExtraHeaders: cfg.Auth.ExtraHeaders}
	}
	authJS, err := marshalIndent(buildAuthJS(auth))
	if err != nil {
		return nil, err
	}
	headersJS, err := marshalIndent(ParseExtraHeaders(auth.ExtraHeaders))
	if err != nil {
		return nil, err
	}
	vars := cfg.Variables
	if vars == nil {
		vars = []string{}
	}
	varsJS, err := marshalIndent(vars)
	if err != nil {
		return nil, err
	}

	sc := cfg.Scenario
	thinkMax := max(sc.ThinkMax, sc.ThinkMin)

	data := scriptData{
		RunID:       id,
		Name:        cfg.Name,
		BaseURL:     baseURL,
		OptionsJSON: string(optsJSON),
		ExtraJSON:   string(extraJSON),
		EndpointsJS: string(epsJSON),
		AuthJS:      string(authJS),
		HeadersJS:   string(headersJS),
		VarsJS:      string(varsJS),
		ThinkMin:    sc.ThinkMin,
		ThinkMax:    thinkMax,
	}

	// [[ ]] delimiters keep the JS-side {{placeholders}} literal for k6...
	var buf strings.Builder
	if err := scriptTmpl.Execute(&buf, data); err != nil {
		return nil, err
	}
	return []byte(buf.String()), nil
}

var scriptTmpl = template.Must(template.New("script").Delims("[[", "]]").Parse(scriptSource))

func buildAuthJS(a Auth) map[string]any {
	out := map[string]any{"mode": orDefault(a.Mode, AuthNone)}
	switch a.Mode {
	case AuthLogin:
		out["login"] = map[string]any{
			"method":   orDefault(a.LoginMethod, "POST"),
			"path":     a.LoginPath,
			"body":     a.LoginBody,
			"tokenKey": a.LoginTokenKey,
			"prefix":   orDefault(a.LoginPrefix, "Bearer "),
		}
	case AuthSession:
		out["session"] = map[string]any{
			"loginPage": a.SessionLoginPage,
			"csrfField": a.SessionCSRFField,
			"loginPath": a.SessionLoginPath,
			"body":      a.SessionBody,
			"cookie":    a.SessionCookie,
		}
	}
	return out
}

// ParseExtraHeaders turns the "Name: value" per-line text into a header map,
// skipping malformed lines.
func ParseExtraHeaders(text string) map[string]string {
	out := map[string]string{}
	for line := range strings.SplitSeq(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		name, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		out[strings.TrimSpace(name)] = strings.TrimSpace(value)
	}
	return out
}

func orDefault(v, def string) string {
	if strings.TrimSpace(v) == "" {
		return def
	}
	return v
}

// marshalIndent keeps "<500" readable: json.Marshal would escape it to <500...
func marshalIndent(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimRight(buf.Bytes(), "\n"), nil
}

// BuildOptions assembles the k6 options object. Executor settings live under
// `scenarios` (k6 rejects a bare top-level "executor"), thresholds use the
// string-expression array form.
func BuildOptions(sc Scenario, th Thresholds, probeNames []string) (map[string]any, error) {
	scen := map[string]any{}
	switch sc.Executor {
	case ConstantVUs:
		if sc.VUs <= 0 || sc.Duration == "" {
			return nil, fmt.Errorf("constant VUs needs VUs > 0 and a duration")
		}
		scen["executor"] = ConstantVUs
		scen["vus"] = sc.VUs
		scen["duration"] = sc.Duration
	case ConstantArrivalRate:
		if sc.Rate <= 0 || sc.Duration == "" {
			return nil, fmt.Errorf("constant arrival rate needs rate > 0 and a duration")
		}
		pre := sc.PreAllocated
		if pre <= 0 {
			pre = sc.Rate
		}
		maxVUs := sc.MaxVUs
		if maxVUs < pre {
			maxVUs = pre * 2
		}
		scen["executor"] = ConstantArrivalRate
		scen["rate"] = sc.Rate
		scen["timeUnit"] = "1s"
		scen["duration"] = sc.Duration
		scen["preAllocatedVUs"] = pre
		scen["maxVUs"] = maxVUs
	case SharedIterations:
		vus := max(sc.VUs, 1)
		iters := max(sc.Iterations, vus)
		scen["executor"] = SharedIterations
		scen["vus"] = vus
		scen["iterations"] = iters
		scen["maxDuration"] = orDefault(sc.Duration, "10m")
	case RampingVUs, "":
		if len(sc.Stages) == 0 {
			return nil, fmt.Errorf("ramping VUs needs at least one stage")
		}
		stages := make([]map[string]any, 0, len(sc.Stages))
		for _, s := range sc.Stages {
			if s.Duration == "" {
				return nil, fmt.Errorf("every stage needs a duration")
			}
			stages = append(stages, map[string]any{"duration": s.Duration, "target": s.Target})
		}
		scen["executor"] = RampingVUs
		scen["stages"] = stages
	default:
		return nil, fmt.Errorf("unknown executor %q", sc.Executor)
	}

	opts := map[string]any{
		"discardResponseBodies": false,
		"scenarios":             map[string]any{"load": scen},
	}

	t := map[string]any{}
	if th.FailRatePct > 0 {
		t["http_req_failed"] = []string{fmt.Sprintf("rate<%g", th.FailRatePct/100)}
	}
	if th.ChecksMinPct > 0 {
		t["checks"] = []string{fmt.Sprintf("rate>%g", th.ChecksMinPct/100)}
	}
	var dur []string
	if th.P95ms > 0 {
		dur = append(dur, fmt.Sprintf("p(95)<%d", th.P95ms))
	}
	if th.P99ms > 0 {
		dur = append(dur, fmt.Sprintf("p(99)<%d", th.P99ms))
	}
	if len(dur) > 0 {
		t["http_req_duration"] = dur
	}
	for _, n := range probeNames {
		t[fmt.Sprintf("http_req_duration{name:%s}", n)] = []string{SentinelThreshold}
		t[fmt.Sprintf("http_reqs{name:%s}", n)] = []string{SentinelCountThreshold}
		t[fmt.Sprintf("http_req_failed{name:%s}", n)] = []string{SentinelFailedThreshold}
	}
	if len(t) > 0 {
		opts["thresholds"] = t
	}
	return opts, nil
}

// ExpandEndpoints validates the selection, normalizes auth values, and expands
// weights into the round-robin pool (weight w ⇒ the endpoint appears w times).
func ExpandEndpoints(eps []Endpoint) ([]Endpoint, error) {
	pool := make([]Endpoint, 0, len(eps))
	for _, ep := range eps {
		if ep.Path == "" {
			continue
		}
		ep.NormalizeAuth()
		if !strings.HasPrefix(ep.Path, "/") {
			return nil, fmt.Errorf("endpoint path must start with /: %q", ep.Path)
		}
		w := min(max(ep.Weight, 1), 50)
		for range w {
			pool = append(pool, ep)
		}
	}
	if len(pool) == 0 {
		return nil, fmt.Errorf("select at least one endpoint")
	}
	return pool, nil
}
