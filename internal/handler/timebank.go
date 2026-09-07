package handler

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

const frontendVersion = "20260907.2"

// getStaticDir resolves the path to the html/TimeBank directory.
func getStaticDir() string {
	candidates := []string{
		filepath.Join("html", "TimeBank"),
		filepath.Join("..", "html", "TimeBank"),
		filepath.Join("..", "..", "html", "TimeBank"),
	}
	for _, dir := range candidates {
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			return dir
		}
	}
	return filepath.Join("html", "TimeBank")
}

// Charts serves the charts.html page.
func Charts(w http.ResponseWriter, r *http.Request) {
	servePage(w, r, "charts.html", "charts")
}

func LoginPage(w http.ResponseWriter, r *http.Request) {
	servePage(w, r, "login.html", "")
}

func RegisterPage(w http.ResponseWriter, r *http.Request) {
	servePage(w, r, "register.html", "")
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

func servePage(w http.ResponseWriter, r *http.Request, name, active string) {
	w.Header().Set("Cache-Control", "no-store, max-age=0")
	page, err := os.ReadFile(filepath.Join(getStaticDir(), name))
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
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(content))
}

func appNavigation(active string) string {
	link := func(key, href, label string) string {
		if key == active {
			return fmt.Sprintf(`<a class="sidebar-link active" href="%s" aria-current="page">%s</a>`, href, label)
		}
		return fmt.Sprintf(`<a class="sidebar-link" href="%s">%s</a>`, href, label)
	}
	return `<aside class="app-sidebar" aria-label="Primary navigation">` +
		`<a class="sidebar-brand" href="/">Time Bank</a><nav class="sidebar-nav">` +
		link("home", "/", "Home") +
		link("charts", "/charts?v="+frontendVersion, "Charts") +
		link("friends", "/friends?v="+frontendVersion, "Friends") +
		`</nav></aside>`
}

// TimeBankServer returns an http.Handler that serves the TimeBank static files.
func TimeBankServer() http.Handler {
	files := http.FileServer(http.Dir(getStaticDir()))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			servePage(w, r, "index.html", "home")
			return
		}
		if filepath.Ext(r.URL.Path) == ".html" {
			pages := map[string][2]string{
				"index.html": {"index.html", "home"}, "charts.html": {"charts.html", "charts"},
				"friends.html": {"friends.html", "friends"}, "profile.html": {"profile.html", ""},
				"settings.html": {"settings.html", ""}, "login.html": {"login.html", ""},
				"register.html": {"register.html", ""},
			}
			if page, ok := pages[filepath.Base(r.URL.Path)]; ok {
				servePage(w, r, page[0], page[1])
				return
			}
		}
		w.Header().Set("Cache-Control", "no-cache")
		files.ServeHTTP(w, r)
	})
}
