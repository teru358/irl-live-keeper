package core

import (
	"sync/atomic"
	"testing"

	"github.com/teru358/irl-live-keeper/internal/switcher"
)

// BW-T09/T10 の順序の試験（統合試験の乱数で見ていた範囲の代わり。レビューの Important 3）。
// 戻る切替（StandbyOff）が OBS の応答待ちで止まっている間に、設定の保存と地図の更新が前後して届いても、
// 持ち主・履歴・戻り先が変わらず、余計な OBS の操作が出ず、止まっていた切替が届いたあとの結果が正しいこと。
// Machine の内部（ConfigEpoch・期待・バッチ）は core の試験からは読めないので、その結果として見える
// status（持ち主・Stack・ReturnScene）、OBS の操作の列、届いたあとの状態を、同期チャネルで明示的に比べる。

type heldOff struct {
	h       *harness
	block   atomic.Bool
	entered chan struct{}
	release chan struct{}
	calls   int
}

// newHeldOff は手動の待機（戻り先 Camera）に入れ、StandbyOff の「Camera への切替」を OBS の応答待ちで止める。
func newHeldOff(t *testing.T) *heldOff {
	t.Helper()
	h := newHarness(t)
	o := &heldOff{h: h, entered: make(chan struct{}, 1), release: make(chan struct{})}
	h.obs.onScene = func(name string) error {
		if name == camera && o.block.Load() {
			o.entered <- struct{}{}
			h.obs.gate(o.release)
		}
		h.obs.emit(switcher.SceneChanged{At: h.clk.Now(), Scene: name, SceneUUID: name})
		return nil
	}
	h.start()
	h.manualStandby(camera)
	h.settle()
	o.block.Store(true)
	if err, _ := h.command(switcher.CmdStandbyOff); err != nil {
		t.Fatal(err)
	}
	<-o.entered
	o.calls = len(h.obs.Calls())
	return o
}

// wantHeld は、止まった切替の間、status と OBS の操作が変わっていないこと。
func (o *heldOff) wantHeld(t *testing.T, what string) {
	t.Helper()
	s := o.h.core.Snapshot()
	if !standbyIs("manual", camera)(s) || len(s.OBS.Standby.Stack) != 0 {
		t.Errorf("%s: 持ち主・戻り先・履歴が変わった: %+v", what, s.OBS.Standby)
	}
	if n := len(o.h.obs.Calls()); n != o.calls {
		t.Errorf("%s: 余計な OBS の操作: %v", what, callsSince(o.h.obs, o.calls))
	}
}

// wantArrived は、止まっていた切替が届いたあと、戻り先 Camera に戻って持ち主が消えること（期待が古い設定として捨てられていない）。
func (o *heldOff) wantArrived(t *testing.T, what string) {
	t.Helper()
	close(o.release)
	s := o.h.waitSnap(what+": 届いたあとの状態", both(sceneIs(camera), func(s Snapshot) bool { return s.OBS.Standby.Owner == "none" }))
	if s.OBS.Standby.ReturnScene != nil || len(s.OBS.Standby.Stack) != 0 {
		t.Errorf("%s: 戻ったあとに戻り先・履歴が残った: %+v", what, s.OBS.Standby)
	}
	if got := countPrefix(callsSince(o.h.obs, o.calls), "scene:"); got != 0 {
		t.Errorf("%s: 戻ったあとに余計な切替: %v", what, callsSince(o.h.obs, o.calls))
	}
}

// 設定 → 古い地図: 待機シーンが改名され、設定を新しい名前にしたあとに、改名の前の古い地図が届く。
func TestBWOrderConfigThenStaleMap(t *testing.T) {
	o := newHeldOff(t)
	h := o.h
	h.sendMap(renamedMap(standby, "Standby2"))
	h.settle()
	sc := h.core.Settings().Scenes
	sc.Standby = "Standby2" // 同じ UUID の新しい名前
	h.save(SettingsChange{Scenes: &sc})
	h.settle()
	o.wantHeld(t, "設定のあと")
	h.sendMap(testMap()) // 古い地図（改名の前の名前）
	seen := h.settle()
	wantBindings(t, "古い地図のあと", lastTable(t, seen), map[string]string{"Standby2": standby})
	o.wantHeld(t, "古い地図のあと")
	o.wantArrived(t, "設定→古い地図")
}

// 改名 → 設定 → 遅延イベント: 止まっていた切替の SceneChanged が、改名と設定のあとに届く。
func TestBWOrderRenameConfigThenLateEvent(t *testing.T) {
	o := newHeldOff(t)
	h := o.h
	h.sendMap(renamedMap(standby, "Standby2")) // 改名
	h.settle()
	o.wantHeld(t, "改名のあと")
	sc := h.core.Settings().Scenes
	sc.Standby = "Standby2" // 設定
	h.save(SettingsChange{Scenes: &sc})
	h.settle()
	o.wantHeld(t, "設定のあと")
	o.wantArrived(t, "改名→設定→遅延イベント") // 遅延イベント
}
