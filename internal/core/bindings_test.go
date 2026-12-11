package core

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/teru358/irl-live-keeper/internal/i18n"
	"github.com/teru358/irl-live-keeper/internal/sceneids"
	"github.com/teru358/irl-live-keeper/internal/scenemap"
	"github.com/teru358/irl-live-keeper/internal/settings"
	"github.com/teru358/irl-live-keeper/internal/switcher"
)

// SI-16: 結び付きを Machine へ渡す所（表 bindings-wiring-table v0.2 §7 の BW-T08〜T13）。

func withRows(rows ...switcher.FallbackRow) option {
	return func(_ *switcher.Config, d *Deps) { d.SceneFallbacks = rows }
}

func withStandby(name string) option {
	return func(_ *switcher.Config, d *Deps) { d.StandbyScene = name }
}

// renamedMap は例の地図の uuid のシーンを name に改名したもの（UUID は同じ）。
func renamedMap(uuid, name string) *scenemap.Map {
	m := testMap()
	c := m.Scenes[uuid]
	c.Name = name
	m.Scenes[uuid] = c
	return m
}

// sameNamed は uuids のシーンを全部 name にした地図（同じ名前に複数の UUID）。
func sameNamed(name string, uuids ...string) *scenemap.Map {
	m := testMap()
	for _, u := range uuids {
		c := m.Scenes[u]
		c.Name = name
		m.Scenes[u] = c
	}
	return m
}

func (h *harness) connectWith(m *scenemap.Map) {
	h.t.Helper()
	h.obsEvent(switcher.OBSConnected{At: h.clk.Now(), Scene: camera, SceneUUID: camera, Map: m})
}

func (h *harness) sendMap(m *scenemap.Map) {
	h.t.Helper()
	h.obsEvent(switcher.SceneMapChanged{At: h.clk.Now(), Map: m})
}

// tables は Machine へ渡した入力に添えた結び付きの全量を、入力の順に集める（添えていなければ nil）。
func tables(seen []any) []*switcher.SceneBindings {
	var out []*switcher.SceneBindings
	for _, v := range seen {
		switch e := v.(type) {
		case switcher.OBSConnected:
			out = append(out, e.SceneBindings)
		case switcher.SceneMapChanged:
			out = append(out, e.SceneBindings)
		case switcher.ScenesConfigured:
			out = append(out, e.SceneBindings)
		}
	}
	return out
}

func lastTable(t *testing.T, seen []any) switcher.SceneBindings {
	t.Helper()
	ts := tables(seen)
	if len(ts) == 0 || ts[len(ts)-1] == nil {
		t.Fatalf("結び付きの表が添えられていない: %v", ts)
	}
	return *ts[len(ts)-1]
}

func wantBindings(t *testing.T, what string, got switcher.SceneBindings, want map[string]string) {
	t.Helper()
	if !maps.Equal(got.Bindings, want) {
		t.Errorf("%s: 結び付き = %v, want %v", what, got.Bindings, want)
	}
}

// entriesOf は記録の項目（中核ループが静かなときだけ呼ぶ）。
func (h *harness) entriesOf() []sceneids.Entry { return slices.Clone(h.core.ids.file.Entries) }

// BW-T08 AttachEveryMap: 地図に関わる入口ごとに、門と全量の表が同じ1つの入力に載る。
func TestBWT08AttachEveryMap(t *testing.T) {
	rows := withRows(switcher.FallbackRow{Scene: camera, Fallback: talk})
	full := map[string]string{standby: standby, camera: camera, talk: talk}
	t.Run("接続・同値の地図の読み直し・設定の保存のどれにも1回ずつ添付される", func(t *testing.T) {
		h := newHarness(t, rows)
		h.start()
		h.settle()
		h.connectIn(testCollection)
		seen := h.settle()
		if n := len(tables(seen)); n != 1 {
			t.Fatalf("接続で表を載せた入力 = %d, want 1: %v", n, gateLog(seen))
		}
		wantBindings(t, "接続", lastTable(t, seen), full)
		if g := gateLog(seen); len(g) != 1 || g[0] != "C:open" {
			t.Errorf("接続の門と表が同じ入力にない: %v", g)
		}
		h.mapIn(testCollection) // 同値
		seen = h.settle()
		if g := gateLog(seen); len(g) != 1 || g[0] != "M:open" {
			t.Errorf("同値の地図: %v", g)
		}
		wantBindings(t, "同値の地図", lastTable(t, seen), full)
		auto := false
		sc := h.core.Settings().Scenes
		sc.AutoEnabled = auto
		h.save(SettingsChange{Scenes: &sc})
		seen = h.settle()
		if g := gateLog(seen); len(g) != 1 || g[0] != "S:open" {
			t.Errorf("設定の保存: %v", g)
		}
		wantBindings(t, "設定の保存", lastTable(t, seen), full)
	})
	t.Run("入力の地図を後で書き換えても core と Machine は変わらない", func(t *testing.T) {
		h := newHarness(t, rows)
		h.start()
		m := mapIn(testCollection)
		h.connectWith(m)
		h.settle()
		c := m.Scenes[camera]
		c.Name = "書き換えた"
		m.Scenes[camera] = c
		delete(m.Scenes, talk)
		sc := h.core.Settings().Scenes
		h.save(SettingsChange{Scenes: &sc})
		seen := h.settle()
		wantBindings(t, "書き換えのあとの保存", lastTable(t, seen), full)
		if got := h.core.Snapshot().SceneDetails[camera].Name; got != camera {
			t.Errorf("core の地図が書き換わった: %q", got)
		}
	})
	t.Run("legacy・未指定・不一致は引き直さず空の表を渡す", func(t *testing.T) {
		for name, tc := range map[string]struct {
			opt     option
			connect func(*harness)
		}{
			"legacy": {withCollection(testCollection), func(h *harness) { h.connectLegacy(testCollection) }},
			"未指定":    {withCollection(""), func(h *harness) { h.connectIn(testCollection) }},
			"不一致":    {withCollection(testCollection), func(h *harness) { h.connectIn(otherCollection) }},
		} {
			h := newHarness(t, rows, tc.opt)
			h.start()
			h.settle()
			tc.connect(h)
			seen := h.settle()
			ts := tables(seen)
			if len(ts) != 1 || ts[0] == nil || ts[0].Bindings == nil || ts[0].Unresolvable == nil || len(ts[0].Bindings) != 0 || len(ts[0].Unresolvable) != 0 {
				t.Errorf("%s: 空の全量の表のはず: %+v", name, ts)
			}
			if n := len(h.entriesOf()); n != 0 {
				t.Errorf("%s: 引き直さないのに記録ができた: %v", name, h.entriesOf())
			}
		}
	})
	t.Run("停止の開始のあとは、最後の表をそのまま渡し、記録は変えない", func(t *testing.T) {
		h := newHarness(t, rows)
		h.start()
		h.settle()
		h.connectIn(testCollection)
		h.settle()
		before := h.entriesOf()
		h.core.Stopping(t.Context())
		h.settle()
		h.sendMap(renamedMap(talk, "Talk2")) // 改名は、停止の開始のあとには引き直しに使わない
		seen := h.waitSeen("停止後の地図", func(v any) bool { _, ok := v.(switcher.SceneMapChanged); return ok })
		wantBindings(t, "停止後", lastTable(t, seen), full)
		if !slices.Equal(before, h.entriesOf()) {
			t.Errorf("停止の開始のあとに記録が変わった: %v → %v", before, h.entriesOf())
		}
	})
}

// BW-T09 RenameIdentity: 設定の名前が OBS で改名されても、同じ UUID を引き続ける。
func TestBWT09RenameIdentity(t *testing.T) {
	states := map[string]func(*harness) int{
		"待機でない": func(h *harness) int {
			h.connect(false, camera)
			h.waitSnap("接続", sceneIs(camera))
			return len(h.obs.Calls())
		},
		"自動の待機": func(h *harness) int { return h.autoStandby(camera) },
		"手動の待機": func(h *harness) int { return h.manualStandby(camera) },
	}
	owners := map[string]string{"待機でない": "none", "自動の待機": "auto", "手動の待機": "manual"}
	for name, setup := range states {
		t.Run("待機シーンの改名（"+name+"）", func(t *testing.T) {
			h := newHarness(t)
			h.start()
			calls := setup(h)
			h.settle()
			ret := ""
			if owners[name] != "none" {
				ret = camera
			}
			h.sendMap(renamedMap(standby, "Standby2"))
			seen := h.settle()
			wantBindings(t, "改名のあと", lastTable(t, seen), map[string]string{standby: standby})
			s := h.core.Snapshot()
			if !standbyIs(owners[name], ret)(s) {
				t.Errorf("持ち主・戻り先が変わった: %+v", s.OBS.Standby)
			}
			if n := len(h.obs.Calls()); n != calls {
				t.Errorf("改名で余分な操作: %v", callsSince(h.obs, calls))
			}
			if s.SceneDetails[standby].Kind != "standby" || s.SceneDetails[standby].Name != "Standby2" {
				t.Errorf("改名した待機の種類・表示: %+v", s.SceneDetails[standby])
			}
			// 旧名の新しいシーンができても、結び付きは同じ UUID のまま
			m := renamedMap(standby, "Standby2")
			m.Scenes["new-uuid"] = scenemap.Container{Name: standby}
			h.sendMap(m)
			seen = h.settle()
			wantBindings(t, "旧名の新UUID", lastTable(t, seen), map[string]string{standby: standby})
			s = h.core.Snapshot()
			if !standbyIs(owners[name], ret)(s) || s.SceneDetails["new-uuid"].Kind == "standby" {
				t.Errorf("旧名の新UUIDに乗り換えた: %+v %+v", s.OBS.Standby, s.SceneDetails["new-uuid"])
			}
		})
	}
	t.Run("待機先の行の改名と、同名のシーンが複数あるとき記録の UUID を選ぶ", func(t *testing.T) {
		h := newHarness(t, withRows(switcher.FallbackRow{Scene: camera, Fallback: talk}))
		h.start()
		h.settle()
		h.connectIn(testCollection)
		h.settle()
		m := renamedMap(talk, "Talk2")
		h.sendMap(m)
		seen := h.settle()
		wantBindings(t, "行の改名", lastTable(t, seen), map[string]string{standby: standby, camera: camera, talk: talk})
		if got := h.core.Snapshot().SceneDetails[talk]; got.Kind != "standby" || got.Name != "Talk2" {
			t.Errorf("改名した待機先: %+v", got)
		}
		// 同名のシーンが辞書順で先に現れても、記録の UUID
		m = testMap()
		m.Scenes["AAA"] = scenemap.Container{Name: camera}
		h.sendMap(m)
		seen = h.settle()
		wantBindings(t, "同名複数", lastTable(t, seen), map[string]string{standby: standby, camera: camera, talk: talk})
	})
}

// BW-T10 BindingOnly: 同じ地図でも、設定の保存で結び付きだけが変わることがある。名前だけで別の UUID を引かない。
func TestBWT10BindingOnly(t *testing.T) {
	t.Run("同じ UUID の新しい名前の保存は世代を保ち、別の UUID に替える保存は世代を更新する", func(t *testing.T) {
		h := newHarness(t, withStandby(standby))
		h.start()
		h.settle()
		ret := h.autoStandby(camera)
		_ = ret
		h.settle()
		h.sendMap(renamedMap(standby, "Standby2"))
		h.settle()
		sc := h.core.Settings().Scenes
		sc.Standby = "Standby2" // 同じ UUID の新しい名前
		h.save(SettingsChange{Scenes: &sc})
		seen := h.settle()
		wantBindings(t, "同じUUIDの新名", lastTable(t, seen), map[string]string{"Standby2": standby})
		if s := h.core.Snapshot(); !standbyIs("auto", camera)(s) {
			t.Errorf("同じ UUID の保存で持ち主・戻り先が変わった: %+v", s.OBS.Standby)
		}
		sc.Standby = talk // 別の UUID
		h.save(SettingsChange{Scenes: &sc})
		seen = h.settle()
		wantBindings(t, "別UUID", lastTable(t, seen), map[string]string{talk: talk})
		if s := h.core.Snapshot(); s.OBS.Standby.Owner != "none" {
			t.Errorf("別の UUID の保存で持ち主が残った: %+v", s.OBS.Standby)
		}
	})
	t.Run("設定の名前が OBS にないときは、引けない（名前で別のシーンを引かない）", func(t *testing.T) {
		h := newHarness(t, withRows(switcher.FallbackRow{Scene: camera, Fallback: talk}))
		h.start()
		h.settle()
		h.connectIn(testCollection)
		h.settle()
		sc := h.core.Settings().Scenes
		sc.SceneFallbacks = []switcher.FallbackRow{{Scene: camera, Fallback: "Gone"}}
		h.save(SettingsChange{Scenes: &sc})
		seen := h.settle()
		wantBindings(t, "存在しない名前", lastTable(t, seen), map[string]string{standby: standby, camera: camera})
		if got := h.core.Snapshot().SceneDetails[talk]; got.Kind != "none" {
			t.Errorf("行の宛先が消えたのに待機先のまま: %+v", got)
		}
	})
	t.Run("引けない名前の追加と解除が Machine へ届く", func(t *testing.T) {
		// 待機と行の scene に同じ名前 A を置き、記録の UUID を別々にしておく（同じ名前に2つの UUID）
		target := sceneids.Target{Host: "h", Port: 1, Collection: testCollection}
		restored := sceneids.File{Target: target, Entries: []sceneids.Entry{
			{Item: sceneids.ItemStandby, Name: "A", UUID: standby},
			{Item: sceneids.ItemFallbackScene, Row: "A", Name: "A", UUID: talk},
		}}
		opt := func(_ *switcher.Config, d *Deps) {
			d.StandbyScene, d.SceneFallbacks = "A", []switcher.FallbackRow{{Scene: "A", Fallback: ""}}
			d.SceneIDsTarget, d.SceneIDsRestored = target, restored
		}
		h := newHarness(t, opt)
		h.start()
		h.settle()
		h.connectWith(sameNamed("A", standby, talk))
		seen := h.settle()
		got := lastTable(t, seen)
		if _, bad := got.Unresolvable["A"]; !bad {
			t.Fatalf("同名2つの UUID が引けない名前にならない: %+v", got)
		}
		// 名前を片方にすると、引けない名前が解除される
		sc := h.core.Settings().Scenes
		sc.SceneFallbacks = nil
		h.save(SettingsChange{Scenes: &sc})
		seen = h.settle()
		got = lastTable(t, seen)
		if _, bad := got.Unresolvable["A"]; bad {
			t.Errorf("引けない名前が解除されない: %+v", got)
		}
	})
}

// BW-T11 OfflineProjection: 切断の間は地図を引き直さず、記録から結び付きを投影する。
func TestBWT11OfflineProjection(t *testing.T) {
	rows := withRows(switcher.FallbackRow{Scene: camera, Fallback: talk})
	t.Run("切断中の保存は、記録の同じ UUID を投影する", func(t *testing.T) {
		h := newHarness(t, rows)
		h.start()
		h.settle()
		h.connectIn(testCollection)
		h.settle()
		h.disconnect()
		h.settle()
		sc := h.core.Settings().Scenes
		sc.AutoEnabled = !sc.AutoEnabled
		h.save(SettingsChange{Scenes: &sc})
		seen := h.settle()
		wantBindings(t, "切断中の保存", lastTable(t, seen), map[string]string{standby: standby, camera: camera, talk: talk})
		// 別の名前の保存は、記録の名前と違うので投影しない（未登録）。記録は捨てる
		sc.Standby = "Else"
		h.save(SettingsChange{Scenes: &sc})
		seen = h.settle()
		wantBindings(t, "別名の保存", lastTable(t, seen), map[string]string{camera: camera, talk: talk})
		for _, e := range h.entriesOf() {
			if e.Item == sceneids.ItemStandby {
				t.Errorf("値違いの記録が残った: %v", e)
			}
		}
	})
	t.Run("行を消して同じ名前で足し直しても、古い記録を拾わない", func(t *testing.T) {
		h := newHarness(t, rows)
		h.start()
		h.settle()
		h.connectIn(testCollection)
		h.settle()
		h.disconnect()
		h.settle()
		sc := h.core.Settings().Scenes
		sc.SceneFallbacks = nil
		h.save(SettingsChange{Scenes: &sc})
		h.settle()
		sc.SceneFallbacks = []switcher.FallbackRow{{Scene: camera, Fallback: talk}}
		h.save(SettingsChange{Scenes: &sc})
		seen := h.settle()
		wantBindings(t, "足し直し", lastTable(t, seen), map[string]string{standby: standby})
	})
	t.Run("状態ごとに、設定の入力で不要行・値違いが消えて保存される。行を足し直しても旧記録を拾わない。無効な開始時のシーンも追う", func(t *testing.T) {
		seed := sceneids.File{Target: idsTarget, Entries: []sceneids.Entry{
			{Item: sceneids.ItemStandby, Name: standby, UUID: standby},
			{Item: sceneids.ItemStart, Name: opening, UUID: opening},
			{Item: sceneids.ItemFallbackScene, Row: camera, Name: camera, UUID: camera},
			{Item: sceneids.ItemFallbackFallback, Row: camera, Name: talk, UUID: talk},
		}}
		states := map[string]struct {
			opts    []option
			connect func(*harness)
		}{
			"切断":     {nil, func(h *harness) { h.connectIn(testCollection); h.settle(); h.disconnect() }},
			"未指定":    {[]option{withCollection("")}, func(h *harness) { h.connectIn(testCollection) }},
			"不一致":    {nil, func(h *harness) { h.connectIn(otherCollection) }},
			"legacy": {nil, func(h *harness) { h.connectLegacy(testCollection) }},
			"空の地図":   {nil, func(h *harness) { h.connectWith(&scenemap.Map{Collection: testCollection}) }},
		}
		for name, st := range states {
			env := newIdsEnv(t, false)
			data, err := sceneids.Marshal(seed)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.MkdirAll(filepath.Dir(env.path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(env.path, data, 0o600); err != nil {
				t.Fatal(err)
			}
			opts := append([]option{rows, env.opt(t), func(_ *switcher.Config, d *Deps) { d.StartSceneName = opening }}, st.opts...)
			h := newHarness(t, opts...)
			h.start()
			h.settle()
			st.connect(h)
			h.settle()
			// 行を消す保存: 行の記録は消え、待機と開始時のシーンの記録は残る。ファイルにも反映される
			sc := h.core.Settings().Scenes
			sc.SceneFallbacks = nil
			h.save(SettingsChange{Scenes: &sc})
			h.settle()
			hasItem := func(es []sceneids.Entry, item sceneids.Item) bool {
				return slices.ContainsFunc(es, func(e sceneids.Entry) bool { return e.Item == item })
			}
			es := h.entriesOf()
			if hasItem(es, sceneids.ItemFallbackScene) || hasItem(es, sceneids.ItemFallbackFallback) || !hasItem(es, sceneids.ItemStandby) {
				t.Errorf("%s: 行を消した保存のあとの記録: %v", name, es)
			}
			if !hasItem(es, sceneids.ItemStart) {
				t.Errorf("%s: 無効な開始時のシーンの記録が消えた: %v", name, es)
			}
			eventually(t, name+": 整えた記録が保存される", func() bool {
				b, err := os.ReadFile(env.path)
				if err != nil {
					return false
				}
				f, err := sceneids.Parse(b)
				return err == nil && !hasItem(f.Entries, sceneids.ItemFallbackScene) && !hasItem(f.Entries, sceneids.ItemFallbackFallback)
			})
			// 同じ行を足し直しても、旧い記録を拾わない（切断・一致でない状態では、引き直さないので未登録のまま）
			sc.SceneFallbacks = []switcher.FallbackRow{{Scene: camera, Fallback: talk}}
			h.save(SettingsChange{Scenes: &sc})
			h.settle()
			if es := h.entriesOf(); hasItem(es, sceneids.ItemFallbackScene) {
				t.Errorf("%s: 足し直した行が旧い記録を拾った: %v", name, es)
			}
			h.cancel()
			<-h.runDone
		}
	})
	t.Run("起動の投影: 無効でも開始時のシーンを結ぶ。同じ名前に2つの UUID があれば引けない名前", func(t *testing.T) {
		restored := sceneids.File{Target: idsTarget, Entries: []sceneids.Entry{
			{Item: sceneids.ItemStandby, Name: "A", UUID: "u1"},
			{Item: sceneids.ItemFallbackScene, Row: "A", Name: "A", UUID: "u2"},
			{Item: sceneids.ItemStart, Name: opening, UUID: opening},
		}}
		var boot []any
		newHarness(t, withBoot(&boot), func(_ *switcher.Config, d *Deps) {
			d.StandbyScene, d.StartSceneName = "A", opening
			d.SceneFallbacks = []switcher.FallbackRow{{Scene: "A"}}
			d.SceneIDsTarget, d.SceneIDsRestored = idsTarget, restored
		})
		var got switcher.SceneBindings
		for _, v := range boot {
			if e, ok := v.(switcher.ScenesConfigured); ok && e.SceneBindings != nil {
				got = *e.SceneBindings
			}
		}
		if _, bad := got.Unresolvable["A"]; !bad || got.Bindings[opening] != opening {
			t.Errorf("起動の投影: %+v", got)
		}
	})
}

// BW-T12 StatusBindings: 種類と逃がし先の親は、結び付きの UUID で引く。表示は今の名前。
func TestBWT12StatusBindings(t *testing.T) {
	m := &scenemap.Map{Scenes: map[string]scenemap.Container{
		"u-wait": {Name: "Wait2"},
		"u-cam":  {Name: "Cam2", Items: []scenemap.Item{{SourceUUID: "in", SourceKind: scenemap.InputSource, Enabled: true}}},
		"u-alt":  {Name: "Alt2"},
		"u-dup":  {Name: "Dup"},
		"u-dup2": {Name: "Dup"},
	}, Inputs: map[string]scenemap.Input{"in": {CameraID: "cam1"}}}
	b := switcher.SceneBindings{
		Bindings:     map[string]string{"Wait": "u-wait", "Cam": "u-cam", "Alt": "u-alt", "Dup": "u-dup2"},
		Unresolvable: map[string]struct{}{},
	}
	t.Run("改名済みの待機と行の両端", func(t *testing.T) {
		got := sceneDetails(m, "Wait", []switcher.FallbackRow{{Scene: "Cam", Fallback: "Alt"}}, nil, b)
		if d := got["u-cam"]; d.Kind != "camera" || d.Name != "Cam2" {
			t.Errorf("監視対象の表示: %+v", d)
		}
		if d := got["u-alt"]; d.Kind != "standby" || !slices.Equal(d.FallbackOf, []string{"Cam2"}) {
			t.Errorf("行の宛先の逃がし先の親は今の名前: %+v", d)
		}
		if d := got["u-wait"]; d.Kind != "standby" {
			t.Errorf("改名済みの待機の種類: %+v", d)
		}
	})
	t.Run("引けない名前と欠落の明示行は、共通の待機へ暗黙で逃がさない", func(t *testing.T) {
		unres := switcher.SceneBindings{Bindings: b.Bindings, Unresolvable: map[string]struct{}{"Alt": {}}}
		got := sceneDetails(m, "Wait", []switcher.FallbackRow{{Scene: "Cam", Fallback: "Alt"}}, nil, unres)
		if d := got["u-alt"]; d.Kind != "none" || len(d.FallbackOf) != 0 {
			t.Errorf("引けない名前の宛先: %+v", d)
		}
		if d := got["u-wait"]; slices.Contains(d.FallbackOf, "Cam2") {
			t.Errorf("明示行があるのに待機へ暗黙で逃がした: %+v", d)
		}
		gone := sceneDetails(m, "Wait", []switcher.FallbackRow{{Scene: "Cam", Fallback: "Gone"}}, nil, b)
		if d := gone["u-wait"]; slices.Contains(d.FallbackOf, "Cam2") {
			t.Errorf("欠落の明示行: %+v", d)
		}
	})
	t.Run("同名の別 UUID は結び付きの UUID を引く。空の地図は何も出さない", func(t *testing.T) {
		got := sceneDetails(m, "Dup", nil, nil, b)
		if got["u-dup2"].Kind != "standby" || got["u-dup"].Kind == "standby" {
			t.Errorf("同名: u-dup2=%+v u-dup=%+v", got["u-dup2"], got["u-dup"])
		}
		if n := len(sceneDetails(nil, "Wait", nil, nil, b)); n != 0 {
			t.Errorf("空の地図: %d", n)
		}
	})
	t.Run("一致でないときは結び付きを使わず名前で引く", func(t *testing.T) {
		h := newHarness(t, withRows(switcher.FallbackRow{Scene: camera, Fallback: talk}))
		h.start()
		h.settle()
		h.connectIn(testCollection)
		h.settle()
		h.mapIn(otherCollection) // 不一致
		h.settle()
		if d := h.core.Snapshot().SceneDetails[talk]; d.Kind != "standby" {
			t.Errorf("名前で引いた種類: %+v", d)
		}
		// 不一致の間に改名されると、結び付きを使わないので、旧名の行は引けない
		m2 := renamedMap(talk, "Talk2")
		m2.Collection = otherCollection
		h.sendMap(m2)
		h.settle()
		if d := h.core.Snapshot().SceneDetails[talk]; d.Kind == "standby" {
			t.Errorf("不一致なのに結び付きで引いた: %+v", d)
		}
	})
}

// ---- BW-T13 WarningSource ----

func missingCodes(s Snapshot) []string {
	var out []string
	for _, w := range s.OBS.Warnings {
		if w.Code == "obs.scene_missing" {
			out = append(out, w.Values["name"].(string))
		}
	}
	return out
}

func withObsMissing(names ...string) option {
	return withWarnings(func() []i18n.Msg {
		out := []i18n.Msg{i18n.New("obs.scene_list", "error", "e")}
		for _, n := range names {
			out = append(out, i18n.New("obs.scene_missing", "name", n))
		}
		return out
	})
}

func TestBWT13WarningSource(t *testing.T) {
	t.Run("match: OBS 由来の欠落を外し、結び付きで引ければ警告なし。真の欠落は名前ごと1件", func(t *testing.T) {
		h := newHarness(t, withObsMissing(standby, "Gone"), withRows(switcher.FallbackRow{Scene: camera, Fallback: talk}))
		h.start()
		h.settle()
		h.connectIn(testCollection)
		h.settle()
		h.sendMap(renamedMap(standby, "Standby2")) // 記録ができたあとの改名
		h.settle()
		s := h.core.Snapshot()
		if got := missingCodes(s); len(got) != 0 {
			t.Errorf("結び付きで引けるのに欠落が出た: %v", got)
		}
		if !hasCode(s, "obs.scene_list") {
			t.Errorf("obs.scene_list が消えた: %v", codes(s))
		}
		// 真の欠落（待機を OBS にない名前にする）。OBS 由来と core の2つがあっても1件
		sc := h.core.Settings().Scenes
		sc.Standby = "Gone"
		h.save(SettingsChange{Scenes: &sc})
		h.settle()
		if got := missingCodes(h.core.Snapshot()); !slices.Equal(got, []string{"Gone"}) {
			t.Errorf("真の欠落 = %v, want [Gone] の1件", got)
		}
	})
	t.Run("不一致・閉門中は、名前の注意を出さない（SI-5 の抑止を保つ）", func(t *testing.T) {
		h := newHarness(t, withObsMissing("Gone"), withStandby("Gone"))
		h.start()
		h.settle()
		h.connectIn(otherCollection)
		h.settle()
		s := h.core.Snapshot()
		for _, c := range []string{"obs.scene_missing", "notice.scene_unresolvable", "notice.scene_rename_blocked", "obs.scene_list"} {
			if hasCode(s, c) {
				t.Errorf("不一致なのに %s: %v", c, codes(s))
			}
		}
	})
	t.Run("直前が一致の切断中は、OBS 由来の古い欠落を戻さず、core の注意を保つ", func(t *testing.T) {
		h := newHarness(t, withObsMissing("Gone"), withStandby("Gone"))
		h.start()
		h.settle()
		h.connectIn(testCollection)
		h.settle()
		if got := missingCodes(h.core.Snapshot()); !slices.Equal(got, []string{"Gone"}) {
			t.Fatalf("接続中の欠落 = %v", got)
		}
		h.disconnect()
		h.settle()
		if got := missingCodes(h.core.Snapshot()); !slices.Equal(got, []string{"Gone"}) {
			t.Errorf("切断中は core の最後の評価を保つ: %v", got)
		}
	})
	t.Run("同名の Unresolvable は専用の注意だけで、欠落と二重に出ない", func(t *testing.T) {
		target := sceneids.Target{Host: "h", Port: 1, Collection: testCollection}
		restored := sceneids.File{Target: target, Entries: []sceneids.Entry{
			{Item: sceneids.ItemStandby, Name: "A", UUID: standby},
			{Item: sceneids.ItemFallbackScene, Row: "A", Name: "A", UUID: talk},
		}}
		h := newHarness(t, withObsMissing("A"), func(_ *switcher.Config, d *Deps) {
			d.StandbyScene, d.SceneFallbacks = "A", []switcher.FallbackRow{{Scene: "A"}}
			d.SceneIDsTarget, d.SceneIDsRestored = target, restored
		})
		h.start()
		h.settle()
		h.connectWith(sameNamed("A", standby, talk))
		h.settle()
		s := h.core.Snapshot()
		if !hasCode(s, "notice.scene_unresolvable") || len(missingCodes(s)) != 0 {
			t.Errorf("引けない名前: %v", codes(s))
		}
		if n := countOfCode(codes(s), "notice.scene_unresolvable"); n != 1 {
			t.Errorf("名前ごと1件のはず: %d", n)
		}
	})
	t.Run("ログ: match は core の結果を1回だけ。legacy は obs。不一致は出さない", func(t *testing.T) {
		h := newHarness(t, withStandby("Gone"))
		h.start()
		h.settle()
		h.connectIn(testCollection)
		h.settle()
		h.core.Snapshot()
		sc := h.core.Settings().Scenes
		h.save(SettingsChange{Scenes: &sc}) // 同じ評価結果の再公開
		h.settle()
		want := `The scene \"Gone\" is missing in OBS.`
		if n := strings.Count(h.log.String(), want); n != 1 {
			t.Errorf("名前の WARN = %d回, want 1（引用は1回）:\n%s", n, h.log.String())
		}
		// 一致で出したあと、不一致・未指定・切断では、別の欠落した名前を保存しても新しい WARN は出ない
		// （同じ名前の重複でごまかされないよう、保存のたびに名前を替える）
		missing := func() int { return strings.Count(h.log.String(), "is missing in OBS") }
		saveStandby := func(name string) {
			t.Helper()
			s := h.core.Settings().Scenes
			s.Standby = name
			h.save(SettingsChange{Scenes: &s})
			h.settle()
		}
		h.mapIn(otherCollection) // 不一致
		h.settle()
		saveStandby("Gone2")
		name := "Gone"
		h.saveTarget("") // 未指定
		h.settle()
		saveStandby("Gone3")
		h.disconnect() // 切断（直前は閉門）
		h.settle()
		saveStandby("Gone4")
		if missing() != 1 || strings.Contains(h.log.String(), name+"2") || strings.Contains(h.log.String(), name+"3") || strings.Contains(h.log.String(), name+"4") {
			t.Errorf("閉門中・不一致・未指定・切断で名前の WARN が出た:\n%s", h.log.String())
		}
		// 初めから不一致でも出さない
		h2 := newHarness(t, withStandby("Gone"))
		h2.start()
		h2.settle()
		h2.connectIn(otherCollection)
		h2.settle()
		if strings.Contains(h2.log.String(), "Gone") {
			t.Errorf("不一致なのに名前の WARN: %s", h2.log.String())
		}
	})
}

// 改名の候補が重なって当てられないとき、status に専用の注意が名前ごとに出る。切断しても core の最後の評価を保つ。
func TestBWT13RenameBlockedEndToEnd(t *testing.T) {
	h := newHarness(t, withObsMissing(standby), withRows(switcher.FallbackRow{Scene: camera, Fallback: talk}))
	h.start()
	h.settle()
	h.connectIn(testCollection)
	h.settle()
	// 待機と待機先が、同じ新しい名前に改名された（2つの名前が1つになる）。候補は当てられない
	h.sendMap(sameNamed("Merged", standby, talk))
	h.settle()
	blocked := func() []string {
		var out []string
		for _, w := range h.core.Snapshot().OBS.Warnings {
			if w.Code == "notice.scene_rename_blocked" || w.Code == "notice.scene_rename_overlap" { // 重なりは2つの名前を出す文（SI-17）
				out = append(out, w.Values["name"].(string))
			}
		}
		return out
	}
	if got := blocked(); len(got) == 0 {
		t.Fatalf("重なった改名の注意が status にない: %v / %v", got, codes(h.core.Snapshot()))
	}
	want := blocked()
	if got := missingCodes(h.core.Snapshot()); len(got) != 0 {
		t.Errorf("直せなかった改名が欠落とも二重に出た: %v", got)
	}
	h.disconnect()
	h.settle()
	if got := blocked(); !slices.Equal(got, want) {
		t.Errorf("切断で core の注意が変わった: %v → %v", want, got)
	}
	if got := missingCodes(h.core.Snapshot()); len(got) != 0 {
		t.Errorf("切断で OBS 由来の古い欠落が戻った: %v", got)
	}
}

// 全 NoteKind の行き先と、status・ベルの文の一致。
func TestBWT13EveryNoteKind(t *testing.T) {
	names := settings.SceneNames{Standby: "S", Start: "T"}
	c := newHarness(t, withStandby("S")).core // Run しない。中核ループの状態を直接見る
	c.mapCopy = testMap()
	res := sceneids.Result{Notes: []sceneids.Note{
		{Kind: sceneids.NoteTaken, Name: "A", UUID: "u"},
		{Kind: sceneids.NoteConflict, Name: "B", UUIDs: []string{"u", "v"}},
		{Kind: sceneids.NoteRenameBlocked, Name: "C", Reason: &sceneids.BlockReason{Kind: sceneids.BlockOverlap, Candidate: sceneids.Change{To: "C2"}}},
		{Kind: sceneids.NoteRenameBlocked, Name: "D", Reason: &sceneids.BlockReason{Kind: sceneids.BlockInvalid, Candidate: sceneids.Change{To: "D2"}}},
	}}
	base := c.buildBase(res, names)
	byName := map[string]sceneNote{}
	for _, n := range base {
		byName[n.Name+"/"+n.Kind.condType()] = n
	}
	for _, k := range []string{"A/" + noteUnresolvable.condType(), "B/" + noteUnresolvable.condType(), "C/" + noteRenameBlocked.condType(), "D/" + noteRenameBlocked.condType(), "S/" + noteMissing.condType()} {
		if _, ok := byName[k]; !ok {
			t.Errorf("注意の候補に %s がない: %v", k, base)
		}
	}
	if byName["A/"+noteUnresolvable.condType()].Values["reason"] != "taken" || byName["B/"+noteUnresolvable.condType()].Values["reason"] != "conflict" {
		t.Errorf("引けない理由: %v", base)
	}
	if v := byName["C/"+noteRenameBlocked.condType()].Values; v["reason"] != "overlap" || v["to"] != "C2" {
		t.Errorf("重なりの値: %v", v)
	}
	// 評価は、一致で評価済みのときだけ。文は status とベルで同じ
	c.ids.base, c.ids.baseOK = base, true
	ok, notes := c.evalSceneNotes(collectionView{State: collMatch}, []string{"F"})
	if !ok || !slices.ContainsFunc(notes, func(n sceneNote) bool { return n.Name == "F" && n.Kind == noteMissing }) {
		t.Fatalf("評価結果: %v %v", ok, notes)
	}
	if ok, _ := c.evalSceneNotes(collectionView{State: collMismatch}, nil); ok {
		t.Errorf("不一致は未評価のはず")
	}
	c.ids.baseOK = false
	if ok, _ := c.evalSceneNotes(collectionView{State: collMatch}, nil); ok {
		t.Errorf("空の地図（未評価）は評価しないはず")
	}
	c.ids.baseOK = true
	msgs := sceneNoteMessages(notes)
	for _, n := range pickSceneNotes(notes) {
		want := condMessage(n.Kind.condType(), n.vals())
		if !slices.ContainsFunc(msgs, func(m i18n.Msg) bool { return i18n.Render(i18n.JA, m) == i18n.Render(i18n.JA, want) }) {
			t.Errorf("status の文とベルの文が違う: %v", n)
		}
	}
}

// BW-T05（core 側）: 開始時のシーンの名前は、無効でも保つ。カメラだけの保存でも欠けない。
func TestBWT05CoreStartSceneName(t *testing.T) {
	h := newHarness(t, func(_ *switcher.Config, d *Deps) { d.StartSceneName = "Opening" })
	h.start()
	h.settle()
	if got := h.core.Settings().Scenes; got.StartScene != nil || got.StartSceneName != "Opening" {
		t.Fatalf("無効の開始時のシーン: %+v", got)
	}
	cams := []CameraSettings{{ID: mainCam, Name: "別の名前", OnBad: scenemap.MotionStandby, Thresholds: testThresholds}}
	h.save(SettingsChange{Cameras: cams}) // カメラだけの保存
	if got := h.core.Settings().Scenes; got.StartSceneName != "Opening" {
		t.Errorf("カメラだけの保存で名前が欠けた: %+v", got)
	}
	on := camera
	sc := h.core.Settings().Scenes
	sc.StartScene = &on
	h.save(SettingsChange{Scenes: &sc})
	if got := h.core.Settings().Scenes; got.StartScene == nil || got.StartSceneName != camera {
		t.Errorf("有効にした: %+v", got)
	}
	sc.StartScene, sc.StartSceneName = nil, talk
	h.save(SettingsChange{Scenes: &sc})
	if got := h.core.Settings().Scenes; got.StartScene != nil || got.StartSceneName != talk {
		t.Errorf("無効に戻した: %+v", got)
	}
}

// BW-E01: 最初の ScenesConfigured は、記録から投影した結び付きと GateNone を1つの入力で運ぶ。
func TestBWE01InitialConfigured(t *testing.T) {
	var boot []any
	restored := sceneids.File{Target: idsTarget, Entries: []sceneids.Entry{{Item: sceneids.ItemStandby, Name: standby, UUID: "kept"}}}
	h := newHarness(t, withBoot(&boot), func(_ *switcher.Config, d *Deps) {
		d.SceneIDsTarget, d.SceneIDsRestored = idsTarget, restored
	})
	_ = h
	var sc switcher.ScenesConfigured
	n := 0
	for _, v := range boot {
		if e, ok := v.(switcher.ScenesConfigured); ok {
			sc, n = e, n+1
		}
	}
	if n != 1 {
		t.Fatalf("最初の ScenesConfigured = %d個: %v", n, boot)
	}
	if sc.SceneBindings == nil || sc.SceneBindings.Bindings[standby] != "kept" || sc.CollectionGate != switcher.GateNone {
		t.Errorf("最初の ScenesConfigured: %+v", sc)
	}
}
