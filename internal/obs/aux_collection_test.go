package obs

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/andreykaipov/goobs"

	"github.com/teru358/irl-live-keeper/internal/switcher"
)

// ---- 送る前の印（ErrAuxNotSent） ----

// 接続を開く待ちの期限切れは、送る前。ErrAuxTimeout も真のまま。
func TestAuxNotSentWhenDeadlineWhileOpening(t *testing.T) {
	s := newAuxServer(t)
	clk := newFakeClock()
	a := newTestAux(t, s.config(t), 2*time.Second)
	a.clock = clk
	release := make(chan struct{})
	started := make(chan struct{}, 1)
	a.dialFn = func(ctx context.Context) (*goobs.Client, *connRecorder, error) {
		started <- struct{}{}
		select {
		case <-release:
		case <-ctx.Done():
		}
		return nil, nil, errors.New("開けない")
	}
	a.SetMainConnected(true)
	<-started
	errc := make(chan error, 1)
	go func() { _, err := a.GetSceneList(); errc <- err }()
	waitFor(t, "要求の期限の待ちが置かれる", func() bool { return clk.pending() == 1 })
	clk.Advance(2 * time.Second)
	select {
	case err := <-errc:
		if !errors.Is(err, ErrAuxNotSent) || !errors.Is(err, ErrAuxTimeout) {
			t.Fatalf("ErrAuxNotSent と ErrAuxTimeout の両方のはずが %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("期限が来ても戻らない")
	}
	close(release)
}

// 送る前の待ち（gate）の期限切れは送る前。goobs に渡したあとの期限切れには付かない。
func TestAuxNotSentOnlyBeforeHandOff(t *testing.T) {
	s := newAuxServer(t)
	s.setHandler(func(auxReq) auxReply { return auxReply{Skip: true} })
	a := newTestAux(t, s.config(t), 300*time.Millisecond)
	a.respTimeout = 1500 * time.Millisecond
	a.SetMainConnected(true)
	waitFor(t, "開く", func() bool { return s.accepted() == 1 })

	r1, r2 := make(chan error, 1), make(chan error, 1)
	go func() { _, err := a.GetSceneList(); r1 <- err }()
	waitFor(t, "1本目が相手に届く", func() bool { return len(s.requests()) == 1 })
	go func() { _, err := a.GetSceneList(); r2 <- err }()
	e1, e2 := <-r1, <-r2
	if !errors.Is(e1, ErrAuxTimeout) || errors.Is(e1, ErrAuxNotSent) {
		t.Errorf("goobs に渡したあとの期限切れは ErrAuxTimeout だけのはずが %v", e1)
	}
	if !errors.Is(e2, ErrAuxTimeout) || !errors.Is(e2, ErrAuxNotSent) {
		t.Errorf("送る前の待ちの期限切れは ErrAuxTimeout と ErrAuxNotSent の両方のはずが %v", e2)
	}
}

// 送る前の待ちの間に接続が捨てられたら、ErrAuxUncertain と ErrAuxNotSent の両方。
// 送ったあとの1本目は ErrAuxNotSent を持たない。
func TestAuxNotSentWhenDroppedWhileWaitingForGate(t *testing.T) {
	s := newAuxServer(t)
	s.setHandler(func(auxReq) auxReply { return auxReply{Skip: true} })
	a := newTestAux(t, s.config(t), time.Second)
	a.respTimeout = time.Second
	a.SetMainConnected(true)
	waitFor(t, "開く", func() bool { return s.accepted() == 1 })

	r1, r2 := make(chan error, 1), make(chan error, 1)
	go func() { _, err := a.GetSceneList(); r1 <- err }()
	waitFor(t, "1本目が相手に届く", func() bool { return len(s.requests()) == 1 })
	go func() { _, err := a.GetSceneList(); r2 <- err }()
	time.Sleep(50 * time.Millisecond)
	a.SetMainConnected(false) // 本来の接続が切れ、補助の接続を捨てる
	e1, e2 := <-r1, <-r2
	if !errors.Is(e1, ErrAuxUncertain) || errors.Is(e1, ErrAuxNotSent) {
		t.Errorf("送ったあとに捨てられたら ErrAuxUncertain だけのはずが %v", e1)
	}
	if !errors.Is(e2, ErrAuxUncertain) || !errors.Is(e2, ErrAuxNotSent) {
		t.Errorf("送る前の待ちで捨てられたら ErrAuxUncertain と ErrAuxNotSent の両方のはずが %v", e2)
	}
	if n := len(s.requests()); n != 1 {
		t.Errorf("2本目は相手に届かないはずが %d 本", n)
	}
}

// ---- コレクションの読み取り ----

func TestAuxCollectionList(t *testing.T) {
	s, _ := collFixture(t)
	a := newTestAux(t, s.config(t), 2*time.Second)
	a.SetMainConnected(true)
	got, err := a.CollectionList()
	if err != nil {
		t.Fatal(err)
	}
	if got.Current != "ライブ" {
		t.Errorf("今の名前: %q", got.Current)
	}
	if want := []string{"ライブ", "練習", "予備"}; !slices.Equal(got.Names, want) {
		t.Errorf("一覧: %v（want %v）", got.Names, want)
	}
}

func TestAuxCollectionListUnavailable(t *testing.T) {
	s, _ := collFixture(t)
	a := newTestAux(t, s.config(t), 2*time.Second)
	if _, err := a.CollectionList(); !errors.Is(err, ErrAuxUnavailable) {
		t.Fatalf("本来の接続がないとき ErrAuxUnavailable のはずが %v", err)
	}
}

// ---- 戻す ----

func switchOn(a *Aux, name string) (CollectionSwitchResult, error) {
	a.SetMainConnected(true)
	return a.SwitchCollection(name)
}

// 一覧の名前は受け付け。既定の順（応答のあとに Changing と Changed）。
func TestAuxSwitchCollectionAcceptedDefaultOrder(t *testing.T) {
	s, f := collFixture(t)
	a := newTestAux(t, s.config(t), 2*time.Second)
	res, err := switchOn(a, "練習")
	if res != CollectionSwitchAccepted || err != nil {
		t.Fatalf("受け付けのはずが %v / %v", res, err)
	}
	if n := f.count("SetCurrentSceneCollection"); n != 1 {
		t.Fatalf("要求が %d 本", n)
	}
	r := s.requestsOf("SetCurrentSceneCollection")
	if d := mustJSON(t, r[0].Data); d["sceneCollectionName"] != "練習" {
		t.Errorf("名前: %s", r[0].Data)
	}
}

// 応答の前に Changing が来る順で、補助の接続が応答の前に落ちても受け付け。
func TestAuxSwitchCollectionAcceptedWhenAuxDropsBeforeReply(t *testing.T) {
	s, f := collFixture(t)
	f.update(func(f *fakeOBS) { f.changingFirst = true })
	a := newTestAux(t, s.config(t), time.Second)
	f.setHook(func(r auxReq) (auxReply, bool) {
		if r.Type == "SetCurrentSceneCollection" {
			// 切替が始まると本体が補助の接続を落とす。応答を書く前に落ちる。
			a.SetMainConnected(false)
			return auxReply{Skip: true}, true
		}
		return auxReply{}, false
	})
	res, err := switchOn(a, "練習")
	if res != CollectionSwitchAccepted || err != nil {
		t.Fatalf("受け付けのはずが %v / %v", res, err)
	}
}

// 応答が期限までに来なくても、送ったあとなら受け付け。
func TestAuxSwitchCollectionAcceptedOnTimeoutAfterSend(t *testing.T) {
	s, f := collFixture(t)
	f.setHook(func(r auxReq) (auxReply, bool) {
		if r.Type == "SetCurrentSceneCollection" {
			return auxReply{Skip: true}, true
		}
		return auxReply{}, false
	})
	a := newTestAux(t, s.config(t), 300*time.Millisecond)
	res, err := switchOn(a, "練習")
	if res != CollectionSwitchAccepted || err != nil {
		t.Fatalf("受け付けのはずが %v / %v", res, err)
	}
}

// 一覧にない名前は、OBS の断り（600）。見分けられる。
func TestAuxSwitchCollectionUnknownName(t *testing.T) {
	s, _ := collFixture(t)
	a := newTestAux(t, s.config(t), 2*time.Second)
	res, err := switchOn(a, "なし")
	if res != CollectionSwitchNotFound {
		t.Fatalf("一覧にない名前のはずが %v / %v", res, err)
	}
	if !errors.Is(err, ErrAuxRejected) {
		t.Errorf("ErrAuxRejected も真のはずが %v", err)
	}
}

// OBS の断りが 600 以外なら、一覧にない名前とは見分ける。
func TestAuxSwitchCollectionOtherRejection(t *testing.T) {
	s, f := collFixture(t)
	f.setHook(func(r auxReq) (auxReply, bool) {
		if r.Type == "SetCurrentSceneCollection" {
			return auxReply{Code: 500}, true
		}
		return auxReply{}, false
	})
	a := newTestAux(t, s.config(t), 2*time.Second)
	res, err := switchOn(a, "練習")
	if res != CollectionSwitchRejected || !errors.Is(err, ErrAuxRejected) {
		t.Fatalf("OBS の断りのはずが %v / %v", res, err)
	}
}

// 本来の接続がなければ、送れていない。断る。
func TestAuxSwitchCollectionNotSentWhenUnavailable(t *testing.T) {
	s, f := collFixture(t)
	a := newTestAux(t, s.config(t), 2*time.Second)
	res, err := a.SwitchCollection("練習")
	if res != CollectionSwitchNotSent || !errors.Is(err, ErrAuxNotSent) {
		t.Fatalf("送れていないのはずが %v / %v", res, err)
	}
	if n := f.count("SetCurrentSceneCollection"); n != 0 {
		t.Fatalf("相手に届いた: %d", n)
	}
	if n := s.accepted(); n != 0 {
		t.Fatalf("接続が開いた: %d", n)
	}
}

// 接続を開く待ちで期限が来たら、送れていない。断る。
func TestAuxSwitchCollectionNotSentOnOpenTimeout(t *testing.T) {
	s := newAuxServer(t)
	clk := newFakeClock()
	a := newTestAux(t, s.config(t), 2*time.Second)
	a.clock = clk
	release := make(chan struct{})
	started := make(chan struct{}, 1)
	a.dialFn = func(ctx context.Context) (*goobs.Client, *connRecorder, error) {
		started <- struct{}{}
		select {
		case <-release:
		case <-ctx.Done():
		}
		return nil, nil, errors.New("開けない")
	}
	a.SetMainConnected(true)
	<-started
	type out struct {
		res CollectionSwitchResult
		err error
	}
	ch := make(chan out, 1)
	go func() { r, err := a.SwitchCollection("練習"); ch <- out{r, err} }()
	waitFor(t, "要求の期限の待ちが置かれる", func() bool { return clk.pending() == 1 })
	clk.Advance(2 * time.Second)
	o := <-ch
	if o.res != CollectionSwitchNotSent || !errors.Is(o.err, ErrAuxTimeout) {
		t.Fatalf("送れていないのはずが %v / %v", o.res, o.err)
	}
	close(release)
}

// 送る前の待ちの間に補助の接続が捨てられたら、送れていない。断る。
func TestAuxSwitchCollectionNotSentWhenDroppedBeforeSend(t *testing.T) {
	s, f := collFixture(t)
	f.setHook(func(r auxReq) (auxReply, bool) {
		if r.Type == "GetSceneList" {
			return auxReply{Skip: true}, true
		}
		return auxReply{}, false
	})
	a := newTestAux(t, s.config(t), time.Second)
	a.respTimeout = time.Second
	a.SetMainConnected(true)
	waitFor(t, "開く", func() bool { return s.accepted() == 1 })
	go func() { _, _ = a.GetSceneList() }()
	waitFor(t, "先の要求が相手に届く", func() bool { return len(s.requests()) == 1 })
	type out struct {
		res CollectionSwitchResult
		err error
	}
	ch := make(chan out, 1)
	go func() { r, err := a.SwitchCollection("練習"); ch <- out{r, err} }()
	time.Sleep(50 * time.Millisecond)
	a.SetMainConnected(false) // 本来の接続が切れ、補助の接続を捨てる
	o := <-ch
	if o.res != CollectionSwitchNotSent || !errors.Is(o.err, ErrAuxNotSent) {
		t.Fatalf("送れていないのはずが %v / %v", o.res, o.err)
	}
	if n := f.count("SetCurrentSceneCollection"); n != 0 {
		t.Fatalf("相手に届いた: %d", n)
	}
}

// ---- 古い OBS の印 ----

func TestOBSConnectedLegacyFlag(t *testing.T) {
	for v, want := range map[string]bool{"5.3.0": true, "5.3.3": true, "5.4.0": false, "5.5.0": false} {
		t.Run(v, func(t *testing.T) {
			s := newAuxServer(t)
			f := newFakeOBS()
			f.version = v
			s.setHandler(f.handle)
			h := startWSHarness(t, s, f, nil)
			c, _ := lastOf[switcher.OBSConnected](h.awaitConnected(1))
			if c.Legacy != want {
				t.Fatalf("版 %s の Legacy は %v のはずが %v", v, want, c.Legacy)
			}
			if c.CollectionGate != switcher.GateNone {
				t.Errorf("門の値は入れない: %v", c.CollectionGate)
			}
		})
	}
}
