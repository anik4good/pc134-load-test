package models

import (
	"time"

	"go.laravel.com/db"

	"app/support/k6script"
)

// Profile is one project under test: where it lives, how to sign in (never
// the secrets themselves), and which run-time variables it needs.
type Profile struct {
	ID          int64                  `json:"id"`
	Name        string                 `json:"name"`
	Description string                 `json:"description"`
	BaseURL     string                 `json:"base_url"`
	Auth        db.JSON[k6script.Auth] `json:"auth"`
	Variables   db.JSON[[]string]      `json:"variables"`
	CreatedAt   time.Time              `json:"created_at"`
	UpdatedAt   time.Time              `json:"updated_at"`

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
