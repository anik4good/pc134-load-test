package vaultsecrets

import (
	"net/http"
	"net/netip"

	"go.laravel.com/web"

	"app/services"
)

// Show hands a run's secrets to the queue worker exactly once. Only loopback
// callers are served: the key is single-use and the secrets never leave the
// machine.
func Show(r *web.Request) *web.Response {
	ip, err := netip.ParseAddr(r.IP())
	if err != nil || !ip.IsLoopback() {
		return web.Abort(http.StatusNotFound)
	}

	secrets, ok := services.From(r).Vault.Take(r.PathValue("key"))
	if !ok {
		return web.Abort(http.StatusNotFound)
	}

	return web.JSON(secrets).WithHeader("Cache-Control", "no-store")
}
