package dashboard

import (
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

func Show(r *web.Request) *web.Response {
	active, err := actions.ActiveRun(r)
	if err != nil {
		return web.Fail(err)
	}

	runs, err := model.Query[models.Run]().Latest("id").Limit(10).Get(r)
	if err != nil {
		return web.Fail(err)
	}

	profiles, err := model.Query[models.Profile]().WithCount("endpoints").OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Dashboard", inertia.Props{
		"activeRun": active,
		"runs":      runs,
		"profiles":  profiles,
		"suites":    actions.Suites,
	})
}
