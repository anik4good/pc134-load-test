package runs

import (
	"errors"
	"fmt"
	"strings"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/jobs"
	"app/models"
	"app/services"
	"app/support/k6script"
	"app/support/vault"
)

type NewRun struct {
	ProfileID       int64               `json:"profile_id"`
	Name            string              `json:"name"`
	Suite           string              `json:"suite"`
	BaseURL         string              `json:"base_url"`
	EndpointIDs     []int64             `json:"endpoint_ids"`
	AuthMode        string              `json:"auth_mode"`
	Scenario        k6script.Scenario   `json:"scenario"`
	Thresholds      k6script.Thresholds `json:"thresholds"`
	AdvancedOptions string              `json:"advanced_options"`
	Secrets         map[string]string   `json:"secrets"`
}

func (f *NewRun) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.ProfileID, rule.Required),
		rule.Field(&f.Name, rule.Max(255)),
		rule.Field(&f.Suite, rule.Max(40)),
		rule.Field(&f.BaseURL, rule.When(f.BaseURL != "", rule.URL)),
		rule.Field(&f.EndpointIDs, rule.Required, rule.Max(500)),
		rule.Field(&f.AuthMode, rule.When(f.AuthMode != "", rule.In(
			k6script.AuthNone, k6script.AuthToken, k6script.AuthLogin, k6script.AuthSession))),
		rule.Field(&f.AdvancedOptions, rule.When(strings.TrimSpace(f.AdvancedOptions) != "", rule.JSON)),
	)
}

type CreateQuery struct {
	Profile int64  `json:"profile"`
	Suite   string `json:"suite"`
	From    int64  `json:"from"`
}

func Index(r *web.Request) *web.Response {
	runs, err := model.Query[models.Run]().Latest("id").Limit(500).Get(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Runs/Index", inertia.Props{"runs": runs})
}

func Create(r *web.Request) *web.Response {
	q, err := r.Query[CreateQuery]()
	if err != nil {
		return web.Fail(err)
	}

	profiles, err := model.Query[models.Profile]().With("endpoints").OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	savedSecrets := map[int64][]string{}
	for _, p := range profiles {
		savedSecrets[p.ID] = p.SavedSecretEnvs()
	}

	var from *models.Run
	if q.From > 0 {
		prev, err := model.Find[models.Run](r, q.From)
		if err != nil {
			return web.Fail(err)
		}
		from = &prev
	}

	return inertia.Render("Runs/Create", inertia.Props{
		"profiles":        profiles,
		"suites":          actions.Suites,
		"selectedProfile": q.Profile,
		"selectedSuite":   q.Suite,
		"from":            from,
		"savedSecrets":    savedSecrets,
	})
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[NewRun]()
	if err != nil {
		return web.Fail(err)
	}

	profile, err := model.Find[models.Profile](r, form.ProfileID)
	if err != nil {
		return web.Fail(err)
	}

	req := actions.RunRequest{
		Name:            form.Name,
		Suite:           form.Suite,
		EndpointIDs:     form.EndpointIDs,
		AuthMode:        form.AuthMode,
		BaseURL:         form.BaseURL,
		Scenario:        form.Scenario,
		Thresholds:      form.Thresholds,
		AdvancedOptions: form.AdvancedOptions,
	}
	cfg, err := actions.RunConfig(r, profile, req)
	if err != nil {
		return web.Invalid("config", err.Error())
	}

	secrets := vault.Secrets{}
	for _, s := range actions.RequiredSecrets(cfg) {
		v := strings.TrimSpace(form.Secrets[s.Env])
		if v == "" {
			v = profile.SavedSecret(s.Env)
		}
		if v == "" {
			return web.Invalid("secrets."+s.Env, s.Label+" is required for this run.")
		}
		secrets[s.Env] = v
	}

	run, err := actions.NewRun(r, profile, req)
	if errors.Is(err, actions.ErrRunActive) {
		return web.Invalid("run", err.Error())
	}
	if err != nil {
		return web.Invalid("config", err.Error())
	}

	key := services.From(r).Vault.Put(secrets)
	if _, err := queue.Dispatch(r, jobs.RunLoadTest{RunID: run.ID, SecretsKey: key}); err != nil {
		return web.Fail(err)
	}

	return web.Redirect(fmt.Sprintf("/runs/%d", run.ID))
}

func Show(r *web.Request) *web.Response {
	run, err := model.FromRoute[models.Run](r, "run")
	if err != nil {
		return web.Fail(err)
	}

	if run.IsActive() {
		if _, err := actions.ActiveRun(r); err != nil {
			return web.Fail(err)
		}
		if run, err = model.Find[models.Run](r, run.ID); err != nil {
			return web.Fail(err)
		}
	}

	return inertia.Render("Runs/Show", inertia.Props{
		"run":            run,
		"logTail":        actions.LogTail(r, run, 12_000),
		"plannedSeconds": actions.PlannedSeconds(run.Config.V.Scenario),
		"secrets":        actions.RequiredSecrets(run.Config.V),
	})
}
