package services

import (
	"context"
	"os/exec"
	"strings"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"

	"app/support/vault"
)

type Services struct {
	// K6Bin is the k6 executable the RunLoadTest job starts.
	K6Bin string

	// K6Version is the installed k6's version line ("" when k6 is missing).
	K6Version string

	// Vault keeps run secrets in this process's memory until the job takes them.
	Vault *vault.Vault
}

func New(env *config.Env, app *laravel.App) Services {
	k6Bin := env.String("K6_BIN", "k6")

	return Services{
		K6Bin:     k6Bin,
		K6Version: k6Version(k6Bin),
		Vault:     vault.New(30 * time.Minute),
	}
}

func From(ctx context.Context) *Services {
	return laravel.ServicesOf[*Services](ctx)
}

func k6Version(bin string) string {
	out, err := exec.Command(bin, "version").Output()
	if err != nil {
		return ""
	}
	line, _, _ := strings.Cut(string(out), "\n")
	return strings.TrimSpace(line)
}
