package sceneids

import (
	"fmt"
	"reflect"
	"sort"
	"testing"

	"github.com/teru358/irl-live-keeper/internal/config"
	"github.com/teru358/irl-live-keeper/internal/scenemap"
	"github.com/teru358/irl-live-keeper/internal/settings"
)

// mp は (uuid, 名前) の並びから地図を作る。
func mp(pairs ...string) *scenemap.Map {
	m := &scenemap.Map{Collection: "c", Scenes: map[string]scenemap.Container{}}
	for i := 0; i+1 < len(pairs); i += 2 {
		m.Scenes[pairs[i]] = scenemap.Container{Name: pairs[i+1]}
	}
	return m
}

func sb(name, uuid string) Entry { return Entry{ItemStandby, "", name, uuid} }
func st(name, uuid string) Entry { return Entry{ItemStart, "", name, uuid} }
func fs(row, uuid string) Entry  { return Entry{ItemFallbackScene, row, row, uuid} }
func ff(row, name, uuid string) Entry {
	return Entry{ItemFallbackFallback, row, name, uuid}
}

// 候補の短い書き方。
func cStandby(from, to, uuid string) Change { return Change{ItemStandby, "", "", from, to, uuid} }
func cStart(from, to, uuid string) Change   { return Change{ItemStart, "", "", from, to, uuid} }
func cScene(row, rowAfter, uuid string) Change {
	return Change{ItemFallbackScene, row, rowAfter, row, rowAfter, uuid}
}
func cFallback(row, rowAfter, from, to, uuid string) Change {
	return Change{ItemFallbackFallback, row, rowAfter, from, to, uuid}
}

func noteStrings(ns []Note) []string {
	var out []string
	for _, n := range ns {
		switch n.Kind {
		case NoteRebuilt:
			out = append(out, "rebuilt:"+n.Name)
		case NoteTaken:
			out = append(out, "taken:"+n.Name)
		case NoteConflict:
			out = append(out, "conflict:"+n.Name)
		case NoteRenameBlocked:
			out = append(out, fmt.Sprintf("blocked:%s>%s", n.Reason.Candidate.From, n.Reason.Candidate.To))
		}
	}
	return out
}

func unresList(m map[string]bool) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func nonEmptyOrNil[T any](s []T) []T {
	if len(s) == 0 {
		return nil
	}
	return s
}

type rc struct {
	name        string
	names       settings.SceneNames
	startOn     bool
	m           *scenemap.Map
	entries     []Entry
	writing     bool
	skipped     bool
	wantEntries []Entry
	wantBind    map[string]string
	wantUnres   []string
	wantCands   []Change
	wantAfter   *settings.SceneNames
	wantBlocked bool
	wantNotes   []string
	wantReq     bool
}

func runResolve(t *testing.T, c rc) Result {
	t.Helper()
	r := Resolve(Input{Map: c.m, Names: c.names, StartEnabled: c.startOn, Entries: c.entries, Writing: c.writing})
	if r.Skipped != c.skipped {
		t.Errorf("Skipped = %v, want %v", r.Skipped, c.skipped)
	}
	eqEntries(t, r.Entries, c.wantEntries)
	if !reflect.DeepEqual(nonEmptyMap(r.Bindings), nonEmptyMap(c.wantBind)) {
		t.Errorf("Bindings = %v, want %v", r.Bindings, c.wantBind)
	}
	if !reflect.DeepEqual(nonEmptyOrNil(unresList(r.Unresolvable)), nonEmptyOrNil(c.wantUnres)) {
		t.Errorf("Unresolvable = %v, want %v", unresList(r.Unresolvable), c.wantUnres)
	}
	if !reflect.DeepEqual(nonEmptyOrNil(r.Candidates), nonEmptyOrNil(c.wantCands)) {
		t.Errorf("Candidates =\n %+v\nwant\n %+v", r.Candidates, c.wantCands)
	}
	wantAfter := c.names
	if c.wantAfter != nil {
		wantAfter = *c.wantAfter
	}
	if !r.After.Equal(wantAfter) {
		t.Errorf("After = %+v, want %+v", r.After, wantAfter)
	}
	if r.Blocked != c.wantBlocked {
		t.Errorf("Blocked = %v, want %v (reasons %+v)", r.Blocked, c.wantBlocked, r.Reasons)
	}
	if r.Blocked != (len(r.Reasons) > 0) {
		t.Errorf("Blocked と Reasons が合わない: %v, %d 件", r.Blocked, len(r.Reasons))
	}
	if !reflect.DeepEqual(nonEmptyOrNil(noteStrings(r.Notes)), nonEmptyOrNil(c.wantNotes)) {
		t.Errorf("Notes = %v, want %v", noteStrings(r.Notes), c.wantNotes)
	}
	if r.RequestWrite != c.wantReq {
		t.Errorf("RequestWrite = %v, want %v", r.RequestWrite, c.wantReq)
	}
	return r
}

func nonEmptyMap(m map[string]string) map[string]string {
	if len(m) == 0 {
		return nil
	}
	return m
}

func TestResolve(t *testing.T) {
	afterNames := func(n settings.SceneNames) *settings.SceneNames { return &n }
	cases := []rc{
		{
			name:  "止まっていた間の改名",
			names: names("A", ""), m: mp("u1", "B"), entries: []Entry{sb("A", "u1")},
			wantEntries: []Entry{sb("A", "u1")},
			wantBind:    map[string]string{"A": "u1"},
			wantCands:   []Change{cStandby("A", "B", "u1")},
			wantAfter:   afterNames(names("B", "")),
			wantReq:     true,
		},
		{
			name:  "改名がなければ候補も書き込みもない",
			names: names("A", ""), m: mp("u1", "A"), entries: []Entry{sb("A", "u1")},
			wantEntries: []Entry{sb("A", "u1")},
			wantBind:    map[string]string{"A": "u1"},
		},
		{
			name:  "A ⇄ B の入れ替え",
			names: names("A", "B"), startOn: true, m: mp("u1", "B", "u2", "A"),
			entries:     []Entry{sb("A", "u1"), st("B", "u2")},
			wantEntries: []Entry{sb("A", "u1"), st("B", "u2")},
			wantBind:    map[string]string{"A": "u1", "B": "u2"},
			wantCands:   []Change{cStandby("A", "B", "u1"), cStart("B", "A", "u2")},
			wantAfter:   afterNames(names("B", "A")),
			wantReq:     true,
		},
		{
			name:  "改名のあと同じ名前で作る（UUID を優先）",
			names: names("待機", ""), m: mp("u1", "待機（旧）", "u2", "待機"), entries: []Entry{sb("待機", "u1")},
			wantEntries: []Entry{sb("待機", "u1")},
			wantBind:    map[string]string{"待機": "u1"},
			wantCands:   []Change{cStandby("待機", "待機（旧）", "u1")},
			wantAfter:   afterNames(names("待機（旧）", "")),
			wantReq:     true,
		},
		{
			name:  "作り直し: 同じ名前のシーンに結び付け、記録の UUID を替える",
			names: names("A", ""), m: mp("u9", "A"), entries: []Entry{sb("A", "u1")},
			wantEntries: []Entry{sb("A", "u9")},
			wantBind:    map[string]string{"A": "u9"},
			wantNotes:   []string{"rebuilt:A"},
		},
		{
			name:  "作り直し: 同じ名前の候補が2つなら UUID の辞書順で先",
			names: names("A", ""), m: mp("u9", "A", "u3", "A", "u5", "A"), entries: []Entry{sb("A", "u1")},
			wantEntries: []Entry{sb("A", "u3")},
			wantBind:    map[string]string{"A": "u3"},
			wantNotes:   []string{"rebuilt:A"},
		},
		{
			name:  "改名と作り直しが重なる",
			names: names("A", "S"), startOn: true, m: mp("u9", "A", "u2", "S2"),
			entries:     []Entry{sb("A", "u1"), st("S", "u2")},
			wantEntries: []Entry{sb("A", "u9"), st("S", "u2")},
			wantBind:    map[string]string{"A": "u9", "S": "u2"},
			wantCands:   []Change{cStart("S", "S2", "u2")},
			wantAfter:   afterNames(names("A", "S2")),
			wantNotes:   []string{"rebuilt:A"},
			wantReq:     true,
		},
		{
			name:  "作り直しが、ほかの項目の改名の候補の UUID を引かない（引けない名前）",
			names: names("A", "B"), startOn: true, m: mp("u2", "A"),
			entries:     []Entry{sb("A", "u1"), st("B", "u2")},
			wantEntries: []Entry{sb("A", "u1"), st("B", "u2")},
			wantBind:    map[string]string{"B": "u2"},
			wantUnres:   []string{"A"},
			wantCands:   []Change{cStart("B", "A", "u2")},
			wantAfter:   afterNames(names("A", "A")),
			wantBlocked: true,
			wantNotes:   []string{"taken:A", "blocked:B>A"},
		},
		{
			name:  "改名で2つの名前が1つになる（当てない、結び付きはそのまま、理由）",
			names: names("A", "", [2]string{"G", "F"}), m: mp("u1", "F", "uG", "G"),
			entries:     []Entry{sb("A", "u1"), fs("G", "uG")},
			wantEntries: []Entry{sb("A", "u1"), fs("G", "uG")},
			wantBind:    map[string]string{"A": "u1", "G": "uG"},
			wantUnres:   []string{"F"},
			wantCands:   []Change{cStandby("A", "F", "u1")},
			wantAfter:   afterNames(names("F", "", [2]string{"G", "F"})),
			wantBlocked: true,
			wantNotes:   []string{"taken:F", "blocked:A>F"},
		},
		{
			name:  "改名で scene と fallback が同じになる（当てない、2つの名前の理由）",
			names: names("S0", "", [2]string{"G", "H"}), m: mp("uS", "S0", "uG", "H"),
			entries:     []Entry{sb("S0", "uS"), fs("G", "uG")},
			wantEntries: []Entry{sb("S0", "uS"), fs("G", "uG")},
			wantBind:    map[string]string{"S0": "uS", "G": "uG"},
			wantUnres:   []string{"H"},
			wantCands:   []Change{cScene("G", "H", "uG")},
			wantAfter:   afterNames(names("S0", "", [2]string{"H", "H"})),
			wantBlocked: true,
			wantNotes:   []string{"taken:H", "blocked:G>H"},
		},
		{
			name:  "記録のない項目が、ほかの項目の改名の候補の UUID を引かない（引けない名前）",
			names: names("A", "B"), startOn: true, m: mp("u1", "B"),
			entries:     []Entry{sb("A", "u1")},
			wantEntries: []Entry{sb("A", "u1")},
			wantBind:    map[string]string{"A": "u1"},
			wantUnres:   []string{"B"},
			wantCands:   []Change{cStandby("A", "B", "u1")},
			wantAfter:   afterNames(names("B", "B")),
			wantBlocked: true,
			wantNotes:   []string{"taken:B", "blocked:A>B"},
		},
		{
			name:  "検証に通らない候補が1つあれば、その回は全部当てない（当てられる候補も当てない）",
			names: names("A", "S", [2]string{"G", "F"}), startOn: true, m: mp("u1", "F", "uS", "S2", "uG", "G"),
			entries:     []Entry{sb("A", "u1"), st("S", "uS"), fs("G", "uG")},
			wantEntries: []Entry{sb("A", "u1"), st("S", "uS"), fs("G", "uG")},
			wantBind:    map[string]string{"A": "u1", "S": "uS", "G": "uG"},
			wantUnres:   []string{"F"},
			wantCands:   []Change{cStandby("A", "F", "u1"), cStart("S", "S2", "uS")},
			wantAfter:   afterNames(names("F", "S2", [2]string{"G", "F"})),
			wantBlocked: true,
			wantNotes:   []string{"taken:F", "blocked:A>F"},
		},
		{
			name:  "同じ名前の項目が2つで片方に記録（同じ UUID）: 記録のない側は同じ UUID に結び付けて記録する",
			names: names("A", "", [2]string{"G", "A"}), m: mp("u1", "A", "uG", "G"),
			entries:     []Entry{sb("A", "u1")},
			wantEntries: []Entry{sb("A", "u1"), fs("G", "uG"), ff("G", "A", "u1")},
			wantBind:    map[string]string{"A": "u1", "G": "uG"},
		},
		{
			name:  "同じ名前の項目が2つで片方に記録: 改名の候補は記録のある項目だけ（記録のない側は次の回）",
			names: names("A", "", [2]string{"G", "A"}), m: mp("u1", "B", "uG", "G"),
			entries:     []Entry{sb("A", "u1")},
			wantEntries: []Entry{sb("A", "u1"), fs("G", "uG"), ff("G", "A", "u1")},
			wantBind:    map[string]string{"A": "u1", "G": "uG"},
			wantCands:   []Change{cStandby("A", "B", "u1")},
			wantAfter:   afterNames(names("B", "", [2]string{"G", "A"})),
			wantReq:     true,
		},
		{
			name:  "同じ名前に2つの UUID の記録（引けない名前）",
			names: names("A", "", [2]string{"G", "A"}), m: mp("u1", "A", "u2", "B", "uG", "G"),
			entries:     []Entry{sb("A", "u1"), fs("G", "uG"), ff("G", "A", "u2")},
			wantEntries: []Entry{sb("A", "u1"), fs("G", "uG"), ff("G", "A", "u2")},
			wantBind:    map[string]string{"G": "uG"},
			wantUnres:   []string{"A"},
			wantCands:   []Change{cFallback("G", "G", "A", "B", "u2")},
			wantAfter:   afterNames(names("A", "", [2]string{"G", "B"})),
			wantNotes:   []string{"conflict:A"},
			wantReq:     true,
		},
		{
			name:  "待機を選び直した名前に古い記録がある（名前で引く）",
			names: names("C", ""), m: mp("u1", "B", "u3", "C"), entries: []Entry{sb("B", "u1")},
			wantEntries: []Entry{sb("C", "u3")},
			wantBind:    map[string]string{"C": "u3"},
		},
		{
			name:  "待機先の行の足し・並べ替えでほかの行の記録が生きる",
			names: names("", "", [2]string{"G2", "F2"}, [2]string{"G3", "F3"}, [2]string{"G1", "F1"}),
			m:     mp("uG1", "G1", "uG2", "G2", "uG3", "G3", "uF1", "F1", "uF2", "F2", "uF3", "F3"),
			entries: []Entry{
				fs("G1", "uG1"), ff("G1", "F1", "uF1"), fs("G2", "uG2"), ff("G2", "F2", "uF2"),
			},
			wantEntries: []Entry{
				fs("G1", "uG1"), ff("G1", "F1", "uF1"), fs("G2", "uG2"), ff("G2", "F2", "uF2"),
				fs("G3", "uG3"), ff("G3", "F3", "uF3"),
			},
			wantBind: map[string]string{"G1": "uG1", "G2": "uG2", "G3": "uG3", "F1": "uF1", "F2": "uF2", "F3": "uF3"},
		},
		{
			name:  "待機先の行を消すと、その行の記録を捨て、ほかの行の記録が生きる",
			names: names("", "", [2]string{"G1", "F1"}),
			m:     mp("uG1", "G1", "uG2", "G2", "uF1", "F1", "uF2", "F2"),
			entries: []Entry{
				fs("G1", "uG1"), ff("G1", "F1", "uF1"), fs("G2", "uG2"), ff("G2", "F2", "uF2"),
			},
			wantEntries: []Entry{fs("G1", "uG1"), ff("G1", "F1", "uF1")},
			wantBind:    map[string]string{"G1": "uG1", "F1": "uF1"},
		},
		{
			name:  "行の fallback だけを変えた（fallback の側だけ名前で引き直す）",
			names: names("", "", [2]string{"G1", "F1b"}),
			m:     mp("uG1", "G1", "uF1", "F1", "uF1b", "F1b"),
			entries: []Entry{
				fs("G1", "uG1"), ff("G1", "F1", "uF1"),
			},
			wantEntries: []Entry{fs("G1", "uG1"), ff("G1", "F1b", "uF1b")},
			wantBind:    map[string]string{"G1": "uG1", "F1b": "uF1b"},
		},
		{
			name:  "同じ fallback を2つの行で使う（引けない名前にならない）",
			names: names("", "", [2]string{"G1", "F"}, [2]string{"G2", "F"}),
			m:     mp("uG1", "G1", "uG2", "G2", "uF", "F"),
			wantEntries: []Entry{
				fs("G1", "uG1"), ff("G1", "F", "uF"), fs("G2", "uG2"), ff("G2", "F", "uF"),
			},
			wantBind: map[string]string{"G1": "uG1", "G2": "uG2", "F": "uF"},
		},
		{
			name:  "記録のある名前と同じ名前の行を足した（同じ UUID に結び付けて記録する）",
			names: names("", "", [2]string{"G1", "F1"}, [2]string{"G3", "F1"}),
			m:     mp("uG1", "G1", "uG3", "G3", "uF1", "F1"),
			entries: []Entry{
				fs("G1", "uG1"), ff("G1", "F1", "uF1"),
			},
			wantEntries: []Entry{
				fs("G1", "uG1"), ff("G1", "F1", "uF1"), fs("G3", "uG3"), ff("G3", "F1", "uF1"),
			},
			wantBind: map[string]string{"G1": "uG1", "G3": "uG3", "F1": "uF1"},
		},
		{
			name:  "続けての改名 A→B→C（記録は A のまま、候補は A→C）",
			names: names("A", ""), m: mp("u1", "C"), entries: []Entry{sb("A", "u1")},
			wantEntries: []Entry{sb("A", "u1")},
			wantBind:    map[string]string{"A": "u1"},
			wantCands:   []Change{cStandby("A", "C", "u1")},
			wantAfter:   afterNames(names("C", "")),
			wantReq:     true,
		},
		{
			name:  "続けての改名 A→B→A（名前が同じなので候補はなくなる）",
			names: names("A", ""), m: mp("u1", "A"), entries: []Entry{sb("A", "u1")},
			wantEntries: []Entry{sb("A", "u1")},
			wantBind:    map[string]string{"A": "u1"},
		},
		{
			name:  "書いている間（控えがある間）は候補を返すが、書き込みは頼まない",
			names: names("A", ""), m: mp("u1", "C"), entries: []Entry{sb("A", "u1")}, writing: true,
			wantEntries: []Entry{sb("A", "u1")},
			wantBind:    map[string]string{"A": "u1"},
			wantCands:   []Change{cStandby("A", "C", "u1")},
			wantAfter:   afterNames(names("C", "")),
		},
		{
			name:  "配信開始時の切替が無効のときも、開始時のシーンを追う（改名の候補になる）",
			names: names("A", "S"), startOn: false, m: mp("uA", "A", "uS", "S2"),
			entries:     []Entry{sb("A", "uA"), st("S", "uS")},
			wantEntries: []Entry{sb("A", "uA"), st("S", "uS")},
			wantBind:    map[string]string{"A": "uA", "S": "uS"},
			wantCands:   []Change{cStart("S", "S2", "uS")},
			wantAfter:   afterNames(names("A", "S2")),
			wantReq:     true,
		},
		{
			name:  "配信開始時の切替が無効のとき、記録のない開始時のシーンも名前で引いて記録する",
			names: names("A", "S"), startOn: false, m: mp("uA", "A", "uS", "S"),
			entries:     []Entry{sb("A", "uA")},
			wantEntries: []Entry{sb("A", "uA"), st("S", "uS")},
			wantBind:    map[string]string{"A": "uA", "S": "uS"},
		},
		{
			name:  "配信開始時の切替が無効のときも、開始時のシーンは名前の重なりに数える（当てない）",
			names: names("A", "B"), startOn: false, m: mp("u1", "B"),
			entries:     []Entry{sb("A", "u1")},
			wantEntries: []Entry{sb("A", "u1")},
			wantBind:    map[string]string{"A": "u1"},
			wantUnres:   []string{"B"},
			wantCands:   []Change{cStandby("A", "B", "u1")},
			wantAfter:   afterNames(names("B", "B")),
			wantBlocked: true,
			wantNotes:   []string{"taken:B", "blocked:A>B"},
		},
		{
			name:  "空の地図（nil）では何もしない",
			names: names("A", ""), m: nil, entries: []Entry{sb("A", "u1"), fs("Gx", "ux")},
			skipped:     true,
			wantEntries: []Entry{sb("A", "u1"), fs("Gx", "ux")},
		},
		{
			name:  "空の地図（シーンもグループもない）では何もしない",
			names: names("A", ""), m: mp(), entries: []Entry{sb("A", "u1")},
			skipped:     true,
			wantEntries: []Entry{sb("A", "u1")},
		},
		{
			name:  "地図になく同じ名前もないとき、結び付けず記録は残す（引けない名前にはしない）",
			names: names("A", ""), m: mp("u2", "B"), entries: []Entry{sb("A", "u1")},
			wantEntries: []Entry{sb("A", "u1")},
		},
		{
			name:  "記録も名前もない項目は何も記録しない",
			names: names("A", ""), m: mp("u2", "B"),
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) { runResolve(t, c) })
	}
}

func TestResolve_行を消して同じ名前で足し直した_古い記録を拾わない(t *testing.T) {
	entries := []Entry{fs("G", "uOld"), ff("G", "F", "uF")}
	// 行がない設定で引く: 記録が捨てられる
	r1 := Resolve(Input{Map: mp("uF", "F"), Names: names("", ""), Entries: entries})
	if len(r1.Entries) != 0 {
		t.Fatalf("行を消したのに記録が残った: %+v", r1.Entries)
	}
	// 同じ名前で足し直す（シーンは作り直されていて UUID が違う）。作り直しではなく、名前で引く
	r2 := Resolve(Input{Map: mp("uNew", "G", "uF", "F"), Names: names("", "", [2]string{"G", "F"}), Entries: r1.Entries})
	eqEntries(t, r2.Entries, []Entry{fs("G", "uNew"), ff("G", "F", "uF")})
	if len(r2.Notes) != 0 {
		t.Errorf("古い記録を拾って作り直し扱いになった: %v", noteStrings(r2.Notes))
	}
	if r2.Bindings["G"] != "uNew" {
		t.Errorf("Bindings[G] = %q", r2.Bindings["G"])
	}
}

// 検証の関数を差し替えて、名前の重なり以外の「ふつうの検証」に通らない場合を確かめる。
func TestResolve_検証に通らない候補は当てない(t *testing.T) {
	orig := validateNames
	defer func() { validateNames = orig }()
	bad := func(standby string, _ bool, _ string, _ []config.SceneFallback) []config.FieldError {
		if standby == "BAD" {
			return []config.FieldError{{Field: "obs.standby_scene", Reason: "駄目"}}
		}
		return nil
	}
	t.Run("新しい誤りが出れば当てない", func(t *testing.T) {
		validateNames = bad
		r := runResolve(t, rc{
			names: names("A", ""), m: mp("u1", "BAD"), entries: []Entry{sb("A", "u1")},
			wantEntries: []Entry{sb("A", "u1")},
			wantBind:    map[string]string{"A": "u1"},
			wantCands:   []Change{cStandby("A", "BAD", "u1")},
			wantAfter:   &settings.SceneNames{Standby: "BAD", Fallbacks: []settings.SceneNameRow{}},
			wantBlocked: true,
			wantNotes:   []string{"blocked:A>BAD"},
		})
		if r.Reasons[0].Kind != BlockInvalid || len(r.Reasons[0].Errors) != 1 {
			t.Errorf("理由 = %+v", r.Reasons)
		}
	})
	t.Run("もとからある誤りも、全部当てた名前の誤りに入る（差し引かない）", func(t *testing.T) {
		validateNames = func(string, bool, string, []config.SceneFallback) []config.FieldError {
			return []config.FieldError{{Field: "x", Reason: "もとから"}}
		}
		r := runResolve(t, rc{
			names: names("A", ""), m: mp("u1", "B"), entries: []Entry{sb("A", "u1")},
			wantEntries: []Entry{sb("A", "u1")},
			wantBind:    map[string]string{"A": "u1"},
			wantCands:   []Change{cStandby("A", "B", "u1")},
			wantAfter:   &settings.SceneNames{Standby: "B", Fallbacks: []settings.SceneNameRow{}},
			wantBlocked: true,
			wantNotes:   []string{"blocked:A>B"},
		})
		if r.Reasons[0].Kind != BlockInvalid {
			t.Errorf("理由 = %+v", r.Reasons)
		}
	})
}

// 実際の config.ValidateSceneNames を使う（差し替えない）。
func TestResolve_名前だけの検証に通らない候補は当てない_実際の検証(t *testing.T) {
	t.Run("改名で新しく輪（P→Q2→P）ができる", func(t *testing.T) {
		// 行1の fallback Q1 と行2の scene Q2 は、同じシーン uQ（記録の名前だけが違う）。Q1→Q2 に改名すると輪ができる。
		// 同じ UUID なので、名前の重なりでは止まらない。
		n := names("", "", [2]string{"P", "Q1"}, [2]string{"Q2", "P"})
		r := runResolve(t, rc{
			names: n, m: mp("uP", "P", "uQ", "Q2"),
			entries:     []Entry{fs("P", "uP"), ff("P", "Q1", "uQ"), fs("Q2", "uQ"), ff("Q2", "P", "uP")},
			wantEntries: []Entry{fs("P", "uP"), ff("P", "Q1", "uQ"), fs("Q2", "uQ"), ff("Q2", "P", "uP")},
			wantBind:    map[string]string{"P": "uP", "Q2": "uQ", "Q1": "uQ"},
			wantCands:   []Change{cFallback("P", "P", "Q1", "Q2", "uQ")},
			wantAfter:   &settings.SceneNames{Fallbacks: []settings.SceneNameRow{{Scene: "P", Fallback: "Q2"}, {Scene: "Q2", Fallback: "P"}}},
			wantBlocked: true,
			wantNotes:   []string{"blocked:Q1>Q2"},
		})
		if len(r.Reasons) != 1 || r.Reasons[0].Kind != BlockInvalid || len(r.Reasons[0].Errors) == 0 {
			t.Fatalf("理由 = %+v", r.Reasons)
		}
		if f := r.Reasons[0].Errors[0].Field; f != "obs.scene_fallbacks[0].fallback" {
			t.Errorf("誤りの項目 = %q", f)
		}
	})
	t.Run("有効な開始時のシーンが空なら、独立した待機の改名も当てない", func(t *testing.T) {
		r := runResolve(t, rc{
			names: names("A", ""), startOn: true, m: mp("u1", "B"),
			entries:     []Entry{sb("A", "u1")},
			wantEntries: []Entry{sb("A", "u1")},
			wantBind:    map[string]string{"A": "u1"},
			wantCands:   []Change{cStandby("A", "B", "u1")},
			wantAfter:   &settings.SceneNames{Standby: "B", Fallbacks: []settings.SceneNameRow{}},
			wantBlocked: true,
			wantNotes:   []string{"blocked:A>B"},
		})
		if len(r.Reasons) != 1 || r.Reasons[0].Kind != BlockInvalid || r.Reasons[0].Errors[0].Field != "on_stream_start.scene" {
			t.Errorf("理由 = %+v", r.Reasons)
		}
	})
}

func TestResolve_重なりの理由はどの候補が何と重なったかを持つ(t *testing.T) {
	r := Resolve(Input{
		Map: mp("u1", "F", "uG", "G"), Names: names("A", "", [2]string{"G", "F"}),
		Entries: []Entry{sb("A", "u1"), fs("G", "uG")},
	})
	if len(r.Reasons) != 1 {
		t.Fatalf("理由 = %+v", r.Reasons)
	}
	got := r.Reasons[0]
	want := BlockReason{Kind: BlockOverlap, Candidate: cStandby("A", "F", "u1"), Other: Slot{ItemFallbackFallback, "G", "F"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("理由 =\n %+v\nwant\n %+v", got, want)
	}
	// scene と fallback が同じになる: 2つの名前（候補の From と、重なった側の Name）
	r = Resolve(Input{
		Map: mp("uS", "S0", "uG", "H"), Names: names("S0", "", [2]string{"G", "H"}),
		Entries: []Entry{sb("S0", "uS"), fs("G", "uG")},
	})
	got = r.Reasons[0]
	if got.Candidate.From != "G" || got.Candidate.To != "H" || got.Other.Name != "H" || got.Other.Item != ItemFallbackFallback {
		t.Errorf("理由 = %+v", got)
	}
	if r.Notes[len(r.Notes)-1].Reason == nil {
		t.Errorf("改名を直せない注意が理由を持たない")
	}
}

func TestResolve_引けない名前の注意は名前ごとに1件(t *testing.T) {
	// 同じ名前 B の項目が2つ（start と fallback）とも、改名の候補の UUID を引くので引けない名前。注意は1件
	r := Resolve(Input{
		Map: mp("u1", "B", "uG", "G"), Names: names("A", "B", [2]string{"G", "B"}), StartEnabled: true,
		Entries: []Entry{sb("A", "u1")},
	})
	n := 0
	for _, s := range noteStrings(r.Notes) {
		if s == "taken:B" {
			n++
		}
	}
	if n != 1 {
		t.Errorf("taken:B が %d 件: %v", n, noteStrings(r.Notes))
	}
	if !r.Unresolvable["B"] {
		t.Errorf("B が引けない名前でない: %v", r.Unresolvable)
	}
}

func TestNewWriting(t *testing.T) {
	t.Run("待機だけの改名（行の鍵はない）", func(t *testing.T) {
		n := names("A", "", [2]string{"G", "F"})
		r := Resolve(Input{Map: mp("u1", "B", "uG", "G", "uF", "F"), Names: n, Entries: []Entry{sb("A", "u1"), fs("G", "uG"), ff("G", "F", "uF")}})
		w := NewWriting(7, n, r)
		if w.ID != 7 || !w.Before.Equal(n) || !w.After.Equal(names("B", "", [2]string{"G", "F"})) {
			t.Errorf("writing = %+v", w)
		}
		if !reflect.DeepEqual(w.Changes, []Change{cStandby("A", "B", "u1")}) {
			t.Errorf("changes = %+v", w.Changes)
		}
	})
	t.Run("行の fallback だけの改名（行の鍵は同じ）", func(t *testing.T) {
		n := names("", "", [2]string{"G", "F"})
		r := Resolve(Input{Map: mp("uG", "G", "uF", "F2"), Names: n, Entries: []Entry{fs("G", "uG"), ff("G", "F", "uF")}})
		w := NewWriting(1, n, r)
		if !reflect.DeepEqual(w.Changes, []Change{cFallback("G", "G", "F", "F2", "uF")}) {
			t.Errorf("changes = %+v", w.Changes)
		}
	})
	t.Run("行の scene が替わる行の fallback の側は、改名しなくても入れる", func(t *testing.T) {
		n := names("", "", [2]string{"G", "F"})
		r := Resolve(Input{Map: mp("uG", "G2", "uF", "F"), Names: n, Entries: []Entry{fs("G", "uG"), ff("G", "F", "uF")}})
		w := NewWriting(2, n, r)
		want := []Change{cScene("G", "G2", "uG"), cFallback("G", "G2", "F", "F", "uF")}
		if !reflect.DeepEqual(w.Changes, want) {
			t.Errorf("changes =\n %+v\nwant\n %+v", w.Changes, want)
		}
		if !w.After.Equal(names("", "", [2]string{"G2", "F"})) {
			t.Errorf("after = %+v", w.After)
		}
	})
	t.Run("行の scene が替わる行で、fallback の側の記録がなければ入れない", func(t *testing.T) {
		n := names("", "", [2]string{"G", "F"})
		// F のシーンがなく、fallback の側は記録できない
		r := Resolve(Input{Map: mp("uG", "G2"), Names: n, Entries: []Entry{fs("G", "uG")}})
		w := NewWriting(2, n, r)
		if !reflect.DeepEqual(w.Changes, []Change{cScene("G", "G2", "uG")}) {
			t.Errorf("changes = %+v", w.Changes)
		}
	})
}

// 行の scene どうしの入れ替えと玉突き: 候補 → 控え → 控えのとおりに移す、と、起動したときの決めの両方で、
// どの行も正しい UUID を保ち、そのあとの引き方で候補が出ない。
func TestRenameFlows(t *testing.T) {
	cases := []struct {
		name      string
		before    settings.SceneNames
		m         *scenemap.Map
		entries   []Entry
		wantCands []Change
		wantAfter settings.SceneNames
		wantMoved []Entry
		wantBind  map[string]string // 移したあと（after の名前）の結び付き
	}{
		{
			name:    "待機先の行の scene どうしの入れ替え（fallback が違う）",
			before:  names("", "", [2]string{"G1", "F1"}, [2]string{"G2", "F2"}),
			m:       mp("uG1", "G2", "uG2", "G1", "uF1", "F1", "uF2", "F2"),
			entries: []Entry{fs("G1", "uG1"), ff("G1", "F1", "uF1"), fs("G2", "uG2"), ff("G2", "F2", "uF2")},
			wantCands: []Change{
				cScene("G1", "G2", "uG1"), cScene("G2", "G1", "uG2"),
			},
			wantAfter: names("", "", [2]string{"G2", "F1"}, [2]string{"G1", "F2"}),
			wantMoved: []Entry{fs("G2", "uG1"), ff("G2", "F1", "uF1"), fs("G1", "uG2"), ff("G1", "F2", "uF2")},
			wantBind:  map[string]string{"G1": "uG2", "G2": "uG1", "F1": "uF1", "F2": "uF2"},
		},
		{
			name:    "待機先の行の scene どうしの入れ替え（fallback が同じ）",
			before:  names("", "", [2]string{"G1", "F"}, [2]string{"G2", "F"}),
			m:       mp("uG1", "G2", "uG2", "G1", "uF", "F"),
			entries: []Entry{fs("G1", "uG1"), ff("G1", "F", "uF"), fs("G2", "uG2"), ff("G2", "F", "uF")},
			wantCands: []Change{
				cScene("G1", "G2", "uG1"), cScene("G2", "G1", "uG2"),
			},
			wantAfter: names("", "", [2]string{"G2", "F"}, [2]string{"G1", "F"}),
			wantMoved: []Entry{fs("G2", "uG1"), ff("G2", "F", "uF"), fs("G1", "uG2"), ff("G1", "F", "uF")},
			wantBind:  map[string]string{"G1": "uG2", "G2": "uG1", "F": "uF"},
		},
		{
			name:    "玉突き（G2→G3、G1→G2）",
			before:  names("", "", [2]string{"G1", "F1"}, [2]string{"G2", "F2"}),
			m:       mp("uG1", "G2", "uG2", "G3", "uF1", "F1", "uF2", "F2"),
			entries: []Entry{fs("G1", "uG1"), ff("G1", "F1", "uF1"), fs("G2", "uG2"), ff("G2", "F2", "uF2")},
			wantCands: []Change{
				cScene("G1", "G2", "uG1"), cScene("G2", "G3", "uG2"),
			},
			wantAfter: names("", "", [2]string{"G2", "F1"}, [2]string{"G3", "F2"}),
			wantMoved: []Entry{fs("G2", "uG1"), ff("G2", "F1", "uF1"), fs("G3", "uG2"), ff("G3", "F2", "uF2")},
			wantBind:  map[string]string{"G2": "uG1", "G3": "uG2", "F1": "uF1", "F2": "uF2"},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r1 := Resolve(Input{Map: c.m, Names: c.before, Entries: c.entries})
			if r1.Blocked || !r1.RequestWrite {
				t.Fatalf("Blocked=%v RequestWrite=%v reasons=%+v", r1.Blocked, r1.RequestWrite, r1.Reasons)
			}
			if !reflect.DeepEqual(r1.Candidates, c.wantCands) {
				t.Errorf("Candidates =\n %+v\nwant\n %+v", r1.Candidates, c.wantCands)
			}
			if !r1.After.Equal(c.wantAfter) {
				t.Errorf("After = %+v", r1.After)
			}
			w := NewWriting(5, c.before, r1)
			if w.ID != 5 || !w.Before.Equal(c.before) || !w.After.Equal(c.wantAfter) {
				t.Fatalf("writing = %+v", w)
			}

			// 書けたとき: 控えのとおりに移す
			moved := ApplyWriting(r1.Entries, w)
			eqEntries(t, moved, c.wantMoved)

			// 設定ファイルを書いて記録を移す前に落ちた起動: 要約が after
			file := File{Target: tgt, Entries: r1.Entries, Writing: &w}
			f2, res := Startup(file, tgt, c.wantAfter)
			if res != StartupApplied || f2.Writing != nil {
				t.Fatalf("res=%v writing=%+v", res, f2.Writing)
			}
			eqEntries(t, f2.Entries, c.wantMoved)

			// そのあとの引き方で、候補が出ない（繰り返さない）。どの行も正しい UUID
			for label, es := range map[string][]Entry{"書けたとき": moved, "起動": f2.Entries} {
				r2 := Resolve(Input{Map: c.m, Names: c.wantAfter, Entries: es})
				if len(r2.Candidates) != 0 || r2.RequestWrite || r2.Blocked || len(r2.Notes) != 0 {
					t.Errorf("%s: 次の引き方で候補が出た: %+v notes=%v", label, r2.Candidates, noteStrings(r2.Notes))
				}
				if !reflect.DeepEqual(r2.Bindings, c.wantBind) {
					t.Errorf("%s: Bindings = %v, want %v", label, r2.Bindings, c.wantBind)
				}
				eqEntries(t, r2.Entries, c.wantMoved)
			}

			// 控えを書いたあと設定ファイルを書く前に落ちた起動: 要約が before。記録は書く前のままで、もう一度候補になる
			f3, res := Startup(file, tgt, c.before)
			if res != StartupNotWritten || f3.Writing != nil {
				t.Fatalf("res=%v writing=%+v", res, f3.Writing)
			}
			eqEntries(t, f3.Entries, c.entries)
			r3 := Resolve(Input{Map: c.m, Names: c.before, Entries: f3.Entries})
			if !reflect.DeepEqual(r3.Candidates, c.wantCands) {
				t.Errorf("もう一度の候補 = %+v", r3.Candidates)
			}
		})
	}
}

// 書いている間の B→C: A→B を書いている間に C になったとき、控えがある間は頼まず、書けたあと記録が (B,uuid1) になり、
// 次の候補が B→C になる。
func TestResolve_書いている間の改名はあとで次の候補になる(t *testing.T) {
	before := names("A", "")
	r1 := Resolve(Input{Map: mp("u1", "B"), Names: before, Entries: []Entry{sb("A", "u1")}})
	if !r1.RequestWrite || !reflect.DeepEqual(r1.Candidates, []Change{cStandby("A", "B", "u1")}) {
		t.Fatalf("r1 = %+v", r1)
	}
	w := NewWriting(1, before, r1)

	// 書いている間に OBS で C になった。控えがある間は頼まない
	r2 := Resolve(Input{Map: mp("u1", "C"), Names: before, Entries: r1.Entries, Writing: true})
	if r2.RequestWrite || len(r2.Candidates) != 1 {
		t.Fatalf("r2 = %+v", r2)
	}

	// 書けた: 記録は控えのとおり (B,u1)
	moved := ApplyWriting(r1.Entries, w)
	eqEntries(t, moved, []Entry{sb("B", "u1")})
	r3 := Resolve(Input{Map: mp("u1", "C"), Names: names("B", ""), Entries: moved})
	if !r3.RequestWrite || !reflect.DeepEqual(r3.Candidates, []Change{cStandby("B", "C", "u1")}) {
		t.Errorf("r3 = %+v", r3)
	}
}

func TestResolve_改名の候補は名前の順で決まった並び(t *testing.T) {
	// 候補は待機、開始時のシーン、待機先の行（scene、fallback）の順に、設定の順で並ぶ
	n := names("A", "S", [2]string{"G1", "F1"}, [2]string{"G2", "F2"})
	r := Resolve(Input{
		Map: mp("uA", "A2", "uS", "S2", "uG1", "G1b", "uF1", "F1b", "uG2", "G2", "uF2", "F2b"), Names: n, StartEnabled: true,
		Entries: []Entry{sb("A", "uA"), st("S", "uS"), fs("G1", "uG1"), ff("G1", "F1", "uF1"), fs("G2", "uG2"), ff("G2", "F2", "uF2")},
	})
	want := []Change{
		cStandby("A", "A2", "uA"), cStart("S", "S2", "uS"),
		cScene("G1", "G1b", "uG1"), cFallback("G1", "G1b", "F1", "F1b", "uF1"),
		cFallback("G2", "G2", "F2", "F2b", "uF2"),
	}
	if !reflect.DeepEqual(r.Candidates, want) {
		t.Errorf("Candidates =\n %+v\nwant\n %+v", r.Candidates, want)
	}
	if r.Blocked || !r.RequestWrite {
		t.Errorf("Blocked=%v req=%v reasons=%+v", r.Blocked, r.RequestWrite, r.Reasons)
	}
}

// 同じ名前の項目が2つで、片方だけ先に改名された（記録のない側は次の回）。次の回で、同じ UUID に結び付く2つの項目は
// 重なりとして止めず、残りの項目も改名できる。
func TestResolve_同じ名前の項目が2つ_次の回で残りも改名できる(t *testing.T) {
	n := names("A", "", [2]string{"G", "A"})
	m := mp("u1", "B", "uG", "G")
	r1 := Resolve(Input{Map: m, Names: n, Entries: []Entry{sb("A", "u1")}})
	w := NewWriting(1, n, r1)
	moved := ApplyWriting(r1.Entries, w)
	eqEntries(t, moved, []Entry{sb("B", "u1"), fs("G", "uG"), ff("G", "A", "u1")})

	n2 := names("B", "", [2]string{"G", "A"})
	r2 := Resolve(Input{Map: m, Names: n2, Entries: moved})
	if r2.Blocked || !r2.RequestWrite || !reflect.DeepEqual(r2.Candidates, []Change{cFallback("G", "G", "A", "B", "u1")}) {
		t.Fatalf("r2 = blocked %v req %v cands %+v reasons %+v", r2.Blocked, r2.RequestWrite, r2.Candidates, r2.Reasons)
	}
	// これも書けたら落ち着く
	w2 := NewWriting(2, n2, r2)
	moved2 := ApplyWriting(r2.Entries, w2)
	r3 := Resolve(Input{Map: m, Names: w2.After, Entries: moved2})
	if len(r3.Candidates) != 0 || r3.Blocked || len(r3.Unresolvable) != 0 {
		t.Errorf("r3 = %+v", r3)
	}
	if r3.Bindings["B"] != "u1" || r3.Bindings["G"] != "uG" {
		t.Errorf("Bindings = %v", r3.Bindings)
	}
}

func TestTidy(t *testing.T) {
	n := settings.SceneNames{Standby: "S", Start: "T", Fallbacks: []settings.SceneNameRow{{Scene: "A", Fallback: "B"}}}
	in := []Entry{
		{Item: ItemStandby, Name: "S", UUID: "u1"},
		{Item: ItemStart, Name: "old", UUID: "u2"},                 // 値違い
		{Item: ItemFallbackScene, Row: "A", Name: "A", UUID: "u3"}, // 生きている
		{Item: ItemFallbackFallback, Row: "A", Name: "B", UUID: "u4"},
		{Item: ItemFallbackScene, Row: "Z", Name: "Z", UUID: "u5"},     // 設定にない行
		{Item: ItemFallbackFallback, Row: "A", Name: "B", UUID: "dup"}, // 同じ鍵が2つ: 全部捨てる
	}
	got := Tidy(n, in)
	want := []Entry{{Item: ItemStandby, Name: "S", UUID: "u1"}, {Item: ItemFallbackScene, Row: "A", Name: "A", UUID: "u3"}}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("Tidy = %v, want %v", got, want)
	}
	if s := Slots(n); len(s) != 4 || s[0].Item != ItemStandby || s[3].Item != ItemFallbackFallback {
		t.Errorf("Slots = %v", s)
	}
}
