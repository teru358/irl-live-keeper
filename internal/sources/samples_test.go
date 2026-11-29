package sources

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/teru358/irl-live-keeper/internal/core"
)

// samples/sources/*.yaml（配るサンプル）は、本体の読み込み（sources.yaml の読み込みと本文の検査）を通らなければならない。
// cam1・cam2 がある設定を前提にしたサンプルなので、その2台のスナップショットで検査する。
func TestSampleSourcesLoad(t *testing.T) {
	files, err := filepath.Glob("../../samples/sources/*.yaml")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"line-status", "standby-notice", "clock", "bad-line-banner"}
	if len(files) < len(want) {
		t.Fatalf("サンプルが足りない: %v", files)
	}
	snapshot := core.Snapshot{Cameras: []core.CameraStatus{{ID: "cam1", Name: "カメラ1"}, {ID: "cam2", Name: "カメラ2"}}}
	load := func(t *testing.T, raw string) []Source {
		t.Helper()
		store := &Store{Path: filepath.Join(t.TempDir(), "sources.yaml")}
		if err := os.WriteFile(store.Path, []byte(raw), 0o600); err != nil {
			t.Fatal(err)
		}
		var list []Source
		var readErr error
		if err := store.Transaction(snapshot, func(l []Source, e error) ([]Source, bool) {
			list, readErr = l, e
			return nil, false
		}); err != nil {
			t.Fatal(err)
		}
		if readErr != nil {
			t.Fatalf("sources.yaml として読めない: %v", readErr)
		}
		return list
	}

	var all strings.Builder
	names := map[string]string{}
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		// 1つのファイルは1つのソース。ほかのソースの後ろにそのまま足せるよう、改行で終わる。
		list := load(t, string(raw))
		if len(list) != 1 {
			t.Errorf("%s: ソースが %d 件ある（1件のはず）", f, len(list))
			continue
		}
		s := list[0]
		if s.Broken != nil {
			t.Errorf("%s: 本文の検査に通らない: %v", f, s.Broken)
		}
		if err := s.Validate(snapshot); err != nil {
			t.Errorf("%s: %v", f, err)
		}
		if base := strings.TrimSuffix(filepath.Base(f), ".yaml"); s.Name != base {
			t.Errorf("%s: name %q がファイル名と違う", f, s.Name)
		}
		if other, dup := names[s.Name]; dup {
			t.Errorf("name %q が %s と %s で重なっている", s.Name, other, f)
		}
		names[s.Name] = f
		if strings.TrimSpace(s.Title) == "" || s.OBSWidth < 1 || s.OBSHeight < 1 {
			t.Errorf("%s: 表示名と大きさが要る", f)
		}
		if !strings.HasSuffix(string(raw), "\n") {
			t.Errorf("%s: 末尾が改行でない", f)
		}
		all.Write(raw)
	}
	for _, n := range want {
		if _, ok := names[n]; !ok {
			t.Errorf("サンプル %s がない", n)
		}
	}
	// 全部を1つの sources.yaml に足しても読める（README の使い方）。
	if list := load(t, all.String()); len(list) != len(files) {
		t.Errorf("まとめて読むと %d 件（%d 件のはず）", len(list), len(files))
	}
}
