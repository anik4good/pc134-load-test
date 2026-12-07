package jobs

import (
	"context"
	"fmt"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/httpclient"
	"go.laravel.com/model"
	"go.laravel.com/queue"

	"app/actions"
	"app/models"
	"app/services"
	"app/support/vault"
)

// RunLoadTest runs one k6 test. It carries only the run's ID and the one-time
// key of its secrets in the web process's in-memory vault, so no password or
// token ever lands in the jobs table.
type RunLoadTest struct {
	RunID      int64  `json:"run_id"`
	SecretsKey string `json:"secrets_key"`
}

func (RunLoadTest) JobOptions() queue.Options {
	return queue.Options{Tries: 1, Timeout: 12 * time.Hour}
}

func (j RunLoadTest) Handle(ctx context.Context) error {
	run, err := model.Find[models.Run](ctx, j.RunID)
	if db.IsNotFound(err) {
		return queue.Delete()
	}
	if err != nil {
		return err
	}
	if run.Status != models.RunQueued {
		return nil
	}

	secrets, err := takeSecrets(ctx, j.SecretsKey)
	if err != nil {
		secrets = vault.Secrets{}
		if _, uerr := model.Query[models.Run]().WhereEq("id", run.ID).Update(ctx, db.Values{"error": err.Error()}); uerr != nil {
			return uerr
		}
	}

	return actions.ExecuteRun(ctx, &run, secrets, nil)
}

// takeSecrets reads the run's secrets from this process's vault (the sync
// queue, tests) or, from a separate worker process, from the web server's
// loopback-only vault endpoint.
func takeSecrets(ctx context.Context, key string) (vault.Secrets, error) {
	if key == "" {
		return vault.Secrets{}, nil
	}
	if s, ok := services.From(ctx).Vault.Take(key); ok {
		return s, nil
	}

	res, err := httpclient.Get(ctx, config.From(ctx).App.URL+"/internal/vault/"+key)
	if err != nil {
		return nil, fmt.Errorf("fetch run secrets from the web server: %w", err)
	}
	if !res.Successful() {
		return nil, fmt.Errorf("run secrets expired or were already used (HTTP %d) — start the run again", res.Status)
	}
	s, err := res.JSON[vault.Secrets]()
	if err != nil {
		return nil, fmt.Errorf("decode run secrets: %w", err)
	}
	return s, nil
}
