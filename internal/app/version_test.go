package app

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/teru358/irl-live-keeper/internal/i18n"
	"github.com/teru358/irl-live-keeper/internal/version"
	"github.com/teru358/irl-live-keeper/internal/web"
)

// S2-96: 版は /api/status と、ページの HTML（bootstrap）と、起動の表示に出る。
func TestVersionInStatusPageAndBanner(t *testing.T) {
	old := version.Version
	defer func() { version.Version = old }()
	version.Version = "v9.9.9-test"
	a := newApp(Options{}, appDeps{initJob: func() error { return nil }})
	a.running = true
	a.adminPassword = "password"
	handler := web.NewWithAuth(&pageBackend{app: a, language: "auto", id: 1}, "password", 8787, a.auth)

	login := httptest.NewRequest("POST", "/api/login", strings.NewReader(`{"password":"password"}`))
	login.Header.Set("X-IRL-Live-Keeper", "1")
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, login)
	cookie := w.Result().Cookies()[0]

	if got := (&pageBackend{app: a, id: 1}).DisplayStatus()["version"]; got != "v9.9.9-test" {
		t.Fatalf("status の version: %v", got)
	}

	page := httptest.NewRequest("GET", "/", nil)
	page.AddCookie(cookie)
	w = httptest.NewRecorder()
	handler.ServeHTTP(w, page)
	if !strings.Contains(w.Body.String(), `"version":"v9.9.9-test"`) {
		t.Fatal("bootstrap に版がない")
	}

	for _, lang := range []i18n.Lang{i18n.JA, i18n.EN} {
		text := startupBanner(bannerInfo{AdminURL: "http://127.0.0.1:8787/", Lang: lang})
		if !strings.HasPrefix(text, "== irl-live-keeper v9.9.9-test ==\n") {
			t.Fatalf("%v banner: %q", lang, text)
		}
	}
}
