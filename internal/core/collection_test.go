package core

import (
	"context"
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/teru358/irl-live-keeper/internal/i18n"
	"github.com/teru358/irl-live-keeper/internal/scenemap"
	"github.com/teru358/irl-live-keeper/internal/switcher"
)

// SI-5: コレクションの状態と門の値（表 core-table-collection v0.2 の試験の列 CC-SQ01〜20）。

const otherCollection = "other"

func withCollection(s string) option {
	return func(_ *switcher.Config, d *Deps) { d.SceneCollection = s }
}

// withBoot は New が最初に Machine へ渡した入力を rec に集める（Run の前の入力を見るため）。
func withBoot(rec *[]any) option {
	return func(_ *switcher.Config, d *Deps) { d.observe = func(v any) { *rec = append(*rec, v) } }
}

// withWarnings は OBS の層が出す注意（Deps.WarningMessages）を差し込む。
func withWarnings(f func() []i18n.Msg) option {
	return func(_ *switcher.Config, d *Deps) { d.WarningMessages = f }
}

// mapIn は例の地図で、コレクションの名前だけを name にしたもの。
func mapIn(name string) *scenemap.Map {
	m := testMap()
	m.Collection = name
	return m
}

// connectIn は streaming でない通常の接続（Camera を program に）をコレクション name で流す。
func (h *harness) connectIn(name string) {
	h.t.Helper()
	h.obsEvent(switcher.OBSConnected{At: h.clk.Now(), Scene: camera, SceneUUID: camera, Map: mapIn(name)})
}

func (h *harness) connectLegacy(name string) {
	h.t.Helper()
	h.obsEvent(switcher.OBSConnected{At: h.clk.Now(), Scene: camera, SceneUUID: camera, Map: mapIn(name), Legacy: true})
}

func (h *harness) mapIn(name string) {
	h.t.Helper()
	h.obsEvent(switcher.SceneMapChanged{At: h.clk.Now(), Map: mapIn(name)})
}

func (h *harness) disconnect() {
	h.t.Helper()
	h.obsEvent(switcher.OBSDisconnected{At: h.clk.Now()})
}

// save は設定の保存を core に渡す。
func (h *harness) save(c SettingsChange) {
	h.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), wait)
	defer cancel()
	if err := h.core.ApplySettings(ctx, c); err != nil {
		h.t.Fatal(err)
	}
}

func (h *harness) saveTarget(name string) {
	h.t.Helper()
	h.save(SettingsChange{SceneCollection: &name})
}

// gateLog は Machine へ渡した入力のうち、門を運ぶ4種類を「C:open」「M:closed」「S:none」「D」の列にする。
func gateLog(seen []any) []string {
	var out []string
	for _, v := range seen {
		switch e := v.(type) {
		case switcher.OBSConnected:
			out = append(out, "C:"+e.CollectionGate.String())
		case switcher.SceneMapChanged:
			out = append(out, "M:"+e.CollectionGate.String())
		case switcher.ScenesConfigured:
			out = append(out, "S:"+e.CollectionGate.String())
		case switcher.OBSDisconnected:
			out = append(out, "D")
		}
	}
	return out
}

func wantLog(t *testing.T, what string, seen []any, want ...string) {
	t.Helper()
	got := gateLog(seen)
	if !slices.Equal(got, want) {
		t.Errorf("%s: Machine へ渡した入力 = %v, want %v", what, got, want)
	}
}

// codes は注意の code の列。
func codes(s Snapshot) []string {
	var out []string
	for _, w := range s.OBS.Warnings {
		out = append(out, w.Code)
	}
	return out
}

func hasCode(s Snapshot, code string) bool { return slices.Contains(codes(s), code) }

func collIs(state, name, setting string) func(Snapshot) bool {
	return func(s Snapshot) bool {
		return s.OBS.CollectionState == state && s.OBS.Collection == name && s.OBS.CollectionSetting == setting
	}
}

func wantColl(t *testing.T, what string, s Snapshot, state, name, setting string) {
	t.Helper()
	if !collIs(state, name, setting)(s) {
		t.Errorf("%s: collection = (%q, %q, %q), want (%q, %q, %q)", what, s.OBS.CollectionState, s.OBS.Collection, s.OBS.CollectionSetting, state, name, setting)
	}
}

func wantFirstWarning(t *testing.T, what string, s Snapshot, code string) {
	t.Helper()
	if code == "" {
		for _, c := range codes(s) {
			if strings.HasPrefix(c, "obs.collection_") {
				t.Errorf("%s: コレクションの注意 %s が出ている（なし のはず）: %v", what, c, codes(s))
			}
		}
		return
	}
	if cs := codes(s); len(cs) == 0 || cs[0] != code || countOfCode(cs, "obs.collection_") != 1 {
		t.Errorf("%s: 注意の先頭 = %v, want %s が先頭で1件", what, cs, code)
	}
}

func countOfCode(cs []string, prefix string) int {
	n := 0
	for _, c := range cs {
		if strings.HasPrefix(c, prefix) {
			n++
		}
	}
	return n
}

// ---- CC-SQ01〜04 起動と OBS の起動 ----

// CC-SQ01 StartupUnset: 対象が空。未接続でも未指定の注意を出し、最初の接続から閉じた門を付ける。
func TestCCSQ01StartupUnset(t *testing.T) {
	var boot []any
	h := newHarness(t, withCollection(""), withBoot(&boot))
	if got := gateLog(boot); !slices.Equal(got, []string{"S:none"}) {
		t.Fatalf("起動の入力 = %v, want [S:none]", got)
	}
	s := h.core.Snapshot()
	wantColl(t, "起動", s, "unset", "", "")
	wantFirstWarning(t, "起動", s, "obs.collection_unset")
	h.start()
	h.settle()
	h.connectIn(testCollection)
	seen := h.settle()
	wantLog(t, "接続", seen, "C:closed")
	s = h.core.Snapshot()
	wantColl(t, "接続", s, "unset", testCollection, "")
	wantFirstWarning(t, "接続", s, "obs.collection_unset")
	if n := len(h.obs.Calls()); n != 0 {
		t.Errorf("門が閉じているのに OBS を操作した: %v", h.obs.Calls())
	}
}

// CC-SQ02 StartupMatch: 対象と同じコレクションの OBS が起動済み。
func TestCCSQ02StartupMatch(t *testing.T) {
	var boot []any
	h := newHarness(t, withBoot(&boot))
	if got := gateLog(boot); !slices.Equal(got, []string{"S:none"}) {
		t.Fatalf("起動の入力 = %v, want [S:none]", got)
	}
	wantColl(t, "起動", h.core.Snapshot(), "offline", "", testCollection)
	wantFirstWarning(t, "起動", h.core.Snapshot(), "")
	h.start()
	h.settle()
	h.connectIn(testCollection)
	wantLog(t, "接続", h.settle(), "C:open")
	s := h.core.Snapshot()
	wantColl(t, "接続", s, "match", testCollection, testCollection)
	wantFirstWarning(t, "接続", s, "")
	b, _ := json.Marshal(s)
	if !strings.Contains(string(b), `"collection":"`+testCollection+`"`) {
		t.Errorf("JSON に現在名がない: %s", b)
	}
}

// CC-SQ03 StartupMismatch: 対象と違うコレクションの OBS が起動済み。最初の接続でバッチを作らない。
func TestCCSQ03StartupMismatch(t *testing.T) {
	h := newHarness(t)
	h.start()
	// 配信中で、受信が止まっている状態。門が開いていれば待機への切替が出る
	h.samplesN(5, goodKbps)
	h.waitSnap("OK", linkIs("OK"))
	h.samplesN(5, 0)
	h.waitSnap("DOWN", linkIs("DOWN"))
	h.settle()
	h.obsEvent(switcher.OBSConnected{At: h.clk.Now(), Streaming: true, Scene: camera, SceneUUID: camera, Map: mapIn(otherCollection)})
	seen := h.settle()
	wantLog(t, "接続", seen, "C:closed")
	if countOf[switcher.BatchDone](seen) != 0 || len(h.obs.Calls()) != 0 {
		t.Errorf("最初の接続でバッチを作った: calls=%v", h.obs.Calls())
	}
	s := h.core.Snapshot()
	wantColl(t, "接続", s, "mismatch", otherCollection, testCollection)
	wantFirstWarning(t, "接続", s, "obs.collection_mismatch")
	w := s.OBS.Warnings[0]
	if w.Values["current"] != otherCollection || w.Values["setting"] != testCollection {
		t.Errorf("不一致の文に両方の名前が入っていない: %#v", w)
	}
}

// CC-SQ04 OBSStart: 本体が先。OBS の起動で O から M か X へ。
func TestCCSQ04OBSStart(t *testing.T) {
	for _, tc := range []struct {
		name, state, code string
		gate              string
	}{
		{testCollection, "match", "", "C:open"},
		{otherCollection, "mismatch", "obs.collection_mismatch", "C:closed"},
	} {
		t.Run(tc.state, func(t *testing.T) {
			h := newHarness(t)
			h.start()
			wantColl(t, "起動", h.core.Snapshot(), "offline", "", testCollection)
			h.settle()
			h.connectIn(tc.name)
			wantLog(t, "接続", h.settle(), tc.gate)
			s := h.core.Snapshot()
			wantColl(t, "接続", s, tc.state, tc.name, testCollection)
			wantFirstWarning(t, "接続", s, tc.code)
			if tc.code != "" {
				// 同じ文が日本語でも英語でも出る
				for _, l := range []i18n.Lang{i18n.JA, i18n.EN} {
					if got := i18n.Render(l, s.OBS.Warnings[0]); !strings.Contains(got, tc.name) || !strings.Contains(got, testCollection) {
						t.Errorf("%s: 文に名前がない: %s", l, got)
					}
				}
			}
		})
	}
}

// ---- CC-SQ05〜06 コレクションの切替 ----

// CC-SQ05 SwitchCollection: M → 切断 → X → 切断 → M。切断の間は D だけで none、現在名は空。
func TestCCSQ05SwitchCollection(t *testing.T) {
	h := newHarness(t)
	h.start()
	h.settle()
	h.connectIn(testCollection)
	wantLog(t, "C1 接続", h.settle(), "C:open")
	wantColl(t, "C1 接続", h.core.Snapshot(), "match", testCollection, testCollection)

	h.disconnect() // Changing（obs の beginSwitch が切断を出す）
	wantLog(t, "Changing", h.settle(), "D")
	s := h.core.Snapshot()
	wantColl(t, "Changing", s, "offline", "", testCollection)
	wantFirstWarning(t, "Changing", s, "")

	h.connectIn(otherCollection) // Changed のあとの読み直しで C2 に接続
	wantLog(t, "C2 接続", h.settle(), "C:closed")
	wantColl(t, "C2 接続", h.core.Snapshot(), "mismatch", otherCollection, testCollection)

	h.disconnect()
	wantLog(t, "C2 の切替", h.settle(), "D")
	wantColl(t, "C2 の切替", h.core.Snapshot(), "offline", "", testCollection)

	h.connectIn(testCollection)
	wantLog(t, "C1 に戻る", h.settle(), "C:open")
	wantColl(t, "C1 に戻る", h.core.Snapshot(), "match", testCollection, testCollection)
}

// CC-SQ06 ChangedOnly: Changing なしの Changed でも、obs の beginSwitch が D→C を出す。
// core に生のイベントは来ないので、core は D のあとの C だけから名前を採る。切替中は offline で、名前を先取りしない。
// （obs 側の beginSwitch は internal/obs の ws_review_test が確かめる）
func TestCCSQ06ChangedOnly(t *testing.T) {
	h := newHarness(t)
	h.start()
	h.settle()
	h.connectIn(testCollection)
	h.settle()
	h.disconnect()
	seen := h.settle()
	wantLog(t, "切替中", seen, "D")
	wantColl(t, "切替中", h.core.Snapshot(), "offline", "", testCollection)
	h.connectIn(otherCollection)
	wantLog(t, "読み直し後", h.settle(), "C:closed")
	wantColl(t, "読み直し後", h.core.Snapshot(), "mismatch", otherCollection, testCollection)
}

// ---- CC-SQ07 対象の保存 ----

// CC-SQ07 SaveTarget: 接続中に対象だけを保存する。ScenesConfigured は門が変わるときだけ1回。
func TestCCSQ07SaveTarget(t *testing.T) {
	h := newHarness(t, withCollection(""))
	h.start()
	h.settle()
	h.connectIn(testCollection)
	wantLog(t, "接続", h.settle(), "C:closed")
	for _, step := range []struct {
		target string
		state  string
		want   []string
	}{
		{testCollection, "match", []string{"S:open"}},
		{otherCollection, "mismatch", []string{"S:closed"}},
		{"", "unset", nil}, // 門は閉じたまま（控えと同じ）。送らない
		{testCollection, "match", []string{"S:open"}},
		{testCollection, "match", nil}, // 同じ値の保存は送らない
	} {
		h.saveTarget(step.target)
		wantLog(t, "対象="+step.target, h.settle(), step.want...)
		wantColl(t, "対象="+step.target, h.core.Snapshot(), step.state, testCollection, step.target)
		if got := h.core.Settings().SceneCollection; got != step.target {
			t.Errorf("Settings.SceneCollection = %q, want %q", got, step.target)
		}
	}
}

// ---- CC-SQ08 配信中の切替 ----

// CC-SQ08 StreamingSwitch: 配信中にコレクションが変わっても配信は続き、閉じている間は何も送らず、
// 開いたときに配信開始時の切替を出さない。
func TestCCSQ08StreamingSwitch(t *testing.T) {
	h := newHarness(t, withStartScene(talk))
	h.start()
	h.samplesN(5, goodKbps)
	h.waitSnap("OK", linkIs("OK"))
	h.settle()
	h.obsEvent(switcher.OBSConnected{At: h.clk.Now(), Streaming: true, Scene: camera, SceneUUID: camera, Map: mapIn(testCollection)})
	wantLog(t, "接続", h.settle(), "C:open")

	h.mapIn(otherCollection) // OBS でコレクションの名前だけが変わった
	wantLog(t, "名前だけ変わる", h.settle(), "M:closed")
	s := h.core.Snapshot()
	wantColl(t, "名前だけ変わる", s, "mismatch", otherCollection, testCollection)
	if !s.OBS.Streaming {
		t.Error("配信が止まった")
	}
	h.samplesN(5, 0) // DOWN。門が開いていれば待機へ逃がす
	h.waitSnap("DOWN", linkIs("DOWN"))
	h.settle()
	if calls := h.obs.Calls(); len(calls) != 0 {
		t.Fatalf("閉じている間に OBS を操作した: %v", calls)
	}

	h.mapIn(testCollection) // 戻した
	wantLog(t, "戻す", h.settle(), "M:open")
	wantColl(t, "戻す", h.core.Snapshot(), "match", testCollection, testCollection)
	if slices.Contains(h.obs.Calls(), "scene:"+talk) {
		t.Errorf("開いたときに配信開始時の切替が出た: %v", h.obs.Calls())
	}
}

// CC-SQ08 の別ケース: 配信中に対象だけを保存する。
func TestCCSQ08StreamingSaveTarget(t *testing.T) {
	h := newHarness(t, withStartScene(talk))
	h.start()
	h.settle()
	h.obsEvent(switcher.OBSConnected{At: h.clk.Now(), Streaming: true, Scene: camera, SceneUUID: camera, Map: mapIn(testCollection)})
	h.settle()
	h.saveTarget(otherCollection)
	wantLog(t, "不一致の対象", h.settle(), "S:closed")
	s := h.core.Snapshot()
	wantColl(t, "不一致の対象", s, "mismatch", testCollection, otherCollection)
	if !s.OBS.Streaming {
		t.Error("配信が止まった")
	}
	h.saveTarget(testCollection)
	wantLog(t, "戻す", h.settle(), "S:open")
	if slices.Contains(h.obs.Calls(), "scene:"+talk) {
		t.Errorf("開いたときに配信開始時の切替が出た: %v", h.obs.Calls())
	}
}

// ---- CC-SQ09 名前だけの変更 ----

// CC-SQ09 RenameCollection: 切断なしで名前だけ変わる。読み直しの地図が来るたびに判定し、同値として捨てない。
func TestCCSQ09RenameCollection(t *testing.T) {
	h := newHarness(t)
	h.start()
	h.settle()
	h.connectIn(testCollection)
	h.settle()
	h.mapIn(otherCollection)
	wantLog(t, "改名", h.settle(), "M:closed")
	wantColl(t, "改名", h.core.Snapshot(), "mismatch", otherCollection, testCollection)
	h.mapIn(testCollection)
	wantLog(t, "戻す", h.settle(), "M:open")
	wantColl(t, "戻す", h.core.Snapshot(), "match", testCollection, testCollection)

	t.Run("設定を変える", func(t *testing.T) {
		h := newHarness(t)
		h.start()
		h.settle()
		h.connectIn(testCollection)
		h.settle()
		h.mapIn(otherCollection)
		h.settle()
		h.saveTarget(otherCollection) // 注意の「設定のコレクションを変える」
		wantLog(t, "設定を新しい名前に", h.settle(), "S:open")
		wantColl(t, "設定を新しい名前に", h.core.Snapshot(), "match", otherCollection, otherCollection)
	})
}

// ---- CC-SQ10 古い OBS ----

// CC-SQ10 LegacyPriority: 古い OBS は対象が空でもありでも「古い OBS」が先。門は開き、名前は問い合わせない。
func TestCCSQ10LegacyPriority(t *testing.T) {
	scene := func() []i18n.Msg {
		return []i18n.Msg{i18n.New("obs.legacy"), i18n.New("obs.scene_missing", "name", "X")}
	}
	for _, setting := range []string{"", testCollection} {
		t.Run("対象="+setting, func(t *testing.T) {
			h := newHarness(t, withCollection(setting), withWarnings(scene))
			h.start()
			h.settle()
			h.connectLegacy("") // 古い OBS は名前を読まない
			wantLog(t, "接続", h.settle(), "C:open")
			s := h.core.Snapshot()
			wantColl(t, "接続", s, "legacy", "", setting)
			wantFirstWarning(t, "接続", s, "")
			if !hasCode(s, "obs.legacy") || !hasCode(s, "obs.scene_missing") {
				t.Errorf("既存の注意（古い OBS とシーン名）が消えた: %v", codes(s))
			}
			// 対象だけの保存は送らない。ほかの設定と一緒なら、門は開いたまま
			h.saveTarget(otherCollection)
			wantLog(t, "対象だけの保存", h.settle())
			wantColl(t, "対象だけの保存", h.core.Snapshot(), "legacy", "", otherCollection)
			scenes := h.core.Settings().Scenes
			scenes.AutoEnabled = !scenes.AutoEnabled
			h.save(SettingsChange{Scenes: &scenes, SceneCollection: ptr("")})
			wantLog(t, "シーン設定の保存", h.settle(), "S:open")
			// 地図の読み直し
			h.mapIn("ignored")
			wantLog(t, "地図の更新", h.settle(), "M:open")
			wantColl(t, "地図の更新", h.core.Snapshot(), "legacy", "", "")
			h.disconnect()
			wantLog(t, "切断", h.settle(), "D")
			wantColl(t, "切断", h.core.Snapshot(), "unset", "", "") // 保存で対象は空になっている
			// 通常の OBS に再接続すると、通常の判定になる
			h.connectIn(testCollection)
			wantLog(t, "通常の再接続", h.settle(), "C:closed")
			wantColl(t, "通常の再接続", h.core.Snapshot(), "unset", testCollection, "")
		})
	}
}

func ptr[T any](v T) *T { return &v }

// ---- CC-SQ11〜12 未接続の間の対象の変更 ----

// CC-SQ11 OfflineRoundTrip: 未接続の間に対象を空にして元へ戻しても、持ち主と戻り先が残る。
func TestCCSQ11OfflineRoundTrip(t *testing.T) {
	for _, mode := range []string{"auto", "manual"} {
		t.Run(mode, func(t *testing.T) {
			h := newHarness(t)
			h.start()
			h.settle()
			if mode == "auto" {
				h.autoStandby(camera)
			} else {
				h.manualStandby(camera)
			}
			h.settle()
			h.disconnect()
			wantLog(t, "切断", h.settle(), "D")
			h.saveTarget("") // 未指定（門は none。結び付きは対象の記録と一緒に捨てるので、空の表を ScenesConfigured で1回渡す。SI-16）
			wantLog(t, "空にする", h.settle(), "S:none")
			wantColl(t, "空にする", h.core.Snapshot(), "unset", "", "")
			h.saveTarget(testCollection) // 元へ
			wantLog(t, "元へ戻す", h.settle())
			wantColl(t, "元へ戻す", h.core.Snapshot(), "offline", "", testCollection)
			if !standbyIs(mode, camera)(h.core.Snapshot()) {
				t.Fatalf("切断の間に持ち主と戻り先が変わった: %+v", h.core.Snapshot().OBS.Standby)
			}
			calls := len(h.obs.Calls())
			h.obsEvent(switcher.OBSConnected{At: h.clk.Now(), Streaming: true, Scene: standby, SceneUUID: standby, Map: mapIn(testCollection)})
			wantLog(t, "再接続", h.settle(), "C:open")
			s := h.waitSnap("再接続", both(sceneIs(standby), standbyIs(mode, camera)))
			wantColl(t, "再接続", s, "match", testCollection, testCollection)
			if n := len(h.obs.Calls()); n != calls {
				t.Errorf("再接続で余分な操作: %v", callsSince(h.obs, calls))
			}
		})
	}
}

// CC-SQ12 OfflineKeepChanged: 切断中に対象を空・別のコレクションにしたまま接続する。接続で初めて閉じた門を渡す。
func TestCCSQ12OfflineKeepChanged(t *testing.T) {
	for _, tc := range []struct{ setting, state string }{{"", "unset"}, {otherCollection, "mismatch"}} {
		t.Run(tc.state, func(t *testing.T) {
			h := newHarness(t)
			h.start()
			h.settle()
			h.connectIn(testCollection)
			h.settle()
			h.disconnect()
			h.settle()
			h.saveTarget(tc.setting)
			// 対象が変わると記録と結び付きを捨てるので、空の表を ScenesConfigured で1回渡す（SI-16。門は none のまま）
			wantLog(t, "切断中の保存", h.settle(), "S:none")
			h.connectIn(testCollection)
			wantLog(t, "接続", h.settle(), "C:closed")
			s := h.core.Snapshot()
			wantColl(t, "接続", s, tc.state, testCollection, tc.setting)
			if tc.state == "mismatch" {
				wantFirstWarning(t, "接続", s, "obs.collection_mismatch")
			} else {
				wantFirstWarning(t, "接続", s, "obs.collection_unset")
			}
		})
	}
}

// ---- CC-SQ13 status の形 ----

// CC-SQ13 StatusShape: obs の3項目は常に文字列で出て、null や省略がなく、未知は空。名前は削らず変えない。
func TestCCSQ13StatusShape(t *testing.T) {
	const spaced = "  本番 Col  "
	type step func(h *harness)
	cases := []struct {
		name                string
		opts                []option
		do                  step
		state, coll, target string
	}{
		{"offline", nil, func(h *harness) {}, "offline", "", testCollection},
		{"unset 未接続", []option{withCollection("")}, func(h *harness) {}, "unset", "", ""},
		{"unset 接続中", []option{withCollection("")}, func(h *harness) { h.connectIn(testCollection) }, "unset", testCollection, ""},
		{"match", nil, func(h *harness) { h.connectIn(testCollection) }, "match", testCollection, testCollection},
		{"mismatch", nil, func(h *harness) { h.connectIn(otherCollection) }, "mismatch", otherCollection, testCollection},
		{"legacy 対象空", []option{withCollection("")}, func(h *harness) { h.connectLegacy("") }, "legacy", "", ""},
		{"legacy", nil, func(h *harness) { h.connectLegacy("") }, "legacy", "", testCollection},
		{"前後の空白と日本語", []option{withCollection(spaced)}, func(h *harness) { h.connectIn(spaced) }, "match", spaced, spaced},
		{"大小は区別する", []option{withCollection("COL")}, func(h *harness) { h.connectIn("col") }, "mismatch", "col", "COL"},
		{"名前を読めない", nil, func(h *harness) {
			h.obsEvent(switcher.OBSConnected{At: h.clk.Now(), Scene: camera, SceneUUID: camera, Map: mapIn("")})
		}, "mismatch", "", testCollection},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, tc.opts...)
			h.start()
			h.settle()
			tc.do(h)
			h.settle()
			s := h.core.Snapshot()
			wantColl(t, tc.name, s, tc.state, tc.coll, tc.target)
			for _, lang := range []i18n.Lang{i18n.JA, i18n.EN} {
				b, err := json.Marshal(s.Render(lang))
				if err != nil {
					t.Fatal(err)
				}
				var m map[string]any
				if err := json.Unmarshal(b, &m); err != nil {
					t.Fatal(err)
				}
				o := m["obs"].(map[string]any)
				for k, want := range map[string]string{"collection_state": tc.state, "collection": tc.coll, "collection_setting": tc.target} {
					if v, ok := o[k].(string); !ok || v != want {
						t.Errorf("%s: obs.%s = %#v, want %q", lang, k, o[k], want)
					}
				}
				if w, ok := o["warnings"].([]any); !ok || (w == nil) {
					t.Errorf("%s: warnings = %#v", lang, o["warnings"])
				}
				for _, k := range []string{"connected", "streaming", "scene", "scene_uuid", "scene_class", "scene_cameras", "scene_health", "studio_mode", "standby", "auto_enabled"} {
					if _, ok := o[k]; !ok {
						t.Errorf("%s: 既存の obs.%s がない", lang, k)
					}
				}
			}
		})
	}
	// warnings は空でも [] （null にしない）
	h := newHarness(t)
	b, _ := json.Marshal(h.core.Snapshot().Render(i18n.JA))
	if !strings.Contains(string(b), `"warnings":[]`) {
		t.Errorf("warnings が [] でない: %s", b)
	}
}

// ---- CC-SQ14 注意の外し方 ----

// CC-SQ14 WarningFilter: 閉じている間は、シーン名とソースの注意を外し、コレクションの文を先頭に置く。
// 控えの門が閉じた未接続でも外すが、コレクションの文は出さない。一致に戻すと再び出る。
func TestCCSQ14WarningFilter(t *testing.T) {
	src := []i18n.Msg{
		i18n.New("obs.scene_missing", "name", "X"), i18n.New("obs.scene_list", "error", "e"),
		i18n.New("obs.source_missing", "name", "S"), i18n.New("obs.legacy_url", "name", "S", "old", "a", "path", "b"),
		i18n.New("obs.stale_credentials", "name", "S", "camera", "c"),
		i18n.New("obs.map", "reason", "r"), i18n.New("obs.media", "name", "M"),
	}
	keep := []string{"obs.map", "obs.media"}
	sceneCodes := []string{"fallback.scene", "fallback.target", "obs.standby_unset", "obs.scene_missing", "obs.scene_list", "obs.source_missing", "obs.legacy_url", "obs.stale_credentials"}
	rows := func(_ *switcher.Config, d *Deps) {
		d.StandbyScene = "" // obs.standby_unset
		d.SceneFallbacks = []switcher.FallbackRow{{Scene: "Nope", Fallback: talk}, {Scene: camera, Fallback: "Gone"}}
	}
	before := slices.Clone(src)
	h := newHarness(t, rows, withWarnings(func() []i18n.Msg { return src }))
	h.start()
	h.settle()

	// 一致のとき、obs 由来の obs.scene_missing は外し、結び付きの評価結果を使う（SI-16）。この組の中の名前は評価の対象でない
	all := func(s Snapshot, what string, present bool) {
		t.Helper()
		for _, c := range sceneCodes {
			want := present // 一致のとき、obs.scene_missing は待機先の欠落の名前（Nope・Gone）から作る（SI-17。ベルと同じ評価）
			if got := hasCode(s, c); got != want {
				t.Errorf("%s: %s の有無 = %v, want %v (codes=%v)", what, c, got, want, codes(s))
			}
		}
		for _, w := range s.OBS.Warnings {
			if w.Code == "obs.scene_missing" && w.Values["name"] == "X" {
				t.Errorf("%s: obs 由来の「X」が残った", what)
			}
		}
		for _, c := range keep {
			if !hasCode(s, c) {
				t.Errorf("%s: 残すはずの %s が消えた (codes=%v)", what, c, codes(s))
			}
		}
	}
	h.connectIn(testCollection) // 一致
	h.settle()
	all(h.core.Snapshot(), "一致", true)
	wantFirstWarning(t, "一致", h.core.Snapshot(), "")

	h.mapIn(otherCollection) // 不一致
	h.settle()
	all(h.core.Snapshot(), "不一致", false)
	wantFirstWarning(t, "不一致", h.core.Snapshot(), "obs.collection_mismatch")

	h.disconnect() // 切断。控えの門は閉じたまま
	h.settle()
	all(h.core.Snapshot(), "切断（控えは閉）", false)
	wantFirstWarning(t, "切断（控えは閉）", h.core.Snapshot(), "")
	wantColl(t, "切断", h.core.Snapshot(), "offline", "", testCollection)

	h.saveTarget("") // 未指定
	h.settle()
	all(h.core.Snapshot(), "未指定", false)
	wantFirstWarning(t, "未指定", h.core.Snapshot(), "obs.collection_unset")

	h.saveTarget(testCollection)
	h.connectIn(testCollection) // 一致へ
	h.settle()
	all(h.core.Snapshot(), "一致へ戻す", true)
	wantFirstWarning(t, "一致へ戻す", h.core.Snapshot(), "")

	if !reflect.DeepEqual(src, before) {
		t.Errorf("元の注意の列を書き換えた: %v", src)
	}
}

// 控えの門が開いた未接続では外さない（切断の前が一致なら、注意はそのまま）。ただし obs 由来の obs.scene_missing は、
// 直前が一致の切断中は戻さない（core が最後に評価した結果を使う。SI-16）。
func TestCCSQ14OfflineOpenKeepsWarnings(t *testing.T) {
	h := newHarness(t, withWarnings(func() []i18n.Msg {
		return []i18n.Msg{i18n.New("obs.scene_list", "error", "e"), i18n.New("obs.scene_missing", "name", "X")}
	}))
	h.start()
	h.settle()
	h.connectIn(testCollection)
	h.disconnect()
	h.settle()
	if !hasCode(h.core.Snapshot(), "obs.scene_list") {
		t.Errorf("控えが開いているのに外した: %v", codes(h.core.Snapshot()))
	}
	if hasCode(h.core.Snapshot(), "obs.scene_missing") {
		t.Errorf("直前が一致の切断中に、obs 由来の古い obs.scene_missing が戻った: %v", codes(h.core.Snapshot()))
	}
}

// ---- CC-SQ16 入力の順 ----

// CC-SQ16 InputOrder: 接続・地図は元のイベント1回だけ（ScenesConfigured を重ねない）。
// 対象の保存は、門が変わるときかシーン・カメラの入力があるときだけ 0 / 1 回。
func TestCCSQ16InputOrder(t *testing.T) {
	h := newHarness(t, withCollection(""))
	h.start()
	h.settle()
	h.connectIn(otherCollection)
	wantLog(t, "接続", h.settle(), "C:closed")
	h.mapIn(otherCollection) // 地図だけ。同値でも門を添える（closed のまま）
	wantLog(t, "同値の地図", h.settle(), "M:closed")
	h.saveTarget(otherCollection) // 対象だけで開く。新しい地図より先に開かない
	wantLog(t, "対象で開く", h.settle(), "S:open")
	h.mapIn(otherCollection)
	wantLog(t, "同値の地図（開）", h.settle(), "M:open")
	h.saveTarget(otherCollection)
	wantLog(t, "同値の設定", h.settle())
	h.mapIn(testCollection) // 地図だけで閉じる
	wantLog(t, "地図で閉じる", h.settle(), "M:closed")

	// 対象以外の設定・カメラの保存は、いまの判定結果の門を添えて1回送る（T21）
	cams := h.core.Settings().Cameras
	cams[0].Name = "改名"
	h.save(SettingsChange{Cameras: cams})
	wantLog(t, "カメラの保存（不一致）", h.settle(), "S:closed")
	// URL だけで門が同値なら送らない
	h.save(SettingsChange{URLs: []CameraURLs{{ID: mainCam, OBSRead: "rtsp://y"}}})
	wantLog(t, "URL だけ", h.settle())

	// 旧門が closed のまま古い OBS へ。接続で open を渡す
	h.disconnect()
	h.settle()
	h.connectLegacy("")
	wantLog(t, "古い OBS", h.settle(), "C:open")
	wantColl(t, "古い OBS", h.core.Snapshot(), "legacy", "", otherCollection)
}

// ---- CC-SQ17 名前不明と古い入力 ----

// CC-SQ17 UnknownAndStale: 名前が空の接続・地図、空シーンでも名前あり、切断後の古い入力。
func TestCCSQ17UnknownAndStale(t *testing.T) {
	t.Run("名前不明で対象あり", func(t *testing.T) {
		h := newHarness(t)
		h.start()
		h.settle()
		h.connectIn("")
		wantLog(t, "接続", h.settle(), "C:closed")
		s := h.core.Snapshot()
		wantColl(t, "接続", s, "mismatch", "", testCollection)
		wantFirstWarning(t, "接続", s, "obs.collection_unknown")
		for _, w := range s.OBS.Warnings {
			if w.Code == "obs.collection_mismatch" {
				t.Errorf("名前不明なのに不一致の文を出した: %#v", w)
			}
		}
	})
	t.Run("名前不明で対象なし", func(t *testing.T) {
		h := newHarness(t, withCollection(""))
		h.start()
		h.settle()
		h.connectIn("")
		wantLog(t, "接続", h.settle(), "C:closed")
		s := h.core.Snapshot()
		wantColl(t, "接続", s, "unset", "", "")
		wantFirstWarning(t, "接続", s, "obs.collection_unset")
	})
	t.Run("名前がある空のシーン", func(t *testing.T) {
		h := newHarness(t)
		h.start()
		h.settle()
		m := &scenemap.Map{Collection: testCollection, Scenes: map[string]scenemap.Container{}, Groups: map[string]scenemap.Container{}, Inputs: map[string]scenemap.Input{}}
		h.obsEvent(switcher.OBSConnected{At: h.clk.Now(), Scene: camera, SceneUUID: camera, Map: m})
		wantLog(t, "接続", h.settle(), "C:open")
		wantColl(t, "接続", h.core.Snapshot(), "match", testCollection, testCollection)
	})
	t.Run("接続中の名前が空の地図", func(t *testing.T) {
		h := newHarness(t)
		h.start()
		h.settle()
		h.connectIn(testCollection)
		h.settle()
		h.mapIn("")
		wantLog(t, "地図", h.settle(), "M:closed")
		s := h.core.Snapshot()
		wantColl(t, "地図", s, "mismatch", "", testCollection)
		wantFirstWarning(t, "地図", s, "obs.collection_unknown")
	})
	t.Run("nil の地図の接続", func(t *testing.T) {
		h := newHarness(t)
		h.start()
		h.settle()
		h.obsEvent(switcher.OBSConnected{At: h.clk.Now(), Scene: camera, SceneUUID: camera})
		wantLog(t, "接続", h.settle(), "C:closed")
		wantColl(t, "接続", h.core.Snapshot(), "mismatch", "", testCollection)
	})
	t.Run("切断後の古い入力を捨てる", func(t *testing.T) {
		h := newHarness(t)
		h.start()
		h.settle()
		h.connectIn(testCollection)
		h.settle()
		h.disconnect()
		h.settle()
		h.mapIn(otherCollection) // 古い読み直しの結果
		h.obsEvent(switcher.ItemEnabledChanged{At: h.clk.Now(), SceneUUID: camera, ItemID: 1, Enabled: false})
		wantLog(t, "切断後", h.settle())
		wantColl(t, "切断後", h.core.Snapshot(), "offline", "", testCollection)
	})
}

// ---- CC-SQ18 設定の配線（core 側） ----

// CC-SQ18 の core 側: SettingsChange.SceneCollection は nil と空文字を区別し、呼び手の値とは独立に持つ。
func TestCCSQ18CoreSettings(t *testing.T) {
	h := newHarness(t)
	h.start()
	h.settle()
	h.connectIn(testCollection)
	h.settle()

	// nil は変更なし
	h.save(SettingsChange{})
	wantLog(t, "nil", h.settle())
	if got := h.core.Settings().SceneCollection; got != testCollection {
		t.Errorf("nil で変わった: %q", got)
	}
	// 空文字のポインタは空への変更
	empty := ""
	h.save(SettingsChange{SceneCollection: &empty})
	wantLog(t, "空への変更", h.settle(), "S:closed")
	if got := h.core.Settings().SceneCollection; got != "" {
		t.Errorf("空に変わらない: %q", got)
	}
	// 呼び手の値を後から書き換えても、core の値は変わらない
	v := otherCollection
	h.save(SettingsChange{SceneCollection: &v})
	v = "mutated"
	if got := h.core.Settings().SceneCollection; got != otherCollection {
		t.Errorf("呼び手の値の変更が届いた: %q", got)
	}
	// Settings の戻り値も独立（文字列なので値渡し）
	c := cloneChange(SettingsChange{SceneCollection: &v})
	*c.SceneCollection = "x"
	if v != "mutated" {
		t.Error("cloneChange が値を複製していない")
	}
}

// ---- CC-SQ19 同時の保存 ----

// CC-SQ19 CombinedSave: シーン設定と対象を同時に変えると、ScenesConfigured は1回で、新しい設定と新しい門が同時に届く。
func TestCCSQ19CombinedSave(t *testing.T) {
	h := newHarness(t, withCollection(""))
	h.start()
	h.settle()
	h.connectIn(testCollection)
	h.settle()
	scenes := h.core.Settings().Scenes
	scenes.Standby = camera2
	target := testCollection
	h.save(SettingsChange{Scenes: &scenes, SceneCollection: &target})
	seen := h.settle()
	wantLog(t, "同時の保存", seen, "S:open")
	for _, v := range seen {
		if e, ok := v.(switcher.ScenesConfigured); ok && (e.Standby != camera2 || e.CollectionGate != switcher.GateOpen) {
			t.Errorf("新しい設定と門が同時でない: standby=%q gate=%v", e.Standby, e.CollectionGate)
		}
	}
	wantColl(t, "同時の保存", h.core.Snapshot(), "match", testCollection, testCollection)
}

// ---- CC-SQ20 初期の門 ----

// CC-SQ20 InitialGate: 控えの門は初期 open（Machine と同じ）。none と切断では変わらず、closed を渡したあとは closed を保つ。
func TestCCSQ20InitialGate(t *testing.T) {
	var boot []any
	h := newHarness(t, withCollection(otherCollection), withBoot(&boot))
	if got := gateLog(boot); !slices.Equal(got, []string{"S:none"}) {
		t.Fatalf("起動の入力 = %v", got)
	}
	if h.core.gateSent != switcher.GateOpen {
		t.Fatalf("初期の控え = %v, want open", h.core.gateSent)
	}
	h.start()
	h.settle()
	h.disconnect() // 一度も接続していないが、切断は none のまま
	h.settle()
	if h.core.gateSent != switcher.GateOpen {
		t.Errorf("切断で控えが変わった: %v", h.core.gateSent)
	}
	h.connectIn(testCollection) // 不一致 → closed
	h.settle()
	if h.core.gateSent != switcher.GateClosed {
		t.Fatalf("閉じたのに控えが %v", h.core.gateSent)
	}
	h.disconnect()
	h.settle()
	if h.core.gateSent != switcher.GateClosed {
		t.Errorf("切断で控えが変わった: %v", h.core.gateSent)
	}
	// 切断の間に Scenes を明示した保存は S:none。控えは closed のまま
	scenes := h.core.Settings().Scenes
	scenes.AutoEnabled = !scenes.AutoEnabled
	h.save(SettingsChange{Scenes: &scenes})
	wantLog(t, "切断中の Scenes", h.settle(), "S:none")
	if h.core.gateSent != switcher.GateClosed {
		t.Errorf("none で控えが変わった: %v", h.core.gateSent)
	}
}

// ---- CC-SQ03 の補強: 門が閉じる入力は、Machine.Handle が空のバッチを返す ----

// batchLog は、Machine.Handle が返したバッチの数を、門を運ぶ3つの入力（C / M / S）ごとに記録する。
// 実行役の承認・完了を待つ観測は、列で待っているバッチを見逃すため、Handle の戻り値を直接見る。
type batchLog struct {
	mu   sync.Mutex
	recs []batchRec
}

type batchRec struct {
	kind string // 「C:closed」「M:open」「S:closed」の形
	n    int
}

func (b *batchLog) add(ev switcher.Event, bs []switcher.Batch) {
	kind := ""
	switch e := ev.(type) {
	case switcher.OBSConnected:
		kind = "C:" + e.CollectionGate.String()
	case switcher.SceneMapChanged:
		kind = "M:" + e.CollectionGate.String()
	case switcher.ScenesConfigured:
		kind = "S:" + e.CollectionGate.String()
	default:
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.recs = append(b.recs, batchRec{kind, len(bs)})
}

// take は記録を返して空にする（呼ぶ前に settle で処理の終わりを待つこと）。
func (b *batchLog) take() []batchRec {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := b.recs
	b.recs = nil
	return out
}

func withBatchLog(b *batchLog) option {
	return func(_ *switcher.Config, d *Deps) { d.observeBatches = b.add }
}

func wantBatches(t *testing.T, what string, got []batchRec, want ...batchRec) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("%s: Handle が返したバッチ = %v, want %v", what, got, want)
	}
}

// 受信が止まった（DOWN）まま、配信中の Camera へつなぐ。門が開いていれば待機への切替バッチが出る状況。
func (h *harness) downThenConnect(name string) {
	h.t.Helper()
	h.samplesN(5, goodKbps)
	h.waitSnap("OK", linkIs("OK"))
	h.samplesN(5, 0)
	h.waitSnap("DOWN", linkIs("DOWN"))
	h.settle()
	h.obsEvent(switcher.OBSConnected{At: h.clk.Now(), Streaming: true, Scene: camera, SceneUUID: camera, Map: mapIn(name)})
	h.settle()
}

func TestCCSQ03NoBatchWhileClosed(t *testing.T) {
	// 初回の接続: 不一致は空。同じ状況で一致なら、バッチが出る（観測が効いている確かめ）
	t.Run("OBSConnected", func(t *testing.T) {
		var bl batchLog
		h := newHarness(t, withBatchLog(&bl))
		bl.take() // New の最初の ScenesConfigured は除く
		h.start()
		h.downThenConnect(otherCollection)
		wantBatches(t, "不一致の初回接続", bl.take(), batchRec{"C:closed", 0})

		var ctl batchLog
		h2 := newHarness(t, withBatchLog(&ctl))
		ctl.take()
		h2.start()
		h2.downThenConnect(testCollection)
		if got := ctl.take(); len(got) != 1 || got[0].kind != "C:open" || got[0].n == 0 {
			t.Errorf("対照（一致）でバッチが出ない: %v", got)
		}
	})
	// 30秒の読み直しで不一致になる地図: 空。同じ状況で一致に戻る地図なら、バッチが出る
	t.Run("SceneMapChanged", func(t *testing.T) {
		var bl batchLog
		h := newHarness(t, withBatchLog(&bl))
		bl.take() // New の最初の ScenesConfigured は除く
		h.start()
		h.downThenConnect(otherCollection)
		bl.take()
		h.mapIn("other2")
		h.settle()
		wantBatches(t, "不一致の読み直し", bl.take(), batchRec{"M:closed", 0})
		h.mapIn(testCollection)
		h.settle()
		if got := bl.take(); len(got) != 1 || got[0].kind != "M:open" || got[0].n == 0 {
			t.Errorf("対照（一致に戻る）でバッチが出ない: %v", got)
		}
	})
	// 保存で対象を変えて閉じる ScenesConfigured: 空。シーン設定も同時に変える
	t.Run("ScenesConfigured", func(t *testing.T) {
		var bl batchLog
		h := newHarness(t, withBatchLog(&bl))
		bl.take() // New の最初の ScenesConfigured は除く
		h.start()
		h.settle()
		h.autoStandby(camera) // 受信 DOWN、自動の待機
		h.settle()
		bl.take()
		scenes := h.core.Settings().Scenes
		scenes.Standby = camera2
		target := otherCollection
		h.save(SettingsChange{Scenes: &scenes, SceneCollection: &target})
		h.settle()
		wantBatches(t, "対象を変えて閉じる保存", bl.take(), batchRec{"S:closed", 0})
	})
}
