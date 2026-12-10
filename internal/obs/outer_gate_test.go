package obs

import (
	"encoding/json"
	"errors"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/teru358/irl-live-keeper/internal/scenemap"
)

// SI-6 OG-Q15（レビューの直し）: URL の書き換えの補助は、1回の呼びの中で読み取りと複数の書き込みをする。
// 各書き込み（SetInputSettings）の直前に呼ぶ before が誤りを返したら、その書き込みも後の書き込みも送らず、
// 送る前の失敗（ErrAuxNotSent）で戻る。本物の Aux と偽の OBS で、接続が替わったあとの書き込みが0件であることを見る。

// switchAux は補助の接続を1度閉じて開き直す（本来の接続が切れてつながり直した状態）。開き直るまで待つ。
func switchAux(t *testing.T, h *wsHarness) {
	t.Helper()
	n := h.s.accepted()
	h.w.aux.SetMainConnected(false)
	h.w.aux.SetMainConnected(true)
	waitFor(t, "補助の接続が開き直る", func() bool { return h.s.accepted() > n })
}

// writtenUUIDs は、偽の OBS が受けた SetInputSettings の対象の入力。
func writtenUUIDs(h *wsHarness) []string {
	var out []string
	for _, r := range h.s.requestsOf("SetInputSettings") {
		var q struct {
			InputUUID string `json:"inputUuid"`
		}
		_ = json.Unmarshal(r.Data, &q)
		out = append(out, q.InputUUID)
	}
	return out
}

func oldMatchRig(t *testing.T) (h *wsHarness, paths []scenemap.CameraPath, cred scenemap.Credentials) {
	h = newMapHarness(t, nil)
	h.awaitConnected(1)
	waitFor(t, "補助の接続が開く", func() bool { return h.s.accepted() == 2 })
	h.f.update(func(f *fakeOBS) {
		f.inputs = []fakeInput{
			rtspInput("own1", "Own1", "rtsp://reader:old@relay:8554/live/cam1"),
			rtspInput("own2", "Own2", "rtsp://reader:old@relay:8554/live/cam1"),
		}
	})
	return h, []scenemap.CameraPath{{ID: "cam1", Path: "live/cam1"}}, scenemap.Credentials{User: "reader", Pass: "old"}
}

const gateNewURL = "rtsp://reader:new@relay:8554/live/cam1"

// 読み取りのあと（最初の書き込みの前）に接続が替わり、before が中止すると、書き込みは1件も送らない。
func TestOGQ15OldMatchAbortAfterReadSendsNothing(t *testing.T) {
	h, paths, cred := oldMatchRig(t)
	errGate := errors.New("接続が替わった")
	calls := 0
	wrote, err := h.w.SetMediaInputURLByOldMatch("cam1", paths, 8554, cred, gateNewURL, func(string) error {
		calls++
		switchAux(t, h) // 読み取りは済んだ。ここで接続が替わる
		return errGate
	})
	if !errors.Is(err, ErrAuxNotSent) || !errors.Is(err, errGate) {
		t.Fatalf("err = %v, want 送る前の失敗（ErrAuxNotSent）で原因を含む", err)
	}
	if len(wrote) != 0 || calls != 1 {
		t.Fatalf("wrote=%v before の呼び=%d, want 0 件で1回だけ", wrote, calls)
	}
	if got := writtenUUIDs(h); len(got) != 0 {
		t.Fatalf("中止したのに書き込みが届いた: %v", got)
	}
}

// 最初の書き込みのあとに接続が替わり、2回目の before が中止すると、2件目は送らない。1件目は written に残る。
func TestOGQ15OldMatchAbortAfterFirstWriteStops(t *testing.T) {
	h, paths, cred := oldMatchRig(t)
	errGate := errors.New("接続が替わった")
	calls := 0
	wrote, err := h.w.SetMediaInputURLByOldMatch("cam1", paths, 8554, cred, gateNewURL, func(string) error {
		calls++
		if calls == 1 {
			return nil
		}
		switchAux(t, h)
		return errGate
	})
	if !errors.Is(err, ErrAuxNotSent) || !errors.Is(err, errGate) {
		t.Fatalf("err = %v", err)
	}
	if len(wrote) != 1 || calls != 2 {
		t.Fatalf("wrote=%v before の呼び=%d, want 1件目だけ書いて2回目で止まる", wrote, calls)
	}
	if got := writtenUUIDs(h); len(got) != 1 || got[0] != wrote[0] {
		t.Fatalf("書き込み = %v, want 1件目の1件だけ（%v）", got, wrote)
	}
}

// 所有の確認つきの書き込みも、設定を読んだあと・書き込みの前に中止できる（送らず、owned は true のまま）。
func TestOGQ15IfOwnedAbortBeforeWriteSendsNothing(t *testing.T) {
	h, paths, cred := oldMatchRig(t)
	errGate := errors.New("接続が替わった")
	calls := 0
	owned, done, err := h.w.SetMediaInputURLIfOwned("cam1", "own1", nil, paths, 8554, cred, gateNewURL, func() error {
		calls++
		switchAux(t, h)
		return errGate
	})
	if !errors.Is(err, ErrAuxNotSent) || !errors.Is(err, errGate) {
		t.Fatalf("err = %v", err)
	}
	if !owned || done || calls != 1 {
		t.Fatalf("owned=%v done=%v before の呼び=%d", owned, done, calls)
	}
	if got := writtenUUIDs(h); len(got) != 0 {
		t.Fatalf("中止したのに書き込みが届いた: %v", got)
	}
}

// SI-6 OG-Q15 AuxBeforeSend: 補助の接続の層は、送る前の失敗で OBS へ何も送らず、見張りの取り消しのあとに
// 新しい読み取り・入れ直しを始めない。本物の補助の接続（Aux）と偽の OBS の相手（auxServer）で、
// 受信した要求（auxServer.requests）を見る。

func reqTypes(s *auxServer) []string {
	var out []string
	for _, r := range s.requests() {
		out = append(out, r.Type)
	}
	return out
}

// 補助の接続が開いていない（本来の接続が切れている）間は、どの書き込み・読み取りも OBS へ送らず、
// 送る前の失敗（ErrAuxNotSent。ErrAuxUnavailable でもある）で返る。
func TestOGQ15UnavailableSendsNothing(t *testing.T) {
	s := newAuxServer(t)
	a := newTestAux(t, s.config(t), 2*time.Second)
	// SetMainConnected していない
	_, err := a.SetInputSettings("u1", map[string]any{"input": "rtsp://x"}, true)
	if !errors.Is(err, ErrAuxNotSent) || !errors.Is(err, ErrAuxUnavailable) {
		t.Fatalf("SetInputSettings = %v, want ErrAuxNotSent かつ ErrAuxUnavailable", err)
	}
	if _, err := a.GetMediaInputStatus("u1"); !errors.Is(err, ErrAuxUnavailable) {
		t.Fatalf("GetMediaInputStatus = %v", err)
	}
	if _, err := a.GetInputSettings("u1"); !errors.Is(err, ErrAuxUnavailable) {
		t.Fatalf("GetInputSettings = %v", err)
	}
	if got := reqTypes(s); len(got) != 0 {
		t.Fatalf("送る前の失敗なのに OBS へ要求が届いた: %v", got)
	}
	// 本来の接続が切れたあとも同じ
	a.SetMainConnected(true)
	a.SetMainConnected(false)
	if _, err := a.SetInputSettings("u1", nil, true); !errors.Is(err, ErrAuxNotSent) {
		t.Fatalf("切断後の SetInputSettings = %v", err)
	}
	if got := reqTypes(s); len(got) != 0 {
		t.Fatalf("切断後に要求が届いた: %v", got)
	}
}

// newWatchRig は、本物の Aux を使う MediaWatch（時計は偽物）。入力 u1 は PLAYING のまま位置が 0 の止まったソース。
func newWatchRig(t *testing.T, onStatus func()) (*MediaWatch, *auxServer, *fakeClock) {
	t.Helper()
	s := newAuxServer(t)
	s.setHandler(func(r auxReq) auxReply {
		switch r.Type {
		case "GetMediaInputStatus":
			if onStatus != nil {
				onStatus()
			}
			return auxReply{Data: `{"mediaState":"OBS_MEDIA_STATE_PLAYING","mediaCursor":0}`}
		case "GetInputSettings":
			return auxReply{Data: `{"inputSettings":{"input":"rtsp://127.0.0.1:8554/cam1"},"inputKind":"ffmpeg_source"}`}
		}
		return auxReply{}
	})
	a := newTestAux(t, s.config(t), 2*time.Second)
	a.SetMainConnected(true)
	clk := newFakeClock()
	mw := NewMediaWatch(a.MediaAux(), slog.New(slog.DiscardHandler), clk)
	t.Cleanup(mw.Close)
	return mw, s, clk
}

// 見張りの取り消しが先なら、最初の待ちを過ぎても（再検査の待ちまで進めても）読み取りも入れ直しも送らない。
func TestOGQ15CancelBeforeFirstReadSendsNothing(t *testing.T) {
	mw, s, clk := newWatchRig(t, nil)
	mw.Watch("cam1", src1)
	waitFor(t, "最初の待ち", func() bool { return clk.pending() == 1 })
	mw.CancelAll()
	clk.Advance(mediaWatchFirstWait + mediaWatchRecheck + time.Hour)
	mw.Close() // goroutine が終わってから数える
	if got := reqTypes(s); len(got) != 0 {
		t.Fatalf("取り消したあとに OBS へ要求が届いた: %v", got)
	}
}

// 取り消しより前に引き渡した1要求（読み取り）は止めない。ただし、そのあとの次の読み取りと入れ直しは始めない。
func TestOGQ15CancelAfterHandoffAllowsOnlyThatRequest(t *testing.T) {
	var once sync.Once
	entered, release := make(chan struct{}), make(chan struct{})
	mw, s, clk := newWatchRig(t, func() {
		once.Do(func() { close(entered); <-release })
	})
	mw.Watch("cam1", src1)
	waitFor(t, "最初の待ち", func() bool { return clk.pending() == 1 })
	clk.Advance(mediaWatchFirstWait) // 最初の読み取りが引き渡される
	<-entered
	mw.CancelAll() // 引き渡し済みの読み取りの応答待ちの間に閉じる
	close(release)
	clk.Advance(mediaWatchReadGap + mediaWatchRecheck + time.Hour)
	mw.Close()
	got := reqTypes(s)
	if len(got) != 1 || got[0] != "GetMediaInputStatus" {
		t.Fatalf("引き渡し済みの1要求だけのはず: %v", got)
	}
}
