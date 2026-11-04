package admin

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

const adminFrontendVersion = "20261026.1"

func adminWebDir() string {
	for _, root := range []string{"web/admin", filepath.Join("..", "web", "admin"), filepath.Join("..", "..", "web", "admin")} {
		if info, err := os.Stat(root); err == nil && info.IsDir() {
			return root
		}
	}
	return "web/admin"
}

func securityHeaders(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-store, max-age=0")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self'; script-src 'self'; connect-src 'self'; img-src 'self' data:; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'")
	w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Content-Type-Options", "nosniff")
}

func (h *Handler) loginPage(w http.ResponseWriter, r *http.Request) { h.servePage(w, "login.html") }
func (h *Handler) dashboardPage(w http.ResponseWriter, r *http.Request) {
	h.servePage(w, "dashboard.html")
}

func (h *Handler) servePage(w http.ResponseWriter, name string) {
	securityHeaders(w)
	page, err := os.ReadFile(filepath.Join(adminWebDir(), "pages", name))
	if err != nil {
		http.Error(w, "page not found", http.StatusNotFound)
		return
	}
	content := strings.ReplaceAll(string(page), "ADMIN_FRONTEND_VERSION", adminFrontendVersion)
	content = strings.Replace(content, "</head>", `<link rel="icon" href="/admin-static/icons/habitreserve.svg" type="image/svg+xml"></head>`, 1)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(content))
}

func adminStaticServer() http.Handler {
	allowed := map[string]string{
		"css/admin.css":                  "css/admin.css",
		"css/alpine-admin.css":           "css/alpine-admin.css",
		"js/alpine-admin.js":             "js/alpine-admin.js",
		"js/dashboard.js":                "js/dashboard.js",
		"js/vendor/alpine-csp-3.17.4.js": "js/vendor/alpine-csp-3.17.4.js",
		"icons/habitreserve.svg":         "icons/habitreserve.svg",
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		securityHeaders(w)
		name := strings.TrimPrefix(r.PathValue("name"), "/")
		file, ok := allowed[name]
		if !ok {
			http.NotFound(w, r)
			return
		}
		http.ServeFile(w, r, filepath.Join(adminWebDir(), "static", file))
	})
}
