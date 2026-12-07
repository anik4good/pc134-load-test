package profileimports

import (
	"fmt"

	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
)

type ImportForm struct {
	File string `json:"file"`
}

func (f *ImportForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.File, rule.Required, rule.Max(200)))
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[ImportForm]()
	if err != nil {
		return web.Fail(err)
	}

	profile, err := actions.ImportProfileFile(r, form.File)
	if err != nil {
		return web.Invalid("file", err.Error())
	}

	inertia.Flash(r, "toast", fmt.Sprintf("Imported %s — %d secrets saved.", profile.Name, len(profile.SavedSecretEnvs())))
	return web.Redirect("/profiles")
}
