package core

import (
	"errors"
	"testing"
	"time"

	"github.com/teru358/irl-live-keeper/internal/scenemap"
	"github.com/teru358/irl-live-keeper/internal/switcher"
)

// 同じ C1 の match のまま地図が変わったとき（入力の追加・削除、項目の Enabled）も、制御情報の地図は新しくなる。
// 接続の識別・表示状態が同じでも、読み手（app の UUID の整理）が古い地図を使い続けないため（OG-U03）。
func TestOBSControlViewMapFollowsSameStateChanges(t *testing.T) {
	h := newHarness(t)
	h.start()
	h.connect(false, standby)
	v0 := h.mustOpenNotice("接続")
	if _, ok := v0.Map.Inputs["NEW"]; ok {
		t.Fatal("前提: 最初から NEW がある")
	}
	hasNew := func() bool { _, ok := h.core.OBSControlView().Map.Inputs["NEW"]; return ok }
	// 入力を足す
	added := testMap()
	added.Inputs["NEW"] = scenemap.Input{Name: "New", CameraID: mainCam}
	h.mapChanged(added)
	h.mustNoOpenNotice("同じ状態の地図の更新")
	if v1 := h.core.OBSControlView(); v1.State != "match" || v1.ConnSeq != v0.ConnSeq {
		t.Fatalf("状態が変わった: %+v", v1)
	}
	if !hasNew() {
		t.Fatalf("足した入力が制御情報の地図にない: %v", h.core.OBSControlView().Map.Inputs)
	}
	// 入力を消す
	h.mapChanged(testMap())
	h.settle()
	if hasNew() {
		t.Fatalf("消した入力が制御情報の地図に残る: %v", h.core.OBSControlView().Map.Inputs)
	}
	// 項目の Enabled（ItemEnabledChanged）も写しに当たり、制御情報に出る
	h.item(camera, 1, false)
	h.settle()
	if on, found := enabledOf(h.core.OBSControlView().Map, camera, 1); !found || on {
		t.Fatalf("項目の Enabled が制御情報に出ない: on=%v found=%v", on, found)
	}
	h.item(camera, 1, true)
	h.settle()
	if on, found := enabledOf(h.core.OBSControlView().Map, camera, 1); !found || !on {
		t.Fatalf("項目を戻しても制御情報が古い: on=%v found=%v", on, found)
	}
}

// SI-6: 制御情報（OBSControlView）と開門の通知（CollectionGateOpened）。表の OG-U02・U03 と OG-Q08。

// pendingOpen は、開門の通知が今たまっているか（取り出す）。中核ループの入力が処理し終えたあとに呼ぶ。
func pendingOpen(h *harness) bool {
	select {
	case <-h.core.CollectionGateOpened():
		return true
	default:
		return false
	}
}

func (h *harness) mustOpenNotice(what string) OBSControlView {
	h.t.Helper()
	h.settle()
	if !pendingOpen(h) {
		h.t.Fatalf("%s: 開門の通知が来ない", what)
	}
	return h.core.OBSControlView()
}

func (h *harness) mustNoOpenNotice(what string) {
	h.t.Helper()
	h.settle()
	if pendingOpen(h) {
		h.t.Errorf("%s: 開門の通知が来た（来ないはず）", what)
	}
}

// 起動直後は未接続の制御情報。接続で地図の写しと接続の識別が入り、切断で戻る。
func TestOBSControlViewLifecycle(t *testing.T) {
	h := newHarness(t)
	v0 := h.core.OBSControlView()
	if v0.State != "offline" || v0.Setting != testCollection || v0.Map != nil || v0.Legacy || v0.Stopping {
		t.Fatalf("起動直後 = %+v", v0)
	}
	h.start()
	h.connect(false, standby)
	v1 := h.mustOpenNotice("接続")
	if v1.State != "match" || v1.Map == nil || v1.Map.Collection != testCollection || v1.ConnSeq <= v0.ConnSeq || v1.Stopping {
		t.Fatalf("接続 = %+v", v1)
	}
	// 返した地図は独立した写し。変えても core の公開値は変わらない
	v1.Map.Collection = "changed"
	delete(v1.Map.Scenes, standby)
	if v2 := h.core.OBSControlView(); v2.Map.Collection != testCollection || len(v2.Map.Scenes) == 0 {
		t.Fatalf("公開値が変わった: %+v", v2.Map)
	}
	h.disconnect()
	h.settle()
	v3 := h.core.OBSControlView()
	if v3.State != "offline" || v3.Map != nil || v3.Legacy || v3.ConnSeq <= v1.ConnSeq {
		t.Fatalf("切断 = %+v", v3)
	}
}

// 古い OBS は Legacy が立ち、接続の処理が終わったとき通知する。同値の更新では通知しない。
func TestOBSControlViewLegacyNotice(t *testing.T) {
	h := newHarness(t, withCollection(""))
	h.start()
	h.connectLegacy("")
	v := h.mustOpenNotice("legacy の接続")
	if v.State != "legacy" || !v.Legacy || v.Map == nil {
		t.Fatalf("legacy = %+v", v)
	}
	h.mapIn("")
	h.mustNoOpenNotice("legacy の同値の更新")
}

// 通知は match に入る時だけ。閉じる・同値の更新・Tick では出ない。
func TestOGQ08NoticeOnlyWhenEntering(t *testing.T) {
	h := newHarness(t)
	h.start()
	h.connect(false, standby)
	h.mustOpenNotice("最初の接続")
	h.mapIn(testCollection)
	h.mustNoOpenNotice("同値の地図")
	h.saveTarget(testCollection)
	h.mustNoOpenNotice("同値の対象")
	h.mapIn(otherCollection)
	h.mustNoOpenNotice("閉じる")
	if v := h.core.OBSControlView(); v.State != "mismatch" || v.Map == nil || v.Map.Collection != otherCollection {
		t.Fatalf("閉じたあと = %+v", v)
	}
	h.mapIn(testCollection)
	if v := h.mustOpenNotice("開く"); v.State != "match" || v.Map.Collection != testCollection {
		t.Fatalf("開いたあと = %+v", v)
	}
}

// OG-Q08 RenameReopen: 切断なしで C1 → C2 → C1。接続・地図・対象の保存の3入口のどれでも、開いたときに通知し、
// 通知を受けた時点で制御情報はもう一致している。満杯の通知は1つにまとまり、最後の値を読む。
func TestOGQ08RenameReopen(t *testing.T) {
	entries := []struct {
		name        string
		close, open func(h *harness)
	}{
		{"接続", func(h *harness) { h.connectIn(otherCollection) }, func(h *harness) { h.connectIn(testCollection) }},
		{"地図", func(h *harness) { h.mapIn(otherCollection) }, func(h *harness) { h.mapIn(testCollection) }},
		{"対象の保存", func(h *harness) { h.saveTarget(otherCollection) }, func(h *harness) { h.saveTarget(testCollection) }},
	}
	for _, e := range entries {
		t.Run(e.name, func(t *testing.T) {
			h := newHarness(t)
			h.start()
			h.connect(false, standby)
			h.mustOpenNotice("最初")
			e.close(h)
			h.mustNoOpenNotice("閉")
			e.open(h)
			v := h.mustOpenNotice("開")
			if v.State != "match" || v.Setting != testCollection || v.Map == nil || v.Map.Collection != testCollection {
				t.Fatalf("開 = %+v", v)
			}
			// 通知を取り出さないまま閉じて開く。通知は1つにまとまり、読むのは最後の値
			e.close(h)
			e.open(h)
			e.close(h)
			e.open(h)
			h.settle()
			if !pendingOpen(h) || pendingOpen(h) {
				t.Fatalf("たまった通知が1つでない")
			}
			if v := h.core.OBSControlView(); v.State != "match" {
				t.Fatalf("最後の値 = %+v", v)
			}
		})
	}
}

// 停止が始まれば、制御情報の Stopping が立つ。一致のままでも書き換えを止める印になる。
func TestOBSControlViewStopping(t *testing.T) {
	h := newHarness(t)
	h.start()
	h.connect(false, standby)
	h.mustOpenNotice("接続")
	done := make(chan struct{})
	go func() { h.core.Stopping(h.ctx); close(done) }()
	select {
	case <-done:
	case <-time.After(wait):
		t.Fatal("Stopping が戻らない")
	}
	h.settle()
	if v := h.core.OBSControlView(); !v.Stopping {
		t.Fatalf("Stopping が立っていない: %+v", v)
	}
}

// 停止が始まったあとの SelectScene は、一致のままでも受けず、ReasonStopping で断る（OBS へは送らない）。
func TestSelectSceneAfterStopping(t *testing.T) {
	h := newHarness(t)
	h.start()
	h.connect(false, standby)
	h.waitSnap("接続", func(s Snapshot) bool { return s.OBS.Connected })
	h.core.Stopping(h.ctx)
	err := h.core.SelectScene(h.ctx, talk)
	var inv switcher.ErrInvalidState
	if !errors.As(err, &inv) || inv.Reason != switcher.ReasonStopping {
		t.Fatalf("停止後の SelectScene = %v, want ErrInvalidState{ReasonStopping}", err)
	}
	if got := h.obs.Selected(); len(got) != 0 {
		t.Fatalf("停止後に送った: %v", got)
	}
}

// 停止のあとに開いても、見張りを頼み直さず通知も出さない（同じ core を再開しない。OG-T05）。
func TestOGT05NoReopenAfterStop(t *testing.T) {
	h, w := outerHarness(t)
	h.mustOpenNotice("最初の接続")
	h.saveTarget(otherCollection)
	h.fence(w)
	h.core.Stopping(h.ctx)
	h.fence(w)
	// 止め始めたあとの設定は受け付けない（適用されないので、開く経路そのものに入らない）
	name := testCollection
	if err := h.core.ApplySettings(h.ctx, SettingsChange{SceneCollection: &name}); !errors.Is(err, ErrStopped) {
		t.Fatalf("停止後の設定 = %v, want ErrStopped", err)
	}
	wantWatchLog(t, "停止後の開", h.fence(w))
	h.mustNoOpenNotice("停止後の開")
}
