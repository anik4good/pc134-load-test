package web

import (
	"embed"
	"html/template"
	"io"
)

// Templates and static assets are embedded so the UI runs as a single binary.
//
//go:embed templates/*.html
var tmplFS embed.FS

//go:embed static/*
var staticFS embed.FS

// pages maps a page name to its parsed template (shared layout + page body).
var pages = map[string]*template.Template{}

// statusChip maps a run status to a chip CSS class for the templates.
func statusChip(s string) string {
	switch s {
	case "completed":
		return "ok"
	case "breached":
		return "warn"
	case "failed", "canceled", "interrupted":
		return "fail"
	default:
		return "run"
	}
}

var funcMap = template.FuncMap{"chip": statusChip}

func init() {
	layout, err := tmplFS.ReadFile("templates/layout.html")
	if err != nil {
		panic(err)
	}
	for _, name := range []string{"dashboard", "history", "new", "run", "catalog"} {
		body, err := tmplFS.ReadFile("templates/" + name + ".html")
		if err != nil {
			panic(err)
		}
		t := template.Must(template.New("layout").Funcs(funcMap).Parse(string(layout)))
		pages[name] = template.Must(t.Parse(string(body)))
	}
}

// render writes one page through the shared layout.
func render(w io.Writer, name string, data any) error {
	return pages[name].ExecuteTemplate(w, "layout", data)
}
