package core

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/teru358/irl-live-keeper/internal/obs"
	"github.com/teru358/irl-live-keeper/internal/scenemap"
	"github.com/teru358/irl-live-keeper/internal/switcher"
)

// SI-6: Machine の外の門（表 outer-gate-table v0.2 の core の層の試験の列 OG-Q01〜04、08、10、11、13、14）。
// 「0 回」は、あとから頼んだ目印の見張り（fenceCamera）が届くまで待ってから、それより前の記録で確かめる
// （短い sleep で無通信と判定しない）。

// fenceCamera は、頼みの取りこぼしを調べるための目印のカメラ。中核ループの頼みより後に頼むので、
// 目印が届いたとき、それより前の頼みは見張りの偽物にすべて届いている。
const fenceCamera = "~fence"

// takeLog は偽物が受けた記録を取り出して空にする（目印は除く）。
func (f *fakeWatcher) takeLog() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []string
	for _, s := range f.log {
		if s != "watch:"+fenceCamera {
			out = append(out, s)
		}
	}
	f.log = nil
	return out
}

func (f *fakeWatcher) hasFence() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Contains(f.log, "watch:"+fenceCamera)
}

// fence は、ここまでの入力で起きた見張りの頼みが偽物に届き終わるまで待ち、その記録を返す。
func (h *harness) fence(w *fakeWatcher) []string {
	h.t.Helper()
	h.settle() // 中核ループがここまでの入力を処理し終えた
	h.core.media.request(fenceCamera, nil)
	waitFor(h.t, w.hasFence, "目印の見張り")
	return w.takeLog()
}

func wantWatchLog(t *testing.T, what string, got []string, want ...string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("%s: 見張りの記録 = %v, want %v", what, got, want)
	}
}

// outerHarness は見張りの偽物つきで起動し、cam1 が届いたうえで対象のコレクションに一致して接続する。
func outerHarness(t *testing.T, opts ...option) (*harness, *fakeWatcher) {
	t.Helper()
	w := newFakeWatcher()
	h := newHarness(t, append([]option{withMediaWatch(w)}, opts...)...)
	h.start()
	h.sample(goodKbps)
	h.connect(false, standby)
	h.waitSnap("接続", func(s Snapshot) bool { return s.OBS.Connected })
	wantWatchLog(t, "最初の接続", h.fence(w), "watch:"+mainCam)
	return h, w
}

// closeBy は、表示状態を閉じる4通りの入り方。
var closers = []struct {
	name  string
	state string
	do    func(h *harness)
	open  func(h *harness)
}{
	{"保存で対象を空に", "unset", func(h *harness) { h.saveTarget("") }, func(h *harness) { h.saveTarget(testCollection) }},
	{"保存で別の対象に", "mismatch", func(h *harness) { h.saveTarget(otherCollection) }, func(h *harness) { h.saveTarget(testCollection) }},
	{"地図が別のコレクションに", "mismatch", func(h *harness) { h.mapIn(otherCollection) }, func(h *harness) { h.mapIn(testCollection) }},
}

// OG-Q01 AllPathsLocked（core の層）: unset と mismatch の間、外の道がどれも OBS へ送らず、見張りも頼まない。
func TestOGQ01AllPathsLocked(t *testing.T) {
	for _, c := range closers {
		t.Run(c.name, func(t *testing.T) {
			h, w := outerHarness(t, twoCameras)
			c.do(h)
			h.waitSnap(c.state, func(s Snapshot) bool { return s.OBS.CollectionState == c.state })
			wantWatchLog(t, "閉じた", h.fence(w), "cancel")

			// 閉じている間に届いたカメラ（false → true）は頼まない
			h.sampleSet(0, 0)
			h.sampleSet(goodKbps, goodKbps)
			wantWatchLog(t, "閉中のオンライン", h.fence(w))

			// 管理ページのシーン選択
			err := h.core.SelectScene(h.ctx, talk)
			var inv switcher.ErrInvalidState
			if !errors.As(err, &inv) || inv.Reason != switcher.ReasonCollectionLocked {
				t.Errorf("閉中の SelectScene = %v, want ErrInvalidState{ReasonCollectionLocked}", err)
			}
			if got := h.obs.Selected(); len(got) != 0 {
				t.Errorf("閉中なのにシーンを選んだ: %v", got)
			}
			// 手動の待機と全部表示
			for _, k := range []switcher.CommandKind{switcher.CmdStandbyOn, switcher.CmdShowAllCameras} {
				if err, _ := h.command(k); !errors.As(err, &inv) || inv.Reason != switcher.ReasonCollectionLocked {
					t.Errorf("閉中の Command(%v) = %v", k, err)
				}
			}
			// 終了の戻し
			h.core.Stopping(context.Background())
			if calls := h.obs.Calls(); len(calls) != 0 {
				t.Errorf("閉中に OBS を操作した: %v", calls)
			}
			wantWatchLog(t, "終了まで", h.fence(w), "cancel") // 停止の開始でも取り消す
		})
	}
}

// OG-Q02 OfflineAndUnknown: 切断・対象空・現在名が読めない接続でも、見張りを頼まない。接続が確定した一致だけ頼む。
func TestOGQ02OfflineAndUnknown(t *testing.T) {
	h, w := outerHarness(t)
	h.disconnect()
	wantWatchLog(t, "切断", h.fence(w), "cancel")
	// 切断中にカメラが届き直しても頼まない
	h.sample(0)
	h.sample(goodKbps)
	wantWatchLog(t, "切断中のオンライン", h.fence(w))
	if err := h.core.SelectScene(h.ctx, talk); err == nil || len(h.obs.Selected()) != 0 {
		t.Errorf("切断中の SelectScene = %v, selected=%v", err, h.obs.Selected())
	}

	// 現在のコレクション名が読めない（空）接続。対象があれば不一致で閉じる
	h.connectIn("")
	h.waitSnap("名前不明", func(s Snapshot) bool { return s.OBS.CollectionState == "mismatch" })
	wantWatchLog(t, "名前不明の接続", h.fence(w))
	h.disconnect()
	h.fence(w)

	// 一致した接続が確定してはじめて頼む（1回）
	h.connectIn(testCollection)
	h.waitSnap("一致", func(s Snapshot) bool { return s.OBS.CollectionState == "match" })
	wantWatchLog(t, "一致の接続", h.fence(w), "watch:"+mainCam)
}

// OG-Q03 WatchTransitions: 閉じると取り消し、開くと今のオンラインのカメラを1回だけ頼み直す。同値の更新では増えない。
func TestOGQ03WatchTransitions(t *testing.T) {
	for _, c := range closers {
		t.Run(c.name, func(t *testing.T) {
			h, w := outerHarness(t, twoCameras)
			h.sampleSet(goodKbps, goodKbps) // cam2 も届く（つながったあと。一致なので cam2 の頼み）
			h.fence(w)

			c.do(h)
			wantWatchLog(t, "閉", h.fence(w), "cancel")
			c.do(h) // 同じ値の更新は何も起こさない
			wantWatchLog(t, "閉の同値", h.fence(w))

			c.open(h)
			// 再開は、そのときオンラインの各カメラを1回ずつ（cam2 は地図にメディアソースがなくても頼む。名前の順）
			wantWatchLog(t, "開", h.fence(w), "watch:"+mainCam, "watch:"+subCam)
			c.open(h) // 同値
			wantWatchLog(t, "開の同値", h.fence(w))
		})
	}
}

// 開いたとき、オフラインのカメラは頼まない。閉じている間に切れたカメラは数えない。
func TestOGQ03ReopenSkipsOfflineCameras(t *testing.T) {
	h, w := outerHarness(t, twoCameras)
	h.saveTarget(otherCollection)
	h.fence(w)
	h.sampleSet(0, goodKbps) // cam1 が切れ、cam2 が届く
	h.saveTarget(testCollection)
	wantWatchLog(t, "開", h.fence(w), "watch:"+subCam)
}

// 取り出し済みの頼みが閉門より前に引き渡されていても、そのあとの取り消しは必ず届く（古い頼みを CancelAll のあとへ戻さない）。
func TestOGQ03CancelAfterTakenTodo(t *testing.T) {
	w := newFakeWatcher()
	w.block = make(chan struct{})
	var once sync.Once
	release := func() { once.Do(func() { close(w.block) }) }
	h := newHarness(t, withMediaWatch(w))
	t.Cleanup(release)
	h.start()
	h.sample(goodKbps)
	h.connect(false, standby) // 頼む。見張りの偽物の中で止まる
	waitFor(t, func() bool { w.mu.Lock(); defer w.mu.Unlock(); return slices.Contains(w.log, "watch:"+mainCam) }, "最初の Watch")
	h.saveTarget(otherCollection) // 閉門の取り消し
	h.settle()
	release()
	h.saveTarget(testCollection) // 開き直し
	waitFor(t, func() bool { return w.cancels.Load() >= 1 }, "CancelAll")
	got := w.takeLogAfterFence(h)
	// 取り出し済みの Watch → CancelAll → 新しい Watch の順で、CancelAll より後に古い頼みは来ない
	if want := []string{"watch:" + mainCam, "cancel", "watch:" + mainCam}; !slices.Equal(got, want) {
		t.Errorf("記録 = %v, want %v", got, want)
	}
}

func (f *fakeWatcher) takeLogAfterFence(h *harness) []string {
	h.settle()
	h.core.media.request(fenceCamera, nil)
	waitFor(h.t, f.hasFence, "目印の見張り")
	return f.takeLog()
}

// OG-Q04 SelectRace: 一覧の取得中に閉じれば、選択は送らず意図も残さない。
func TestOGQ04SelectRaceClosedBeforeHandoff(t *testing.T) {
	h, w := outerHarness(t)
	entered, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	h.obs.onScenes = func() { once.Do(func() { close(entered) }); <-release }
	done := make(chan error, 1)
	go func() { done <- h.core.SelectScene(h.ctx, talk) }()
	<-entered
	h.mapIn(otherCollection) // 一覧の取得中に閉じる
	h.settle()
	close(release)
	err := <-done
	var inv switcher.ErrInvalidState
	if !errors.As(err, &inv) || inv.Reason != switcher.ReasonCollectionLocked {
		t.Fatalf("SelectScene = %v, want ErrInvalidState{ReasonCollectionLocked}", err)
	}
	if got := h.obs.Selected(); len(got) != 0 {
		t.Fatalf("閉じたあとに送った: %v", got)
	}
	// 閉じている間に目的のシーンが現れても、人の意図は残っていない（持ち主も戻り先もつけない）
	h.obsEvent(switcher.SceneChanged{At: h.clk.Now(), SceneUUID: talk})
	h.mapIn(testCollection)
	h.waitSnap("再開", func(s Snapshot) bool { return s.OBS.CollectionState == "match" })
	if o := h.core.Snapshot().OBS.Standby.Owner; o != "none" {
		t.Errorf("持ち主 = %s, want none", o)
	}
	h.fence(w)
}

// 引き渡したあとに閉じても、送った要求は取り消さない（1要求の短い隙間は許す）。送る前の失敗なら意図を取り消し、閉中でも止まらない。
func TestOGQ04SelectRaceClosedAfterHandoff(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
	}{
		{"送った", nil},
		{"送る前の失敗", obs.ErrAuxNotSent},
		{"送ったあとの不確か", obs.ErrAuxUncertain},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, _ := outerHarness(t)
			entered, release := make(chan struct{}), make(chan struct{})
			h.obs.onSelect = func(string) error { close(entered); <-release; return tc.err }
			done := make(chan error, 1)
			go func() { done <- h.core.SelectScene(h.ctx, talk) }()
			<-entered
			h.mapIn(otherCollection) // 引き渡したあとに閉じる
			h.settle()
			close(release)
			if err := <-done; !errors.Is(err, tc.err) {
				t.Fatalf("SelectScene = %v, want %v", err, tc.err)
			}
			if got := h.obs.Selected(); !slices.Equal(got, []string{talk}) {
				t.Fatalf("送った要求 = %v, want 1つ", got)
			}
			// 閉じている間に着いても、持ち主・戻り先はつかない。中核ループは動き続ける
			h.obsEvent(switcher.SceneChanged{At: h.clk.Now(), SceneUUID: talk})
			h.settle()
			if o := h.core.Snapshot().OBS.Standby.Owner; o != "none" {
				t.Errorf("持ち主 = %s, want none", o)
			}
		})
	}
}

// 応答待ちの間も、呼び出し元の期限で待ちを終えられ、中核ループは止まらない。
func TestOGQ04SelectCallerContext(t *testing.T) {
	h, _ := outerHarness(t)
	entered, release := make(chan struct{}), make(chan struct{})
	h.obs.onSelect = func(string) error { close(entered); <-release; return nil }
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- h.core.SelectScene(ctx, talk) }()
	<-entered
	if err := <-done; !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("SelectScene = %v, want DeadlineExceeded", err)
	}
	h.settle() // 要求が飛んでいる間も中核ループは動く
	close(release)
}

// OG-Q10 StopAndHidden: 閉じたまま終了しても、隠した項目の記録を保ち、true を送らない。
// 閉じ方は2通り。OBS は C1 のまま対象だけを替える（C1 の記録は今の区切りのまま。門が開いていれば戻す）と、
// OBS が別のコレクションに替わる。
func TestOGQ10StopWhileClosedKeepsRecords(t *testing.T) {
	for _, tc := range []struct {
		name string
		do   func(h *harness)
	}{
		{"対象だけ替える", func(h *harness) { h.saveTarget(otherCollection) }},
		{"対象を空にする", func(h *harness) { h.saveTarget("") }},
		{"OBS が別のコレクションに", func(h *harness) {
			h.obsEvent(switcher.SceneMapChanged{At: h.clk.Now(), Map: otherHideMap()})
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, path := hideHarness(t)
			h.hideSub(path)
			tc.do(h)
			h.waitSnap("閉じた", func(s Snapshot) bool { return s.OBS.CollectionState == "mismatch" || s.OBS.CollectionState == "unset" })
			n := len(h.obs.Calls())
			h.core.Stopping(context.Background())
			if got := callsSince(h.obs, n); len(got) != 0 {
				t.Errorf("閉中の終了で OBS を操作した: %v", got)
			}
			if es, ok := readFile(t, path); !ok || len(es) != 1 || es[0].State != "hidden" || es[0].Collection != testCollection {
				t.Errorf("hidden.json = %+v, ok=%v, want C1 の隠した記録が1件残る", es, ok)
			}
		})
	}
}

// OG-Q11 HiddenOtherZone: 別のコレクションの記録は、今のコレクションが一致でも戻さない。
// C2 の地図は同じシーン・項目 ID を持たない（C1 の記録と同じ項目を C2 の自分の項目と取り違えないため）。
func TestOGQ11OtherZoneRecordsNotRestored(t *testing.T) {
	h, path := hideHarness(t)
	h.hideSub(path)
	// 対象を C2 に替え、OBS も C2 にする（C1 の記録は別の区切りに残る）
	h.saveTarget(otherCollection)
	h.obsEvent(switcher.SceneMapChanged{At: h.clk.Now(), Map: otherHideMapNewIDs()})
	h.waitSnap("C2 に一致", func(s Snapshot) bool { return s.OBS.CollectionState == "match" })
	n := len(h.obs.Calls())
	if err, _ := h.command(switcher.CmdShowAllCameras); err != nil {
		t.Fatalf("ShowAll: %v", err)
	}
	h.core.Stopping(context.Background())
	for _, c := range callsSince(h.obs, n) {
		if c == "item:Camera:2:true" {
			t.Errorf("C1 の記録を C2 で戻した: %v", callsSince(h.obs, n))
		}
	}
	if es, _ := readFile(t, path); len(es) != 1 || es[0].Collection != testCollection || es[0].Item != 2 {
		t.Errorf("hidden.json = %+v, want C1 の記録が1件そのまま", es)
	}
}

func otherHideMap() *scenemap.Map {
	m := hideMap()
	m.Collection = otherCollection
	return m
}

// otherHideMapNewIDs は、C1 の記録の項目（Camera の項目 2）と同じ ID の項目を持たない C2 の地図。
func otherHideMapNewIDs() *scenemap.Map {
	m := otherHideMap()
	c := m.Scenes[camera]
	for i := range c.Items {
		if c.Items[i].ID == 2 {
			c.Items[i].ID = 7
		}
	}
	m.Scenes[camera] = c
	return m
}

// OG-Q13 StreamException: 閉中も配信の開始・停止は通す。開始のシーン切替は送らない。
func TestOGQ13StreamStartStopAllowedWhileClosed(t *testing.T) {
	h, _ := outerHarness(t, withStartScene(camera))
	h.saveTarget(otherCollection)
	h.waitSnap("閉じた", func(s Snapshot) bool { return s.OBS.CollectionState == "mismatch" })
	if err, _ := h.command(switcher.CmdStreamStart); err != nil {
		t.Fatalf("StreamStart = %v", err)
	}
	h.waitCall("start")
	h.obsEvent(switcher.StreamStateChanged{At: h.clk.Now(), Streaming: true})
	h.settle()
	if err, _ := h.command(switcher.CmdStreamStop); err != nil {
		t.Fatalf("StreamStop = %v", err)
	}
	h.waitCall("stop")
	for _, c := range h.obs.Calls() {
		if len(c) >= 6 && c[:6] == "scene:" {
			t.Errorf("閉中の配信開始でシーンを切り替えた: %v", h.obs.Calls())
		}
	}
}

// OG-Q14 LegacyAndLocks: 古い OBS は今のまま。接続処理のあと、オンラインの各カメラを1回頼み、同値の更新では増えない。
func TestOGQ14Legacy(t *testing.T) {
	for _, target := range []string{"", testCollection} {
		t.Run("対象="+target, func(t *testing.T) {
			w := newFakeWatcher()
			h := newHarness(t, withMediaWatch(w), withCollection(target))
			h.start()
			h.sample(goodKbps)
			h.connectLegacy("") // 古い OBS はコレクションの名前を持たない
			h.waitSnap("legacy", func(s Snapshot) bool { return s.OBS.CollectionState == "legacy" })
			wantWatchLog(t, "接続", h.fence(w), "watch:"+mainCam)
			h.obsEvent(switcher.SceneMapChanged{At: h.clk.Now(), Map: mapIn("")})
			wantWatchLog(t, "同値の地図", h.fence(w))
			// シーン選択は今のまま通る
			if err := h.core.SelectScene(h.ctx, talk); err != nil {
				t.Errorf("legacy の SelectScene = %v", err)
			}
			if got := h.obs.Selected(); !slices.Equal(got, []string{talk}) {
				t.Errorf("選択 = %v", got)
			}
		})
	}
}
