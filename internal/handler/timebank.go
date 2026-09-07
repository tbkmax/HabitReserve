package handler

import (
	"net/http"
	"os"
	"path/filepath"
)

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
	servePage(w, r, "charts.html")
}

func LoginPage(w http.ResponseWriter, r *http.Request) {
	servePage(w, r, "login.html")
}

func RegisterPage(w http.ResponseWriter, r *http.Request) {
	servePage(w, r, "register.html")
}

func ProfilePage(w http.ResponseWriter, r *http.Request) {
	servePage(w, r, "profile.html")
}

func SettingsPage(w http.ResponseWriter, r *http.Request) {
	servePage(w, r, "settings.html")
}

func FriendsPage(w http.ResponseWriter, r *http.Request) {
	servePage(w, r, "friends.html")
}

func servePage(w http.ResponseWriter, r *http.Request, name string) {
	w.Header().Set("Cache-Control", "no-store, max-age=0")
	http.ServeFile(w, r, filepath.Join(getStaticDir(), name))
}

// TimeBankServer returns an http.Handler that serves the TimeBank static files.
func TimeBankServer() http.Handler {
	files := http.FileServer(http.Dir(getStaticDir()))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" || filepath.Ext(r.URL.Path) == ".html" {
			w.Header().Set("Cache-Control", "no-store, max-age=0")
		}
		files.ServeHTTP(w, r)
	})
}
