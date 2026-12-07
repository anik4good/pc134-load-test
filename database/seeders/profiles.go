package seeders

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
	"app/support/k6script"
)

type seedProfile struct {
	profile   models.Profile
	endpoints []models.Endpoint
}

// profiles seeds the example projects under test. Secrets (credentials,
// tokens, the chatbot's widget token) are never seeded: they are entered when
// a run starts. Existing profiles are left alone, so re-seeding keeps edits.
func profiles(ctx context.Context) error {
	for _, seed := range []seedProfile{selfProfile(), vuexyProfile(), chatbotProfile()} {
		exists, err := model.Query[models.Profile]().WhereEq("name", seed.profile.Name).Exists(ctx)
		if err != nil {
			return err
		}
		if exists {
			continue
		}

		p := seed.profile
		if p.Variables.V == nil {
			p.Variables = db.JSON[[]string]{V: []string{}}
		}
		if err := model.Create(ctx, &p); err != nil {
			return err
		}
		for _, ep := range seed.endpoints {
			ep.ProfileID = p.ID
			if ep.Expect == 0 {
				ep.Expect = 200
			}
			if ep.Weight == 0 {
				ep.Weight = 1
			}
			if err := model.Create(ctx, &ep); err != nil {
				return err
			}
		}
	}
	return nil
}

func selfProfile() seedProfile {
	return seedProfile{
		profile: models.Profile{
			Name:        "loadtest-studio",
			Description: "This app's own health route — a safe target to try the studio end to end.",
			BaseURL:     "http://localhost:8018",
			Auth:        db.JSON[k6script.Auth]{V: k6script.Auth{Mode: k6script.AuthNone}},
		},
		endpoints: []models.Endpoint{
			{Method: "GET", Path: "/up", Auth: "none", Group: "Public", Description: "health check"},
		},
	}
}

// vuexyProfile carries the stdlib studio's default catalog: the Vuexy Go
// starter's safe READ routes. Write routes are left out on purpose.
func vuexyProfile() seedProfile {
	api := func(path, desc string) models.Endpoint {
		return models.Endpoint{Method: "GET", Path: path, Auth: "inherit", Group: "API /api/v1", Description: desc}
	}
	web := func(path, group, desc string) models.Endpoint {
		return models.Endpoint{Method: "GET", Path: path, Auth: "inherit", Group: group, Description: desc}
	}
	return seedProfile{
		profile: models.Profile{
			Name:        "vuexy-go",
			Description: "Vuexy Go starter (go_html_version, :8017). API routes use the JWT from /api/v1/login; web pages need the session login (switch auth to session: login page /login, CSRF field _token, cookie vuexy_go_session). Login is throttled to 10 attempts / 5 min per email+IP.",
			BaseURL:     "http://127.0.0.1:8017",
			Auth: db.JSON[k6script.Auth]{V: k6script.Auth{
				Mode:          k6script.AuthLogin,
				LoginMethod:   "POST",
				LoginPath:     "/api/v1/login",
				LoginBody:     "email={{email}}&password={{password}}",
				LoginTokenKey: "access_token",
				LoginPrefix:   "Bearer ",
			}},
		},
		endpoints: []models.Endpoint{
			{Method: "GET", Path: "/up", Auth: "none", Group: "Public", Description: "health check"},
			api("/api/v1/profile", "signed-in user payload"),
			api("/api/v1/users", "user catalog (heaviest API read)"),
			api("/api/v1/user/1", "user detail"),
			api("/api/v1/roles", "role catalog"),
			api("/api/v1/permissions", "permission catalog"),
			web("/dashboard", "Web pages", "admin dashboard (full render)"),
			web("/users", "Web pages", "users page"),
			web("/roles", "Web pages", "roles page"),
			web("/permission", "Web pages", "permissions page"),
			web("/companies", "Web pages", "companies page"),
			web("/billing", "Web pages", "billing page"),
			web("/profile", "Web pages", "own profile page"),
			web("/user/get-list", "Web AJAX", "DataTables server-side list"),
			web("/role/get-list", "Web AJAX", "roles DataTables list"),
			web("/permission/get-list", "Web AJAX", "permissions DataTables list"),
			web("/company/get-list", "Web AJAX", "companies DataTables list"),
			web("/notifications/unread-count", "Web AJAX", "bell polling"),
			web("/notifications/recent", "Web AJAX", "bell dropdown"),
			web("/activity/list", "Web AJAX", "activity trail"),
			web("/server-status/log", "Web AJAX", "server status request feed"),
		},
	}
}

// chatbotProfile targets the pc131 SiteAgent stack on the homelab (FastAPI
// behind Nginx Proxy Manager). Paths verified against backend/main.py and the
// widget/auth routers.
func chatbotProfile() seedProfile {
	merchant := func(path, desc string) models.Endpoint {
		return models.Endpoint{Method: "GET", Path: path, Auth: "inherit", Group: "Merchant dashboard", Description: desc}
	}
	return seedProfile{
		profile: models.Profile{
			Name: "pc131-chatbot",
			Description: "pc131 SiteAgent chatbot on the Proxmox homelab (Docker LXC behind Nginx Proxy Manager). " +
				"Always test the local NPM hostname — never the public Cloudflare domain. " +
				"Widget chat is rate limited to 20 msgs/min per IP per agent (and calls the LLM), so a real capacity test " +
				"needs a dedicated test agent with a higher limit and a fake LLM; that lives in the pc131-chatbot repo. " +
				"widget_token and the merchant login are entered at run time.",
			BaseURL: "https://chatbot.local.root2tech.com",
			Auth: db.JSON[k6script.Auth]{V: k6script.Auth{
				Mode:          k6script.AuthLogin,
				LoginMethod:   "POST",
				LoginPath:     "/api/auth/login",
				LoginBody:     `{"email": "{{email}}", "password": "{{password}}"}`,
				LoginTokenKey: "access_token",
				LoginPrefix:   "Bearer ",
			}},
			Variables: db.JSON[[]string]{V: []string{"widget_token"}},
		},
		endpoints: []models.Endpoint{
			{Method: "GET", Path: "/healthz", Auth: "none", Group: "Public", Description: "API health"},
			{Method: "GET", Path: "/api/widget/{{widget_token}}/config", Auth: "none", Group: "Widget", Description: "widget bootstrap (token lookup + agent settings)"},
			{
				Method: "POST", Path: "/api/widget/{{widget_token}}/chat", Auth: "none", Group: "Widget",
				Body:        `{"message": "Load test message {{iter}}", "visitor_id": "lt-{{vu}}"}`,
				Description: "widget chat (SSE, hits the LLM; 20 msgs/min per IP per agent)",
			},
			merchant("/api/auth/me", "signed-in merchant"),
			merchant("/api/companies/me", "own tenant"),
			merchant("/api/company/overview", "dashboard overview"),
			merchant("/api/analytics/summary", "analytics summary"),
			merchant("/api/agents", "agent list"),
			merchant("/api/conversations", "inbox list"),
			merchant("/api/leads", "leads list"),
			merchant("/api/notifications", "notification feed"),
			merchant("/api/kb", "knowledge base items"),
		},
	}
}
