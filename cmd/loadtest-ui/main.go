// loadtest-ui: a small local web app that wraps the k6 CLI — pick endpoints,
// run load tests, and get a saved HTML report per run. k6 does all the actual
// load generation; this is only the cockpit.
//
// Flags: -addr (default 127.0.0.1:8018), -k6 (path to the k6 binary,
// default: $K6_BIN or "k6" from PATH).
package main

import (
	"flag"
	"log"
	"net/http"
	"os"
	"path/filepath"

	"loadtest-studio/internal/catalog"
	"loadtest-studio/internal/report"
	"loadtest-studio/internal/runner"
	"loadtest-studio/internal/store"
	"loadtest-studio/internal/web"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8018", "listen address (local-only by design)")
	k6Bin := flag.String("k6", envOr("K6_BIN", "k6"), "k6 binary")
	flag.Parse()

	root, err := os.Getwd()
	if err != nil {
		log.Fatalf("workdir: %v", err)
	}
	for _, dir := range []string{"data", "logs", "reports", "scripts"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o755); err != nil {
			log.Fatalf("mkdir %s: %v", dir, err)
		}
	}

	st, err := store.Open(filepath.Join(root, "data"))
	if err != nil {
		log.Fatalf("store: %v", err)
	}
	cat, err := catalog.Open(filepath.Join(root, "data"))
	if err != nil {
		log.Fatalf("catalog: %v", err)
	}

	k6Version := runner.New(root, *k6Bin, st, nil).K6Version()
	r := runner.New(root, *k6Bin, st, func(summaryPath string, run *store.Run) error {
		return report.Render(summaryPath, run.ReportPath, run, k6Version)
	})

	h := web.New(web.Deps{
		Store:     st,
		Catalog:   cat,
		Runner:    r,
		K6Version: k6Version,
	})

	log.Printf("LoadTest Studio on http://%s (k6: %q %q, root: %s)", *addr, *k6Bin, k6Version, root)
	log.Fatal(http.ListenAndServe(*addr, h))
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
