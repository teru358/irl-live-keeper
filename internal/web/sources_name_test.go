package web

import (
	"encoding/json"
	"github.com/teru358/irl-live-keeper/internal/sources"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestSourcesCreateWithoutNameGeneratesOne(t *testing.T) {
	b := &sourcesBackend{store: sources.Store{Path: filepath.Join(t.TempDir(), "sources.yaml")}}
	h := apiHandler(b, nil)
	call := func(method, path, body string, want int) string {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set(headerName, "1")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s %s: %d %s", method, path, body, w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	// handwritten and old-style names stay and are skipped over: source1 and src-… are taken, so the next is source2... source<N> is the smallest unused.
	call("POST", "/api/sources", `{"name":"source2","title":"t","body":"ok"}`, 201)
	call("POST", "/api/sources", `{"name":"src-abc123","title":"t","body":"ok"}`, 201)
	answers := map[string]bool{}
	for i := 0; i < 5; i++ {
		var answer struct {
			OK   bool
			Name string
		}
		if err := json.Unmarshal([]byte(call("POST", "/api/sources", `{"title":"回線","body":"ok"}`, 201)), &answer); err != nil || !answer.OK || answer.Name != []string{"source1", "source3", "source4", "source5", "source6"}[i] {
			t.Fatal(err, answer)
		}
		answers[answer.Name] = true
	}
	var list struct{ Sources []sources.Source }
	if err := json.Unmarshal([]byte(call("GET", "/api/sources", "", 200)), &list); err != nil || len(list.Sources) != 7 {
		t.Fatal(err, list)
	}
	seen := map[string]bool{}
	for _, src := range list.Sources {
		if !sources.NamePattern.MatchString(src.Name) || seen[src.Name] {
			t.Fatalf("bad source %+v", src)
		}
		seen[src.Name] = true
		if src.Title == "t" {
			continue
		}
		if src.Title != "回線" {
			t.Fatalf("bad source %+v", src)
		}
		if !answers[src.Name] {
			t.Fatalf("the answer of the POST did not carry the name %q", src.Name)
		}
	}
	// 表示名が空（空白だけも）なら、POST も PUT も 422 で title の欄の誤り。名前は変えられない。
	for _, body := range []string{`{"body":"ok"}`, `{"title":"  ","body":"ok"}`} {
		if got := call("POST", "/api/sources", body, 422); !strings.Contains(got, `"sources.title_empty"`) {
			t.Fatal(got)
		}
	}
	name := "source1"
	if got := call("PUT", "/api/sources/"+name, `{"name":"`+name+`","body":"ok"}`, 422); !strings.Contains(got, `"sources.title_empty"`) {
		t.Fatal(got)
	}
	call("PUT", "/api/sources/"+name, `{"name":"`+name+`","title":"直した","body":"ok"}`, 200)
	call("PUT", "/api/sources/"+name, `{"name":"other","title":"直した","body":"ok"}`, 422)
	// 名前を送ってきたときは、今までどおり検べて、そのまま使う。
	call("POST", "/api/sources", `{"name":"mine","title":"t","body":"ok"}`, 201)
	call("POST", "/api/sources", `{"name":"mine","title":"t","body":"ok"}`, 409)
}
