package runartifacts

import (
	"net/http"

	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/models"
)

// Show serves one of a run's files: the HTML report, the raw k6 summary, the
// generated script, or the full k6 log.
func Show(r *web.Request) *web.Response {
	run, err := model.FromRoute[models.Run](r, "run")
	if err != nil {
		return web.Fail(err)
	}

	switch r.PathValue("artifact") {
	case "report":
		return web.File(run.HTMLPath()).WithHeader("Content-Type", "text/html; charset=utf-8")
	case "summary":
		return web.File(run.SummaryPath()).WithHeader("Content-Type", "application/json")
	case "script":
		return web.File(run.ScriptPath()).WithHeader("Content-Type", "text/plain; charset=utf-8")
	case "log":
		return web.File(run.LogPath()).WithHeader("Content-Type", "text/plain; charset=utf-8")
	}

	return web.Abort(http.StatusNotFound)
}
