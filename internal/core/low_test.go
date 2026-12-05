package core

import (
	"strings"
	"testing"
	"time"

	"github.com/teru358/irl-live-keeper/internal/scenemap"
	"github.com/teru358/irl-live-keeper/internal/switcher"
)

func sceneHealthIs(want string) func(Snapshot) bool {
	return func(s Snapshot) bool { return s.OBS.SceneHealth != nil && *s.OBS.SceneHealth == want }
}

// LOW は注意の段階で切り替えない。LOW から OK へはすぐ戻り、待機に移らない。
// 低い状態が low_sec 続いて DOWN になると、理由 low で待機に移る（spec v0.71）。
func TestLowDoesNotSwitchAndLowSecDownsWithReasonLow(t *testing.T) {
	h := newHarness(t)
	h.start()
	h.samplesN(5, goodKbps)
	h.waitSnap("OK", linkIs("OK"))
	h.connect(true, camera)
	h.waitSnap("camera", sceneIs(camera))

	h.sample(500) // 平均 500 < fail_kbps（1000）で LOW。待機には移らない
	s := h.waitSnap("LOW", linkIs("LOW"))
	if s.Cameras[0].Kbps != 500 {
		t.Errorf("kbps = %v, want 500", s.Cameras[0].Kbps)
	}
	s = h.waitSnap("シーンも LOW", sceneHealthIs("LOW"))
	if len(s.OBS.SceneCameras) != 1 || s.Cameras[0].Hidden != 0 {
		t.Errorf("scene_cameras = %v, hidden = %d", s.OBS.SceneCameras, s.Cameras[0].Hidden)
	}
	h.settle()
	if n := countPrefix(h.obs.Calls(), "scene:"); n != 0 {
		t.Fatalf("LOW で切り替えた: %v", h.obs.Calls())
	}

	h.sample(goodKbps) // すぐ OK（回復の秒数は待たない）
	h.waitSnap("OK に戻る", linkIs("OK"))
	h.waitSnap("シーンも OK", sceneHealthIs("OK"))
	h.settle()
	if n := countPrefix(h.obs.Calls(), "scene:"); n != 0 {
		t.Fatalf("LOW から OK へ戻って切り替えた: %v", h.obs.Calls())
	}

	h.samplesN(4, 500) // LOW が4秒。まだ DOWN ではない
	h.waitSnap("LOW", linkIs("LOW"))
	h.settle()
	if n := countPrefix(h.obs.Calls(), "scene:"); n != 0 {
		t.Fatalf("LOW が low_sec 未満で切り替えた: %v", h.obs.Calls())
	}
	h.sample(500) // 5秒目で DOWN（理由 low）
	h.waitCall("scene:" + standby)
	h.waitSeen("AutoFail の BatchDone", isBatchDone(switcher.BatchCompleted))
	want := `msg="scene switch" from=Camera to=Standby reason=low camera=cam1 kbps=500`
	if out := h.log.String(); !strings.Contains(out, want) {
		t.Errorf("ログに %q がない:\n%s", want, out)
	}
	if r := h.core.cams[0].judge.DownReason(); r != "low" {
		t.Errorf("理由 = %q", r)
	}
}

// 画面とログの kbps は判定に使う平均（時間の重み）。切り替えに渡す状態は LOW を OK にする。
func TestKbpsIsAverageAndLowMapsToOK(t *testing.T) {
	h := newHarness(t, func(_ *switcher.Config, d *Deps) {
		c := testCamera(mainCam, "メイン", scenemap.MotionStandby)
		c.Thresholds.AverageSec = 3 * time.Second
		d.Cameras = []Camera{c}
	})
	h.start()
	h.samplesN(10, 3000)
	h.waitSnap("OK", linkIs("OK"))
	h.sample(600) // 平均 (3000+3000+600)/3 = 2200
	s := h.waitSnap("平均", func(s Snapshot) bool { return s.Cameras[0].Kbps == 2200 })
	if s.Cameras[0].State != "OK" {
		t.Errorf("state = %s", s.Cameras[0].State)
	}
	h.sample(600) // 平均 1400
	h.sample(600) // 平均 600 < 1000 で LOW。ログの kbps も平均
	h.waitSnap("LOW", linkIs("LOW"))
	if out := h.log.String(); !strings.Contains(out, `msg="camera changed" camera=cam1 from=OK to=LOW kbps=600`) {
		t.Errorf("camera changed の行がない:\n%s", out)
	}
	if got := cameraState(h.core.cams[0].judge.State()); got != scenemap.StateOK {
		t.Errorf("switcher に渡す状態 = %s, want OK", got)
	}
}
