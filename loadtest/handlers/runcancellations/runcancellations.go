package runcancellations

import (
	"fmt"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

func Store(r *web.Request) *web.Response {
	run, err := model.FromRoute[models.Run](r, "run")
	if err != nil {
		return web.Fail(err)
	}

	if err := actions.RequestCancel(r, &run); err != nil {
		inertia.Flash(r, "error", err.Error())
	} else {
		inertia.Flash(r, "toast", "Cancelling — k6 will be stopped within a second.")
	}

	return web.Redirect(fmt.Sprintf("/runs/%d", run.ID))
}
