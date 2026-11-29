package web

import (
	"net/http/httptest"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/teru358/irl-live-keeper/internal/i18n"
	"github.com/teru358/irl-live-keeper/internal/supervisor"
)

// S2-91 C-1・D-1: パスワードが違うログインは「パスワードが違います」と言い、ログインが切れたときの文（api.unauthorized）とは別にする。
func TestLoginWrongPasswordHasItsOwnMessage(t *testing.T) {
	h := NewWithAuth(&fakeBackend{}, testPass, 8787, NewAuth(time.Now))
	for i, tc := range []struct{ lang, want string }{{"ja", "パスワードが違います。"}, {"en", "Wrong password."}} {
		w := bruteRequest(h, "POST", "/api/login?lang="+tc.lang, "bad", "1", "[::1]:"+strconv.Itoa(100+i), nil)
		body := decodeBody(t, w)
		if w.Code != 401 || body["code"] != "api.wrong_password" || body["error"] != tc.want {
			t.Fatalf("%s: %d %v", tc.lang, w.Code, body)
		}
	}
	// ログインが切れた要求（資格情報なし）は、今までどおり api.unauthorized。
	w := bruteRequest(h, "POST", "/api/status?lang=ja", "", "1", "[::1]:900", nil)
	if body := decodeBody(t, w); w.Code != 401 || body["code"] != "api.unauthorized" || body["error"] != "ログインが必要です。" {
		t.Fatalf("%d %v", w.Code, body)
	}
}

func TestTooManyAttemptsMessage(t *testing.T) {
	if got := i18n.Render(i18n.JA, i18n.New("api.too_many_attempts")); got != "パスワードの誤りが続きました。しばらく待ってから、もう一度試してください。" {
		t.Fatal(got)
	}
}

// S2-103a: MediaMTX は「接続中」か「未接続」だけを出す（動いていれば接続中、それ以外は未接続）。状態ごとの文は持たない。
func TestMediaMTXStatesHaveText(t *testing.T) {
	ja, en := i18n.UI(i18n.JA), i18n.UI(i18n.EN)
	for _, state := range []string{supervisor.StateRunning, supervisor.StateDown, supervisor.StateStarting, "stopped", "restarting", "failed"} {
		if _, ok := ja["mediamtx_"+state]; ok {
			t.Fatal("mediamtx_" + state)
		}
		if _, ok := en["mediamtx_"+state]; ok {
			t.Fatal("mediamtx_" + state)
		}
	}
	for key, want := range map[string][2]string{"state_connected": {"接続中", "Connected"}, "state_not_connected": {"未接続", "Not connected"}} {
		if ja[key] != want[0] || en[key] != want[1] {
			t.Fatal(key, ja[key], en[key])
		}
	}
	main, _ := assets.ReadFile("assets/app/main.js")
	facts, _ := assets.ReadFile("assets/app/status-facts.js")
	// 知らない値は生の値を出さず「未接続」にする。
	if regexp.MustCompile(`\|\|data\.mediamtx`).Match(main) || !strings.Contains(string(main), "facts.mediamtx") || !strings.Contains(string(facts), "data?.mediamtx==='running'?'state_connected':'state_not_connected'") {
		t.Fatal("状態の欄が生の値を出すか、動いていないときの「未接続」がない")
	}
}

// S2-91 B-1: ダークのとき、プレビューの iframe が白く塗られない（枠の文書は変えず、iframe の要素に color-scheme を置く）。
func TestPreviewFrameKeepsColorSchemeOfFrameDocument(t *testing.T) {
	css, _ := os.ReadFile("assets/style.css")
	if !regexp.MustCompile(`\.source-preview iframe\s*\{[^}]*color-scheme:\s*light`).Match(css) {
		t.Fatal("iframe の color-scheme がない")
	}
	w := httptest.NewRecorder()
	writeSourceFrame(w, "x", true)
	if strings.Contains(w.Body.String(), "color-scheme") {
		t.Fatal("OBS のページの文書には color-scheme を足さない（既定の文字色が変わるため）")
	}
}
