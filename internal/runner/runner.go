// Package runner orchestrates k6 executions: it writes the per-run script,
// spawns the k6 CLI with the target's credentials in its environment only,
// captures the log, and renders the HTML report when the run settles.
package runner

import (
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"loadtest-studio/internal/store"
)

// Runner executes one k6 process at a time — two simultaneous load tests would
// contaminate each other's numbers.
type Runner struct {
	mu      sync.Mutex
	root    string // loadtest module root (k6/, scripts/, reports/, logs/)
	k6Bin   string
	store   *store.Store
	render  func(summaryPath string, r *store.Run) error
	active  *exec.Cmd
	activeM *sync.Mutex
}

// New creates a Runner. render is called after a run settles if its summary
// JSON exists (rendered by the report package).
func New(root, k6Bin string, st *store.Store, render func(string, *store.Run) error) *Runner {
	return &Runner{root: root, k6Bin: k6Bin, store: st, render: render, activeM: &sync.Mutex{}}
}

// Root returns the loadtest module root this runner operates in.
func (r *Runner) Root() string { return r.root }

// K6Version returns the first line of `k6 version`, or an empty string when
// the binary is missing.
func (r *Runner) K6Version() string {
	out, err := exec.Command(r.k6Bin, "version").Output()
	if err != nil {
		return ""
	}
	line, _, _ := strings.Cut(string(out), "\n")
	return strings.TrimSpace(line)
}

// Paths returns the artifact paths for a run id.
func (r *Runner) Paths(id int) (script, logFile, summary, report string) {
	base := filepath.Join(r.root, "scripts", fmt.Sprintf("run-%d", id))
	return base + ".js",
		filepath.Join(r.root, "logs", fmt.Sprintf("run-%d.log", id)),
		filepath.Join(r.root, "reports", fmt.Sprintf("run-%d.json", id)),
		filepath.Join(r.root, "reports", fmt.Sprintf("run-%d.html", id))
}

// Start validates the config, materializes the script, and launches k6 in the
// background. It returns immediately; progress goes to the run's log file and
// the final state lands in the store.
func (r *Runner) Start(cfg store.Config) (*store.Run, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.active != nil {
		return nil, errors.New("another test is already running — cancel it first or wait")
	}
	if a := r.store.Active(); a != nil {
		return nil, fmt.Errorf("run #%d is still marked active; restart the UI if that is stale", a.ID)
	}
	if err := validate(cfg); err != nil {
		return nil, err
	}

	run, err := r.store.Create(cfg, r.Paths)
	if err != nil {
		return nil, err
	}

	scriptPath := run.ScriptPath
	if cfg.Mode == "preset" {
		// Presets run straight from the bundled k6/ suites; the generated
		// scripts/run-N.js slot is only used by custom runs.
		scriptPath = PresetPath(r.root, cfg.Preset)
		_ = r.store.Update(run.ID, func(x *store.Run) { x.ScriptPath = scriptPath })
	} else {
		script, err := buildScript(run.ID, cfg, cfg.Scenario, cfg.Thresholds)
		if err != nil {
			return nil, err
		}
		if err := os.WriteFile(run.ScriptPath, script, 0o644); err != nil {
			return nil, err
		}
	}

	// summaryTrendStats: p(99) is not in k6's default trend stats — without
	// this flag the report's p99 column would read 0 unless a threshold
	// happened to reference it.
	cmd := exec.Command(r.k6Bin, "run", "--summary-trend-stats", "avg,min,med,max,p(90),p(95),p(99)", scriptPath)
	cmd.Dir = r.root
	cmd.Env = append(os.Environ(),
		"BASE_URL="+strings.TrimRight(cfg.BaseURL, "/"),
		"EMAIL="+cfg.Email,
		"PASSWORD="+cfg.Password,
		"REPORT_JSON="+run.SummaryPath,
	)
	if cfg.Auth != nil && cfg.Auth.TokenValue != "" {
		cmd.Env = append(cmd.Env, "AUTH_TOKEN="+cfg.Auth.TokenValue)
	}
	logFile, err := os.Create(run.LogPath)
	if err != nil {
		return nil, err
	}
	cmd.Stdout, cmd.Stderr = logFile, logFile

	r.activeM.Lock()
	r.active = cmd
	r.activeM.Unlock()

	if err := cmd.Start(); err != nil {
		r.activeM.Lock()
		r.active = nil
		r.activeM.Unlock()
		logFile.Close()
		return nil, err
	}

		_ = r.store.Update(run.ID, func(x *store.Run) {
			x.Status = store.StatusRunning
			x.StartedAt = time.Now()
		})

	go func() {
		err := cmd.Wait()
		logFile.Close()
		r.activeM.Lock()
		r.active = nil
		r.activeM.Unlock()

		exit := 0
		if err != nil {
			var ee *exec.ExitError
			if errors.As(err, &ee) {
				exit = ee.ExitCode()
			} else {
				exit = -1
			}
		}
		final := store.StatusCompleted
		detail := ""
		switch {
		case exit == 99:
			// k6's threshold-failure exit code: the test ran, the bar was missed.
			final = store.StatusBreached
		case exit != 0:
			final = store.StatusFailed
			detail = fmt.Sprintf("k6 exited with %d", exit)
		}
		// Cancel() already recorded the user's intent; a killed process must
		// not relabel the run as failed.
		if fresh, err := r.store.Get(run.ID); err == nil && fresh.Status == store.StatusCanceled {
			final = store.StatusCanceled
			detail = ""
		}
		_ = r.store.Update(run.ID, func(x *store.Run) {
			x.Status = final
			x.ExitCode = exit
			x.Error = detail
			x.FinishedAt = time.Now()
		})

		// Render the report whenever k6 managed to write a summary — even on
		// a failed/threshold-breached run, that is exactly what you want to see.
		fresh, err := r.store.Get(run.ID)
		if err == nil {
			if _, statErr := os.Stat(run.SummaryPath); statErr == nil {
				if renderErr := r.render(run.SummaryPath, fresh); renderErr != nil {
					log.Printf("run #%d: render report: %v", run.ID, renderErr)
				}
			}
		}
		log.Printf("run #%d (%s): %s", run.ID, cfg.Name, final)
	}()

	return run, nil
}

// Cancel kills the running k6 process, if any.
func (r *Runner) Cancel(id int) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	active := r.store.Active()
	if active == nil || active.ID != id {
		return errors.New("that run is not the active one")
	}
	r.activeM.Lock()
	cmd := r.active
	r.activeM.Unlock()
	if cmd == nil || cmd.Process == nil {
		return errors.New("no k6 process to cancel")
	}
	if err := cmd.Process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
		return err
	}
	// The waiter goroutine observes the kill and records StatusCanceled.
	_ = r.store.Update(id, func(x *store.Run) {
		if x.Status == store.StatusRunning {
			x.Status = store.StatusCanceled
		}
	})
	return nil
}

func validate(cfg store.Config) error {
	if cfg.BaseURL == "" {
		return errors.New("target URL is required")
	}
	if !strings.HasPrefix(cfg.BaseURL, "http://") && !strings.HasPrefix(cfg.BaseURL, "https://") {
		return errors.New("target URL must start with http:// or https://")
	}
	if cfg.Mode != "preset" && cfg.Mode != "custom" {
		return errors.New("unknown mode")
	}
	if cfg.Mode == "preset" {
		for _, p := range Presets {
			if p.ID == cfg.Preset {
				return nil
			}
		}
		return fmt.Errorf("unknown preset %q", cfg.Preset)
	}
	if len(cfg.Endpoints) == 0 {
		return errors.New("select at least one endpoint")
	}
	return nil
}
