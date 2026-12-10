package sceneids

import (
	"errors"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/teru358/irl-live-keeper/internal/settings"
)

// sortedEntries は並びを見ずに比べるため、鍵の順に並べた写しを返す。
func sortedEntries(es []Entry) []Entry {
	out := append([]Entry{}, es...)
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Item != b.Item {
			return a.Item < b.Item
		}
		if a.Row != b.Row {
			return a.Row < b.Row
		}
		if a.Name != b.Name {
			return a.Name < b.Name
		}
		return a.UUID < b.UUID
	})
	return out
}

func eqEntries(t *testing.T, got, want []Entry) {
	t.Helper()
	g, w := sortedEntries(got), sortedEntries(want)
	if !reflect.DeepEqual(g, w) {
		t.Errorf("記録が違う\n got: %+v\nwant: %+v", g, w)
	}
}

// 第5.2節の例のとおりの JSON を読める。
const specJSON = `{"version":1,
 "target":{"host":"127.0.0.1","port":4455,"collection":"配信用"},
 "entries":[
  {"item":"standby","name":"⚠回線待機中","uuid":"u1"},
  {"item":"start","name":"オープニング","uuid":"u2"},
  {"item":"fallback.scene","row":"ゲーム","name":"ゲーム","uuid":"u3"},
  {"item":"fallback.fallback","row":"ゲーム","name":"⚠ゲーム待機","uuid":"u4"}
 ],
 "writing":{
  "id":7,
  "before":{"standby":"⚠回線待機中","start":"オープニング","fallbacks":[{"scene":"ゲーム","fallback":"⚠ゲーム待機"}]},
  "after":{"standby":"⚠回線待機中","start":"オープニング","fallbacks":[{"scene":"ゲーム2","fallback":"⚠ゲーム待機"}]},
  "changes":[
   {"item":"fallback.scene","row":"ゲーム","row_after":"ゲーム2","from":"ゲーム","to":"ゲーム2","uuid":"u3"},
   {"item":"fallback.fallback","row":"ゲーム","row_after":"ゲーム2","from":"⚠ゲーム待機","to":"⚠ゲーム待機","uuid":"u4"}
  ]}}`

func TestParse_specExample(t *testing.T) {
	f, err := Parse([]byte(specJSON))
	if err != nil {
		t.Fatal(err)
	}
	if f.Target != (Target{Host: "127.0.0.1", Port: 4455, Collection: "配信用"}) {
		t.Errorf("target = %+v", f.Target)
	}
	eqEntries(t, f.Entries, []Entry{
		{ItemStandby, "", "⚠回線待機中", "u1"},
		{ItemStart, "", "オープニング", "u2"},
		{ItemFallbackScene, "ゲーム", "ゲーム", "u3"},
		{ItemFallbackFallback, "ゲーム", "⚠ゲーム待機", "u4"},
	})
	w := f.Writing
	if w == nil || w.ID != 7 || len(w.Changes) != 2 {
		t.Fatalf("writing = %+v", w)
	}
	if w.After.Fallbacks[0].Scene != "ゲーム2" || w.Changes[0].RowAfter != "ゲーム2" || w.Changes[1].From != w.Changes[1].To {
		t.Errorf("writing の中身が違う: %+v", w)
	}
}

func TestMarshal_roundTrip(t *testing.T) {
	f, err := Parse([]byte(specJSON))
	if err != nil {
		t.Fatal(err)
	}
	b, err := Marshal(f)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), `\u`) {
		t.Errorf("日本語や記号が escape されている: %s", b)
	}
	g, err := Parse(b)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(f, g) {
		t.Errorf("往復で変わった\n %+v\n %+v", f, g)
	}
}

func TestMarshal_emptyIsArrays(t *testing.T) {
	b, err := Marshal(File{Target: Target{Host: "h", Port: 1, Collection: "c"}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"entries":[]`) || strings.Contains(string(b), "writing") {
		t.Errorf("空の書き出しが違う: %s", b)
	}
	b, _ = Marshal(File{Writing: &Writing{ID: 1}})
	if !strings.Contains(string(b), `"changes":[]`) || !strings.Contains(string(b), `"fallbacks":[]`) {
		t.Errorf("控えの空が [] でない: %s", b)
	}
	// 待機・開始時のシーンの行の鍵は出ない
	b, _ = Marshal(File{Entries: []Entry{{Item: ItemStandby, Name: "A", UUID: "u"}}})
	if strings.Contains(string(b), `"row"`) {
		t.Errorf("standby に row が出ている: %s", b)
	}
}

func TestParse_broken(t *testing.T) {
	cases := []struct {
		name string
		in   string
		is   error
	}{
		{"記録のファイルがない（空）", ``, nil},
		{"壊れている", `{"version":1,`, nil},
		{"JSON でない", `hello`, nil},
		{"版が違う", `{"version":2,"target":{},"entries":[]}`, ErrVersion},
		{"版がない", `{"target":{},"entries":[]}`, ErrVersion},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := Parse([]byte(c.in))
			if err == nil {
				t.Fatal("誤りを返すはず")
			}
			if c.is != nil && !errors.Is(err, c.is) {
				t.Errorf("err = %v, want %v", err, c.is)
			}
		})
	}
}

func TestParse_entries(t *testing.T) {
	parse := func(entries string) []Entry {
		t.Helper()
		f, err := Parse([]byte(`{"version":1,"target":{},"entries":[` + entries + `]}`))
		if err != nil {
			t.Fatal(err)
		}
		return f.Entries
	}
	t.Run("同じ鍵の記録が重なる standby は2つとも捨てる", func(t *testing.T) {
		got := parse(`{"item":"standby","name":"A","uuid":"u1"},{"item":"standby","name":"B","uuid":"u2"},{"item":"start","name":"S","uuid":"u3"}`)
		eqEntries(t, got, []Entry{{ItemStart, "", "S", "u3"}})
	})
	t.Run("standby・start の鍵は item だけ: row が違う重複も両方捨てる", func(t *testing.T) {
		got := parse(`{"item":"standby","name":"A","uuid":"u1"},{"item":"standby","row":"X","name":"A","uuid":"u2"},` +
			`{"item":"start","row":"Y","name":"S","uuid":"u3"},{"item":"start","name":"S","uuid":"u4"},` +
			`{"item":"fallback.scene","row":"G","name":"G","uuid":"u5"}`)
		eqEntries(t, got, []Entry{{ItemFallbackScene, "G", "G", "u5"}})
	})
	t.Run("standby の記録の row は空にそろえる", func(t *testing.T) {
		got := parse(`{"item":"standby","row":"X","name":"A","uuid":"u1"}`)
		eqEntries(t, got, []Entry{{ItemStandby, "", "A", "u1"}})
	})
	t.Run("同じ鍵の記録が重なる 待機先は (item,row) の鍵だけ捨てる", func(t *testing.T) {
		got := parse(`{"item":"fallback.scene","row":"G","name":"G","uuid":"u1"},` +
			`{"item":"fallback.scene","row":"G","name":"G","uuid":"u2"},` +
			`{"item":"fallback.fallback","row":"G","name":"F","uuid":"u3"},` +
			`{"item":"fallback.scene","row":"H","name":"H","uuid":"u4"}`)
		eqEntries(t, got, []Entry{
			{ItemFallbackFallback, "G", "F", "u3"},
			{ItemFallbackScene, "H", "H", "u4"},
		})
	})
	t.Run("違う鍵の記録が同じ名前・同じ UUID を持つのはふつうに読める", func(t *testing.T) {
		got := parse(`{"item":"fallback.fallback","row":"G1","name":"F","uuid":"uf"},` +
			`{"item":"fallback.fallback","row":"G2","name":"F","uuid":"uf"},` +
			`{"item":"standby","name":"F","uuid":"uf"}`)
		if len(got) != 3 {
			t.Errorf("3件のはず: %+v", got)
		}
	})
	t.Run("知らない項目と UUID の空は捨てる", func(t *testing.T) {
		got := parse(`{"item":"scene_rules","name":"X","uuid":"u"},{"item":"standby","name":"A","uuid":""},{"item":"start","name":"S","uuid":"u2"}`)
		eqEntries(t, got, []Entry{{ItemStart, "", "S", "u2"}})
	})
}

func names(standby, start string, rows ...[2]string) settings.SceneNames {
	n := settings.SceneNames{Standby: standby, Start: start, Fallbacks: []settings.SceneNameRow{}}
	for _, r := range rows {
		n.Fallbacks = append(n.Fallbacks, settings.SceneNameRow{Scene: r[0], Fallback: r[1]})
	}
	return n
}

var tgt = Target{Host: "h", Port: 4455, Collection: "c"}

func TestApplyWriting(t *testing.T) {
	t.Run("名前を替える（行の鍵も row_after へ）", func(t *testing.T) {
		es := []Entry{
			{ItemStandby, "", "A", "u1"},
			{ItemFallbackScene, "G", "G", "u2"},
			{ItemFallbackFallback, "G", "F", "u3"},
			{ItemFallbackScene, "H", "H", "u4"},
		}
		w := Writing{Changes: []Change{
			{ItemStandby, "", "", "A", "B", "u1"},
			{ItemFallbackScene, "G", "G2", "G", "G2", "u2"},
			{ItemFallbackFallback, "G", "G2", "F", "F", "u3"},
		}}
		eqEntries(t, ApplyWriting(es, w), []Entry{
			{ItemStandby, "", "B", "u1"},
			{ItemFallbackScene, "G2", "G2", "u2"},
			{ItemFallbackFallback, "G2", "F", "u3"},
			{ItemFallbackScene, "H", "H", "u4"},
		})
	})
	t.Run("入れ替えは移す前の記録からまとめて作り直す（上書きしない）", func(t *testing.T) {
		es := []Entry{
			{ItemFallbackScene, "G1", "G1", "u1"},
			{ItemFallbackFallback, "G1", "F1", "uf1"},
			{ItemFallbackScene, "G2", "G2", "u2"},
			{ItemFallbackFallback, "G2", "F2", "uf2"},
		}
		w := Writing{Changes: []Change{
			{ItemFallbackScene, "G1", "G2", "G1", "G2", "u1"},
			{ItemFallbackFallback, "G1", "G2", "F1", "F1", "uf1"},
			{ItemFallbackScene, "G2", "G1", "G2", "G1", "u2"},
			{ItemFallbackFallback, "G2", "G1", "F2", "F2", "uf2"},
		}}
		eqEntries(t, ApplyWriting(es, w), []Entry{
			{ItemFallbackScene, "G2", "G2", "u1"},
			{ItemFallbackFallback, "G2", "F1", "uf1"},
			{ItemFallbackScene, "G1", "G1", "u2"},
			{ItemFallbackFallback, "G1", "F2", "uf2"},
		})
	})
	t.Run("玉突き G1→G2、G2→G3", func(t *testing.T) {
		es := []Entry{
			{ItemFallbackScene, "G1", "G1", "u1"},
			{ItemFallbackFallback, "G1", "F1", "uf1"},
			{ItemFallbackScene, "G2", "G2", "u2"},
			{ItemFallbackFallback, "G2", "F2", "uf2"},
		}
		w := Writing{Changes: []Change{
			{ItemFallbackScene, "G1", "G2", "G1", "G2", "u1"},
			{ItemFallbackFallback, "G1", "G2", "F1", "F1", "uf1"},
			{ItemFallbackScene, "G2", "G3", "G2", "G3", "u2"},
			{ItemFallbackFallback, "G2", "G3", "F2", "F2", "uf2"},
		}}
		eqEntries(t, ApplyWriting(es, w), []Entry{
			{ItemFallbackScene, "G2", "G2", "u1"},
			{ItemFallbackFallback, "G2", "F1", "uf1"},
			{ItemFallbackScene, "G3", "G3", "u2"},
			{ItemFallbackFallback, "G3", "F2", "uf2"},
		})
	})
	t.Run("changes がなければそのまま", func(t *testing.T) {
		es := []Entry{{ItemStandby, "", "A", "u1"}}
		eqEntries(t, ApplyWriting(es, Writing{}), es)
	})
}

func TestStartup(t *testing.T) {
	es := []Entry{
		{ItemStandby, "", "A", "u1"},
		{ItemFallbackScene, "G", "G", "u2"},
		{ItemFallbackFallback, "G", "F", "u3"},
		{ItemFallbackScene, "H", "H", "u4"},
	}
	before := names("A", "S", [2]string{"G", "F"}, [2]string{"H", "F"})
	after := names("B", "S", [2]string{"G2", "F"}, [2]string{"H", "F"})
	w := &Writing{ID: 3, Before: before, After: after, Changes: []Change{
		{ItemStandby, "", "", "A", "B", "u1"},
		{ItemFallbackScene, "G", "G2", "G", "G2", "u2"},
		{ItemFallbackFallback, "G", "G2", "F", "F", "u3"},
	}}
	file := File{Target: tgt, Entries: es, Writing: w}

	t.Run("対象が違えば記録と控えを全部捨てる", func(t *testing.T) {
		for _, c := range []struct {
			name string
			t    Target
		}{
			{"host", Target{"other", 4455, "c"}},
			{"port", Target{"h", 4456, "c"}},
			{"collection", Target{"h", 4455, "other"}},
		} {
			got, res := Startup(file, c.t, before)
			if res != StartupTargetChanged || len(got.Entries) != 0 || got.Writing != nil || got.Target != c.t {
				t.Errorf("%s: res=%v got=%+v", c.name, res, got)
			}
		}
	})
	t.Run("記録のファイルがない（ゼロ値）は空の記録", func(t *testing.T) {
		got, res := Startup(File{}, tgt, before)
		if res != StartupNone || len(got.Entries) != 0 || got.Writing != nil || got.Target != tgt {
			t.Errorf("res=%v got=%+v", res, got)
		}
	})
	t.Run("控えがなければそのまま", func(t *testing.T) {
		got, res := Startup(File{Target: tgt, Entries: es}, tgt, before)
		if res != StartupNone {
			t.Errorf("res = %v", res)
		}
		eqEntries(t, got.Entries, es)
	})
	t.Run("要約が after と同じ: 控えのとおりに移して控えを消す", func(t *testing.T) {
		got, res := Startup(file, tgt, after)
		if res != StartupApplied || got.Writing != nil {
			t.Fatalf("res=%v writing=%+v", res, got.Writing)
		}
		eqEntries(t, got.Entries, []Entry{
			{ItemStandby, "", "B", "u1"},
			{ItemFallbackScene, "G2", "G2", "u2"},
			{ItemFallbackFallback, "G2", "F", "u3"},
			{ItemFallbackScene, "H", "H", "u4"},
		})
	})
	t.Run("要約が before と同じ: 控えを消すだけ", func(t *testing.T) {
		got, res := Startup(file, tgt, before)
		if res != StartupNotWritten || got.Writing != nil {
			t.Fatalf("res=%v writing=%+v", res, got.Writing)
		}
		eqEntries(t, got.Entries, es)
	})
	t.Run("どちらでもない: 控えを消し、changes に関わる項目の記録を捨てる", func(t *testing.T) {
		hand := names("A", "S", [2]string{"G", "F9"}, [2]string{"H", "F"})
		got, res := Startup(file, tgt, hand)
		if res != StartupDiverged || got.Writing != nil {
			t.Fatalf("res=%v writing=%+v", res, got.Writing)
		}
		// standby、G の2つ（書く前の鍵）が捨てられ、H は残る
		eqEntries(t, got.Entries, []Entry{{ItemFallbackScene, "H", "H", "u4"}})
	})
	t.Run("どちらでもない: 書いたあとの鍵（row_after）の記録も捨てる", func(t *testing.T) {
		f := File{Target: tgt, Entries: append(append([]Entry{}, es...), Entry{ItemFallbackFallback, "G2", "X", "ux"}), Writing: w}
		got, _ := Startup(f, tgt, names("Z", "S"))
		eqEntries(t, got.Entries, []Entry{{ItemFallbackScene, "H", "H", "u4"}})
	})
	t.Run("同じ鍵の重なりは起動のときも捨てたまま", func(t *testing.T) {
		f := File{Target: tgt, Entries: []Entry{{ItemStandby, "", "A", "u1"}, {ItemStandby, "", "B", "u2"}}}
		got, _ := Startup(f, tgt, before)
		if len(got.Entries) != 0 {
			t.Errorf("got %+v", got.Entries)
		}
	})
}
