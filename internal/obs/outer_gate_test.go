package obs

import (
	"errors"
	"log/slog"
	"sync"
	"testing"
	"time"
)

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
