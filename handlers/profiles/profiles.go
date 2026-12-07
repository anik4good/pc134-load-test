package profiles

import (
	"fmt"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
	"app/support/k6script"
)

type ProfileForm struct {
	Name        string        `json:"name"`
	Description string        `json:"description"`
	BaseURL     string        `json:"base_url"`
	Auth        k6script.Auth `json:"auth"`
	Variables   []string      `json:"variables"`
}

func (f *ProfileForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(60), rule.Regex(`^[a-z0-9][a-z0-9._-]*$`)),
		rule.Field(&f.Description, rule.Max(5000)),
		rule.Field(&f.BaseURL, rule.Required, rule.URL, rule.Max(500)),
		rule.Field(&f.Auth.Mode, rule.Required, rule.In(k6script.AuthNone, k6script.AuthToken, k6script.AuthLogin, k6script.AuthSession)),
		rule.Field(&f.Auth.LoginPath, rule.When(f.Auth.Mode == k6script.AuthLogin, rule.Required, rule.StartsWith("/"))),
		rule.Field(&f.Auth.LoginTokenKey, rule.When(f.Auth.Mode == k6script.AuthLogin, rule.Required)),
		rule.Field(&f.Auth.SessionLoginPath, rule.When(f.Auth.Mode == k6script.AuthSession, rule.Required, rule.StartsWith("/"))),
		rule.Field(&f.Auth.SessionCookie, rule.When(f.Auth.Mode == k6script.AuthSession, rule.Required)),
		rule.Field(&f.Variables, rule.Max(20), rule.Each(rule.Distinct)),
	)
}

func Index(r *web.Request) *web.Response {
	profiles, err := model.Query[models.Profile]().WithCount("endpoints").OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	files, err := actions.ImportFiles(r)
	if err != nil {
		return web.Fail(err)
	}
	savedSecrets := map[int64][]string{}
	for _, p := range profiles {
		savedSecrets[p.ID] = p.SavedSecretEnvs()
	}

	return inertia.Render("Profiles/Index", inertia.Props{
		"profiles":     profiles,
		"importFiles":  files,
		"savedSecrets": savedSecrets,
	})
}

func Create(r *web.Request) *web.Response {
	return inertia.Render("Profiles/Edit", inertia.Props{"profile": nil})
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[ProfileForm]()
	if err != nil {
		return web.Fail(err)
	}
	if res := invalidVariable(form.Variables); res != nil {
		return res
	}

	profile := models.Profile{
		Name:        form.Name,
		Description: form.Description,
		BaseURL:     strings.TrimRight(form.BaseURL, "/"),
		Auth:        db.JSON[k6script.Auth]{V: form.Auth},
		Variables:   db.JSON[[]string]{V: nonNil(form.Variables)},
	}
	err = model.Create(r, &profile)
	if db.IsUniqueViolation(err) {
		return web.Invalid("name", "A profile with this name already exists.")
	}
	if err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", "Profile created — now add its endpoints.")
	return web.Redirect(fmt.Sprintf("/profiles/%d/edit", profile.ID))
}

func Edit(r *web.Request) *web.Response {
	profile, err := model.FromRoute[models.Profile](r, "profile")
	if err != nil {
		return web.Fail(err)
	}

	endpoints, err := model.Query[models.Endpoint]().WhereEq("profile_id", profile.ID).OrderBy("group_name").OrderBy("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	profile.Endpoints = endpoints

	return inertia.Render("Profiles/Edit", inertia.Props{"profile": profile})
}

func Update(r *web.Request) *web.Response {
	profile, err := model.FromRoute[models.Profile](r, "profile")
	if err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[ProfileForm]()
	if err != nil {
		return web.Fail(err)
	}
	if res := invalidVariable(form.Variables); res != nil {
		return res
	}

	err = model.Update(r, &profile, db.Values{
		"name":        form.Name,
		"description": form.Description,
		"base_url":    strings.TrimRight(form.BaseURL, "/"),
		"auth":        db.JSON[k6script.Auth]{V: form.Auth},
		"variables":   db.JSON[[]string]{V: nonNil(form.Variables)},
	})
	if db.IsUniqueViolation(err) {
		return web.Invalid("name", "A profile with this name already exists.")
	}
	if err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", "Profile saved.")
	return web.Redirect(fmt.Sprintf("/profiles/%d/edit", profile.ID))
}

func Destroy(r *web.Request) *web.Response {
	profile, err := model.FromRoute[models.Profile](r, "profile")
	if err != nil {
		return web.Fail(err)
	}

	if err := model.Delete(r, &profile); err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", "Profile "+profile.Name+" deleted (its past runs are kept).")
	return web.Redirect("/profiles")
}

func invalidVariable(vars []string) *web.Response {
	for i, v := range vars {
		if err := k6script.ValidateVariable(v); err != nil {
			return web.Invalid(fmt.Sprintf("variables.%d", i), err.Error())
		}
	}
	return nil
}

func nonNil(v []string) []string {
	if v == nil {
		return []string{}
	}
	return v
}
