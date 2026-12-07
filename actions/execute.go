package actions

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
	"app/services"
	"app/support/k6report"
	"app/support/k6script"
	"app/support/vault"
)

// k6's exit code when the test ran but a threshold was breached.
const k6ThresholdsBreached = 99

// gracefulStop is how long a cancelled k6 gets to wind down before it is killed.
const gracefulStop = 10 * time.Second

// trendStats adds p(99) to k6's summary (not in its defaults), so the report's
// p99 column is never empty.
const trendStats = "avg,min,med,max,p(90),p(95),p(99)"

// ExecuteRun generates the script, runs k6 to completion (or cancellation),
// renders the report and records the outcome on the run. Secrets only ever
// reach the k6 process environment. k6 output is written to the run's log
// and, when tee is non-nil, copied there too.
func ExecuteRun(ctx context.Context, run *models.Run, secrets vault.Secrets, tee io.Writer) error {
	base := config.From(ctx).App.BasePath
	abs := func(rel string) string { return filepath.Join(base, rel) }
	settle := context.WithoutCancel(ctx)

	for _, dir := range []string{"scripts", "logs", "reports"} {
		if err := os.MkdirAll(abs(dir), 0o755); err != nil {
			return fail(settle, run, err)
		}
	}

	script, err := k6script.Build(run.ID, run.Config.V)
	if err != nil {
		return fail(settle, run, err)
	}
	if err := os.WriteFile(abs(run.ScriptPath()), script, 0o644); err != nil {
		return fail(settle, run, err)
	}
	if missing := missingSecrets(run.Config.V, secrets); len(missing) > 0 {
		return fail(settle, run, fmt.Errorf("missing run secrets: %s (start the run again and fill them in)", strings.Join(missing, ", ")))
	}

	logFile, err := os.Create(abs(run.LogPath()))
	if err != nil {
		return fail(settle, run, err)
	}
	defer logFile.Close()

	var out io.Writer = logFile
	if tee != nil {
		out = io.MultiWriter(logFile, tee)
	}

	k6Bin := services.From(ctx).K6Bin
	cmd := exec.Command(k6Bin, "run", "--no-color", "--summary-trend-stats", trendStats, abs(run.ScriptPath()))
	cmd.Dir = base
	cmd.Env = k6Env(run.Config.V, abs(run.SummaryPath()), secrets)
	cmd.Stdout, cmd.Stderr = out, out

	_ = os.Remove(abs(run.SummaryPath()))
	if err := cmd.Start(); err != nil {
		return fail(settle, run, fmt.Errorf("start k6 (%s): %w", k6Bin, err))
	}

	started := date.Now(ctx)
	if err := model.Update(settle, run, db.Values{
		"status":       models.RunRunning,
		"started_at":   started,
		"heartbeat_at": started,
	}); err != nil {
		_ = cmd.Process.Kill()
		return err
	}

	done := make(chan struct{})
	cancelled := make(chan bool, 1)
	go watch(ctx, run.ID, cmd, done, cancelled)

	waitErr := cmd.Wait()
	close(done)
	wasCancelled := <-cancelled

	exit := exitCode(waitErr)
	finished := date.Now(settle)
	values := db.Values{
		"exit_code":   exit,
		"finished_at": finished,
	}
	switch {
	case wasCancelled:
		values["status"] = models.RunCancelled
	case exit == 0:
		values["status"] = models.RunPassed
	case exit == k6ThresholdsBreached:
		values["status"] = models.RunBreached
	default:
		values["status"] = models.RunFailed
		values["error"] = fmt.Sprintf("k6 exited with %d — see the log", exit)
	}

	// Render whenever k6 wrote a summary, even for a breached or cancelled
	// run: that is exactly when you want to look at the numbers...
	if _, err := os.Stat(abs(run.SummaryPath())); err == nil {
		summary, err := k6report.Render(abs(run.SummaryPath()), abs(run.HTMLPath()), k6report.RunInfo{
			ID:        run.ID,
			Name:      run.Name,
			Target:    run.Config.V.BaseURL,
			Profile:   run.Config.V.Name,
			Suite:     run.Suite,
			K6Version: services.From(ctx).K6Version,
			StartedAt: started,
			Elapsed:   finished.Sub(started),
		})
		if err != nil {
			fmt.Fprintf(out, "\nLoadTest Studio: could not render the report: %v\n", err)
		} else {
			values["summary"] = db.JSON[k6report.Model]{V: *summary}
			values["report_path"] = run.HTMLPath()
		}
	}

	return model.Update(settle, run, values)
}

// LogTail returns up to the last n bytes of a run's k6 log.
func LogTail(ctx context.Context, run models.Run, n int64) string {
	f, err := os.Open(filepath.Join(config.From(ctx).App.BasePath, run.LogPath()))
	if err != nil {
		return ""
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return ""
	}
	offset := max(info.Size()-n, 0)
	b, err := io.ReadAll(io.NewSectionReader(f, offset, info.Size()-offset))
	if err != nil {
		return ""
	}
	s := string(b)
	if offset > 0 {
		if i := strings.IndexByte(s, '\n'); i >= 0 {
			s = s[i+1:]
		}
	}
	return s
}

// watch stops k6 when the run is cancelled from the UI or the job's context
// ends, and keeps the run's heartbeat fresh while k6 works.
func watch(ctx context.Context, runID int64, cmd *exec.Cmd, done <-chan struct{}, cancelled chan<- bool) {
	settle := context.WithoutCancel(ctx)
	tick := time.NewTicker(time.Second)
	defer tick.Stop()

	for i := 1; ; i++ {
		select {
		case <-done:
			cancelled <- false
			return
		case <-ctx.Done():
			stop(cmd, done)
			cancelled <- true
			return
		case <-tick.C:
		}

		requested, err := model.Query[models.Run]().WhereEq("id", runID).Value[bool](settle, "cancel_requested")
		if err == nil && requested {
			stop(cmd, done)
			cancelled <- true
			return
		}
		if i%5 == 0 {
			_, _ = model.Query[models.Run]().WhereEq("id", runID).Update(settle, db.Values{"heartbeat_at": date.Now(settle)})
		}
	}
}

// stop interrupts k6 like Ctrl+C, so it ends the test gracefully and still
// writes its summary (a partial report), and kills it if it hangs...
func stop(cmd *exec.Cmd, done <-chan struct{}) {
	if err := cmd.Process.Signal(os.Interrupt); err != nil {
		_ = cmd.Process.Kill()
	}
	select {
	case <-done:
	case <-time.After(gracefulStop):
		_ = cmd.Process.Kill()
		<-done
	}
}

// k6Env is deliberately minimal: the worker's own environment (APP_KEY,
// DATABASE_URL, ...) has no business in a load-test process.
func k6Env(cfg k6script.Config, summaryPath string, secrets vault.Secrets) []string {
	env := []string{
		"BASE_URL=" + strings.TrimRight(cfg.BaseURL, "/"),
		"REPORT_JSON=" + summaryPath,
		"NO_COLOR=1",
		"K6_NO_USAGE_REPORT=true",
	}
	for _, name := range []string{"PATH", "HOME", "TMPDIR", "SSL_CERT_FILE", "SSL_CERT_DIR", "HTTPS_PROXY", "HTTP_PROXY", "NO_PROXY"} {
		if v, ok := os.LookupEnv(name); ok {
			env = append(env, name+"="+v)
		}
	}
	for k, v := range secrets {
		env = append(env, k+"="+v)
	}
	return env
}

func missingSecrets(cfg k6script.Config, secrets vault.Secrets) []string {
	var missing []string
	for _, s := range RequiredSecrets(cfg) {
		if strings.TrimSpace(secrets[s.Env]) == "" {
			missing = append(missing, s.Label)
		}
	}
	return missing
}

func exitCode(err error) int64 {
	if err == nil {
		return 0
	}
	if ee, ok := errors.AsType[*exec.ExitError](err); ok {
		return int64(ee.ExitCode())
	}
	return -1
}

func fail(ctx context.Context, run *models.Run, cause error) error {
	err := model.Update(ctx, run, db.Values{
		"status":      models.RunFailed,
		"error":       cause.Error(),
		"finished_at": date.Now(ctx),
	})
	return errors.Join(cause, err)
}
