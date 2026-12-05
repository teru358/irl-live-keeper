package web

import (
	"encoding/json"
	"github.com/teru358/irl-live-keeper/internal/sources"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// S2-114: POST /api/sources/{name}/rename with {"name": "<new>"}.
func TestSourceRename(t *testing.T) {
	b := &sourcesBackend{store: sources.Store{Path: filepath.Join(t.TempDir(), "sources.yaml")}}
	e := NewEvents(b, nil, nil)
	defer e.Close()
	api := apiHandler(b, e)
	public := New(b, "secret")
	do := func(method, path, body string, want int) string {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set(headerName, "1")
		w := httptest.NewRecorder()
		api.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s %s: %d %s", method, path, body, w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	page := func(path string) int {
		w := httptest.NewRecorder()
		public.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		return w.Code
	}
	do("POST", "/api/sources", `{"title":"A","body":"<b>a</b>"}`, 201)
	do("POST", "/api/sources", `{"title":"B","body":"<b>b</b>"}`, 201)
	e.updateSources(time.Now())
	if _, ok := e.texts()["source1"]; !ok {
		t.Fatal(e.texts())
	}

	// 変えられる: 答えは新しい名前、一覧・本文・表示名はそのまま。
	var answer struct {
		OK   bool
		Name string
	}
	if err := json.Unmarshal([]byte(do("POST", "/api/sources/source1/rename", `{"name":"main"}`, 200)), &answer); err != nil || !answer.OK || answer.Name != "main" {
		t.Fatal(err, answer)
	}
	var list struct{ Sources []sources.Source }
	if err := json.Unmarshal([]byte(do("GET", "/api/sources", "", 200)), &list); err != nil || len(list.Sources) != 2 {
		t.Fatal(err, list)
	}
	if got := list.Sources[0]; got.Name != "main" || got.Title != "A" || got.Body != "<b>a</b>" {
		t.Fatalf("%+v", got)
	}
	if list.Sources[1].Name != "source2" {
		t.Fatal(list.Sources[1])
	}
	if got := do("GET", "/api/sources/main", "", 200); !strings.Contains(got, `"title":"A"`) {
		t.Fatal(got)
	}
	do("GET", "/api/sources/source1", "", 404)
	// 新しい URL が配られ、古い URL は 404。OBS のページの文は新しい名前の下に出て、古い名前は消える。
	if page("/source/main") != 200 || page("/source/source1") != 404 {
		t.Fatal("pages")
	}
	if _, ok := e.texts()["main"]; !ok {
		t.Fatal(e.texts())
	}
	if _, ok := e.texts()["source1"]; ok {
		t.Fatal("old name still published")
	}
	// 名前を変えて空いた番号（source1）は使い回さず、いちばん大きい番号の次を使う。
	if got := do("POST", "/api/sources", `{"title":"C","body":"c"}`, 201); !strings.Contains(got, `"source3"`) {
		t.Fatal(got)
	}

	// 重なれば 409、形が違えば 422（理由つき）、ないソースは 404、本文の形の誤りは 400。
	if got := do("POST", "/api/sources/main/rename", `{"name":"source2"}`, 409); !strings.Contains(got, `"sources.duplicate"`) {
		t.Fatal(got)
	}
	for body, code := range map[string]string{`{"name":""}`: "sources.name_empty", `{"name":"a b"}`: "sources.name_chars", `{"name":"` + strings.Repeat("a", 33) + `"}`: "sources.name_long", `{"name":"files"}`: "sources.reserved_name", `{"name":"日本"}`: "sources.name_chars"} {
		if got := do("POST", "/api/sources/main/rename", body, 422); !strings.Contains(got, `"`+code+`"`) {
			t.Fatal(body, got)
		}
	}
	do("POST", "/api/sources/none/rename", `{"name":"x"}`, 404)
	for _, body := range []string{`{`, `{"name":1}`, `{"name":"x","title":"t"}`, `{"name":"x"}{}`, ``} {
		do("POST", "/api/sources/main/rename", body, 400)
	}
	// 同じ名前への変更は何も変えない（200）。失敗のあとも main は残っている。
	do("POST", "/api/sources/main/rename", `{"name":"main"}`, 200)
	do("GET", "/api/sources/main", "", 200)
	// 独自ヘッダーが要り、POST だけ。
	r := httptest.NewRequest("POST", "/api/sources/main/rename", strings.NewReader(`{"name":"x"}`))
	w := httptest.NewRecorder()
	api.ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatal(w.Code)
	}
	get := httptest.NewRecorder()
	api.ServeHTTP(get, httptest.NewRequest("GET", "/api/sources/main/rename", nil))
	if get.Code != 405 {
		t.Fatal(get.Code)
	}
	// handwritten names and src-… names can be renamed too, and a source can take a name that is a prefix of the path words ("rename").
	do("POST", "/api/sources/main/rename", `{"name":"rename"}`, 200)
	do("POST", "/api/sources/rename/rename", `{"name":"main"}`, 200)
}
