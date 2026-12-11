package core

import (
	"math/rand"
	"slices"
	"sort"
	"testing"

	"github.com/teru358/irl-live-keeper/internal/sceneids"
	"github.com/teru358/irl-live-keeper/internal/scenemap"
	"github.com/teru358/irl-live-keeper/internal/settings"
	"github.com/teru358/irl-live-keeper/internal/switcher"
)

// core の resolveName は switcher の resolveScene と同じ契約（core は switcher の非公開関数を使えないので、同じ規則の写し）。
// 公開の switcher.ResolveFallbacks の待機の引き方を物差しにして、乱数の入力で食い違わないことを確かめる。
func TestResolveNameParityWithSwitcher(t *testing.T) {
	rng := rand.New(rand.NewSource(16))
	pool := []string{"", "A", "B", "C", " A", "A ", "Gone", "ａ"}
	uuids := []string{"u1", "u2", "u3", "u4", "stale"}
	for trial := 0; trial < 2000; trial++ {
		m := &scenemap.Map{Scenes: map[string]scenemap.Container{}}
		for _, u := range uuids[:4] {
			if rng.Intn(4) > 0 {
				m.Scenes[u] = scenemap.Container{Name: pool[rng.Intn(len(pool))]}
			}
		}
		if rng.Intn(10) == 0 {
			m = nil
		}
		b := switcher.SceneBindings{Bindings: map[string]string{}, Unresolvable: map[string]struct{}{}}
		for _, n := range pool {
			switch rng.Intn(4) {
			case 0:
				b.Bindings[n] = uuids[rng.Intn(len(uuids))]
			case 1:
				b.Unresolvable[n] = struct{}{}
				if rng.Intn(2) == 0 {
					b.Bindings[n] = uuids[rng.Intn(len(uuids))]
				}
			}
		}
		for _, name := range pool {
			want := switcher.ResolveFallbacks(m, name, nil, b).Standby
			if got := resolveName(m, name, b); got != want {
				t.Fatalf("name=%q map=%v b=%+v: resolveName=%q, switcher=%q", name, m, b, got, want)
			}
		}
	}
}

// 地図なしの整え（sceneids.Tidy）は、引き直し（sceneids.Resolve）が「生きている記録」と見るものと同じ決め方。
// 設定のどの名前も地図にない（名前では何も引けない）ようにして、Resolve が残す項目の鍵と一致することを確かめる。
func TestTidyEntriesParityWithResolve(t *testing.T) {
	rng := rand.New(rand.NewSource(17))
	// 項目ごとに違う名前にする（同じ名前を別の項目の記録から借りる動きは、投影の試験が見る）
	for trial := 0; trial < 1000; trial++ {
		next := 0
		pick := func() string { next++; return "n" + string(rune('a'+next)) }
		n := settings.SceneNames{Standby: pick()}
		if rng.Intn(2) == 0 {
			n.Start = pick()
		}
		for i := rng.Intn(4); i > 0; i-- {
			n.Fallbacks = append(n.Fallbacks, settings.SceneNameRow{Scene: pick(), Fallback: pick()})
		}
		// 地図のシーンの名前は設定と無関係（"m1" など）。UUID u1..u4 が実在する
		m := &scenemap.Map{Scenes: map[string]scenemap.Container{}}
		for i, u := range []string{"u1", "u2", "u3", "u4"} {
			m.Scenes[u] = scenemap.Container{Name: "m" + string(rune('1'+i))}
		}
		var entries []sceneids.Entry
		for _, s := range sceneids.Slots(n) {
			if rng.Intn(3) == 0 {
				continue // 記録なし
			}
			name := s.Name
			if rng.Intn(3) == 0 {
				name = "old-" + name // 値違い
			}
			entries = append(entries, sceneids.Entry{Item: s.Item, Row: s.Row, Name: name, UUID: []string{"u1", "u2", "u3", "u4"}[rng.Intn(4)]})
		}
		// 設定にない行の記録
		if rng.Intn(2) == 0 {
			entries = append(entries, sceneids.Entry{Item: sceneids.ItemFallbackScene, Row: "Z", Name: "Z", UUID: "u1"})
		}
		tidy := sceneids.Tidy(n, entries)
		res := sceneids.Resolve(sceneids.Input{Map: m, Names: n, StartEnabled: true, Entries: entries})
		var got, want []string
		for _, e := range res.Entries {
			got = append(got, string(e.Item)+"/"+e.Row)
		}
		for _, e := range tidy {
			want = append(want, string(e.Item)+"/"+e.Row)
		}
		sort.Strings(got)
		sort.Strings(want)
		if !slices.Equal(got, want) {
			t.Fatalf("names=%+v entries=%+v\n  Resolve の鍵=%v\n  整えの鍵=%v", n, entries, got, want)
		}
	}
}
