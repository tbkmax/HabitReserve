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
	for _, path := range []string{"/login", "/register", "/me", "/profile/123", "/settings", "/friends", "/leaderboard"} {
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
	for _, path := range []string{"/", "/charts", "/friends", "/leaderboard", "/me", "/settings"} {
		t.Run(path, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, path, nil)
			rr := httptest.NewRecorder()
			mux.ServeHTTP(rr, req)
			body := rr.Body.Bytes()
			if bytes.Count(body, []byte(`class="app-sidebar"`)) != 1 {
				t.Fatalf("%s does not contain exactly one shared app sidebar", path)
			}
			for _, destination := range []string{`href="/"`, `href="/charts?v=`, `href="/friends?v=`} {
				if !bytes.Contains(body, []byte(destination)) {
					t.Fatalf("%s navigation is missing %s", path, destination)
				}
			}
			if !bytes.Contains(body, []byte(`href="/leaderboard?v=`)) {
				t.Fatalf("%s navigation is missing leaderboard", path)
			}
			friendsPosition := bytes.Index(body, []byte(`href="/friends?v=`))
			leaderboardPosition := bytes.Index(body, []byte(`href="/leaderboard?v=`))
			if friendsPosition < 0 || leaderboardPosition <= friendsPosition {
				t.Fatalf("%s does not place leaderboard below Friends", path)
			}
			if bytes.Contains(body, []byte("APP_NAVIGATION")) {
				t.Fatalf("%s still contains the unrendered navigation marker", path)
			}
		})
	}
}

func TestFrontendAssetsAndPrivateSources(t *testing.T) {
	mux := handler.NewMux()
	for _, path := range []string{"/static/css/navigation.css", "/static/js/home.js"} {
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
	for _, path := range []string{"/navigation.css", "/DESIGN.txt", "/timebank_design.txt", "/nested/charts.html"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rr := httptest.NewRecorder()
		mux.ServeHTTP(rr, req)
		if rr.Code != http.StatusNotFound {
			t.Fatalf("private or legacy path %s returned %d, want 404", path, rr.Code)
		}
	}
}
