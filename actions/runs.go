package actions

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
	"app/support/k6script"
)

// ErrRunActive is returned when another run is queued or running: two load
// tests at once would contaminate each other's numbers.
var ErrRunActive = errors.New("another test is already queued or running — cancel it or wait for it to finish")

// staleAfter is how long a running run may go without a heartbeat before it
// counts as interrupted (the worker died or restarted mid-run).
const staleAfter = 45 * time.Second

// RunRequest is what a person picks for a new run (secrets excluded).
type RunRequest struct {
	Name            string
	Suite           string
	EndpointIDs     []int64
	AuthMode        string
	BaseURL         string
	Scenario        k6script.Scenario
	Thresholds      k6script.Thresholds
	AdvancedOptions string
}

// NewRun validates a run request against its profile, snapshots the config,
// and stores the run as queued.
func NewRun(ctx context.Context, profile models.Profile, req RunRequest) (models.Run, error) {
	if err := ensureNoActiveRun(ctx); err != nil {
		return models.Run{}, err
	}

	cfg, err := RunConfig(ctx, profile, req)
	if err != nil {
		return models.Run{}, err
	}

	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = profile.Name
		if req.Suite != "" {
			name += " · " + req.Suite
		}
	}

	run := models.Run{
		ProfileID: &profile.ID,
		Name:      name,
		Suite:     req.Suite,
		Config:    db.JSON[k6script.Config]{V: cfg},
		Status:    models.RunQueued,
	}
	if err := model.Create(ctx, &run); err != nil {
		return models.Run{}, err
	}
	return run, nil
}

// RunConfig builds (and dry-run validates) the script config for a request.
func RunConfig(ctx context.Context, profile models.Profile, req RunRequest) (k6script.Config, error) {
	if len(req.EndpointIDs) == 0 {
		return k6script.Config{}, errors.New("select at least one endpoint")
	}
	endpoints, err := model.Query[models.Endpoint]().
		WhereEq("profile_id", profile.ID).
		WhereIn("id", req.EndpointIDs).
		OrderBy("id").
		Get(ctx)
	if err != nil {
		return k6script.Config{}, err
	}
	if len(endpoints) == 0 {
		return k6script.Config{}, errors.New("none of the selected endpoints belong to this profile")
	}

	specs := make([]k6script.Endpoint, 0, len(endpoints))
	for _, ep := range endpoints {
		specs = append(specs, ep.Spec())
	}

	auth := profile.Auth.V
	if req.AuthMode != "" {
		auth.Mode = req.AuthMode
	}

	baseURL := strings.TrimRight(strings.TrimSpace(req.BaseURL), "/")
	if baseURL == "" {
		baseURL = strings.TrimRight(profile.BaseURL, "/")
	}
	if !strings.HasPrefix(baseURL, "http://") && !strings.HasPrefix(baseURL, "https://") {
		return k6script.Config{}, errors.New("target URL must start with http:// or https://")
	}

	scenario := req.Scenario
	if scenario.Executor == k6script.SharedIterations && scenario.Iterations <= 0 {
		pool, err := k6script.ExpandEndpoints(specs)
		if err != nil {
			return k6script.Config{}, err
		}
		scenario.Iterations = int64(len(pool))
	}

	cfg := k6script.Config{
		Name:            profile.Name,
		BaseURL:         baseURL,
		Auth:            auth,
		Variables:       usedVariables(profile.VariableNames(), specs),
		Endpoints:       specs,
		Scenario:        scenario,
		Thresholds:      req.Thresholds,
		AdvancedOptions: req.AdvancedOptions,
	}
	if _, err := k6script.Build(0, cfg); err != nil {
		return k6script.Config{}, err
	}
	return cfg, nil
}

// RequiredSecrets lists the secrets a run config needs at run time: the k6
// env var name, and a label for forms and prompts.
func RequiredSecrets(cfg k6script.Config) []Secret {
	var out []Secret
	if cfg.UsesAuth() {
		switch cfg.Auth.Mode {
		case k6script.AuthToken:
			out = append(out, Secret{Env: "AUTH_TOKEN", Label: "Authorization header value"})
		case k6script.AuthLogin, k6script.AuthSession:
			body := cfg.Auth.LoginBody + cfg.Auth.SessionBody
			if strings.Contains(body, "{{email}}") {
				out = append(out, Secret{Env: "EMAIL", Label: "Email"})
			}
			if strings.Contains(body, "{{password}}") {
				out = append(out, Secret{Env: "PASSWORD", Label: "Password"})
			}
		}
	}
	for _, v := range cfg.Variables {
		out = append(out, Secret{Env: k6script.VarEnv(v), Label: v})
	}
	return out
}

// Secret names one value a run needs from the person starting it.
type Secret struct {
	Env   string `json:"env"`
	Label string `json:"label"`
}

// RequestCancel asks the job to kill k6; a run that hasn't started yet is
// cancelled on the spot.
func RequestCancel(ctx context.Context, run *models.Run) error {
	switch run.Status {
	case models.RunQueued:
		now := date.Now(ctx)
		return model.Update(ctx, run, db.Values{
			"status":           models.RunCancelled,
			"cancel_requested": true,
			"finished_at":      now,
		})
	case models.RunRunning:
		return model.Update(ctx, run, db.Values{"cancel_requested": true})
	}
	return fmt.Errorf("run #%d is already %s", run.ID, run.Status)
}

// ActiveRun returns the queued or running run, if any, after settling runs
// whose worker stopped sending heartbeats.
func ActiveRun(ctx context.Context) (*models.Run, error) {
	if err := settleStaleRuns(ctx); err != nil {
		return nil, err
	}
	run, err := model.Query[models.Run]().WhereIn("status", models.ActiveStatuses).Latest("id").First(ctx)
	if db.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &run, nil
}

// PlannedSeconds estimates how long a run's load shape lasts (0 if unknown),
// for the run page's progress bar.
func PlannedSeconds(sc k6script.Scenario) int64 {
	var total time.Duration
	switch sc.Executor {
	case k6script.ConstantVUs, k6script.ConstantArrivalRate:
		total, _ = time.ParseDuration(sc.Duration)
	case k6script.RampingVUs, "":
		for _, s := range sc.Stages {
			d, _ := time.ParseDuration(s.Duration)
			total += d
		}
	}
	return int64(total.Seconds())
}

func ensureNoActiveRun(ctx context.Context) error {
	active, err := ActiveRun(ctx)
	if err != nil {
		return err
	}
	if active != nil {
		return ErrRunActive
	}
	return nil
}

func settleStaleRuns(ctx context.Context) error {
	cutoff := date.Now(ctx).Add(-staleAfter)
	_, err := model.Query[models.Run]().
		WhereEq("status", models.RunRunning).
		WhereLt("heartbeat_at", cutoff).
		Update(ctx, db.Values{
			"status":      models.RunFailed,
			"error":       "interrupted: the queue worker stopped while k6 was running",
			"finished_at": date.Now(ctx),
		})
	return err
}

func usedVariables(declared []string, eps []k6script.Endpoint) []string {
	used := []string{}
	for _, v := range declared {
		token := "{{" + v + "}}"
		if slices.ContainsFunc(eps, func(ep k6script.Endpoint) bool {
			return strings.Contains(ep.Path, token) || strings.Contains(ep.Body, token)
		}) {
			used = append(used, v)
		}
	}
	return used
}
