package endpoints

import (
	"fmt"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/models"
)

type EndpointForm struct {
	Method      string `json:"method" transform:"uppercase"`
	Path        string `json:"path"`
	Body        string `json:"body"`
	Auth        string `json:"auth"`
	Expect      int64  `json:"expect"`
	Weight      int64  `json:"weight"`
	Group       string `json:"group"`
	Description string `json:"description"`
}

func (f *EndpointForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Method, rule.Required, rule.In("GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS")),
		rule.Field(&f.Path, rule.Required, rule.StartsWith("/"), rule.Max(1000)),
		rule.Field(&f.Body, rule.Max(100_000)),
		rule.Field(&f.Auth, rule.Required, rule.In("inherit", "none")),
		rule.Field(&f.Expect, rule.Required, rule.Between(100, 599)),
		rule.Field(&f.Weight, rule.Required, rule.Between(1, 50)),
		rule.Field(&f.Group, rule.Max(100)),
		rule.Field(&f.Description, rule.Max(255)),
	)
}

func (f EndpointForm) values() db.Values {
	return db.Values{
		"method":      strings.ToUpper(f.Method),
		"path":        strings.TrimSpace(f.Path),
		"body":        f.Body,
		"auth":        f.Auth,
		"expect":      f.Expect,
		"weight":      f.Weight,
		"group_name":  strings.TrimSpace(f.Group),
		"description": strings.TrimSpace(f.Description),
	}
}

func Store(r *web.Request) *web.Response {
	profile, err := model.FromRoute[models.Profile](r, "profile")
	if err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[EndpointForm]()
	if err != nil {
		return web.Fail(err)
	}

	endpoint := models.Endpoint{
		ProfileID:   profile.ID,
		Method:      strings.ToUpper(form.Method),
		Path:        strings.TrimSpace(form.Path),
		Body:        form.Body,
		Auth:        form.Auth,
		Expect:      form.Expect,
		Weight:      form.Weight,
		Group:       strings.TrimSpace(form.Group),
		Description: strings.TrimSpace(form.Description),
	}
	if err := model.Create(r, &endpoint); err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", "Endpoint added.")
	return web.Redirect(fmt.Sprintf("/profiles/%d/edit", profile.ID))
}

func Update(r *web.Request) *web.Response {
	endpoint, err := model.FromRoute[models.Endpoint](r, "endpoint")
	if err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[EndpointForm]()
	if err != nil {
		return web.Fail(err)
	}

	if err := model.Update(r, &endpoint, form.values()); err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", "Endpoint saved.")
	return web.Redirect(fmt.Sprintf("/profiles/%d/edit", endpoint.ProfileID))
}

func Destroy(r *web.Request) *web.Response {
	endpoint, err := model.FromRoute[models.Endpoint](r, "endpoint")
	if err != nil {
		return web.Fail(err)
	}

	if err := model.Delete(r, &endpoint); err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", "Endpoint removed.")
	return web.Redirect(fmt.Sprintf("/profiles/%d/edit", endpoint.ProfileID))
}
