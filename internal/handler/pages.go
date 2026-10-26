package handler

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	frontendVersion = "20261026.1"
	pageIconLinks   = `<link rel="icon" href="/static/icons/habitreserve.svg" type="image/svg+xml"><link rel="apple-touch-icon" href="/static/icons/habitreserve-192.png"><link rel="manifest" href="/static/icons/site.webmanifest">`
)

// getWebDir resolves the frontend root in development, tests, and the container.
func getWebDir() string {
	candidates := []string{
		"web",
		filepath.Join("..", "web"),
		filepath.Join("..", "..", "web"),
	}
	for _, dir := range candidates {
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			return dir
		}
	}
	return "web"
}

// Charts serves the charts.html page.
func Charts(w http.ResponseWriter, r *http.Request) {
	servePage(w, r, "charts.html", "charts")
}

func DownloadPage(w http.ResponseWriter, r *http.Request) {
	servePage(w, r, "download.html", "download")
}

func LoginPage(w http.ResponseWriter, r *http.Request) {
	servePage(w, r, "login.html", "")
}

func ForgotPasswordPage(w http.ResponseWriter, r *http.Request) {
	servePage(w, r, "forgot-password.html", "")
}

func RegisterPage(w http.ResponseWriter, r *http.Request) {
	servePage(w, r, "register.html", "")
}

func servePageWithReplacements(w http.ResponseWriter, r *http.Request, name, active string, replacements map[string]string) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Cache-Control", "no-store, max-age=0")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline' https://fonts.googleapis.com; font-src 'self' https://fonts.gstatic.com; connect-src 'self'; img-src 'self' data:; object-src 'none'; base-uri 'self'; frame-ancestors 'none'; form-action 'self'")
	w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
	w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	page, err := os.ReadFile(filepath.Join(getWebDir(), "pages", name))
	if err != nil {
		http.Error(w, "page not found", http.StatusNotFound)
		return
	}
	content := strings.Replace(string(page), "<!-- APP_NAVIGATION -->", appNavigation(active), 1)
	for key, value := range replacements {
		content = strings.ReplaceAll(content, key, value)
	}
	content = withPageIcons(content)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(content))
}

func ProfilePage(w http.ResponseWriter, r *http.Request) {
	servePage(w, r, "profile.html", "")
}

func SettingsPage(w http.ResponseWriter, r *http.Request) {
	servePage(w, r, "settings.html", "")
}

func FriendsPage(w http.ResponseWriter, r *http.Request) {
	servePage(w, r, "friends.html", "friends")
}

func AnnouncementsPage(w http.ResponseWriter, r *http.Request) {
	servePage(w, r, "announcements.html", "updates")
}

func LeaderboardPage(w http.ResponseWriter, r *http.Request) {
	servePage(w, r, "leaderboard.html", "leaderboard")
}

func servePage(w http.ResponseWriter, r *http.Request, name, active string) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Cache-Control", "no-store, max-age=0")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline' https://fonts.googleapis.com; font-src 'self' https://fonts.gstatic.com; connect-src 'self'; img-src 'self' data:; object-src 'none'; base-uri 'self'; frame-ancestors 'none'; form-action 'self'")
	w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
	w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	page, err := os.ReadFile(filepath.Join(getWebDir(), "pages", name))
	if err != nil {
		http.Error(w, "page not found", http.StatusNotFound)
		return
	}
	pageText := string(page)
	if strings.Contains(pageText, "app-with-sidebar") && !strings.Contains(pageText, "<!-- APP_NAVIGATION -->") {
		http.Error(w, "application navigation is not configured", http.StatusInternalServerError)
		return
	}
	content := strings.Replace(pageText, "<!-- APP_NAVIGATION -->", appNavigation(active), 1)
	content = withPageIcons(content)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(content))
}

func withPageIcons(content string) string {
	return strings.Replace(content, "</head>", pageIconLinks+"</head>", 1)
}

func writeRateLimitPage(w http.ResponseWriter, r *http.Request, retryAfter time.Duration) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' https://fonts.googleapis.com; font-src 'self' https://fonts.gstatic.com; img-src 'self' data:; object-src 'none'; base-uri 'self'; frame-ancestors 'none'; form-action 'self'")
	w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	page, err := os.ReadFile(filepath.Join(getWebDir(), "pages", "rate-limited.html"))
	if err != nil {
		http.Error(w, "too many requests; try again later", http.StatusTooManyRequests)
		return
	}
	content := strings.ReplaceAll(string(page), "RETRY_SECONDS", strconv.Itoa(retryAfterSeconds(retryAfter)))
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusTooManyRequests)
	if r.Method != http.MethodHead {
		_, _ = w.Write([]byte(content))
	}
}

func appNavigation(active string) string {
	link := func(key, href, label string) string {
		if key == active {
			return fmt.Sprintf(`<a class="sidebar-link active" data-nav-key="%s" href="%s" aria-current="page">%s</a>`, key, href, label)
		}
		return fmt.Sprintf(`<a class="sidebar-link" data-nav-key="%s" href="%s">%s</a>`, key, href, label)
	}
	return `<aside class="app-sidebar" aria-label="Primary navigation">` +
		`<a class="sidebar-brand" href="/">HabitReserve</a><nav class="sidebar-nav">` +
		link("home", "/", "Home") +
		link("charts", "/charts?v="+frontendVersion, "Charts") +
		link("friends", "/friends?v="+frontendVersion, `Friends<span class="sidebar-notification-mark" data-unread-count hidden aria-hidden="true"></span>`) +
		link("updates", "/updates?v="+frontendVersion, `Updates<span class="sidebar-notification-mark" data-announcement-unread-count hidden aria-hidden="true"></span>`) +
		link("leaderboard", "/leaderboard?v="+frontendVersion, "Leaderboard") +
		link("download", "/download?v="+frontendVersion, "Download") +
		`</nav></aside>`
}

// TimeBankServer serves the home page and the explicitly public /static tree.
// Source pages and design documentation are never exposed as static files.
func TimeBankServer() http.Handler {
	staticFiles := http.StripPrefix("/static/", http.FileServer(http.Dir(filepath.Join(getWebDir(), "static"))))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			servePage(w, r, "index.html", "home")
			return
		}
		if filepath.Ext(r.URL.Path) == ".html" {
			pages := map[string][2]string{
				"index.html": {"index.html", "home"}, "charts.html": {"charts.html", "charts"},
				"friends.html": {"friends.html", "friends"}, "announcements.html": {"announcements.html", "updates"}, "profile.html": {"profile.html", ""},
				"leaderboard.html": {"leaderboard.html", "leaderboard"},
				"download.html":    {"download.html", "download"},
				"settings.html":    {"settings.html", ""}, "login.html": {"login.html", ""},
				"register.html": {"register.html", ""}, "forgot-password.html": {"forgot-password.html", ""},
			}
			base := filepath.Base(r.URL.Path)
			if page, ok := pages[base]; ok && r.URL.Path == "/"+base {
				servePage(w, r, page[0], page[1])
				return
			}
		}
		if strings.HasPrefix(r.URL.Path, "/static/") {
			w.Header().Set("Cache-Control", "no-cache")
			w.Header().Set("X-Content-Type-Options", "nosniff")
			staticFiles.ServeHTTP(w, r)
			return
		}
		http.NotFound(w, r)
	})
}
