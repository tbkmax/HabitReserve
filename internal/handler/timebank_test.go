package handler_test

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"app/internal/handler"
)

func TestRootServesIndex(t *testing.T) {
	mux := handler.NewMux()

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rr := httptest.NewRecorder()

	mux.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("got status %d, want %d", rr.Code, http.StatusOK)
	}
	for _, fragment := range [][]byte{[]byte("HabitReserve"), []byte(`/static/icons/habitreserve.svg`)} {
		if !bytes.Contains(rr.Body.Bytes(), fragment) {
			t.Fatalf("home page is missing HabitReserve brand fragment %q", fragment)
		}
	}
}

func TestHelloRouteWasRemoved(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/hello", nil)
	response := httptest.NewRecorder()
	handler.NewMux().ServeHTTP(response, req)
	if response.Code != http.StatusNotFound {
		t.Fatalf("/hello returned %d, want 404", response.Code)
	}
}

func TestChartsPage(t *testing.T) {
	mux := handler.NewMux()

	req := httptest.NewRequest(http.MethodGet, "/charts.html", nil)
	rr := httptest.NewRecorder()

	mux.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("got status %d, want %d", rr.Code, http.StatusOK)
	}
}

func TestCleanChartsRoute(t *testing.T) {
	mux := handler.NewMux()

	req := httptest.NewRequest(http.MethodGet, "/charts", nil)
	rr := httptest.NewRecorder()

	mux.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("got status %d, want %d", rr.Code, http.StatusOK)
	}
	if !bytes.Contains(rr.Body.Bytes(), []byte(`href="/friends?v=`)) {
		t.Fatalf("charts page does not contain Friends navigation")
	}
	if rr.Header().Get("Cache-Control") != "no-store, max-age=0" {
		t.Fatalf("Cache-Control = %q, want no-store", rr.Header().Get("Cache-Control"))
	}
}

func TestAccountPages(t *testing.T) {
	mux := handler.NewMux()
	for _, path := range []string{"/login", "/register", "/me", "/profile/123", "/settings", "/friends", "/updates", "/leaderboard", "/download"} {
		t.Run(path, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, path, nil)
			rr := httptest.NewRecorder()
			mux.ServeHTTP(rr, req)
			if rr.Code != http.StatusOK {
				t.Fatalf("%s returned status %d, want 200", path, rr.Code)
			}
		})
	}
}

func TestApplicationPagesShareNavigation(t *testing.T) {
	mux := handler.NewMux()
	for _, path := range []string{"/", "/charts", "/friends", "/updates", "/leaderboard", "/download", "/me", "/settings"} {
		t.Run(path, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, path, nil)
			rr := httptest.NewRecorder()
			mux.ServeHTTP(rr, req)
			body := rr.Body.Bytes()
			if bytes.Count(body, []byte(`class="app-sidebar"`)) != 1 {
				t.Fatalf("%s does not contain exactly one shared app sidebar", path)
			}
			for _, destination := range []string{`href="/"`, `href="/charts?v=`, `href="/friends?v=`, `href="/updates?v=`} {
				if !bytes.Contains(body, []byte(destination)) {
					t.Fatalf("%s navigation is missing %s", path, destination)
				}
			}
			if !bytes.Contains(body, []byte(`href="/leaderboard?v=`)) {
				t.Fatalf("%s navigation is missing leaderboard", path)
			}
			if !bytes.Contains(body, []byte(`href="/download?v=`)) {
				t.Fatalf("%s navigation is missing download", path)
			}
			if !bytes.Contains(body, []byte(`class="sidebar-notification-mark"`)) {
				t.Fatalf("%s navigation is missing the Friends unread-message mark", path)
			}
			friendsPosition := bytes.Index(body, []byte(`href="/friends?v=`))
			updatesPosition := bytes.Index(body, []byte(`href="/updates?v=`))
			leaderboardPosition := bytes.Index(body, []byte(`href="/leaderboard?v=`))
			if friendsPosition < 0 || updatesPosition <= friendsPosition || leaderboardPosition <= updatesPosition {
				t.Fatalf("%s does not place Updates between Friends and Leaderboard", path)
			}
			if bytes.Contains(body, []byte("APP_NAVIGATION")) {
				t.Fatalf("%s still contains the unrendered navigation marker", path)
			}
			if path == "/" {
				for _, fragment := range []string{`alpine-ui.js?v=20261026.2`, `alpine-motion.css?v=20261026.2`, `x-for="glyph in balanceGlyphs"`, `x-for="glyph in activityGlyphs"`} {
					if !bytes.Contains(body, []byte(fragment)) {
						t.Fatalf("home page missing timer animation markup %q", fragment)
					}
				}
			}
		})
	}
}

func TestDownloadPageDoesNotServeInstallerFromPublicServer(t *testing.T) {
	mux := handler.NewMux()
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/download", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("download page status=%d", response.Code)
	}
	for _, fragment := range [][]byte{
		[]byte(`data-nav-key="download"`),
		[]byte(`href="https://github.com/tbkmax/HabitReserve_Clients/releases"`),
		[]byte(`rel="noopener noreferrer"`),
		[]byte(`/static/css/download.css?v=20261009.2`),
		[]byte(`alpine-ui.js?v=20261026.1`),
		[]byte(`vendor/alpine-csp-3.17.4.js`),
	} {
		if !bytes.Contains(response.Body.Bytes(), fragment) {
			t.Errorf("download page missing %q", fragment)
		}
	}
	if bytes.Contains(response.Body.Bytes(), []byte(`https://github.com/tbkmax/go_server_template/releases`)) {
		t.Fatal("download page points to the private server repository")
	}
	for _, path := range []string{"/desktop/installer/HabitReserve-Setup-0.1.0.exe", "/download/HabitReserve-Setup-0.1.0.exe"} {
		binary := httptest.NewRecorder()
		mux.ServeHTTP(binary, httptest.NewRequest(http.MethodGet, path, nil))
		if binary.Code != http.StatusNotFound {
			t.Errorf("%s served from HabitReserve: %d", path, binary.Code)
		}
	}
	method := httptest.NewRecorder()
	mux.ServeHTTP(method, httptest.NewRequest(http.MethodPost, "/download", nil))
	if method.Code != http.StatusMethodNotAllowed || method.Header().Get("Allow") != "GET, HEAD" {
		t.Errorf("download POST status=%d Allow=%q", method.Code, method.Header().Get("Allow"))
	}
}

func TestFrontendAssetsAndPrivateSources(t *testing.T) {
	mux := handler.NewMux()
	for _, path := range []string{"/static/css/navigation.css", "/static/css/rate-limited.css", "/static/js/home.js", "/static/icons/habitreserve.svg"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rr := httptest.NewRecorder()
		mux.ServeHTTP(rr, req)
		if rr.Code != http.StatusOK {
			t.Fatalf("%s returned %d, want 200", path, rr.Code)
		}
		if rr.Header().Get("X-Content-Type-Options") != "nosniff" {
			t.Fatalf("%s is missing nosniff", path)
		}
	}
	oldIconRequest := httptest.NewRequest(http.MethodGet, "/static/icons/time-bank.svg", nil)
	oldIconResponse := httptest.NewRecorder()
	mux.ServeHTTP(oldIconResponse, oldIconRequest)
	if oldIconResponse.Code != http.StatusNotFound {
		t.Fatalf("legacy icon returned %d, want 404", oldIconResponse.Code)
	}
	accountRequest := httptest.NewRequest(http.MethodGet, "/static/js/account-nav.js", nil)
	accountResponse := httptest.NewRecorder()
	mux.ServeHTTP(accountResponse, accountRequest)
	if bytes.Contains(accountResponse.Body.Bytes(), []byte(`<a href="/friends">Friends</a>`)) {
		t.Fatal("account dropdown still contains Friends")
	}
	profileRequest := httptest.NewRequest(http.MethodGet, "/profile/1", nil)
	profileResponse := httptest.NewRecorder()
	mux.ServeHTTP(profileResponse, profileRequest)
	if !bytes.Contains(profileResponse.Body.Bytes(), []byte(`id="profileRank"`)) || !bytes.Contains(profileResponse.Body.Bytes(), []byte(`href="/leaderboard"`)) {
		t.Fatal("profile page is missing its visible ranking panel")
	}
	for _, path := range []string{"/navigation.css", "/DESIGN.txt", "/timebank_design.txt", "/rate-limited.html", "/nested/charts.html"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rr := httptest.NewRecorder()
		mux.ServeHTTP(rr, req)
		if rr.Code != http.StatusNotFound {
			t.Fatalf("private or legacy path %s returned %d, want 404", path, rr.Code)
		}
	}
	for _, path := range []string{"/admin", "/overview", "/admin-static/css/admin.css", "/web/admin/pages/dashboard.html"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rr := httptest.NewRecorder()
		mux.ServeHTTP(rr, req)
		if rr.Code != http.StatusNotFound {
			t.Fatalf("admin boundary path %s returned %d, want 404", path, rr.Code)
		}
	}
}

func TestDirectMessageModalStaysAboveGlobalAccountControl(t *testing.T) {
	mux := handler.NewMux()
	request := httptest.NewRequest(http.MethodGet, "/static/css/friends.css", nil)
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("friends stylesheet returned %d, want 200", response.Code)
	}
	css := response.Body.Bytes()
	for _, rule := range [][]byte{
		[]byte(".dm-backdrop { position: fixed; z-index: 100;"),
		[]byte(".dm-close { width: 44px; height: 44px;"),
		[]byte("height: 100dvh"),
	} {
		if !bytes.Contains(css, rule) {
			t.Fatalf("friends stylesheet is missing mobile modal rule %q", rule)
		}
	}

	pageRequest := httptest.NewRequest(http.MethodGet, "/friends", nil)
	pageResponse := httptest.NewRecorder()
	mux.ServeHTTP(pageResponse, pageRequest)
	if !bytes.Contains(pageResponse.Body.Bytes(), []byte(`friends.css?v=20261014.4`)) {
		t.Fatal("friends page does not cache-bust the current stylesheet")
	}
}

func TestUpdatesPageUsesDedicatedAssets(t *testing.T) {
	mux := handler.NewMux()
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/updates", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("updates page status=%d", response.Code)
	}
	for _, fragment := range [][]byte{[]byte(`data-nav-key="updates"`), []byte(`announcements.css?v=20260916.1`), []byte(`announcements.js?v=20261026.1`), []byte(`alpine-ui.js?v=20261026.1`), []byte(`vendor/alpine-csp-3.17.4.js`), []byte("Read-only archive")} {
		if !bytes.Contains(response.Body.Bytes(), fragment) {
			t.Errorf("updates page missing %q", fragment)
		}
	}
}

func TestFriendPresenceAssets(t *testing.T) {
	mux := handler.NewMux()
	for path, fragments := range map[string][][]byte{
		"/static/css/friends.css":   {[]byte(".friend-presence.online { color: #63d391;"), []byte(".friend-presence { display: block;")},
		"/static/js/friends.js":     {[]byte("Offline · ${detail}"), []byte("'7+ days ago'"), []byte("addEventListener('presence'")},
		"/static/js/account-nav.js": {[]byte("api('/api/presence'"), []byte("keepalive: true"), []byte("X-CSRF-Token"), []byte("60000")},
	} {
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		if response.Code != http.StatusOK {
			t.Fatalf("%s status=%d", path, response.Code)
		}
		for _, fragment := range fragments {
			if !bytes.Contains(response.Body.Bytes(), fragment) {
				t.Errorf("%s missing %q", path, fragment)
			}
		}
	}
}
