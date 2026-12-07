package feature_test

import (
	"testing"

	"go.laravel.com/model"

	"app/models"
	"app/tests"
)

func TestProfilesCanBeCreatedWithEndpoints(t *testing.T) {
	client := tests.New(t)

	client.PostJSON("/profiles", map[string]any{
		"name":      "my-api",
		"base_url":  "http://127.0.0.1:9000",
		"auth":      map[string]any{"mode": "login", "loginPath": "/login", "loginTokenKey": "data.token"},
		"variables": []string{"tenant_id"},
	}).AssertRedirectContains("/profiles/")

	profile, err := model.Query[models.Profile]().WhereEq("name", "my-api").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if profile.Auth.V.LoginTokenKey != "data.token" || profile.VariableNames()[0] != "tenant_id" {
		t.Fatalf("profile = %+v", profile)
	}

	client.PostJSON("/profiles/"+itoa(profile.ID)+"/endpoints", map[string]any{
		"method": "post", "path": "/t/{{tenant_id}}/items", "body": `{"n": "{{iter}}"}`,
		"auth": "inherit", "expect": 201, "weight": 3, "group": "Writes",
	}).AssertRedirect("/profiles/" + itoa(profile.ID) + "/edit")

	ep, err := model.Query[models.Endpoint]().WhereEq("profile_id", profile.ID).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if ep.Method != "POST" || ep.Expect != 201 || ep.Group != "Writes" {
		t.Fatalf("endpoint = %+v", ep)
	}

	client.Get("/profiles/" + itoa(profile.ID) + "/edit").AssertOK().
		AssertInertia("Profiles/Edit").
		AssertProp("profile.endpoints.0.path", "/t/{{tenant_id}}/items")
}

func TestProfileValidation(t *testing.T) {
	client := tests.New(t)

	client.PostJSON("/profiles", map[string]any{
		"name": "Bad Name", "base_url": "not-a-url", "auth": map[string]any{"mode": "login"},
	}).AssertInvalid("name", "base_url", "auth.loginPath")

	client.PostJSON("/profiles", map[string]any{
		"name": "ok", "base_url": "http://x.test", "auth": map[string]any{"mode": "none"}, "variables": []string{"uuid"},
	}).AssertInvalid("variables.0")
}

func TestEndpointPathsMustBeAbsolute(t *testing.T) {
	client := tests.New(t)
	client.Seed("profiles")

	client.PostJSON("/profiles/1/endpoints", map[string]any{
		"method": "GET", "path": "api/x", "auth": "none", "expect": 200, "weight": 1,
	}).AssertInvalid("path")
}

func TestTheRunCommandListsProfiles(t *testing.T) {
	client := tests.New(t)
	client.Seed("profiles")

	client.Command("loadtest:run").AssertSuccessful().AssertOutputContains("pc131-chatbot")
	client.Command("loadtest:run --profile=nope").AssertFailed()
	client.Command("loadtest:run --profile=pc131-chatbot --suite=bogus").AssertFailed()
}
