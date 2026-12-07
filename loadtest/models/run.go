package models

import (
	"fmt"
	"time"

	"go.laravel.com/db"

	"app/support/k6report"
	"app/support/k6script"
)

type RunStatus string

const (
	RunQueued    RunStatus = "queued"
	RunRunning   RunStatus = "running"
	RunPassed    RunStatus = "passed"
	RunBreached  RunStatus = "breached"
	RunFailed    RunStatus = "failed"
	RunCancelled RunStatus = "cancelled"
)

// ActiveStatuses are the statuses of a run that hasn't settled yet.
var ActiveStatuses = []RunStatus{RunQueued, RunRunning}

// Run is one k6 execution. Config is a snapshot of everything the script was
// generated from, minus secrets: those live only in the k6 process env.
type Run struct {
	ID              int64                    `json:"id"`
	ProfileID       *int64                   `json:"profile_id"`
	Name            string                   `json:"name"`
	Suite           string                   `json:"suite"`
	Config          db.JSON[k6script.Config] `json:"config"`
	Status          RunStatus                `json:"status"`
	ExitCode        *int64                   `json:"exit_code"`
	Error           string                   `json:"error"`
	CancelRequested bool                     `json:"cancel_requested"`
	StartedAt       *time.Time               `json:"started_at"`
	FinishedAt      *time.Time               `json:"finished_at"`
	HeartbeatAt     *time.Time               `json:"heartbeat_at"`
	Summary         *db.JSON[k6report.Model] `json:"summary"`
	ReportPath      string                   `json:"report_path"`
	CreatedAt       time.Time                `json:"created_at"`
	UpdatedAt       time.Time                `json:"updated_at"`

	Profile *Profile `json:"profile,omitzero" model:"belongs_to"`
}

// IsActive reports whether the run may still change state.
func (r Run) IsActive() bool {
	return r.Status == RunQueued || r.Status == RunRunning
}

// Artifact paths, relative to the application's base path.
func (r Run) ScriptPath() string  { return fmt.Sprintf("scripts/run-%d.js", r.ID) }
func (r Run) LogPath() string     { return fmt.Sprintf("logs/run-%d.log", r.ID) }
func (r Run) SummaryPath() string { return fmt.Sprintf("reports/run-%d.json", r.ID) }
func (r Run) HTMLPath() string    { return fmt.Sprintf("reports/run-%d.html", r.ID) }
