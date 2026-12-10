package switcher

import (
	"maps"

	"github.com/teru358/irl-live-keeper/internal/scenemap"
)

// このファイルは、設定のシーンの名前の結び付き（SceneBindings、SI-15）の純粋な部品を持つ。
// 表 docs/superpowers/plans/2026-12-10-switcher-table-bindings.md v0.2 と spec 第5.4節が正。
// internal/sceneids の型は知らない（core が結果から SceneBindings を組み立てる）。

// copyBindings は結び付きの複製を返す。空の辞書は nil にそろえる（nil と空は内容が同じ）。
func copyBindings(b SceneBindings) SceneBindings {
	var c SceneBindings
	if len(b.Bindings) > 0 {
		c.Bindings = maps.Clone(b.Bindings)
	}
	if len(b.Unresolvable) > 0 {
		c.Unresolvable = maps.Clone(b.Unresolvable)
	}
	return c
}

// sameBindings は2つの結び付きの内容が同じかを返す。nil と空は同じ。順序は比べない。
func sameBindings(a, b SceneBindings) bool {
	return maps.Equal(a.Bindings, b.Bindings) && maps.Equal(a.Unresolvable, b.Unresolvable)
}

// applySceneBindings は core から受けた結び付きを全量で置き換える。nil は渡されていないので何もしない。
// 内容が変わったかを返す（BΔ）。同値でも入力の複製は取り直す（呼び元が後から書き換えても状態は変わらない）。
// 判断・整理はしない（呼び元が地図・設定の取り込みと門の手続きのあとにまとめて行う）。
func (m *Machine) applySceneBindings(b *SceneBindings) (changed bool) {
	if b == nil {
		return false
	}
	changed = !sameBindings(m.st.SceneBindings, *b)
	m.st.SceneBindings = copyBindings(*b)
	return changed
}

// resolveScene は設定のシーン名 name を、地図 mp と結び付き b で UUID に引く。引けなければ空。
//  1. 名前が空・地図なしなら引けない。Unresolvable にあれば、Bindings に同名があっても引けない。
//  2. Bindings の UUID が空でなく、地図のシーンにあれば、それ（地図での今の名前は一致しなくてよい）。
//  3. それ以外は名前で引く（完全一致、前後の空白は trim しない、同名が複数なら UUID の辞書順で先）。
//     結び付きの UUID が地図にないときもここへ進む（core が名前で別の UUID を引かせたくない名前を Unresolvable にする）。
func resolveScene(mp *scenemap.Map, name string, b SceneBindings) string {
	if mp == nil || name == "" {
		return ""
	}
	if _, bad := b.Unresolvable[name]; bad {
		return ""
	}
	if u := b.Bindings[name]; u != "" {
		if _, ok := mp.Scenes[u]; ok {
			return u
		}
	}
	found := ""
	for uuid, c := range mp.Scenes {
		if c.Name == name && (found == "" || uuid < found) {
			found = uuid
		}
	}
	return found
}

// bindingUUID は比べる専用の引き方。地図を見ず、結び付きの表だけで名前の UUID を返す。
// Unresolvable・空の名前・未登録・空の UUID なら known=false。地図にない UUID でも known=true。
func bindingUUID(name string, b SceneBindings) (uuid string, known bool) {
	if name == "" {
		return "", false
	}
	if _, bad := b.Unresolvable[name]; bad {
		return "", false
	}
	if u := b.Bindings[name]; u != "" {
		return u, true
	}
	return "", false
}

// sceneRef は設定の名前1つと、旧い（または新しい）表で引いた UUID。known=false の UUID は空。
type sceneRef struct {
	Name  string
	UUID  string
	Known bool
}

func refOf(name string, b SceneBindings) sceneRef {
	u, ok := bindingUUID(name, b)
	return sceneRef{Name: name, UUID: u, Known: ok}
}

// sameRef は、旧と新の名前が同じ意味かを返す。両側とも UUID が分かれば UUID の一致、
// どちらかが分からなければ名前の一致（空の UUID どうしを同じとはしない）。
func sameRef(a, b sceneRef) bool {
	if a.Known && b.Known {
		return a.UUID == b.UUID
	}
	return a.Name == b.Name
}

// refPair は待機先の1行（scene → fallback）の、表で引いた材料。
type refPair struct{ Scene, Fallback sceneRef }

// fallbackRefs は待機先の行を、scene の名前が同じなら先の行だけ（現行の規則）に絞り、表 b で引いた組にする。
func fallbackRefs(rows []FallbackRow, b SceneBindings) []refPair {
	seen := map[string]bool{}
	var out []refPair
	for _, r := range rows {
		if seen[r.Scene] {
			continue
		}
		seen[r.Scene] = true
		out = append(out, refPair{Scene: refOf(r.Scene, b), Fallback: refOf(r.Fallback, b)})
	}
	return out
}

// sameRefPairs は、旧い組の集まりと新しい組の集まりが、一対一に対応づけられるかを返す（行の順は見ない）。
// 先着の貪欲な対応ではなく、増加路で完全な対応を探す。
func sameRefPairs(old, nw []refPair) bool {
	if len(old) != len(nw) {
		return false
	}
	match := make([]int, len(nw)) // nw[j] に対応づけた old の添字。-1 は未対応
	for j := range match {
		match[j] = -1
	}
	var try func(i int, seen []bool) bool
	try = func(i int, seen []bool) bool {
		for j := range nw {
			if seen[j] || !sameRef(old[i].Scene, nw[j].Scene) || !sameRef(old[i].Fallback, nw[j].Fallback) {
				continue
			}
			seen[j] = true
			if match[j] < 0 || try(match[j], seen) {
				match[j] = i
				return true
			}
		}
		return false
	}
	for i := range old {
		if !try(i, make([]bool, len(nw))) {
			return false
		}
	}
	return true
}
