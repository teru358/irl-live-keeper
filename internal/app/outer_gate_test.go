package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/teru358/irl-live-keeper/internal/core"
	"github.com/teru358/irl-live-keeper/internal/obs"
	"github.com/teru358/irl-live-keeper/internal/scenemap"
	"github.com/teru358/irl-live-keeper/internal/switcher"
)

// SI-6: メディア URL の書き換えの門（表 outer-gate-table v0.2 の app の層の試験の列 OG-Q05〜07・09・16〜19、OG-U01）。
// 偽の core（制御情報つき）と偽の OBS の層の呼び出し記録で見る。「0 回」は、同期で呼んだ試行が戻ったあとの記録で確かめる。

// OG-U01: 通常の OBS は、地図の Collection が明示した対象と一致しなければ何もせず、印と控えを残す。
func TestOGU01UpdateGate(t *testing.T) {
	for _, tc := range []struct {
		name    string
		target  string
		mapColl string
		legacy  bool
		want    int
	}{
		{"一致", collA, collA, false, 2},
		{"地図が違う", collA, collB, false, 0},
		{"対象が空", "", collA, false, 0},
		{"対象も地図も空の通常 OBS", "", "", false, 0},
		{"legacy は比べない", "", "", true, 2},
		{"legacy は名前が違っても書く", collA, collB, true, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newOuterRig(t)
			r.a.mu.Lock()
			snap := r.a.snapshotOBSInputsLocked()
			r.a.mu.Unlock()
			r.a.updateOBSInputs(r.ob, switcher.OBSConnected{Map: collMap(tc.mapColl), Legacy: tc.legacy}, tc.target, snap, nil)
			r.wantCalls("書き込み", tc.want)
			if tc.want == 0 {
				r.wantMarkers("拒否", "cam1", "cam2")
				if r.a.obsInputWarning.Load().Code != "app.obs_url_pending" {
					t.Errorf("注意が変わった: %v", r.a.obsInputWarning.Load())
				}
			} else {
				r.wantMarkers("書いた")
			}
		})
	}
}

// OG-Q05 URLWrongConnect: 印があり、違うコレクション C2 につながったときは、C2 向けに書かず、印・UUID・送信の控えを変えない。
// C1 に戻ると、対象の入力だけ更新して印が消える。
func TestOGQ05URLWrongConnect(t *testing.T) {
	r := newOuterRig(t)
	r.a.obsInputUUIDs["cam1"] = []string{"u1", "gone"} // 違う地図で「消えた入力」として整理されないこと
	r.a.obsInputSent = map[string]map[string][]string{"cam1": {"u1": {"rtsp://old/cam1"}}}
	// 別のコレクションの地図には、入力がまったくない（整理が走れば u1 と gone が外れる）
	r.vc.set(func(v *core.OBSControlView) { v.ConnSeq++; v.State = "mismatch"; v.Map = collMapEmpty(collB) })
	r.ob.setConn(true, collMapEmpty(collB))
	r.try(&switcher.OBSConnected{Map: collMapEmpty(collB)})
	r.wantCalls("C2 に接続", 0)
	r.wantMarkers("C2 に接続", "cam1", "cam2")
	if got := r.a.obsInputUUIDs["cam1"]; !slices.Equal(got, []string{"u1", "gone"}) {
		t.Errorf("UUID の控えが変わった: %v", got)
	}
	if got := r.a.obsInputSent["cam1"]["u1"]; !slices.Equal(got, []string{"rtsp://old/cam1"}) {
		t.Errorf("送信の控えが変わった: %v", got)
	}
	if r.a.obsInputWarning.Load().Code != "app.obs_url_pending" {
		t.Errorf("注意が変わった: %v", r.a.obsInputWarning.Load())
	}
	r.reconnect(collA)
	r.try(r.hookFor(collA))
	for _, c := range r.wantCalls("C1 に戻る", 2) {
		if c.coll != collA {
			t.Errorf("C1 以外へ書いた: %+v", c)
		}
	}
	r.wantMarkers("C1 に戻る")
}

// collMapEmpty は入力のない地図（別のコレクションに見える）。
func collMapEmpty(name string) *scenemap.Map { m := collMap(name); clear(m.Inputs); return m }

// applyRig は applyLive を通すための組み立て。保存した設定の対象を target にし、ApplySettings が通ったとき
// core の制御情報を onApplied で書き換える。
func applyRig(t *testing.T, r *outerRig, target string, onApplied func(v *core.OBSControlView)) *savedSettings {
	t.Helper()
	cfg := testConfig(t)
	cfg.OBS.SceneCollection = target
	r.g.ctx = context.Background()
	r.a.apply = Apply{State: ApplyApplying, Kind: ApplyKind("live")}
	r.vc.onApply = func(core.SettingsChange) error {
		if onApplied != nil {
			r.vc.set(onApplied)
		}
		return nil
	}
	saved := &savedSettings{Next: cfg}
	r.a.pendingSettings = saved // applyLive の試行は、この反映に属すると識別される
	return saved
}

// OG-Q06 URLNewTarget: 対象を替える保存で、旧 liveConfig を比べに使わない。
func TestOGQ06URLNewTarget(t *testing.T) {
	t.Run("OBS は C1 のまま対象を C2 に", func(t *testing.T) {
		r := newOuterRig(t)
		old := testConfig(t)
		old.OBS.SceneCollection = collA
		r.a.liveConfig = old
		saved := applyRig(t, r, collB, func(v *core.OBSControlView) { v.Setting = collB; v.State = "mismatch" })
		r.a.applyLive(r.g, saved)
		r.wantCalls("不一致", 0)
		r.wantMarkers("不一致", "cam1", "cam2")
		if r.a.Apply().State != ApplyApplied || r.g.target != collB || r.a.liveConfig != saved.Next {
			t.Fatalf("反映の結果: %+v target=%q", r.a.Apply(), r.g.target)
		}
		// OBS を C2 に替えると、通知の worker が書いて印が消える
		r.reconnect(collB)
		r.try(nil)
		for _, c := range r.wantCalls("C2 に替えた", 2) {
			if c.coll != collB {
				t.Errorf("C2 以外へ書いた: %+v", c)
			}
		}
		r.wantMarkers("C2 に替えた")
	})
	t.Run("対象を C1 に戻す", func(t *testing.T) {
		r := newOuterRig(t)
		// 前の保存で対象が C2 になっていて、OBS は C1（不一致）
		r.vc.set(func(v *core.OBSControlView) { v.Setting = collB; v.State = "mismatch" })
		r.g.target = collB
		saved := applyRig(t, r, collA, func(v *core.OBSControlView) { v.Setting = collA; v.State = core.CollectionMatch })
		r.a.applyLive(r.g, saved)
		for _, c := range r.wantCalls("戻した保存", 2) {
			if c.coll != collA {
				t.Errorf("C1 以外へ書いた: %+v", c)
			}
		}
		r.wantMarkers("戻した保存")
	})
	t.Run("C2 に接続中に対象を C1 から C2 へ", func(t *testing.T) {
		r := newOuterRig(t)
		old := testConfig(t)
		old.OBS.SceneCollection = collA
		r.a.liveConfig = old // 旧 liveConfig の対象は C1。比べに使えば書けない
		r.vc.set(func(v *core.OBSControlView) { v.State = "mismatch"; v.Map = collMap(collB) })
		r.ob.setConn(true, collMap(collB))
		saved := applyRig(t, r, collB, func(v *core.OBSControlView) { v.Setting = collB; v.State = core.CollectionMatch })
		r.a.applyLive(r.g, saved)
		for _, c := range r.wantCalls("新しい対象と一致", 2) {
			if c.coll != collB {
				t.Errorf("C2 以外へ書いた: %+v", c)
			}
		}
		r.wantMarkers("新しい対象と一致")
	})
}

// OG-Q07 ApplyingHook: 反映中は hook・開門の通知から書かず、印を残して反映の完了で再確認する。
func TestOGQ07ApplyingHook(t *testing.T) {
	t.Run("反映中は書かない", func(t *testing.T) {
		r := newOuterRig(t)
		r.a.apply = Apply{State: ApplyApplying, Kind: ApplyKind("live")}
		r.try(r.hookFor(collA))
		r.try(nil)
		r.wantCalls("反映中", 0)
		r.wantMarkers("反映中", "cam1", "cam2")
		if !r.g.retryPending {
			t.Fatal("反映中に消費した起床を残していない")
		}
		// 成功で完了すると、1回だけ再確認が要る。印は残ったまま
		cfg := testConfig(t)
		cfg.OBS.SceneCollection = collA
		if !r.a.finishApplyLive(r.g, cfg, nil) || r.g.retryPending {
			t.Fatal("完了で再確認を求めない")
		}
		if r.a.finishApplyLive(r.g, cfg, nil) {
			t.Fatal("2回目の完了で再確認を求めた")
		}
	})
	t.Run("失敗でも再確認する", func(t *testing.T) {
		r := newOuterRig(t)
		old := testConfig(t)
		r.a.liveConfig = old
		r.a.apply = Apply{State: ApplyApplying, Kind: ApplyKind("live")}
		r.try(nil)
		cfg := testConfig(t)
		cfg.OBS.SceneCollection = collB
		if !r.a.finishApplyLive(r.g, cfg, errors.New("失敗")) {
			t.Fatal("失敗で再確認を求めない")
		}
		if r.a.Apply().State != ApplyFailed || r.a.liveConfig != old || r.g.target != collA {
			t.Fatalf("失敗なのに設定を替えた: %+v target=%q", r.a.Apply(), r.g.target)
		}
	})
	t.Run("applyLive の途中の hook は書かず、完了後の再確認で重複して書かない", func(t *testing.T) {
		r := newOuterRig(t)
		saved := applyRig(t, r, collA, nil)
		inner := r.vc.onApply
		r.vc.onApply = func(c core.SettingsChange) error {
			r.try(r.hookFor(collA)) // ApplySettings の応答前の hook
			if n := len(r.ob.Calls()); n != 0 {
				t.Errorf("反映中の hook が書いた: %d", n)
			}
			return inner(c)
		}
		r.a.applyLive(r.g, saved)
		r.wantCalls("applyLive が新しい設定で試す", 2)
		select {
		case <-r.g.inputWake:
		default:
			t.Fatal("完了のあとに worker を起こしていない")
		}
		r.try(nil)
		r.wantCalls("再確認で重複しない", 2)
	})
}

// OG-Q09 RetryAndGeneration: 3つの入口の直列化、応答を失ったときの印、試行中の新しい印の世代、再起動。
func TestOGQ09Serialized(t *testing.T) {
	r := newOuterRig(t)
	entered, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	r.ob.before = func(string) error { once.Do(func() { close(entered) }); <-release; return nil }
	var wg sync.WaitGroup
	for range 3 {
		wg.Go(func() { r.try(nil) })
	}
	<-entered
	close(release)
	wg.Wait()
	r.wantCalls("3入口を同時に", 2) // 成功は1回ぶんだけ
	r.wantMarkers("3入口を同時に")
}

func TestOGQ09LostResponseKeepsMarker(t *testing.T) {
	r := newOuterRig(t)
	r.ob.before = func(uuid string) error {
		if uuid == "u1" {
			return fmt.Errorf("%w: %w", obs.ErrAuxUncertain, obs.ErrAuxTimeout)
		}
		return nil
	}
	r.try(nil)
	r.wantMarkers("応答を失った", "cam1") // cam2 は書けて消え、応答を失った cam1 の印が残る
	if got := r.a.obsInputSent["cam1"]["u1"]; !slices.Equal(got, []string{"rtsp://new/cam1"}) {
		t.Errorf("送った URL の控えがない: %v", got)
	}
	r.ob.before = nil
	r.try(nil)
	r.wantMarkers("再試行")
}

func TestOGQ09NewGenerationDuringRun(t *testing.T) {
	r := newOuterRig(t)
	r.ob.before = func(uuid string) error {
		if uuid != "u1" {
			return nil
		}
		// 試行中に新しい保存が印を置き換える（世代が進む）
		r.a.mu.Lock()
		r.a.obsInputGen++
		r.a.obsInputURLs = map[string]string{"cam1": "rtsp://newer/cam1"}
		r.a.mu.Unlock()
		return nil
	}
	r.try(nil)
	r.a.mu.Lock()
	defer r.a.mu.Unlock()
	if r.a.obsInputGen != 2 || r.a.obsInputURLs["cam1"] != "rtsp://newer/cam1" {
		t.Fatalf("古い試行が新しい印を消した: gen=%d %v", r.a.obsInputGen, r.a.obsInputURLs)
	}
}

// 再起動する保存を受理してから旧世代を止めるまでは、旧世代の worker は書かず印を残す。
// 新しい世代は、再起動の反映中の表示のままでも接続のあとに試す。commit と完了の間に断られても、完了のあとの起床で取りこぼさない。
func TestOGQ09RestartGenerations(t *testing.T) {
	r := newOuterRig(t)
	r.a.apply = Apply{State: ApplyApplying, Kind: ApplyRestart}
	r.a.current = r.g
	r.try(nil)
	r.wantCalls("旧世代", 0)
	r.wantMarkers("旧世代", "cam1", "cam2")

	// 新世代（まだ current でない）は書ける
	g2 := &generation{target: collA, inputWake: make(chan struct{}, 1), core: r.vc, obs: r.ob, logger: testLogHandle()}
	r.a.tryOBSInputs(g2, r.ob, r.vc, nil)
	r.wantCalls("新世代", 2)
	r.wantMarkers("新世代")
}

func TestOGQ09WakeAfterCommit(t *testing.T) {
	r := newOuterRig(t)
	r.a.apply = Apply{State: ApplyApplying, Kind: ApplyRestart}
	r.a.current = r.g // commit のあと、まだ反映中の表示
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	written := make(chan struct{}, 4)
	r.ob.before = func(string) error { written <- struct{}{}; return nil }
	go func() { r.a.runOBSInputWorker(ctx, r.g, r.ob, r.vc, make(chan switcher.OBSConnected)); close(done) }()
	r.g.wakeInputs() // 断られる（旧世代と同じ判定）。書かない
	r.a.setApply(Apply{State: ApplyApplied, Kind: ApplyRestart})
	r.g.wakeInputs() // 完了のあとの起床
	<-written
	<-written
	cancel()
	<-done
	r.wantMarkers("完了のあとの起床")
}

// OG-Q16 URLReconnectMidRun: 試行の途中で接続が替わったら、残りを書かず、印・控え・注意を残す。
// 切り替わりの時点を1つずつずらし（制御情報を読む回ごと）、そのあと印が変わらず書き込みも増えないことを確かめる。
func TestOGQ16ReconnectAtEveryCheck(t *testing.T) {
	for cut := 1; cut <= 10; cut++ {
		t.Run(fmt.Sprint("読み取り", cut), func(t *testing.T) {
			r := newOuterRig(t)
			r.a.obsInputUUIDs["cam1"] = []string{"u1", "gone"} // 整理の対象
			reads, flipped := 0, false
			var wasMarkers, wasUUIDs string
			wasCalls := 0
			r.vc.onRead = func() {
				reads++
				if reads != cut || flipped {
					return
				}
				flipped = true
				wasMarkers, wasUUIDs = r.snapshotMarkers()
				wasCalls = len(r.ob.Calls())
				r.vc.onRead = nil
				r.reconnect(collB)
			}
			r.try(r.hookFor(collA))
			if !flipped {
				t.Skip("この回数まで読まなかった")
			}
			if n := len(r.ob.Calls()); n != wasCalls {
				t.Errorf("切り替わったあとに書いた: %v", r.ob.Calls())
			}
			if m, u := r.snapshotMarkers(); m != wasMarkers || u != wasUUIDs {
				t.Errorf("切り替わったあとに印が変わった:\n前 %s %s\n後 %s %s", wasMarkers, wasUUIDs, m, u)
			}
		})
	}
}

// snapshotMarkers は印・控えを文字列にしたもの。
func (r *outerRig) snapshotMarkers() (string, string) {
	r.a.mu.Lock()
	defer r.a.mu.Unlock()
	return fmt.Sprint(r.a.obsInputURLs, r.a.obsInputGen, r.a.obsInputWarning.Load().Code), fmt.Sprint(r.a.obsInputUUIDs, r.a.obsInputSent)
}

// 1台目の書き込みの応答の間に C2 へ替わると、2台目は書かず、1台目の印も消さない。C1 に戻ると書き直す。
func TestOGQ16ReconnectBetweenCameras(t *testing.T) {
	r := newOuterRig(t)
	attempts := 0
	r.ob.before = func(string) error { attempts++; return nil }
	r.ob.after = func(uuid string) {
		if uuid == "u1" {
			r.reconnect(collB)
		}
	}
	r.try(nil)
	if attempts != 1 {
		t.Fatalf("切り替わったあとのカメラへ進んだ: attempts=%d", attempts)
	}
	r.wantMarkers("切り替わり", "cam1", "cam2")
	if r.a.obsInputWarning.Load().Code != "app.obs_url_pending" {
		t.Errorf("注意が変わった: %v", r.a.obsInputWarning.Load())
	}
	r.ob.after = nil
	r.reconnect(collA)
	r.try(nil)
	r.wantMarkers("C1 に戻った")
}

// 補助要求が送る前に失敗したら、残りのカメラへ進まず、印と注意を残す。
func TestOGQ16NotSentStopsRemainingCameras(t *testing.T) {
	for _, e := range []error{obs.ErrAuxNotSent, fmt.Errorf("%w: %w", obs.ErrAuxNotSent, obs.ErrAuxUncertain), obs.ErrAuxUnavailable} {
		r := newOuterRig(t)
		attempts := 0
		r.ob.before = func(string) error { attempts++; return e }
		r.try(nil)
		if attempts != 1 {
			t.Errorf("%v: 送る前の失敗のあとに進んだ: attempts=%d", e, attempts)
		}
		r.wantMarkers("送る前の失敗", "cam1", "cam2")
		if r.a.obsInputWarning.Load().Code != "app.obs_url_pending" {
			t.Errorf("注意が変わった: %v", r.a.obsInputWarning.Load())
		}
	}
}

// OG-Q17 StaleCoreHook: core がまだ C1 の一致のままでも、OBS の層が C2 なら書かない。hook の地図の不一致も独立に見る。
func TestOGQ17StaleCoreHook(t *testing.T) {
	r := newOuterRig(t)
	r.ob.setConn(true, collMap(collB)) // OBS の層は切断→C2 に接続済み。core の制御情報は C1 の一致のまま
	r.try(r.hookFor(collB))            // hook
	r.try(nil)                         // 開門の通知・起床
	saved := applyRig(t, r, collA, nil)
	r.a.applyLive(r.g, saved) // applyLive
	r.wantCalls("古い core", 0)
	r.wantMarkers("古い core", "cam1", "cam2")

	// hook の地図が対象と違えば、core と OBS の層が一致でも書かない
	r.ob.setConn(true, collMap(collA))
	r.try(r.hookFor(collB))
	r.wantCalls("hook の地図の不一致", 0)

	// core が追いつき、一致の hook で再試行する
	r.try(r.hookFor(collA))
	r.wantCalls("追いついた", 2)
	r.wantMarkers("追いついた")
}

// OG-Q18 SaveSnapshotBoundary。
func TestOGQ18SaveBeforeSnapshotMeansApplying(t *testing.T) {
	r := newOuterRig(t)
	// 保存が先に受理されていれば、反映中として書かない
	r.a.mu.Lock()
	r.a.apply = Apply{State: ApplyApplying, Kind: ApplyKind("live")}
	r.a.mu.Unlock()
	r.try(r.hookFor(collA))
	r.wantCalls("保存が先", 0)
}

func TestOGQ18SnapshotBeforeSave(t *testing.T) {
	r := newOuterRig(t)
	r.ob.before = func(uuid string) error {
		if uuid != "u1" {
			return nil
		}
		// 試行が印を写したあと、書き込みの途中で新しい保存（対象 C2 と新しい URL）が受理される
		r.a.mu.Lock()
		r.a.apply = Apply{State: ApplyApplying, Kind: ApplyKind("live")}
		r.a.obsInputGen++
		r.a.obsInputURLs = map[string]string{"cam1": "rtsp://newer/cam1", "cam2": "rtsp://newer/cam2"}
		r.a.mu.Unlock()
		return nil
	}
	r.try(nil)
	// 受理より前に引き渡した1本（cam1 の u1）だけ。受理のあとは、旧 URL の書き込みも送らない
	if calls := r.ob.Calls(); len(calls) != 1 || calls[0].uuid != "u1" || calls[0].url != "rtsp://new/cam1" {
		t.Errorf("受理のあとに書いた、または古い試行が新しい URL を送った: %+v", calls)
	}
	r.a.mu.Lock()
	gen, urls := r.a.obsInputGen, r.a.obsInputURLs["cam1"]
	r.a.mu.Unlock()
	if gen != 2 || urls != "rtsp://newer/cam1" {
		t.Fatalf("古い試行が新しい印を消した: gen=%d %q", gen, urls)
	}
	// 新しい保存の反映中は、続きの hook は書かない
	n := len(r.ob.Calls())
	r.try(nil)
	if len(r.ob.Calls()) != n {
		t.Errorf("反映中に書いた")
	}
}

// OG-Q19 FailedApplyAndCapture。
func TestOGQ19FailedApplyStillWakes(t *testing.T) {
	r := newOuterRig(t)
	saved := applyRig(t, r, collB, nil)
	r.vc.onApply = func(core.SettingsChange) error { return errors.New("失敗") }
	r.g.retryPending = true // 反映中に消費された hook
	old := r.a.liveConfig
	r.a.applyLive(r.g, saved)
	if r.a.Apply().State != ApplyFailed || r.a.liveConfig != old || r.g.target != collA {
		t.Fatalf("失敗の結果: %+v target=%q", r.a.Apply(), r.g.target)
	}
	select {
	case <-r.g.inputWake:
	default:
		t.Fatal("失敗でも worker を起こす")
	}
	// 対象は替わっていない（C1 の一致）ので、再確認は更新して印を消す
	r.try(nil)
	r.wantCalls("失敗のあとの再確認", 2)
	// 一方、対象が不一致なら0
	r2 := newOuterRig(t)
	r2.vc.set(func(v *core.OBSControlView) { v.State = "mismatch" })
	r2.try(nil)
	r2.wantCalls("不一致", 0)
}

func TestOGQ19CaptureOnlyWhenMatched(t *testing.T) {
	for _, tc := range []struct {
		name string
		view func(v *core.OBSControlView)
		want bool
	}{
		{"match", func(v *core.OBSControlView) {}, true},
		{"mismatch", func(v *core.OBSControlView) { v.State = "mismatch" }, false},
		{"unset", func(v *core.OBSControlView) { v.State = "unset"; v.Setting = "" }, false},
		{"offline", func(v *core.OBSControlView) { v.State = "offline"; v.Map = nil }, false},
		{"legacy", func(v *core.OBSControlView) { v.State = core.CollectionLegacy; v.Legacy = true }, false},
		{"停止中", func(v *core.OBSControlView) { v.Stopping = true }, false},
		{"core の対象が保存の前と違う", func(v *core.OBSControlView) { v.Setting = collB }, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			old, next := markerConfig("a"), markerConfig("b")
			old.OBS.SceneCollection, next.OBS.SceneCollection = collA, collA
			a := &App{obsInputURLs: map[string]string{"cam1": "rtsp://x/b/cam1"}, obsInputGen: 1, obsInputUUIDs: map[string][]string{"cam1": {"keep"}}}
			m := collMap(collA)
			m.Inputs = map[string]scenemap.Input{"one": {CameraID: "cam1"}}
			vc := &viewCore{view: core.OBSControlView{State: core.CollectionMatch, Setting: collA, Map: m}}
			tc.view(&vc.view)
			a.captureOBSInputUUIDs(&generation{obs: &cameraMapOBS{m: m}, core: vc}, &savedSettings{Old: old, Next: next, MarkerGen: 1})
			got := a.obsInputUUIDs["cam1"]
			want := []string{"keep"}
			if tc.want {
				want = []string{"keep", "one"}
			}
			if !slices.Equal(got, want) {
				t.Errorf("控え = %v, want %v", got, want)
			}
		})
	}
	// 通常の OBS で、制御情報を持たない core には、何も足さない
	old, next := markerConfig("a"), markerConfig("b")
	a := &App{obsInputURLs: map[string]string{"cam1": "x"}, obsInputGen: 1}
	a.captureOBSInputUUIDs(&generation{obs: &cameraMapOBS{m: collMap(collA)}}, &savedSettings{Old: old, Next: next, MarkerGen: 1})
	if len(a.obsInputUUIDs) != 0 {
		t.Errorf("制御情報のない core で控えた: %v", a.obsInputUUIDs)
	}
}

// 起動する世代の対象は、世代の設定の対象で始まる（liveConfig が未登録でも旧世代の対象を読まない。OG-U11）。
func TestOGU11GenerationStartsWithConfigTarget(t *testing.T) {
	f := newFailureFixture(t)
	g, err := f.a.createGeneration(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer g.stopGeneration()
	f.a.mu.Lock()
	target := g.target
	f.a.mu.Unlock()
	if want := f.a.liveConfig.OBS.SceneCollection; target != want {
		t.Errorf("世代の対象 = %q, want %q", target, want)
	}
	if g.inputWake == nil {
		t.Error("worker の起床の口がない")
	}
}

// worker の入口: hook・開門の通知・再確認の起床のどれからも、同じ道で書く。context が終われば戻る。
func TestOGU04WorkerEntries(t *testing.T) {
	for _, entry := range []string{"hook", "開門の通知", "起床"} {
		t.Run(entry, func(t *testing.T) {
			r := newOuterRig(t)
			ctx, cancel := context.WithCancel(context.Background())
			hooks := make(chan switcher.OBSConnected)
			done := make(chan struct{})
			written := make(chan struct{}, 4)
			r.ob.before = func(string) error { written <- struct{}{}; return nil }
			go func() { r.a.runOBSInputWorker(ctx, r.g, r.ob, r.vc, hooks); close(done) }()
			switch entry {
			case "hook":
				hooks <- switcher.OBSConnected{Map: collMap(collA)}
			case "開門の通知":
				r.vc.opened <- struct{}{}
			default:
				r.g.wakeInputs()
			}
			<-written
			<-written
			cancel()
			select {
			case <-done:
			case <-time.After(wait):
				t.Fatal("worker が戻らない")
			}
			r.wantMarkers("書いた")
		})
	}
}

const wait = 5 * time.Second
