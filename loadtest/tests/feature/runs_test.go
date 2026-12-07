package feature_test

import (
	"strings"
	"testing"

	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/queuetest"

	"app/jobs"
	"app/models"
	"app/services"
	"app/tests"
)

func runInput(t *testing.T, profile models.Profile, endpoints []models.Endpoint, secrets map[string]string) map[string]any {
	t.Helper()
	ids := make([]int64, 0, len(endpoints))
	for _, ep := range endpoints {
		ids = append(ids, ep.ID)
	}
	return map[string]any{
		"profile_id":   profile.ID,
		"suite":        "smoke",
		"endpoint_ids": ids,
		"scenario":     map[string]any{"executor": "shared-iterations", "vus": 1},
		"thresholds":   map[string]any{"failRatePct": 1},
		"secrets":      secrets,
	}
}

func seededProfile(t *testing.T, client *laraveltest.Client, name string) (models.Profile, []models.Endpoint) {
	t.Helper()
	ctx := client.Context()
	profile, err := model.Query[models.Profile]().WhereEq("name", name).First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	endpoints, err := model.Query[models.Endpoint]().WhereEq("profile_id", profile.ID).OrderBy("id").Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return profile, endpoints
}

func TestTheDashboardListsProfilesAndRuns(t *testing.T) {
	client := tests.New(t)
	client.Seed("profiles")

	client.Get("/").AssertOK().AssertInertia("Dashboard").AssertProp("profiles.0.name", "loadtest-studio")
}

func TestTheNewTestPageOffersProfilesAndSuites(t *testing.T) {
	client := tests.New(t)
	client.Seed("profiles")

	client.Get("/runs/create").AssertOK().
		AssertInertia("Runs/Create").
		AssertProp("suites.0.name", "smoke").
		AssertProp("selectedSuite", "").
		AssertProp("profiles.1.name", "pc131-chatbot").
		AssertProp("profiles.1.variables.0", "widget_token")
}

func TestStartingARunQueuesTheJobWithoutStoringSecrets(t *testing.T) {
	client := tests.New(t)
	client.Seed("profiles")
	queued := queuetest.New(client)

	profile, endpoints := seededProfile(t, client, "pc131-chatbot")
	input := runInput(t, profile, endpoints, map[string]string{
		"EMAIL":               "merchant@example.test",
		"PASSWORD":            "super-secret-password",
		"LT_VAR_WIDGET_TOKEN": "wt_secret_token",
	})

	client.PostJSON("/runs", input).AssertRedirectContains("/runs/")

	run, err := model.Query[models.Run]().Latest("id").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if run.Status != models.RunQueued || len(run.Config.V.Endpoints) != len(endpoints) {
		t.Fatalf("run = %+v", run)
	}
	if got := run.Config.V.Variables; len(got) != 1 || got[0] != "widget_token" {
		t.Fatalf("variables = %v", got)
	}

	var key string
	queued.AssertPushed(func(job queuetest.Job[jobs.RunLoadTest]) bool {
		key = job.Job.SecretsKey
		return job.Job.RunID == run.ID && key != ""
	})

	// the secrets only exist in the in-memory vault, never in the run row
	stored, _ := model.Query[models.Run]().WhereEq("id", run.ID).Value[string](client.Context(), "config")
	for _, secret := range []string{"super-secret-password", "wt_secret_token", "merchant@example.test"} {
		if strings.Contains(stored, secret) {
			t.Fatalf("secret %q leaked into the runs table", secret)
		}
	}
	secrets, ok := services.From(client.Context()).Vault.Take(key)
	if !ok || secrets["PASSWORD"] != "super-secret-password" || secrets["LT_VAR_WIDGET_TOKEN"] != "wt_secret_token" {
		t.Fatalf("vault = %v %v", secrets, ok)
	}
}

func TestARunNeedsItsSecrets(t *testing.T) {
	client := tests.New(t)
	client.Seed("profiles")
	queued := queuetest.New(client)

	profile, endpoints := seededProfile(t, client, "pc131-chatbot")
	input := runInput(t, profile, endpoints, map[string]string{"EMAIL": "a@b.test", "PASSWORD": "pw"})

	client.PostJSON("/runs", input).AssertInvalid("secrets.LT_VAR_WIDGET_TOKEN")
	queued.AssertNothingPushed()
}

func TestPublicEndpointsNeedNoLogin(t *testing.T) {
	client := tests.New(t)
	client.Seed("profiles")
	queued := queuetest.New(client)

	profile, endpoints := seededProfile(t, client, "pc131-chatbot")
	input := runInput(t, profile, endpoints[:1], nil) // GET /healthz only

	client.PostJSON("/runs", input).AssertRedirectContains("/runs/")
	queued.AssertPushed(func(job queuetest.Job[jobs.RunLoadTest]) bool { return job.Job.SecretsKey == "" })
}

func TestOnlyOneRunAtATime(t *testing.T) {
	client := tests.New(t)
	client.Seed("profiles")
	queuetest.New(client)

	profile, endpoints := seededProfile(t, client, "loadtest-studio")
	input := runInput(t, profile, endpoints, nil)

	client.PostJSON("/runs", input).AssertRedirectContains("/runs/")
	client.PostJSON("/runs", input).AssertInvalid("run")
}

func TestAQueuedRunCanBeCancelled(t *testing.T) {
	client := tests.New(t)
	client.Seed("profiles")
	queuetest.New(client)

	profile, endpoints := seededProfile(t, client, "loadtest-studio")
	client.PostJSON("/runs", runInput(t, profile, endpoints, nil))
	run, err := model.Query[models.Run]().Latest("id").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}

	client.Post("/runs/"+itoa(run.ID)+"/cancellation", nil).AssertRedirect("/runs/" + itoa(run.ID))

	run, _ = model.Find[models.Run](client.Context(), run.ID)
	if run.Status != models.RunCancelled || !run.CancelRequested {
		t.Fatalf("run = %s cancel=%v", run.Status, run.CancelRequested)
	}
}

func TestTheVaultOnlyAnswersLoopback(t *testing.T) {
	client := tests.New(t)
	key := services.From(client.Context()).Vault.Put(map[string]string{"PASSWORD": "pw"})

	client.Get("/internal/vault/" + key).AssertNotFound() // the test client calls from 192.0.2.1

	client.WithIP("127.0.0.1").Get("/internal/vault/" + key).AssertOK().AssertSee("pw")
	client.WithIP("127.0.0.1").Get("/internal/vault/" + key).AssertNotFound()
}

func TestTheNewTestPageHonoursTheSuiteLink(t *testing.T) {
	client := tests.New(t)
	client.Seed("profiles")

	client.Get("/runs/create?profile=1&suite=load").AssertOK().
		AssertProp("selectedProfile", 1).
		AssertProp("selectedSuite", "load")
}
