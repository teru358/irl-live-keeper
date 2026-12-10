package web

import (
	"bytes"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/teru358/irl-live-keeper/internal/config"
	"github.com/teru358/irl-live-keeper/internal/obs"
	"github.com/teru358/irl-live-keeper/internal/settings"
)

// SI-7 レビュー: 入口の検査は本文を読む前の1回だけなので、本文を受け取り終えたあと、保存・書き込みの直前にも
// 最新の Snapshot で断りを確かめる（collectionLockedNow）。

// stalledCall は、本文の前半を送り、flip を呼んでから後半を送る。前半が読み切られるまで Write は戻らないので、
// 入口の検査は flip の前に終わっている。
func stalledCall(t *testing.T, b Backend, method, path, contentType string, body []byte, flip func()) *httptest.ResponseRecorder {
	t.Helper()
	pr, pw := io.Pipe()
	r := httptest.NewRequest(method, path, pr)
	r.RemoteAddr = "127.0.0.1:4"
	r.Header.Set(headerName, "1")
	if contentType != "" {
		r.Header.Set("Content-Type", contentType)
	}
	w := httptest.NewRecorder()
	done := make(chan struct{})
	go func() {
		defer close(done)
		apiHandler(b, nil).ServeHTTP(w, r)
	}()
	half := len(body) / 2
	_, _ = pw.Write(body[:half])
	flip()
	_, _ = pw.Write(body[half:])
	_ = pw.Close()
	<-done
	return w
}

func uploadBody(t *testing.T) (string, []byte) {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	part, err := mw.CreateFormFile("file", "photo.png")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = part.Write(pngBytes(t))
	_ = mw.Close()
	return mw.FormDataContentType(), body.Bytes()
}

func wantLocked(t *testing.T, w *httptest.ResponseRecorder) {
	t.Helper()
	if w.Code != 409 || errorCode(t, w) != "collection.locked" {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
}

func TestSourceWriteRechecksCollectionAfterBody(t *testing.T) {
	const saveBody = `{"title":"t","name":"demo","body":"<p>x</p>"}`
	t.Run("ソースの保存", func(t *testing.T) {
		// 対照: 状態が変わらなければ保存される（試験が保存まで届くことの確かめ）。
		ok := collectionFixture(t, "match")
		if w := stalledCall(t, ok, "POST", "/api/sources", "application/json", []byte(saveBody), func() {}); w.Code != 201 {
			t.Fatalf("対照: %d %s", w.Code, w.Body.String())
		}
		if _, err := os.Stat(ok.sourceStore.Path); err != nil {
			t.Fatalf("対照で保存されない: %v", err)
		}
		b := collectionFixture(t, "match")
		wantLocked(t, stalledCall(t, b, "POST", "/api/sources", "application/json", []byte(saveBody), func() { b.setState("mismatch") }))
		if _, err := os.Stat(b.sourceStore.Path); !os.IsNotExist(err) {
			t.Fatalf("断ったのに保存された: %v", err)
		}
	})
	t.Run("ソースの更新・改名・削除", func(t *testing.T) {
		b := collectionFixture(t, "match")
		if w := callAPI(b, "POST", "/api/sources", saveBody); w.Code != 201 {
			t.Fatalf("%d %s", w.Code, w.Body.String())
		}
		b.setState("unset")
		for _, c := range [][3]string{{"PUT", "/api/sources/demo", saveBody}, {"POST", "/api/sources/demo/rename", `{"name":"two"}`}, {"DELETE", "/api/sources/demo", ""}} {
			if w := callAPI(b, c[0], c[1], c[2]); w.Code != 409 || errorCode(t, w) != "collection.locked" {
				t.Fatalf("%v: %d %s", c, w.Code, w.Body.String())
			}
		}
	})
	t.Run("素材のアップロード", func(t *testing.T) {
		ct, body := uploadBody(t)
		ok := collectionFixture(t, "match")
		if w := stalledCall(t, ok, "POST", "/api/source-files", ct, body, func() {}); w.Code != 201 {
			t.Fatalf("対照: %d %s", w.Code, w.Body.String())
		}
		b := collectionFixture(t, "match")
		wantLocked(t, stalledCall(t, b, "POST", "/api/source-files", ct, body, func() { b.setState("mismatch") }))
		if entries, _ := os.ReadDir(b.files.Dir); len(entries) != 0 {
			t.Fatalf("断ったのに保存された: %v", entries)
		}
	})
	t.Run("素材の削除", func(t *testing.T) {
		b := collectionFixture(t, "match")
		ct, body := uploadBody(t)
		if w := stalledCall(t, b, "POST", "/api/source-files", ct, body, func() {}); w.Code != 201 {
			t.Fatalf("%d %s", w.Code, w.Body.String())
		}
		b.setState("unset")
		wantLocked(t, callAPI(b, "DELETE", "/api/source-files/photo.png", ""))
		if _, err := os.Stat(b.files.Dir + "/photo.png"); err != nil {
			t.Fatalf("断ったのに消えた: %v", err)
		}
	})
	t.Run("値の一覧", func(t *testing.T) {
		b := collectionFixture(t, "match")
		if w := stalledCall(t, b, "POST", "/api/source-values", "application/json", []byte(`{"simulate":{}}`), func() {}); w.Code != 200 {
			t.Fatalf("対照: %d %s", w.Code, w.Body.String())
		}
		wantLocked(t, stalledCall(t, b, "POST", "/api/source-values", "application/json", []byte(`{"simulate":{}}`), func() { b.setState("mismatch") }))
	})
}

// 通す API は、断られないだけでなく、期待の status で処理まで届く（どの状態でも）。
func TestPassedAPIsReachTheirHandlers(t *testing.T) {
	for _, state := range collectionStates {
		t.Run(state, func(t *testing.T) {
			b := collectionFixture(t, state)
			b.list = obs.CollectionList{Current: "本番", Names: []string{"本番"}}
			b.switchRes = obs.CollectionSwitchAccepted

			// 設定のプレビュー: 200 で、書かない。
			preview := `{"page":"settings","hash":"` + settings.PageHash(b.store.Current, "settings") + `","values":{"log":{"keep_days":4}}}`
			if w := callAPI(b, "POST", "/api/settings/preview", preview); w.Code != 200 || b.writes != 0 {
				t.Fatalf("プレビュー: %d %s", w.Code, w.Body.String())
			}
			// 「設定」のページの保存: 202 で書かれ、反映が頼まれる。
			applied := 0
			b.store.ApplySaved = func(*config.Config, *config.Config, settings.ChangeSummary, bool) { applied++ }
			save := `{"page":"settings","hash":"` + settings.PageHash(b.store.Current, "settings") + `","values":{"log":{"keep_days":3}}}`
			if w := callAPI(b, "PUT", "/api/settings", save); w.Code != 202 || b.writes != 1 || applied != 1 {
				t.Fatalf("設定の保存: %d %s writes=%d applied=%d", w.Code, w.Body.String(), b.writes, applied)
			}
			// ソースの一覧（GET）: 200 で sources の列が返る。
			if w := callAPI(b, "GET", "/api/sources", ""); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"sources"`) {
				t.Fatalf("ソースの一覧: %d %s", w.Code, w.Body.String())
			}
			// コレクションの一覧と戻す: 200・202 で、OBS の層まで届く。
			if w := callAPI(b, "GET", "/api/obs/collections", ""); w.Code != 200 || b.listCalls != 1 || !strings.Contains(w.Body.String(), "本番") {
				t.Fatalf("一覧: %d %s", w.Code, w.Body.String())
			}
			if w := callAPI(b, "POST", "/api/obs/collection", `{"name":"本番"}`); w.Code != 202 || b.switchCalls != 1 {
				t.Fatalf("戻す: %d %s", w.Code, w.Body.String())
			}
			// ソースのプレビュー: 200。
			if w := callAPI(b, "POST", "/api/sources/preview", `{"names":[]}`); w.Code != 200 {
				t.Fatalf("ソースのプレビュー: %d %s", w.Code, w.Body.String())
			}
		})
	}
}
