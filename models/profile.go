package models

import (
	"slices"
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/db"

	"app/support/k6script"
)

// Profile is one project under test: where it lives, how to sign in, which
// run-time variables it needs, and optionally the saved secrets for its runs
// (encrypted with APP_KEY, keyed by k6 env name: EMAIL, PASSWORD, AUTH_TOKEN,
// LT_VAR_<NAME>).
type Profile struct {
	ID          int64                               `json:"id"`
	Name        string                              `json:"name"`
	Description string                              `json:"description"`
	BaseURL     string                              `json:"base_url"`
	Auth        db.JSON[k6script.Auth]              `json:"auth"`
	Variables   db.JSON[[]string]                   `json:"variables"`
	Secrets     *crypt.Encrypted[map[string]string] `json:"-"`
	CreatedAt   time.Time                           `json:"created_at"`
	UpdatedAt   time.Time                           `json:"updated_at"`

	Endpoints      []Endpoint `json:"endpoints,omitzero" model:"has_many"`
	EndpointsCount *int       `json:"endpoints_count,omitzero" model:"count"`
}

// VariableNames returns the profile's run-time variable names (never nil).
func (p Profile) VariableNames() []string {
	if p.Variables.V == nil {
		return []string{}
	}
	return p.Variables.V
}

// SavedSecret returns the saved value for a k6 env name, or "".
func (p Profile) SavedSecret(env string) string {
	if p.Secrets == nil {
		return ""
	}
	return p.Secrets.Value[env]
}

// SavedSecretEnvs lists which secrets are saved (names only, never values).
func (p Profile) SavedSecretEnvs() []string {
	out := []string{}
	if p.Secrets != nil {
		for env, v := range p.Secrets.Value {
			if v != "" {
				out = append(out, env)
			}
		}
	}
	slices.Sort(out)
	return out
}
