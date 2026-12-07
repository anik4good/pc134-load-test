package models

import (
	"time"

	"app/support/k6script"
)

// Endpoint is one request a profile's runs can hit.
type Endpoint struct {
	ID          int64     `json:"id"`
	ProfileID   int64     `json:"profile_id"`
	Method      string    `json:"method"`
	Path        string    `json:"path"`
	Body        string    `json:"body"`
	Auth        string    `json:"auth"`
	Expect      int64     `json:"expect"`
	Weight      int64     `json:"weight"`
	Group       string    `json:"group" db:"group_name"`
	Description string    `json:"description"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// Spec converts the endpoint into the script generator's shape.
func (e Endpoint) Spec() k6script.Endpoint {
	return k6script.Endpoint{
		Method: e.Method,
		Path:   e.Path,
		Auth:   e.Auth,
		Body:   e.Body,
		Expect: int(e.Expect),
		Weight: int(e.Weight),
		Group:  e.Group,
		Desc:   e.Description,
	}
}
