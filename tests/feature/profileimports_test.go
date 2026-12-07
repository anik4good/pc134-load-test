package feature_test

import (
	"encoding/json"
	"os"
	"path/filepath"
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

// importClient runs with a temp base path holding profiles/<name> made from
// the committed pc131 example, with its secrets filled in.
func importClient(t *testing.T, name string) *laraveltest.Client {
	t.Helper()
	raw, err := os.ReadFile("../../profiles/pc131-chatbot.example.json")
	if err != nil {
		t.Fatal(err)
	}
	var file map[string]any
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	file["secrets"] = map[string]string{
		"email":        "merchant@example.test",
		"password":     "super-secret-password",
		"widget_token": "wt_secret_token",
	}
	out, _ := json.Marshal(file)

	base := t.TempDir()
	if err := os.MkdirAll(filepath.Join(base, "profiles"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(base, "profiles", name), out, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(base, "profiles", "skip.example.json"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	return tests.New(t, laraveltest.Env(map[string]string{"APP_BASE_PATH": base}))
}

func TestTheProfilesPageOffersImportFiles(t *testing.T) {
	client := importClient(t, "pc131-chatbot.json")
	client.Seed("profiles")

	client.Get("/profiles").AssertOK().
		AssertInertia("Profiles/Index").
		AssertProp("importFiles.0", "pc131-chatbot.json")
}

func TestImportingAProfileSavesItsSecretsEncryptedAndReplacesEndpoints(t *testing.T) {
	client := importClient(t, "pc131-chatbot.json")
	client.Seed("profiles")
	ctx := client.Context()

	client.PostJSON("/profile-imports", map[string]any{"file": "pc131-chatbot.json"}).AssertRedirect("/profiles")

	profile, endpoints := seededProfile(t, client, "pc131-chatbot")
	if got := profile.SavedSecretEnvs(); strings.Join(got, ",") != "EMAIL,LT_VAR_WIDGET_TOKEN,PASSWORD" {
		t.Fatalf("saved secrets = %v", got)
	}
	if profile.SavedSecret("PASSWORD") != "super-secret-password" {
		t.Fatal("password not saved")
	}
	raw, _ := model.Query[models.Profile]().WhereEq("id", profile.ID).Value[string](ctx, "secrets")
	for _, secret := range []string{"super-secret-password", "wt_secret_token", "merchant@example.test"} {
		if strings.Contains(raw, secret) {
			t.Fatalf("secret %q stored in plain text", secret)
		}
	}

	// the import replaced the seeded endpoints: GETs only, so no LLM calls
	if len(endpoints) != 11 {
		t.Fatalf("endpoints = %d", len(endpoints))
	}
	for _, ep := range endpoints {
		if ep.Method != "GET" || strings.Contains(ep.Path, "/chat") {
			t.Fatalf("unexpected endpoint %s %s", ep.Method, ep.Path)
		}
	}

	// importing again is idempotent
	client.PostJSON("/profile-imports", map[string]any{"file": "pc131-chatbot.json"}).AssertRedirect("/profiles")
	if _, again := seededProfile(t, client, "pc131-chatbot"); len(again) != 11 {
		t.Fatalf("re-import endpoints = %d", len(again))
	}
}

func TestARunUsesTheSavedSecretsWithoutAskingForThem(t *testing.T) {
	client := importClient(t, "pc131-chatbot.json")
	client.Seed("profiles")
	queued := queuetest.New(client)
	client.PostJSON("/profile-imports", map[string]any{"file": "pc131-chatbot.json"}).AssertRedirect("/profiles")

	profile, endpoints := seededProfile(t, client, "pc131-chatbot")
	client.PostJSON("/runs", runInput(t, profile, endpoints, nil)).AssertRedirectContains("/runs/")

	var key string
	queued.AssertPushed(func(job queuetest.Job[jobs.RunLoadTest]) bool {
		key = job.Job.SecretsKey
		return key != ""
	})
	secrets, ok := services.From(client.Context()).Vault.Take(key)
	if !ok || secrets["EMAIL"] != "merchant@example.test" || secrets["LT_VAR_WIDGET_TOKEN"] != "wt_secret_token" {
		t.Fatalf("vault = %v %v", secrets, ok)
	}

	run, _ := model.Query[models.Run]().Latest("id").First(client.Context())
	stored, _ := model.Query[models.Run]().WhereEq("id", run.ID).Value[string](client.Context(), "config")
	if strings.Contains(stored, "super-secret-password") {
		t.Fatal("secret leaked into the runs table")
	}
}

func TestImportOnlyReadsListedFiles(t *testing.T) {
	client := importClient(t, "pc131-chatbot.json")

	client.PostJSON("/profile-imports", map[string]any{"file": "../.env"}).AssertInvalid("file")
	client.PostJSON("/profile-imports", map[string]any{"file": "skip.example.json"}).AssertInvalid("file")
}

func TestTheImportCommandImportsEveryFile(t *testing.T) {
	client := importClient(t, "pc131-chatbot.json")

	client.Command("loadtest:import").AssertSuccessful()

	profile, endpoints := seededProfile(t, client, "pc131-chatbot")
	if len(endpoints) != 11 || len(profile.SavedSecretEnvs()) != 3 {
		t.Fatalf("imported %d endpoints, secrets %v", len(endpoints), profile.SavedSecretEnvs())
	}
}

func TestTheSeededChatbotProfileNeverCallsTheLLM(t *testing.T) {
	client := tests.New(t)
	client.Seed("profiles")

	_, endpoints := seededProfile(t, client, "pc131-chatbot")
	for _, ep := range endpoints {
		if ep.Method != "GET" || strings.Contains(ep.Path, "/chat") {
			t.Fatalf("unexpected endpoint %s %s", ep.Method, ep.Path)
		}
	}
}
