package switcher

import (
	"testing"

	"github.com/teru358/irl-live-keeper/internal/scenemap"
)

// SI-15 の純粋な部品（bindings.go）の試験。Machine を通す行は rows_bindings*_test.go。

func TestResolveScene(t *testing.T) {
	m := &scenemap.Map{Scenes: map[string]scenemap.Container{
		"u1": {Name: "A"}, "u2": {Name: "A"}, "u3": {Name: "B"},
	}}
	for _, tc := range []struct {
		name string
		n    string
		b    SceneBindings
		want string
	}{
		{"結び付きなしは名前（同名は UUID の辞書順で先）", "A", SceneBindings{}, "u1"},
		{"結び付きの UUID が地図にあればそれ（地図の名前は違ってよい）", "A", bnd("A", "u3"), "u3"},
		{"結び付きの UUID が地図になければ名前の検索へ", "A", bnd("A", "gone"), "u1"},
		{"空の UUID は不明", "A", bnd("A", ""), "u1"},
		{"Unresolvable は結び付きより先", "A", bnd("A", "u2").unres("A"), ""},
		{"Unresolvable は名前の検索より先", "B", bnd().unres("B"), ""},
		{"空の名前は引けない", "", bnd("", "u1"), ""},
		{"名前が地図になければ空", "Z", SceneBindings{}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := resolveScene(m, tc.n, tc.b); got != tc.want {
				t.Fatalf("resolveScene = %q, want %q", got, tc.want)
			}
		})
	}
	if got := resolveScene(nil, "A", bnd("A", "u1")); got != "" {
		t.Fatalf("地図なしで引けた: %q", got)
	}
}

func TestBindingUUID(t *testing.T) {
	for _, tc := range []struct {
		name      string
		n         string
		b         SceneBindings
		wantUUID  string
		wantKnown bool
	}{
		{"登録あり（地図は見ない）", "A", bnd("A", "u9"), "u9", true},
		{"未登録", "A", bnd("B", "u9"), "", false},
		{"空の UUID", "A", bnd("A", ""), "", false},
		{"Unresolvable", "A", bnd("A", "u9").unres("A"), "", false},
		{"空の名前", "", bnd("", "u9"), "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			u, ok := bindingUUID(tc.n, tc.b)
			if u != tc.wantUUID || ok != tc.wantKnown {
				t.Fatalf("bindingUUID = %q, %v", u, ok)
			}
		})
	}
}

func TestSameBindings(t *testing.T) {
	if !sameBindings(SceneBindings{}, SceneBindings{Bindings: map[string]string{}, Unresolvable: map[string]struct{}{}}) {
		t.Fatalf("nil と空は同じ")
	}
	if sameBindings(bnd("A", "u1"), bnd("A", "u2")) || sameBindings(bnd("A", "u1"), bnd("A", "u1").unres("B")) {
		t.Fatalf("内容が違うのに同じ")
	}
	c := copyBindings(bnd("A", "u1").unres("B"))
	c.Bindings["A"] = "x"
	in := bnd("A", "u1")
	cp := copyBindings(in)
	in.Bindings["A"] = "y"
	if cp.Bindings["A"] != "u1" {
		t.Fatalf("複製が元と map を共有している")
	}
}

func TestSameRefPairsNotGreedy(t *testing.T) {
	// 旧: o1=(A: u1 既知, F)、o2=(A2: 未知, F)。新: n1=(A2: u1 既知, F)、n2=(A: 未知, F)。
	f := sceneRef{Name: "F"}
	old := []refPair{{Scene: sceneRef{Name: "A", UUID: "u1", Known: true}, Fallback: f}, {Scene: sceneRef{Name: "A2"}, Fallback: f}}
	nw := []refPair{{Scene: sceneRef{Name: "A2", UUID: "u1", Known: true}, Fallback: f}, {Scene: sceneRef{Name: "A"}, Fallback: f}}
	if !sameRefPairs(old, nw) {
		t.Fatalf("o1→n2、o2→n1 の対応があるのに非同値にした")
	}
	if sameRefPairs(old, nw[:1]) {
		t.Fatalf("件数が違うのに同値")
	}
	bad := []refPair{nw[0], {Scene: sceneRef{Name: "A3"}, Fallback: f}}
	if sameRefPairs(old, bad) {
		t.Fatalf("対応できない組があるのに同値")
	}
}
