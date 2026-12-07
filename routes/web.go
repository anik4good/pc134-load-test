package routes

import (
	"net/http"

	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/handlers/dashboard"
	"app/handlers/endpoints"
	"app/handlers/profileimports"
	"app/handlers/profiles"
	"app/handlers/runartifacts"
	"app/handlers/runcancellations"
	"app/handlers/runs"
	"app/handlers/vaultsecrets"
)

func Web(route *routing.Router, cfg *config.Config) {
	route.Get("/", dashboard.Show).Name("dashboard")

	route.Get("/runs", runs.Index).Name("runs.index")
	route.Get("/runs/create", runs.Create).Name("runs.create")
	route.Post("/runs", runs.Store).Name("runs.store")
	route.Get("/runs/{run}", runs.Show).Name("runs.show")
	route.Post("/runs/{run}/cancellation", runcancellations.Store).Name("runs.cancel")
	route.Get("/runs/{run}/artifacts/{artifact}", runartifacts.Show).Name("runs.artifacts")

	route.Get("/profiles", profiles.Index).Name("profiles.index")
	route.Get("/profiles/create", profiles.Create).Name("profiles.create")
	route.Post("/profiles", profiles.Store).Name("profiles.store")
	route.Get("/profiles/{profile}/edit", profiles.Edit).Name("profiles.edit")
	route.Put("/profiles/{profile}", profiles.Update).Name("profiles.update")
	route.Delete("/profiles/{profile}", profiles.Destroy).Name("profiles.destroy")
	route.Post("/profile-imports", profileimports.Store).Name("profile-imports.store")

	route.Post("/profiles/{profile}/endpoints", endpoints.Store).Name("endpoints.store")
	route.Put("/endpoints/{endpoint}", endpoints.Update).Name("endpoints.update")
	route.Delete("/endpoints/{endpoint}", endpoints.Destroy).Name("endpoints.destroy")

	route.Get("/internal/vault/{key}", vaultsecrets.Show)

	route.Fallback(func(*web.Request) *web.Response {
		return web.Abort(http.StatusNotFound)
	})
}
