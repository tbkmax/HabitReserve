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
	http.ServeFile(w, r, filepath.Join(getStaticDir(), "charts.html"))
}

func LoginPage(w http.ResponseWriter, r *http.Request) {
	http.ServeFile(w, r, filepath.Join(getStaticDir(), "login.html"))
}

func RegisterPage(w http.ResponseWriter, r *http.Request) {
	http.ServeFile(w, r, filepath.Join(getStaticDir(), "register.html"))
}

func ProfilePage(w http.ResponseWriter, r *http.Request) {
	http.ServeFile(w, r, filepath.Join(getStaticDir(), "profile.html"))
}

func SettingsPage(w http.ResponseWriter, r *http.Request) {
	http.ServeFile(w, r, filepath.Join(getStaticDir(), "settings.html"))
}

func FriendsPage(w http.ResponseWriter, r *http.Request) {
	http.ServeFile(w, r, filepath.Join(getStaticDir(), "friends.html"))
}

// TimeBankServer returns an http.Handler that serves the TimeBank static files.
func TimeBankServer() http.Handler {
	return http.FileServer(http.Dir(getStaticDir()))
}
