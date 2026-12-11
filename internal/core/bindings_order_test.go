package core

import (
	"slices"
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

// wantArrived は、止まっていた切替が届いたあと、戻り先 Camera に戻って持ち主が消えること。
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

// orderRig は、ある操作を止めた状態（held）と、それを再開したあとの結果（arrive）の確認を持つ。
// 履歴が空でない場合を含めて、期待・履歴が保たれたかを結果の違いで見分ける（レビュー2 の I-1）。
type orderRig struct {
	h      *harness
	held   func(t *testing.T, what string)
	arrive func(t *testing.T, what string)
}

// onStandby は、待機シーンにいること。名前は改名で変わるので、UUID で見る。
func onStandby(s Snapshot) bool { return s.OBS.Connected && s.OBS.SceneUUID == standby }

func stackIs(s Snapshot, want ...string) bool {
	return slices.Equal(s.OBS.Standby.Stack, want)
}

// manualRig は既存の、履歴が空の手動待機から止まった StandbyOff。
func manualRig(t *testing.T) *orderRig {
	o := newHeldOff(t)
	return &orderRig{h: o.h, held: o.wantHeld, arrive: o.wantArrived}
}

// escapeRig は、自動退避（Camera → Standby）を、OBS の応答待ち（byApproval=false）か承認の前（true）で止める。
// 届いたあとは、auto の持ち主・戻り先 Camera・非空の Stack があり、却下も引き直しもなく1回だけ切り替わること。
func escapeRig(t *testing.T, byApproval bool) *orderRig {
	t.Helper()
	h := newHarness(t)
	var block atomic.Bool
	entered, release := make(chan struct{}, 1), make(chan struct{})
	hold := func() {
		if block.Load() {
			entered <- struct{}{}
			h.obs.gate(release)
		}
	}
	if byApproval {
		h.obs.onOverride = func(scene string) (*int, bool, error) {
			if scene == standby {
				hold()
			}
			return nil, false, nil
		}
	} else {
		h.obs.onScene = func(name string) error {
			if name == standby {
				hold()
			}
			h.obs.emit(switcher.SceneChanged{At: h.clk.Now(), Scene: name, SceneUUID: name})
			return nil
		}
	}
	h.start()
	h.samplesN(5, goodKbps)
	h.waitSnap("OK", linkIs("OK"))
	h.connect(true, camera)
	h.waitSnap(camera, sceneIs(camera))
	block.Store(true)
	h.samplesN(5, 0)
	<-entered
	n := len(h.obs.Calls())
	return &orderRig{
		h: h,
		held: func(t *testing.T, what string) {
			t.Helper()
			s := h.core.Snapshot()
			if !sceneIs(camera)(s) || s.OBS.Standby.Owner != "none" {
				t.Errorf("%s: 止まっている間に状態が変わった: scene=%s %+v", what, s.OBS.Scene, s.OBS.Standby)
			}
			if got := len(h.obs.Calls()); got != n {
				t.Errorf("%s: 余計な OBS の操作: %v", what, callsSince(h.obs, n))
			}
		},
		arrive: func(t *testing.T, what string) {
			t.Helper()
			close(release)
			s := h.waitSnap(what+": 届いたあとの状態", both(onStandby, func(s Snapshot) bool { return s.OBS.Standby.Owner == "auto" }))
			if !standbyIs("auto", camera)(s) || !stackIs(s, camera) {
				t.Errorf("%s: auto の持ち主・戻り先・履歴が保たれない: %+v", what, s.OBS.Standby)
			}
			var want []string
			if byApproval {
				want = []string{"scene:" + standby} // 承認は却下されず、引き直しもなく、予定の切替が1回だけ届く
			}
			if got := callsSince(h.obs, n); !slices.Equal(got, want) {
				t.Errorf("%s: 届いたあとの OBS の操作 = %v, want %v", what, got, want)
			}
		},
	}
}

// historyRig は、非空の自動履歴（Stack=[Camera]）から手動の待機へ移った状態。arrive は OFF で、履歴が auto に戻ること。
func historyRig(t *testing.T) *orderRig {
	t.Helper()
	h := newHarness(t)
	h.start()
	h.autoStandby(camera)
	if err, _ := h.command(switcher.CmdStandbyOn); err != nil {
		t.Fatal(err)
	}
	h.settle()
	s := h.core.Snapshot()
	if s.OBS.Standby.Owner != "manual" || len(s.OBS.Standby.Stack) != 0 {
		t.Fatalf("前提: 手動の待機に移っていない: %+v", s.OBS.Standby)
	}
	n := len(h.obs.Calls())
	return &orderRig{
		h: h,
		held: func(t *testing.T, what string) {
			t.Helper()
			s := h.core.Snapshot()
			if !onStandby(s) || !standbyIs("manual", camera)(s) || len(s.OBS.Standby.Stack) != 0 {
				t.Errorf("%s: 手動の待機が変わった: scene=%s %+v", what, s.OBS.Scene, s.OBS.Standby)
			}
			if got := len(h.obs.Calls()); got != n {
				t.Errorf("%s: 余計な OBS の操作: %v", what, callsSince(h.obs, n))
			}
		},
		arrive: func(t *testing.T, what string) {
			t.Helper()
			if err, _ := h.command(switcher.CmdStandbyOff); err != nil {
				t.Fatal(err)
			}
			s := h.waitSnap(what+": OFF のあとの状態", func(s Snapshot) bool { return s.OBS.Standby.Owner == "auto" })
			if !onStandby(s) || !standbyIs("auto", camera)(s) || !stackIs(s, camera) {
				t.Errorf("%s: 自動の履歴が戻らない: scene=%s %+v", what, s.OBS.Scene, s.OBS.Standby)
			}
			if got := callsSince(h.obs, n); countPrefix(got, "scene:") != 0 {
				t.Errorf("%s: 余計な切替: %v", what, got)
			}
		},
	}
}

var orderRigs = []struct {
	name string
	make func(t *testing.T) *orderRig
}{
	{"履歴が空の手動の戻り", manualRig},
	{"自動退避の応答待ち", func(t *testing.T) *orderRig { return escapeRig(t, false) }},
	{"自動退避の承認の前", func(t *testing.T) *orderRig { return escapeRig(t, true) }},
	{"自動の履歴から手動の待機へ", historyRig},
}

// 設定 → 古い地図: 待機シーンが改名され、設定を新しい名前にしたあとに、改名の前の古い地図が届く。
func TestBWOrderConfigThenStaleMap(t *testing.T) {
	for _, rg := range orderRigs {
		t.Run(rg.name, func(t *testing.T) {
			r := rg.make(t)
			h := r.h
			h.sendMap(renamedMap(standby, "Standby2"))
			h.settle()
			sc := h.core.Settings().Scenes
			sc.Standby = "Standby2" // 同じ UUID の新しい名前
			h.save(SettingsChange{Scenes: &sc})
			h.settle()
			r.held(t, "設定のあと")
			h.sendMap(testMap()) // 古い地図（改名の前の名前）
			seen := h.settle()
			wantBindings(t, "古い地図のあと", lastTable(t, seen), map[string]string{"Standby2": standby})
			r.held(t, "古い地図のあと")
			r.arrive(t, "設定→古い地図")
		})
	}
}

// 改名 → 設定 → 遅延イベント: 止まっていた操作の結果（SceneChanged・承認・OFF）が、改名と設定のあとに届く。
func TestBWOrderRenameConfigThenLateEvent(t *testing.T) {
	for _, rg := range orderRigs {
		t.Run(rg.name, func(t *testing.T) {
			r := rg.make(t)
			h := r.h
			h.sendMap(renamedMap(standby, "Standby2")) // 改名
			h.settle()
			r.held(t, "改名のあと")
			sc := h.core.Settings().Scenes
			sc.Standby = "Standby2" // 設定
			h.save(SettingsChange{Scenes: &sc})
			h.settle()
			r.held(t, "設定のあと")
			r.arrive(t, "改名→設定→遅延イベント") // 遅延イベント
		})
	}
}
