package actions

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
	"app/support/k6script"
)

// ProfileFile is the import format: a whole profile, its endpoints and,
// optionally, its run secrets, so runs start without typing anything.
// Secret keys: email, password, token, or a run variable name.
type ProfileFile struct {
	Name        string            `json:"name"`
	Description string            `json:"description"`
	BaseURL     string            `json:"base_url"`
	Auth        k6script.Auth     `json:"auth"`
	Variables   []string          `json:"variables"`
	Secrets     map[string]string `json:"secrets"`
	Endpoints   []EndpointFile    `json:"endpoints"`
}

type EndpointFile struct {
	Method      string `json:"method"`
	Path        string `json:"path"`
	Body        string `json:"body,omitempty"`
	Auth        string `json:"auth"`
	Expect      int64  `json:"expect,omitempty"`
	Weight      int64  `json:"weight,omitempty"`
	Group       string `json:"group,omitempty"`
	Description string `json:"description,omitempty"`
}

var profileName = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`)

// ImportDir holds the profile files (profiles/*.json; gitignored, because
// they carry secrets — only *.example.json files are committed).
func ImportDir(ctx context.Context) string {
	return filepath.Join(config.From(ctx).App.BasePath, "profiles")
}

// ImportFiles lists the importable files by base name.
func ImportFiles(ctx context.Context) ([]string, error) {
	paths, err := filepath.Glob(filepath.Join(ImportDir(ctx), "*.json"))
	if err != nil {
		return nil, err
	}
	out := []string{}
	for _, p := range paths {
		if name := filepath.Base(p); !strings.HasSuffix(name, ".example.json") {
			out = append(out, name)
		}
	}
	return out, nil
}

// ImportProfileFile imports profiles/<name>. The name must be one that
// ImportFiles lists, so a request can never read other paths.
func ImportProfileFile(ctx context.Context, name string) (models.Profile, error) {
	files, err := ImportFiles(ctx)
	if err != nil {
		return models.Profile{}, err
	}
	if !slices.Contains(files, name) {
		return models.Profile{}, fmt.Errorf("no profile file %q in profiles/", name)
	}
	raw, err := os.ReadFile(filepath.Join(ImportDir(ctx), name))
	if err != nil {
		return models.Profile{}, err
	}
	var f ProfileFile
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&f); err != nil {
		return models.Profile{}, fmt.Errorf("%s: %w", name, err)
	}
	return ImportProfile(ctx, f)
}

// ImportProfile creates the profile, or replaces an existing one with the
// same name: its settings, its whole endpoint list and its saved secrets.
// Run history is kept.
func ImportProfile(ctx context.Context, f ProfileFile) (models.Profile, error) {
	secrets, err := f.validate()
	if err != nil {
		return models.Profile{}, err
	}

	var profile models.Profile
	err = db.Transaction(ctx, func(ctx context.Context) error {
		existing, err := model.Query[models.Profile]().WhereEq("name", f.Name).First(ctx)
		if err != nil && !db.IsNotFound(err) {
			return err
		}
		values := db.Values{
			"description": f.Description,
			"base_url":    strings.TrimRight(f.BaseURL, "/"),
			"auth":        db.JSON[k6script.Auth]{V: f.Auth},
			"variables":   db.JSON[[]string]{V: f.Variables},
			"secrets":     secrets,
		}
		if err == nil {
			profile = existing
			if err := model.Update(ctx, &profile, values); err != nil {
				return err
			}
			if _, err := model.Query[models.Endpoint]().WhereEq("profile_id", profile.ID).Delete(ctx); err != nil {
				return err
			}
		} else {
			profile = models.Profile{
				Name:        f.Name,
				Description: f.Description,
				BaseURL:     strings.TrimRight(f.BaseURL, "/"),
				Auth:        db.JSON[k6script.Auth]{V: f.Auth},
				Variables:   db.JSON[[]string]{V: f.Variables},
				Secrets:     new(crypt.NewEncrypted(secrets)),
			}
			if err := model.Create(ctx, &profile); err != nil {
				return err
			}
		}
		for _, e := range f.Endpoints {
			ep := models.Endpoint{
				ProfileID: profile.ID, Method: strings.ToUpper(e.Method), Path: e.Path, Body: e.Body,
				Auth: e.Auth, Expect: e.Expect, Weight: e.Weight, Group: e.Group, Description: e.Description,
			}
			if ep.Auth == "" {
				ep.Auth = "inherit"
			}
			if ep.Expect == 0 {
				ep.Expect = 200
			}
			if ep.Weight == 0 {
				ep.Weight = 1
			}
			if err := model.Create(ctx, &ep); err != nil {
				return err
			}
		}
		return nil
	})
	return profile, err
}

// validate checks the file and maps its secrets to k6 env names.
func (f *ProfileFile) validate() (map[string]string, error) {
	if !profileName.MatchString(f.Name) || len(f.Name) > 60 {
		return nil, fmt.Errorf("name %q: use lowercase letters, digits, . _ -", f.Name)
	}
	if !strings.HasPrefix(f.BaseURL, "http://") && !strings.HasPrefix(f.BaseURL, "https://") {
		return nil, fmt.Errorf("base_url must start with http:// or https://")
	}
	switch f.Auth.Mode {
	case "":
		f.Auth.Mode = k6script.AuthNone
	case k6script.AuthNone, k6script.AuthToken, k6script.AuthLogin, k6script.AuthSession:
	default:
		return nil, fmt.Errorf("auth.mode %q: use none, token, login or session", f.Auth.Mode)
	}
	if f.Variables == nil {
		f.Variables = []string{}
	}
	for _, v := range f.Variables {
		if err := k6script.ValidateVariable(v); err != nil {
			return nil, err
		}
	}
	if len(f.Endpoints) == 0 {
		return nil, fmt.Errorf("endpoints: at least one is required")
	}
	for i, e := range f.Endpoints {
		if !strings.HasPrefix(e.Path, "/") {
			return nil, fmt.Errorf("endpoints[%d].path must start with /", i)
		}
		if !slices.Contains([]string{"GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS"}, strings.ToUpper(e.Method)) {
			return nil, fmt.Errorf("endpoints[%d].method %q is not an HTTP method", i, e.Method)
		}
		if e.Auth != "" && e.Auth != "inherit" && e.Auth != "none" {
			return nil, fmt.Errorf("endpoints[%d].auth: use inherit or none", i)
		}
	}

	secrets := map[string]string{}
	for key, value := range f.Secrets {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		switch key {
		case "email":
			secrets["EMAIL"] = value
		case "password":
			secrets["PASSWORD"] = value
		case "token":
			secrets["AUTH_TOKEN"] = value
		default:
			if !slices.Contains(f.Variables, key) {
				return nil, fmt.Errorf("secrets.%s: use email, password, token or one of the profile's variables", key)
			}
			secrets[k6script.VarEnv(key)] = value
		}
	}
	return secrets, nil
}
