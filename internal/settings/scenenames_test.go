package settings

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/teru358/irl-live-keeper/internal/config"
)

// namesSrc は、base に obs と on_stream_start を足した、シーンの名前だけが違う設定を作る。
func namesSrc(standby string, startEnabled bool, start string, rows ...[2]string) []byte {
	var b strings.Builder
	b.WriteString(base)
	b.WriteString("obs:\n  standby_scene: " + quoteYAML(standby) + "\n")
	if len(rows) == 0 {
		b.WriteString("  scene_fallbacks: []\n")
	} else {
		b.WriteString("  scene_fallbacks:\n")
		for _, r := range rows {
			b.WriteString("    - scene: " + quoteYAML(r[0]) + "\n      fallback: " + quoteYAML(r[1]) + "\n")
		}
	}
	b.WriteString("on_stream_start:\n  enabled: ")
	if startEnabled {
		b.WriteString("true")
	} else {
		b.WriteString("false")
	}
	b.WriteString("\n  scene: " + quoteYAML(start) + "\n")
	return []byte(b.String())
}

func quoteYAML(s string) string {
	out, _ := json.Marshal(s)
	return string(out)
}

func namesOf(t *testing.T, src []byte) SceneNames {
	t.Helper()
	cfg, err := config.Parse(src)
	if err != nil {
		t.Fatalf("設定を読めない: %v", err)
	}
	return SceneNamesOf(cfg)
}

func TestSceneNamesOf_要約の並びと中身(t *testing.T) {
	cases := []struct {
		name string
		src  []byte
		want SceneNames
	}{
		{"空の待機と行なし", namesSrc("", false, ""), SceneNames{Fallbacks: []SceneNameRow{}}},
		{"待機と開始時と2行", namesSrc("待機", true, "開始", [2]string{"A", "B"}, [2]string{"C", "D"}),
			SceneNames{Standby: "待機", Start: "開始", Fallbacks: []SceneNameRow{{"A", "B"}, {"C", "D"}}}},
		{"無効の開始時のシーンも入る", namesSrc("待機", false, "開始", [2]string{"A", "B"}),
			SceneNames{Standby: "待機", Start: "開始", Fallbacks: []SceneNameRow{{"A", "B"}}}},
		{"行の並べ替えで並びが変わる", namesSrc("待機", false, "", [2]string{"C", "D"}, [2]string{"A", "B"}),
			SceneNames{Standby: "待機", Fallbacks: []SceneNameRow{{"C", "D"}, {"A", "B"}}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := namesOf(t, tc.src)
			if !got.Equal(tc.want) {
				t.Fatalf("got %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestSceneNames_Equal(t *testing.T) {
	a := namesOf(t, namesSrc("待機", true, "開始", [2]string{"A", "B"}, [2]string{"C", "D"}))
	same := namesOf(t, namesSrc("待機", true, "開始", [2]string{"A", "B"}, [2]string{"C", "D"}))
	if !a.Equal(same) {
		t.Fatal("同じ設定の要約が等しくない")
	}
	for name, src := range map[string][]byte{
		"行を足す":       namesSrc("待機", true, "開始", [2]string{"A", "B"}, [2]string{"C", "D"}, [2]string{"E", "F"}),
		"行を消す":       namesSrc("待機", true, "開始", [2]string{"A", "B"}),
		"行を並べ替える":    namesSrc("待機", true, "開始", [2]string{"C", "D"}, [2]string{"A", "B"}),
		"fallback":   namesSrc("待機", true, "開始", [2]string{"A", "B"}, [2]string{"C", "X"}),
		"待機":         namesSrc("待機2", true, "開始", [2]string{"A", "B"}, [2]string{"C", "D"}),
		"開始時":        namesSrc("待機", true, "開始2", [2]string{"A", "B"}, [2]string{"C", "D"}),
		"前後の空白は別の名前": namesSrc("待機", true, "開始 ", [2]string{"A", "B"}, [2]string{"C", "D"}),
	} {
		if a.Equal(namesOf(t, src)) {
			t.Errorf("%s: 違う要約が等しい", name)
		}
	}
	// nil と空の行は同じ
	if !(SceneNames{}).Equal(SceneNames{Fallbacks: []SceneNameRow{}}) {
		t.Error("nil と空が違う")
	}
}

func TestSceneNames_JSONの形(t *testing.T) {
	n := namesOf(t, namesSrc("待機", false, "", [2]string{"A", "B"}))
	b, err := json.Marshal(n)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(b), `{"standby":"待機","start":"","fallbacks":[{"scene":"A","fallback":"B"}]}`; got != want {
		t.Fatalf("got %s, want %s", got, want)
	}
	b, _ = json.Marshal(namesOf(t, namesSrc("", false, "")))
	if !strings.Contains(string(b), `"fallbacks":[]`) {
		t.Fatalf("空の行が [] でない: %s", b)
	}
	var back SceneNames
	if err = json.Unmarshal(b, &back); err != nil || !back.Equal(namesOf(t, namesSrc("", false, ""))) {
		t.Fatalf("読み戻せない: %v", err)
	}
}

func TestApplySceneNames(t *testing.T) {
	rows := func(r ...[2]string) []SceneNameRow {
		out := make([]SceneNameRow, 0, len(r))
		for _, x := range r {
			out = append(out, SceneNameRow{x[0], x[1]})
		}
		return out
	}
	cases := []struct {
		name   string
		src    []byte
		after  SceneNames
		expect []byte // 期待する設定（要約だけを比べる）
	}{
		{
			name:   "待機の改名",
			src:    namesSrc("待機", true, "開始", [2]string{"A", "B"}),
			after:  SceneNames{Standby: "待機2", Start: "開始", Fallbacks: rows([2]string{"A", "B"})},
			expect: namesSrc("待機2", true, "開始", [2]string{"A", "B"}),
		},
		{
			name:   "開始時のシーンの改名",
			src:    namesSrc("待機", true, "開始", [2]string{"A", "B"}),
			after:  SceneNames{Standby: "待機", Start: "開始2", Fallbacks: rows([2]string{"A", "B"})},
			expect: namesSrc("待機", true, "開始2", [2]string{"A", "B"}),
		},
		{
			name:   "無効の開始時のシーンも改名できる",
			src:    namesSrc("待機", false, "開始", [2]string{"A", "B"}),
			after:  SceneNames{Standby: "待機", Start: "開始2", Fallbacks: rows([2]string{"A", "B"})},
			expect: namesSrc("待機", false, "開始2", [2]string{"A", "B"}),
		},
		{
			name:   "行の scene の改名",
			src:    namesSrc("待機", false, "", [2]string{"A", "B"}, [2]string{"C", "D"}),
			after:  SceneNames{Standby: "待機", Fallbacks: rows([2]string{"A", "B"}, [2]string{"C2", "D"})},
			expect: namesSrc("待機", false, "", [2]string{"A", "B"}, [2]string{"C2", "D"}),
		},
		{
			name:   "行の fallback の改名",
			src:    namesSrc("待機", false, "", [2]string{"A", "B"}, [2]string{"C", "D"}),
			after:  SceneNames{Standby: "待機", Fallbacks: rows([2]string{"A", "B2"}, [2]string{"C", "D"})},
			expect: namesSrc("待機", false, "", [2]string{"A", "B2"}, [2]string{"C", "D"}),
		},
		{
			name:   "行の scene どうしの入れ替え（G1⇄G2）",
			src:    namesSrc("待機", false, "", [2]string{"G1", "X"}, [2]string{"G2", "Y"}),
			after:  SceneNames{Standby: "待機", Fallbacks: rows([2]string{"G2", "X"}, [2]string{"G1", "Y"})},
			expect: namesSrc("待機", false, "", [2]string{"G2", "X"}, [2]string{"G1", "Y"}),
		},
		{
			name:   "行の scene の玉突き（G2→G3、G1→G2）",
			src:    namesSrc("待機", false, "", [2]string{"G1", "X"}, [2]string{"G2", "Y"}),
			after:  SceneNames{Standby: "待機", Fallbacks: rows([2]string{"G2", "X"}, [2]string{"G3", "Y"})},
			expect: namesSrc("待機", false, "", [2]string{"G2", "X"}, [2]string{"G3", "Y"}),
		},
		{
			name:   "同じ名前が待機と行の fallback にあるとき、指した所だけ替わる",
			src:    namesSrc("待機", false, "", [2]string{"A", "待機"}, [2]string{"C", "待機"}),
			after:  SceneNames{Standby: "待機2", Fallbacks: rows([2]string{"A", "待機"}, [2]string{"C", "待機"})},
			expect: namesSrc("待機2", false, "", [2]string{"A", "待機"}, [2]string{"C", "待機"}),
		},
		{
			name:   "同じ名前の行の fallback の片方だけを替える",
			src:    namesSrc("待機", false, "", [2]string{"A", "待機"}, [2]string{"C", "待機"}),
			after:  SceneNames{Standby: "待機", Fallbacks: rows([2]string{"A", "待機"}, [2]string{"C", "待機2"})},
			expect: namesSrc("待機", false, "", [2]string{"A", "待機"}, [2]string{"C", "待機2"}),
		},
		{
			name:   "開始時と行の fallback が同じ名前で、開始時だけ替わる",
			src:    namesSrc("待機", true, "S", [2]string{"A", "S"}),
			after:  SceneNames{Standby: "待機", Start: "S2", Fallbacks: rows([2]string{"A", "S"})},
			expect: namesSrc("待機", true, "S2", [2]string{"A", "S"}),
		},
		{
			name:   "引用が要る名前",
			src:    namesSrc("待機", false, "", [2]string{"A", "B"}),
			after:  SceneNames{Standby: "yes", Fallbacks: rows([2]string{"# 名前", "a: b"})},
			expect: namesSrc("yes", false, "", [2]string{"# 名前", "a: b"}),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			before := namesOf(t, tc.src)
			out, err := ApplySceneNames(tc.src, before, tc.after)
			if err != nil {
				t.Fatalf("誤り: %v", err)
			}
			got, want := namesOf(t, out), namesOf(t, tc.expect)
			if !got.Equal(want) || !got.Equal(tc.after) {
				t.Fatalf("got %+v, want %+v", got, want)
			}
			// 名前以外（カメラなど）は変わらない
			a, _ := config.Parse(tc.src)
			b, _ := config.Parse(out)
			a.OBS.StandbyScene, b.OBS.StandbyScene = "", ""
			a.OBS.SceneFallbacks, b.OBS.SceneFallbacks = nil, nil
			a.OnStreamStart.Scene, b.OnStreamStart.Scene = "", ""
			if len(a.Cameras) != len(b.Cameras) || a.OBS.Host != b.OBS.Host || a.OnStreamStart.Enabled != b.OnStreamStart.Enabled {
				t.Fatal("名前以外が変わった")
			}
		})
	}
}

func TestApplySceneNames_前提が変わった(t *testing.T) {
	src := namesSrc("待機", false, "", [2]string{"A", "B"})
	before := namesOf(t, src)
	after := SceneNames{Standby: "待機2", Fallbacks: []SceneNameRow{{"A", "B"}}}
	for name, human := range map[string][]byte{
		"待機を人が直した":    namesSrc("手直し", false, "", [2]string{"A", "B"}),
		"行の fallback": namesSrc("待機", false, "", [2]string{"A", "手直し"}),
		"行を足した":       namesSrc("待機", false, "", [2]string{"A", "B"}, [2]string{"C", "D"}),
		"開始時のシーン":     namesSrc("待機", false, "手直し", [2]string{"A", "B"}),
	} {
		out, err := ApplySceneNames(human, before, after)
		if !errors.Is(err, ErrSceneNamesChanged) {
			t.Errorf("%s: err = %v", name, err)
		}
		if out != nil {
			t.Errorf("%s: バイト列を返した", name)
		}
	}
}

func TestApplySceneNames_行の数が違えば誤り(t *testing.T) {
	src := namesSrc("待機", false, "", [2]string{"A", "B"})
	before := namesOf(t, src)
	for name, after := range map[string]SceneNames{
		"増える": {Standby: "待機", Fallbacks: []SceneNameRow{{"A", "B"}, {"C", "D"}}},
		"減る":  {Standby: "待機"},
	} {
		out, err := ApplySceneNames(src, before, after)
		if !errors.Is(err, ErrSceneNamesShape) || out != nil {
			t.Errorf("%s: out=%q err=%v", name, out, err)
		}
	}
	// before と after の行数が同じでも、src が違えば前提が変わった
	if _, err := ApplySceneNames(namesSrc("待機", false, ""), before, before); !errors.Is(err, ErrSceneNamesChanged) {
		t.Errorf("err = %v", err)
	}
}

func TestApplySceneNames_変える所がなければ入力と同じ(t *testing.T) {
	src := []byte(string(namesSrc("待機", true, "開始", [2]string{"A", "B"})) + "# 最後のコメント\n")
	n := namesOf(t, src)
	out, err := ApplySceneNames(src, n, n)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(out, src) {
		t.Fatal("入力と違うバイト列")
	}
	out[0] = 'X'
	if src[0] == 'X' {
		t.Fatal("入力と同じ配列を返した")
	}
}

func TestApplySceneNames_検証に通らない名前は誤り(t *testing.T) {
	src := namesSrc("待機", false, "", [2]string{"A", "B"}, [2]string{"C", "D"})
	before := namesOf(t, src)
	// 行の scene が重なる
	out, err := ApplySceneNames(src, before, SceneNames{Standby: "待機", Fallbacks: []SceneNameRow{{"A", "B"}, {"A", "D"}}})
	if err == nil || out != nil {
		t.Fatalf("out=%q err=%v", out, err)
	}
	if errors.Is(err, ErrSceneNamesChanged) {
		t.Fatal("前提が変わったではない")
	}
}

// コメントと並び（キーの順、空行）が残る。
func TestApplySceneNames_ゴールデン(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("testdata", "scene_names.in.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	before := namesOf(t, src)
	if len(before.Fallbacks) != 3 {
		t.Fatalf("入力の行の数 %d", len(before.Fallbacks))
	}
	// 待機の改名、開始時の改名、G1⇄G2 の入れ替え（G2 の fallback は G3 のまま）、G4 の fallback の改名
	after := SceneNames{
		Standby: "⚠待機",
		Start:   "オープニング2",
		Fallbacks: []SceneNameRow{
			{"G2", "⚠回線待機中"},
			{"G1", "G3"},
			{"G4", "G6"},
		},
	}
	got, err := ApplySceneNames(src, before, after)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join("testdata", "scene_names.golden")
	if os.Getenv("UPDATE_GOLDEN") == "1" {
		if err = os.WriteFile(path, got, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("ゴールデン不一致\n%s", got)
	}
	if !namesOf(t, got).Equal(after) {
		t.Fatal("読み直した要約が after と違う")
	}
}
