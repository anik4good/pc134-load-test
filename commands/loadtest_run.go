package commands

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"

	"go.laravel.com/console"
	"go.laravel.com/model"

	"app/actions"
	"app/models"
	"app/support/vault"
)

// LoadtestRun runs a profile's suite in the foreground and streams k6's output.
// Secrets come from the environment (EMAIL, PASSWORD, AUTH_TOKEN, LT_VAR_<NAME>),
// then the profile's saved secrets, or are asked for without echo.
type LoadtestRun struct {
	profile    string
	suite      string
	group      string
	endpoints  string
	baseURL    string
	auth       string
	publicOnly bool
}

func (*LoadtestRun) Name() string { return "loadtest:run" }
func (*LoadtestRun) Description() string {
	return "Run a load test for a profile (e.g. --profile=pc131-chatbot --suite=smoke)"
}

func (l *LoadtestRun) Flags(flags *flag.FlagSet) {
	flags.StringVar(&l.profile, "profile", "", "The `profile` name to test")
	flags.StringVar(&l.suite, "suite", "smoke", "Load shape: smoke, load, stress or soak")
	flags.StringVar(&l.group, "group", "", "Only endpoints in this `group`")
	flags.StringVar(&l.endpoints, "endpoints", "", "Only these endpoint `ids` (comma separated)")
	flags.StringVar(&l.baseURL, "base-url", "", "Override the profile's base `url`")
	flags.StringVar(&l.auth, "auth", "", "Override the auth `mode`: none, token, login or session")
	flags.BoolVar(&l.publicOnly, "public-only", false, "Only endpoints that need no auth")
}

func (l *LoadtestRun) Run(ctx context.Context, c *console.Console) error {
	if l.profile == "" {
		return l.listProfiles(ctx, c)
	}

	profile, err := model.Query[models.Profile]().WhereEq("name", l.profile).First(ctx)
	if err != nil {
		return fmt.Errorf("profile %q: %w", l.profile, err)
	}
	suite, ok := actions.FindSuite(l.suite)
	if !ok {
		return fmt.Errorf("unknown suite %q (smoke, load, stress, soak)", l.suite)
	}

	ids, err := l.endpointIDs(ctx, profile)
	if err != nil {
		return err
	}

	req := actions.RunRequest{
		Suite:       suite.Name,
		EndpointIDs: ids,
		AuthMode:    l.auth,
		BaseURL:     l.baseURL,
		Scenario:    suite.Scenario,
		Thresholds:  suite.Thresholds,
	}
	cfg, err := actions.RunConfig(ctx, profile, req)
	if err != nil {
		return err
	}

	secrets := vault.Secrets{}
	for _, s := range actions.RequiredSecrets(cfg) {
		v := os.Getenv(s.Env)
		if v == "" {
			v = profile.SavedSecret(s.Env)
		}
		if v == "" {
			if v, err = c.Secret(ctx, s.Label+" ("+s.Env+")", console.Required()); err != nil {
				return err
			}
		}
		secrets[s.Env] = v
	}

	run, err := actions.NewRun(ctx, profile, req)
	if err != nil {
		return err
	}
	c.Infof("Run #%d: %s → %s (%d endpoints)", run.ID, run.Name, cfg.BaseURL, len(cfg.Endpoints))

	runErr := actions.ExecuteRun(ctx, &run, secrets, c.Stdout())

	run, err = model.Find[models.Run](context.WithoutCancel(ctx), run.ID)
	if err != nil {
		return errors.Join(runErr, err)
	}
	if run.ReportPath != "" {
		c.Infof("Report: %s", run.ReportPath)
	}
	switch run.Status {
	case models.RunPassed:
		c.Successf("Run #%d passed.", run.ID)
		return nil
	case models.RunBreached:
		c.Warnf("Run #%d breached its thresholds.", run.ID)
		return console.Exit(99)
	case models.RunCancelled:
		c.Warnf("Run #%d cancelled.", run.ID)
		return console.Exit(130)
	}
	if runErr != nil {
		return runErr
	}
	return fmt.Errorf("run #%d %s: %s", run.ID, run.Status, run.Error)
}

func (l *LoadtestRun) endpointIDs(ctx context.Context, profile models.Profile) ([]int64, error) {
	q := model.Query[models.Endpoint]().WhereEq("profile_id", profile.ID)
	if l.group != "" {
		q = q.WhereEq("group_name", l.group)
	}
	if l.publicOnly {
		q = q.WhereEq("auth", "none")
	}
	if l.endpoints != "" {
		var ids []int64
		for part := range strings.SplitSeq(l.endpoints, ",") {
			id, err := strconv.ParseInt(strings.TrimSpace(part), 10, 64)
			if err != nil {
				return nil, fmt.Errorf("--endpoints: %q is not an id", part)
			}
			ids = append(ids, id)
		}
		q = q.WhereIn("id", ids)
	}

	ids, err := q.OrderBy("id").Pluck[int64](ctx, "id")
	if err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return nil, errors.New("no endpoints match — check --group / --endpoints / --public-only")
	}
	return ids, nil
}

func (l *LoadtestRun) listProfiles(ctx context.Context, c *console.Console) error {
	profiles, err := model.Query[models.Profile]().WithCount("endpoints").OrderBy("name").Get(ctx)
	if err != nil {
		return err
	}
	rows := make([][]string, 0, len(profiles))
	for _, p := range profiles {
		count := 0
		if p.EndpointsCount != nil {
			count = *p.EndpointsCount
		}
		rows = append(rows, []string{p.Name, p.BaseURL, p.Auth.V.Mode, strconv.Itoa(count)})
	}
	c.Table([]string{"Profile", "Base URL", "Auth", "Endpoints"}, rows)
	c.Info("Pass --profile=<name> to run one.")
	return nil
}
