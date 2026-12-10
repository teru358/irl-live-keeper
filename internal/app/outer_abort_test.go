package app

import (
	"errors"
	"slices"
	"testing"

	"github.com/teru358/irl-live-keeper/internal/obs"
	"github.com/teru358/irl-live-keeper/internal/scenemap"
	"github.com/teru358/irl-live-keeper/internal/settings"
	"github.com/teru358/irl-live-keeper/internal/switcher"
)

// SI-6 レビューの直し: 1回の補助の呼びの中の各書き込みの前に、app の再検査を渡す（中止できる契約）。
// 偽の書き手は本物の obs.WS と同じく、読み取りのあと・各書き込みの直前に before を呼び、誤りなら止まる。

// multiWriter は、複数の入力を書く ByOldMatch と、1本ずつ確かめて書く IfOwned を持つ偽の書き手。
type multiWriter struct {
	*recOBS
	matches    map[string][]string // カメラ → 保存の前の条件に合う入力（ByOldMatch が書く）
	onRead     func(uuid string)   // 読み取りのあと、書き込みの前（ここで接続が替わりうる）
	afterWrite func(uuid string)   // 書き込みのあと
	owned      bool                // IfOwned が owned と答えるか
}

func (w *multiWriter) SetMediaInputURLByOldMatch(id string, _ []scenemap.CameraPath, _ int, _ scenemap.Credentials, newURL string, before func(string) error) ([]string, error) {
	var written []string
	for _, uuid := range w.matches[id] {
		if w.onRead != nil {
			w.onRead(uuid)
		}
		if err := before(uuid); err != nil {
			return written, err
		}
		_ = w.recOBS.SetMediaInputURL(uuid, newURL)
		written = append(written, uuid)
		if w.afterWrite != nil {
			w.afterWrite(uuid)
		}
	}
	return written, nil
}

func (w *multiWriter) SetMediaInputURLIfOwned(_, uuid string, _ []string, _ []scenemap.CameraPath, _ int, _ scenemap.Credentials, newURL string, before func() error) (bool, bool, error) {
	if w.onRead != nil {
		w.onRead(uuid)
	}
	if !w.owned {
		return false, false, nil
	}
	if err := before(); err != nil {
		return true, false, err
	}
	_ = w.recOBS.SetMediaInputURL(uuid, newURL)
	return true, false, nil
}

// oldMatchRig は cam1 だけ保存の前の条件（olds）を持ち、その条件に合う入力 m1・m2 がある通常の OBS。
func oldMatchRig(t *testing.T) (*outerRig, *multiWriter) {
	r := newOuterRig(t)
	r.a.obsInputUUIDs = nil
	r.a.obsInputOld = map[string]obsOldMatch{"cam1": {Path: "live/cam1", Port: 8554}}
	return r, &multiWriter{recOBS: r.ob, matches: map[string][]string{"cam1": {"m1", "m2"}}, owned: true}
}

func (r *outerRig) tryWith(client any) {
	r.t.Helper()
	r.a.tryOBSInputs(r.g, client, r.vc, nil)
}

func uuidsOf(calls []callRec) []string {
	var out []string
	for _, c := range calls {
		out = append(out, c.uuid)
	}
	return out
}

// OG-Q15 AbortableBefore（ByOldMatch）: 読み取りのあと・最初の書き込みの前に接続が替わると、1件も書かない。
// 印は残り、送っていない入力を送ったと覚えない。
func TestOGQ15OldMatchStopsWhenConnectionChangesAfterRead(t *testing.T) {
	r, w := oldMatchRig(t)
	switched := false
	w.onRead = func(string) {
		if !switched {
			switched = true
			r.reconnect(collB)
		}
	}
	r.tryWith(w)
	r.wantCalls("読み取りのあとに接続が替わった", 0)
	r.wantMarkers("中止", "cam1", "cam2")
	if got := r.a.obsInputSent["cam1"]; len(got) != 0 {
		t.Errorf("送っていない入力を送ったと覚えた: %v", got)
	}
}

// 最初の書き込みのあとに接続が替わると、2件目は書かない（1件目だけ）。印は残る。
func TestOGQ15OldMatchStopsWhenConnectionChangesAfterFirstWrite(t *testing.T) {
	r, w := oldMatchRig(t)
	w.afterWrite = func(uuid string) {
		if uuid == "m1" {
			r.reconnect(collB)
		}
	}
	r.tryWith(w)
	if got := uuidsOf(r.wantCalls("1件目だけ", 1)); !slices.Equal(got, []string{"m1"}) {
		t.Errorf("書いた入力 = %v", got)
	}
	r.wantMarkers("中止", "cam1", "cam2")
	if got := r.a.obsInputUUIDs["cam1"]; !slices.Equal(got, []string{"m1"}) {
		t.Errorf("集まり = %v, want 書いた m1 だけ", got)
	}
	if r.a.obsInputWarning.Load().Code != "app.obs_url_pending" {
		t.Errorf("注意が変わった: %v", r.a.obsInputWarning.Load())
	}
}

// OG-Q15（IfOwned）: 所有を確かめたあと・書き込みの前に接続が替わると、書かない。集まりから外さず、印も残す。
func TestOGQ15IfOwnedStopsWhenConnectionChangesBeforeWrite(t *testing.T) {
	r, w := oldMatchRig(t)
	r.a.obsInputUUIDs = map[string][]string{"cam1": {"u1"}}
	w.onRead = func(string) { r.reconnect(collB) }
	r.tryWith(w)
	r.wantCalls("所有の確認のあとに接続が替わった", 0)
	r.wantMarkers("中止", "cam1", "cam2")
	if got := r.a.obsInputUUIDs["cam1"]; !slices.Equal(got, []string{"u1"}) {
		t.Errorf("集まりが変わった: %v", got)
	}
	if got := r.a.obsInputSent["cam1"]; len(got) != 0 {
		t.Errorf("送っていない入力を送ったと覚えた: %v", got)
	}
}

// 中止の誤りは、送る前の失敗（残りのカメラへ進まない判定）として扱われる。
func TestOGQ15StoppedErrorIsNotSent(t *testing.T) {
	if !notSent(errInputStopped) || !errors.Is(errInputStopped, obs.ErrAuxNotSent) {
		t.Fatalf("errInputStopped = %v", errInputStopped)
	}
}

// OG-U13 / 表末尾の世代保護: 古い試行が「集まりの入力ではない」と分かった UUID の整理は、新しい印の世代には届かない。
// 応答待ちの間に保存で印が新しくなったとき、新しい世代の UUID と送った履歴が残る。
func TestOGU13StaleAttemptKeepsNewGenerationUUIDs(t *testing.T) {
	a0, b0, c0 := markerConfig("a"), markerConfig("b"), markerConfig("c")
	a := &App{}
	be := &pageBackend{app: a}
	be.ApplySaved(a0, b0, settings.ChangeSummary{}, true)
	a.obsInputUUIDs = map[string][]string{"cam1": {"x"}}
	f := &ownedWriter{fakeOldMatchWriter: fakeOldMatchWriter{inputs: map[string]string{"x": "rtsp://unrelated/elsewhere"}}}
	f.hook = func(string) {
		a.mu.Lock()
		be.ApplySaved(b0, c0, settings.ChangeSummary{}, true) // 新しい印（集まりと送った履歴を引き継ぐ）
		a.obsInputSent = map[string]map[string][]string{"cam1": {"x": {"rtsp://new/x"}}}
		a.mu.Unlock()
	}
	a.updateOBSInputsLegacy(f, switcher.OBSConnected{Map: &scenemap.Map{Inputs: map[string]scenemap.Input{"x": {}}}}) // x は集まりの入力ではないと分かる
	if !slices.Equal(a.obsInputUUIDs["cam1"], []string{"x"}) {
		t.Fatalf("新しい世代の集まり = %v", a.obsInputUUIDs)
	}
	if got := a.obsInputSent["cam1"]["x"]; !slices.Equal(got, []string{"rtsp://new/x"}) {
		t.Fatalf("新しい世代の送った履歴 = %v", a.obsInputSent)
	}
}

// 世代が同じなら、整理は今までどおり外す。
func TestOGU13RemoveSameGeneration(t *testing.T) {
	a := &App{obsInputGen: 3, obsInputURLs: map[string]string{"cam1": "u"},
		obsInputUUIDs: map[string][]string{"cam1": {"x", "y"}},
		obsInputSent:  map[string]map[string][]string{"cam1": {"x": {"s"}, "y": {"t"}}}}
	a.removeOBSInputUUIDs("cam1", []string{"x"}, 3)
	if !slices.Equal(a.obsInputUUIDs["cam1"], []string{"y"}) || len(a.obsInputSent["cam1"]) != 1 {
		t.Fatalf("集まり = %v 履歴 = %v", a.obsInputUUIDs, a.obsInputSent)
	}
	a.removeOBSInputUUIDs("cam1", []string{"y"}, 2) // 古い世代は何もしない
	if !slices.Equal(a.obsInputUUIDs["cam1"], []string{"y"}) {
		t.Fatalf("古い世代の整理が届いた: %v", a.obsInputUUIDs)
	}
}

// OG-Q18（試行の途中）: 反映中（live）の保存を受理したら、引き渡し済みの1本のあとの書き込みはしない。
// 反映のあとに worker を起こすよう、再確認の印（retryPending）を立てる。
func TestOGQ18MidAttemptSaveStopsRemainingCameras(t *testing.T) {
	for _, tc := range []struct {
		name   string
		accept func(r *outerRig)
		retry  bool
	}{
		{"live の反映中", func(r *outerRig) { r.a.apply = Apply{State: ApplyApplying, Kind: ApplyKind("live")} }, true},
		{"再起動待ちの旧世代", func(r *outerRig) {
			r.a.apply = Apply{State: ApplyApplying, Kind: ApplyRestart}
			r.a.current = r.g
		}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newOuterRig(t)
			r.ob.before = func(uuid string) error {
				if uuid == "u1" {
					r.a.mu.Lock()
					tc.accept(r)
					r.a.mu.Unlock()
				}
				return nil
			}
			r.try(nil)
			if got := uuidsOf(r.wantCalls("受理のあと", 1)); !slices.Equal(got, []string{"u1"}) {
				t.Errorf("書いた入力 = %v, want 引き渡し済みの u1 だけ", got)
			}
			r.wantMarkers("中止", "cam1", "cam2")
			r.a.mu.Lock()
			retry := r.g.retryPending
			r.a.mu.Unlock()
			if retry != tc.retry {
				t.Errorf("retryPending = %v, want %v", retry, tc.retry)
			}
		})
	}
}

// 試行が写した印の世代・対象が、試行の途中で替わった（保存が受理され、反映も済んだ）ときも、続きを書かない。
func TestOGQ18MidAttemptNewGenerationStopsRemainingCameras(t *testing.T) {
	r := newOuterRig(t)
	r.ob.before = func(uuid string) error {
		if uuid == "u1" {
			r.a.mu.Lock()
			r.a.obsInputGen++ // 反映まで済んでいて、apply は Applied のまま
			r.a.mu.Unlock()
		}
		return nil
	}
	r.try(nil)
	r.wantCalls("世代が替わった", 1)
	r.wantMarkers("中止", "cam1", "cam2")
	r2 := newOuterRig(t)
	r2.ob.before = func(uuid string) error {
		if uuid == "u1" {
			r2.a.mu.Lock()
			r2.g.target = collB // 反映が済んで、世代ごとの対象が替わった
			r2.a.mu.Unlock()
		}
		return nil
	}
	r2.try(nil)
	r2.wantCalls("対象が替わった", 1)
}

// applyLive 自身の試行は、その反映に属すると識別して通す。別の保存の反映（pendingSettings が別）には属さない。
func TestOGQ18OwnAttemptBelongsToItsApply(t *testing.T) {
	r := newOuterRig(t)
	saved := applyRig(t, r, collA, nil)
	r.a.applyLive(r.g, saved)
	r.wantCalls("自分の反映", 2)
	r2 := newOuterRig(t)
	saved2 := applyRig(t, r2, collA, nil)
	r2.a.pendingSettings = &savedSettings{Next: saved2.Next} // 別の反映
	r2.a.applyLive(r2.g, saved2)
	r2.wantCalls("別の反映", 0)
	r2.wantMarkers("別の反映", "cam1", "cam2")
}
