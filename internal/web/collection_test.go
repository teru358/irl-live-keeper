package web

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/teru358/irl-live-keeper/internal/core"
	"github.com/teru358/irl-live-keeper/internal/obs"
	"github.com/teru358/irl-live-keeper/internal/settings"
	"github.com/teru358/irl-live-keeper/internal/sources"
)

// SI-7: spec v1.04 第4.5節・第4.6節。コレクションの状態は core の Snapshot の collection_state で決める。

var collectionStates = []string{"legacy", "unset", "offline", "match", "mismatch"}

// 断る状態は未指定と不一致だけ。未接続・古い OBS・一致は通す。
func lockedState(state string) bool { return state == "unset" || state == "mismatch" }

// collectionBackend は core の代わり。コレクションの一覧と切替を偽にする。
type collectionBackend struct {
	*settingsTestBackend
	cmu         sync.Mutex
	list        obs.CollectionList
	listErr     error
	switchRes   obs.CollectionSwitchResult
	switchErr   error
	switched    []string
	listCalls   int
	switchCalls int
	sourceStore sources.Store
	files       sources.FilesStore
}

// Snapshot と setState は、本文の送信の途中で状態を変える試験のために、同じ鍵で守る。
func (b *collectionBackend) Snapshot() core.Snapshot {
	b.cmu.Lock()
	defer b.cmu.Unlock()
	return b.snap
}

func (b *collectionBackend) setState(state string) {
	b.cmu.Lock()
	b.snap.OBS.CollectionState = state
	b.cmu.Unlock()
}

func (b *collectionBackend) SourcesStore() *sources.Store          { return &b.sourceStore }
func (b *collectionBackend) SourceFilesStore() *sources.FilesStore { return &b.files }

func (b *collectionBackend) CollectionList() (obs.CollectionList, error) {
	b.cmu.Lock()
	defer b.cmu.Unlock()
	b.listCalls++
	return b.list, b.listErr
}

func (b *collectionBackend) SwitchCollection(name string) (obs.CollectionSwitchResult, error) {
	b.cmu.Lock()
	defer b.cmu.Unlock()
	b.switchCalls++
	b.switched = append(b.switched, name)
	return b.switchRes, b.switchErr
}

func collectionFixture(t *testing.T, state string) *collectionBackend {
	t.Helper()
	dir := t.TempDir()
	b := &collectionBackend{settingsTestBackend: settingsFixture(t),
		sourceStore: sources.Store{Path: filepath.Join(dir, "sources.yaml")}, files: sources.FilesStore{Dir: filepath.Join(dir, "source-files")}}
	b.snap.OBS.CollectionState = state
	b.store.OBSCollectionState = state
	return b
}

// callAPI は apiHandler を直接呼ぶ（認証は外側の仕事）。
func callAPI(b Backend, method, path, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.RemoteAddr = "127.0.0.1:4"
	r.Host = "[::1]:8787"
	r.Header.Set("X-Forwarded-For", "127.0.0.1")
	r.Header.Set(headerName, "1")
	w := httptest.NewRecorder()
	apiHandler(b, nil).ServeHTTP(w, r)
	return w
}

func errorCode(t *testing.T, w *httptest.ResponseRecorder) string {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &m); err != nil {
		return ""
	}
	code, _ := m["code"].(string)
	return code
}

// 断る API の表。どの状態でも、断るのは未指定と不一致だけ。
func TestCollectionLockedAPITable(t *testing.T) {
	type call struct{ method, path, body string }
	rejected := []call{
		{"POST", "/api/obs/scene", `{"scene_uuid":"u"}`},
		{"POST", "/api/standby/on", ""},
		{"POST", "/api/standby/off", ""},
		{"POST", "/api/cameras/show-all", ""},
		{"POST", "/api/sources", `{}`},
		{"PUT", "/api/sources/one", `{}`},
		{"DELETE", "/api/sources/one", ""},
		{"POST", "/api/sources/one/rename", `{"name":"two"}`},
		{"POST", "/api/source-files", ""},
		{"DELETE", "/api/source-files/a.png", ""},
		{"POST", "/api/source-values", `{}`},
		{"PUT", "/api/sources/test-obs", `{}`},
		{"DELETE", "/api/sources/test-obs", ""},
		{"PUT", "/api/settings", `{"page":"cameras","hash":"x","values":{"cameras":[]}}`},
		{"PUT", "/api/settings", `{"page":"switching","hash":"x","values":{"obs":{}}}`},
		{"POST", "/api/settings/preview", `{"page":"cameras","hash":"x","values":{"cameras":[]}}`},
		{"POST", "/api/settings/preview", `{"page":"switching","hash":"x","values":{"obs":{}}}`},
		{"POST", "/api/settings/regenerate", `{"target":"publish","camera":"cam1","hash":"x"}`},
	}
	passed := []call{
		{"GET", "/api/status", ""},
		{"GET", "/api/settings", ""},
		// ソースの読み取り（GET）は通す。書き込みだけ断る（上の表）
		{"GET", "/api/sources", ""},
		{"GET", "/api/sources/one", ""},
		{"GET", "/api/source-files", ""},
		{"GET", "/api/source-values", ""},
		{"POST", "/api/stream/start", ""},
		{"POST", "/api/stream/stop", ""},
		{"GET", "/api/sender", ""},
		{"GET", "/api/obs/scenes", ""},
		{"GET", "/api/obs/inputs", ""},
		{"POST", "/api/phone-link", ""},
		{"POST", "/api/sources/preview", `{}`},
		{"GET", "/api/sources/frame", ""},
		{"POST", "/api/sources/test-obs/alive", `{}`},
		{"PUT", "/api/settings", `{"page":"settings","hash":"x","values":{"log":{"keep_days":3}}}`},
		{"POST", "/api/settings/preview", `{"page":"settings","hash":"x","values":{"log":{"keep_days":3}}}`},
		{"POST", "/api/settings/regenerate", `{"target":"read","hash":"x"}`},
		{"POST", "/api/settings/regenerate", `{"target":"admin","hash":"x"}`},
		{"GET", "/api/obs/collections", ""},
		{"POST", "/api/obs/collection", `{"name":"A"}`},
	}
	for _, state := range collectionStates {
		for _, c := range rejected {
			t.Run(state+"/"+c.method+" "+c.path+" "+c.body, func(t *testing.T) {
				b := collectionFixture(t, state)
				w := callAPI(b, c.method, c.path, c.body)
				got := errorCode(t, w) == "collection.locked"
				if got != lockedState(state) {
					t.Fatalf("state %s: collection.locked = %v, want %v (%d %s)", state, got, lockedState(state), w.Code, w.Body.String())
				}
				if got && w.Code != http.StatusConflict {
					t.Fatalf("status = %d", w.Code)
				}
				if got && b.settingsTestBackend.writes != 0 {
					t.Fatal("wrote on refusal")
				}
				if got && b.callCount() != 0 {
					t.Fatal("Command is called on refusal")
				}
			})
		}
		for _, c := range passed {
			t.Run(state+"/pass/"+c.method+" "+c.path, func(t *testing.T) {
				b := collectionFixture(t, state)
				w := callAPI(b, c.method, c.path, c.body)
				if errorCode(t, w) == "collection.locked" {
					t.Fatalf("state %s: %s %s is refused: %d %s", state, c.method, c.path, w.Code, w.Body.String())
				}
			})
		}
	}
}

// 世代がない（collection_state が空）ときは分からないので通す。
func TestCollectionLockedUnknownStatePasses(t *testing.T) {
	b := collectionFixture(t, "")
	if w := callAPI(b, "POST", "/api/standby/on", ""); errorCode(t, w) == "collection.locked" || w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
}

// 断りの文は、画面の言語（日本語と英語）で返り、code が付く。
func TestCollectionLockedMessageIsTranslated(t *testing.T) {
	for lang, want := range map[string]string{"ja": "OBS のシーンコレクション", "en": "scene collection"} {
		b := collectionFixture(t, "unset")
		w := callAPI(b, "POST", "/api/standby/on?lang="+lang, "")
		var m map[string]string
		_ = json.Unmarshal(w.Body.Bytes(), &m)
		if w.Code != 409 || m["code"] != "collection.locked" || !strings.Contains(m["error"], want) {
			t.Fatalf("%s: %d %v", lang, w.Code, m)
		}
	}
}

// 未接続・古い OBS では、これまでどおり Command まで届く。
func TestCollectionOfflineAndLegacyReachCommand(t *testing.T) {
	for _, state := range []string{"offline", "legacy", "match"} {
		b := collectionFixture(t, state)
		callAPI(b, "POST", "/api/cameras/show-all", "")
		if b.callCount() != 1 {
			t.Fatalf("%s: Command calls = %d", state, b.callCount())
		}
	}
}

// 別のタブで対象を変えたあとに、前の対象で作った下書きを保存すると hash_conflict で止まる。
func TestStaleDraftAfterCollectionChangeIsHashConflict(t *testing.T) {
	for _, page := range []string{"cameras", "switching"} {
		for _, method := range []string{"PUT", "POST"} {
			t.Run(page+"/"+method, func(t *testing.T) {
				b := collectionFixture(t, "match")
				b.store.Current.OBS.SceneCollection = "A"
				b.store.Raw = configBytes(t, b.store.Current)
				old := settings.PageHash(b.store.Current, page) // タブ1が読んだときの hash
				other := *b.store.Current
				other.OBS.SceneCollection = "B" // タブ2が対象を変えて保存した
				b.store.Raw = configBytes(t, &other)
				path := "/api/settings"
				if method == "POST" {
					path = "/api/settings/preview"
				}
				values := map[string]any{"cameras": []any{}}
				if page == "switching" {
					values = map[string]any{"obs": map[string]any{"standby_scene": "待機"}}
				}
				body, _ := json.Marshal(map[string]any{"page": page, "hash": old, "values": values})
				w := callAPI(b, method, path, string(body))
				if w.Code != 409 || errorCode(t, w) != "settings.hash_conflict" {
					t.Fatalf("%d %s", w.Code, w.Body.String())
				}
				if b.settingsTestBackend.writes != 0 {
					t.Fatal("wrote on conflict")
				}
			})
		}
	}
}

// 「設定」のページの保存は、どの状態でも通る（未指定・不一致の間の逃げ道）。
func TestSettingsPageSaveWorksWhileLocked(t *testing.T) {
	for _, state := range []string{"unset", "mismatch"} {
		b := collectionFixture(t, state)
		body := `{"page":"settings","hash":"` + settings.PageHash(b.store.Current, "settings") + `","values":{"log":{"keep_days":3}}}`
		if w := callAPI(b, "PUT", "/api/settings", body); w.Code != 202 {
			t.Fatalf("%s: %d %s", state, w.Code, w.Body.String())
		}
	}
}

// ---- 配線: web.SettingsStore の現在名と known が、変更のまとめの「止まります／動き始めます」になる ----

func previewWarnings(t *testing.T, b *collectionBackend, value string) []string {
	t.Helper()
	body, _ := json.Marshal(map[string]any{"page": "settings", "hash": settings.PageHash(b.store.Current, "settings"), "values": map[string]any{"obs": map[string]any{"scene_collection": value}}})
	w := callAPI(b, "POST", "/api/settings/preview", string(body))
	if w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	var out struct {
		Warnings []struct {
			Code string `json:"Code"`
		} `json:"warnings"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	var codes []string
	for _, w := range out.Warnings {
		codes = append(codes, w.Code)
	}
	return codes
}

func TestPreviewWiresOBSCollection(t *testing.T) {
	for _, tc := range []struct {
		name    string
		state   string
		current string
		known   bool
		before  string
		value   string
		want    string // 空は warning なし
	}{
		{name: "空から現在名と同じ値", state: "unset", current: "本番", known: true, value: "本番", want: "settings.collection_starts"},
		{name: "空から現在名と違う値", state: "unset", current: "本番", known: true, value: "予備", want: "settings.collection_stops"},
		{name: "接続中 unset でも現在名があれば known", state: "unset", current: "本番", known: true, value: "本番", want: "settings.collection_starts"},
		{name: "未接続では出ない", state: "offline", current: "", known: false, value: "本番", want: ""},
		{name: "古い OBS では出ない", state: "legacy", current: "", known: false, value: "本番", want: ""},
		{name: "空にすると止まる", state: "match", current: "本番", known: true, before: "本番", value: "", want: "settings.collection_stops"},
		{name: "不一致から現在名へ", state: "mismatch", current: "本番", known: true, before: "予備", value: "本番", want: "settings.collection_starts"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := collectionFixture(t, tc.state)
			b.store.Current.OBS.SceneCollection = tc.before
			b.store.Raw = configBytes(t, b.store.Current)
			b.store.OBSCollection, b.store.OBSCollectionKnown = tc.current, tc.known
			got := previewWarnings(t, b, tc.value)
			joined := strings.Join(got, ",")
			if tc.want == "" && strings.Contains(joined, "settings.collection_") {
				t.Fatalf("warnings = %v", got)
			}
			if tc.want != "" && !strings.Contains(joined, tc.want) {
				t.Fatalf("warnings = %v, want %s", got, tc.want)
			}
		})
	}
}

// ---- /api/obs/collections ----

func TestCollectionsList(t *testing.T) {
	b := collectionFixture(t, "match")
	b.list = obs.CollectionList{Current: "本番", Names: []string{"本番", "予備"}}
	w := callAPI(b, "GET", "/api/obs/collections", "")
	if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("%d %v", w.Code, w.Header())
	}
	var got struct {
		Current     string   `json:"current"`
		Collections []string `json:"collections"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Current != "本番" || len(got.Collections) != 2 || got.Collections[0] != "本番" || got.Collections[1] != "予備" {
		t.Fatalf("%+v", got)
	}
}

// 一覧が空でも null にしない（画面が配列として読む）。
func TestCollectionsListEmptyIsArray(t *testing.T) {
	b := collectionFixture(t, "match")
	w := callAPI(b, "GET", "/api/obs/collections", "")
	if !strings.Contains(w.Body.String(), `"collections":[]`) {
		t.Fatal(w.Body.String())
	}
}

func TestCollectionsListErrors(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
		code int
	}{
		{"未接続", obs.ErrAuxUnavailable, 503},
		{"期限切れ", obs.ErrAuxTimeout, 503},
		{"OBS の断り", obs.ErrAuxRejected, 503},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := collectionFixture(t, "offline")
			b.listErr = tc.err
			w := callAPI(b, "GET", "/api/obs/collections", "")
			if w.Code != tc.code || errorCode(t, w) != "api.disconnected" {
				t.Fatalf("%d %s", w.Code, w.Body.String())
			}
		})
	}
}

// 戻す API を持たない Backend は、シーンの API と同じく 503。
func TestCollectionsWithoutBackendSupport(t *testing.T) {
	b := &fakeBackend{}
	for _, c := range [][2]string{{"GET", "/api/obs/collections"}, {"POST", "/api/obs/collection"}} {
		w := callAPI(b, c[0], c[1], `{"name":"A"}`)
		if w.Code != 503 || errorCode(t, w) != "api.disconnected" {
			t.Fatalf("%v: %d %s", c, w.Code, w.Body.String())
		}
	}
}

// ---- /api/obs/collection（戻す）: obs.Aux.SwitchCollection の4つの結果を応答に写す ----

func TestCollectionSwitchResponseTable(t *testing.T) {
	for _, tc := range []struct {
		name string
		res  obs.CollectionSwitchResult
		err  error
		code int
		want string // 応答の code。成功は空
	}{
		{"受け付け", obs.CollectionSwitchAccepted, nil, 202, ""},
		{"送ったあとの不確か", obs.CollectionSwitchAccepted, obs.ErrAuxUncertain, 202, ""},
		{"期限切れ", obs.CollectionSwitchAccepted, obs.ErrAuxTimeout, 202, ""},
		{"送れなかった", obs.CollectionSwitchNotSent, obs.ErrAuxNotSent, 503, "api.disconnected"},
		{"送る前の期限切れ", obs.CollectionSwitchNotSent, errors.Join(obs.ErrAuxNotSent, obs.ErrAuxTimeout), 503, "api.disconnected"},
		{"一覧にない名前", obs.CollectionSwitchNotFound, obs.ErrAuxRejected, 404, "api.collection_missing"},
		{"ほかの理由の断り", obs.CollectionSwitchRejected, obs.ErrAuxRejected, 502, "api.collection_failed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := collectionFixture(t, "mismatch")
			b.switchRes, b.switchErr = tc.res, tc.err
			w := callAPI(b, "POST", "/api/obs/collection", `{"name":"本番"}`)
			if w.Code != tc.code {
				t.Fatalf("%d %s", w.Code, w.Body.String())
			}
			if tc.code == 202 {
				var m map[string]any
				_ = json.Unmarshal(w.Body.Bytes(), &m)
				if m["ok"] != true {
					t.Fatalf("%s", w.Body.String())
				}
			} else if errorCode(t, w) != tc.want {
				t.Fatalf("code = %q, want %q (%s)", errorCode(t, w), tc.want, w.Body.String())
			}
			if len(b.switched) != 1 || b.switched[0] != "本番" {
				t.Fatalf("switched = %v", b.switched)
			}
		})
	}
}

// 一覧にない名前は「OBS に『…』のコレクションがありません」。名前は文に入る（日本語と英語）。
func TestCollectionSwitchNotFoundMessage(t *testing.T) {
	for lang, want := range map[string]string{"ja": "OBS に『外配信』のコレクションがありません", "en": `OBS has no scene collection named "外配信"`} {
		b := collectionFixture(t, "mismatch")
		b.switchRes, b.switchErr = obs.CollectionSwitchNotFound, obs.ErrAuxRejected
		w := callAPI(b, "POST", "/api/obs/collection?lang="+lang, `{"name":"外配信"}`)
		var m map[string]string
		_ = json.Unmarshal(w.Body.Bytes(), &m)
		if w.Code != 404 || !strings.Contains(m["error"], want) {
			t.Fatalf("%s: %d %v", lang, w.Code, m)
		}
	}
}

// 門が閉じていても、人が押したときだけ送る（どの状態でも送る）。
func TestCollectionSwitchSendsInEveryState(t *testing.T) {
	for _, state := range collectionStates {
		b := collectionFixture(t, state)
		w := callAPI(b, "POST", "/api/obs/collection", `{"name":"A"}`)
		if w.Code != 202 || len(b.switched) != 1 {
			t.Fatalf("%s: %d %s", state, w.Code, w.Body.String())
		}
	}
}

func TestCollectionSwitchBadRequests(t *testing.T) {
	for _, body := range []string{``, `{}`, `{"name":""}`, `{"name":"A","extra":1}`, `{"name":1}`, `{"name":"A"}{"name":"B"}`, `[`} {
		b := collectionFixture(t, "mismatch")
		w := callAPI(b, "POST", "/api/obs/collection", body)
		if w.Code != 400 || errorCode(t, w) != "api.invalid" {
			t.Fatalf("%q: %d %s", body, w.Code, w.Body.String())
		}
		if b.switchCalls != 0 {
			t.Fatalf("%q: sent", body)
		}
	}
}

// 名前は trim せず、そのまま OBS に渡す（コレクションの名前は完全一致）。
func TestCollectionSwitchKeepsNameAsIs(t *testing.T) {
	b := collectionFixture(t, "mismatch")
	callAPI(b, "POST", "/api/obs/collection", `{"name":" 本番 "}`)
	if len(b.switched) != 1 || b.switched[0] != " 本番 " {
		t.Fatalf("%q", b.switched)
	}
}

func TestCollectionAPIMethods(t *testing.T) {
	b := collectionFixture(t, "match")
	if w := callAPI(b, "POST", "/api/obs/collections", ""); w.Code != 405 || w.Header().Get("Allow") != "GET" {
		t.Fatalf("%d %v", w.Code, w.Header())
	}
	if w := callAPI(b, "GET", "/api/obs/collection", ""); w.Code != 405 || w.Header().Get("Allow") != "POST" {
		t.Fatalf("%d %v", w.Code, w.Header())
	}
	// 書き込みには X-IRL-Live-Keeper が要る。
	r := httptest.NewRequest("POST", "/api/obs/collection", strings.NewReader(`{"name":"A"}`))
	w := httptest.NewRecorder()
	apiHandler(b, nil).ServeHTTP(w, r)
	if w.Code != 403 || b.switchCalls != 0 {
		t.Fatalf("%d", w.Code)
	}
}
