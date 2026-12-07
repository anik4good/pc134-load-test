package commands

import (
	"context"
	"flag"
	"fmt"

	"go.laravel.com/console"

	"app/actions"
)

// LoadtestImport imports profile files from profiles/ (all of them, or one
// with --file), including their saved secrets.
type LoadtestImport struct {
	file string
}

func (*LoadtestImport) Name() string { return "loadtest:import" }
func (*LoadtestImport) Description() string {
	return "Import profiles (with saved secrets) from profiles/*.json"
}

func (l *LoadtestImport) Flags(flags *flag.FlagSet) {
	flags.StringVar(&l.file, "file", "", "Only this `file` in profiles/ (e.g. pc131-chatbot.json)")
}

func (l *LoadtestImport) Run(ctx context.Context, c *console.Console) error {
	files := []string{l.file}
	if l.file == "" {
		var err error
		if files, err = actions.ImportFiles(ctx); err != nil {
			return err
		}
		if len(files) == 0 {
			return fmt.Errorf("no profile files in %s (copy a *.example.json and fill in its secrets)", actions.ImportDir(ctx))
		}
	}
	for _, f := range files {
		p, err := actions.ImportProfileFile(ctx, f)
		if err != nil {
			return err
		}
		c.Successf("Imported %s from %s (%d secrets saved).", p.Name, f, len(p.SavedSecretEnvs()))
	}
	return nil
}
