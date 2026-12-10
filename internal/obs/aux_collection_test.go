package obs

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/andreykaipov/goobs"

	"github.com/teru358/irl-live-keeper/internal/switcher"
)

// scriptClock は、要求の期限の待ち（After）の n 回目に、決めた channel を返す時計。
// nil の channel は期限が来ない。timers にない回も nil。呼ばれた回の番号は called に流す。
type scriptClock struct {
	mu     sync.Mutex
	n      int
	timers []<-chan time.Time
	called chan int
}

func newScriptClock(timers ...<-chan time.Time) *scriptClock {
	return &scriptClock{timers: timers, called: make(chan int, 16)}
}

func (c *scriptClock) Now() time.Time { return time.Now() }

func (c *scriptClock) After(time.Duration) <-chan time.Time {
	c.mu.Lock()
	c.n++
	n := c.n
	var ch <-chan time.Time
	if n-1 < len(c.timers) {
		ch = c.timers[n-1]
	}
	c.mu.Unlock()
	c.called <- n
	return ch
}

// waitCall は After の n 回目が呼ばれる（要求が期限の待ちを置く）のを待つ。
func (c *scriptClock) waitCall(t *testing.T, n int) {
	t.Helper()
	for {
		select {
		case got := <-c.called:
			if got == n {
				return
			}
		case <-time.After(3 * time.Second):
			t.Fatalf("要求 %d 本目が期限の待ちを置かない", n)
		}
	}
}

// stuckAux は、GetSceneList に応えない偽の OBS につないだ Aux（先の要求が gate を持ったままになる）。
// 期限は clk が決める。goobs の応答待ちは 2 秒で、それまで先の要求は goobs の中で止まる。
func stuckAux(t *testing.T, clk auxClock) (*auxServer, *fakeOBS, *Aux) {
	t.Helper()
	s, f := collFixture(t)
	f.setHook(func(r auxReq) (auxReply, bool) {
		if r.Type == "GetSceneList" {
			return auxReply{Skip: true}, true
		}
		return auxReply{}, false
	})
	a := newTestAux(t, s.config(t), 2*time.Second)
	a.clock = clk
	a.respTimeout = 2 * time.Second
	a.SetMainConnected(true)
	waitFor(t, "開く", func() bool { return s.accepted() == 1 })
	return s, f, a
}

// ---- 送る前の印（ErrAuxNotSent）。4つの所を、それぞれ独立に確かめる ----

// 1. 接続を開く待ちの期限切れは、送る前。ErrAuxTimeout も真のまま。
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

// 2. 送る前の待ち（gate）の期限切れは、送る前。接続は生きたまま、後の要求の期限だけが来る
// （先の要求の期限で接続が捨てられて、dead の道に入ることはない）。
func TestAuxNotSentWhenDeadlineWhileWaitingForGate(t *testing.T) {
	fire := make(chan time.Time)
	clk := newScriptClock(nil, fire) // 1 本目は期限なし、2 本目だけ fire で期限が来る
	s, _, a := stuckAux(t, clk)

	r1 := make(chan error, 1)
	go func() { _, err := a.GetSceneList(); r1 <- err }()
	clk.waitCall(t, 1)
	waitFor(t, "1本目が相手に届く", func() bool { return len(s.requests()) == 1 })
	r2 := make(chan error, 1)
	go func() { _, err := a.GetSceneList(); r2 <- err }()
	clk.waitCall(t, 2)
	close(fire)
	e2 := <-r2
	if !errors.Is(e2, ErrAuxTimeout) || !errors.Is(e2, ErrAuxNotSent) {
		t.Errorf("ErrAuxTimeout と ErrAuxNotSent の両方のはずが %v", e2)
	}
	if errors.Is(e2, ErrAuxUncertain) {
		t.Errorf("接続は生きているので、捨てられた道（ErrAuxUncertain）ではないはずが %v", e2)
	}
	a.mu.Lock()
	c := a.cur
	a.mu.Unlock()
	if c == nil {
		t.Fatal("2本目の期限切れで接続が捨てられた")
	}
	select {
	case <-c.dead:
		t.Fatal("2本目の期限切れで接続が捨てられた")
	default:
	}
	if n := len(s.requests()); n != 1 {
		t.Errorf("2本目は相手に届かないはずが %d 本", n)
	}
	a.SetMainConnected(false)
	if e1 := <-r1; !errors.Is(e1, ErrAuxUncertain) || errors.Is(e1, ErrAuxNotSent) {
		t.Errorf("goobs に渡したあとに捨てられた1本目は ErrAuxUncertain だけのはずが %v", e1)
	}
}

// 3. 送る前の待ちの間に接続が捨てられたら、ErrAuxUncertain と ErrAuxNotSent の両方。
// 先の要求は goobs の応答待ち（2 秒）まで gate を持つので、その間は dead の道だけが開いている。
func TestAuxNotSentWhenDroppedWhileWaitingForGate(t *testing.T) {
	clk := newScriptClock() // どの要求にも期限なし
	s, _, a := stuckAux(t, clk)

	r1, r2 := make(chan error, 1), make(chan error, 1)
	go func() { _, err := a.GetSceneList(); r1 <- err }()
	clk.waitCall(t, 1)
	waitFor(t, "1本目が相手に届く", func() bool { return len(s.requests()) == 1 })
	go func() { _, err := a.GetSceneList(); r2 <- err }()
	clk.waitCall(t, 2)
	a.SetMainConnected(false) // 本来の接続が切れ、補助の接続を捨てる
	e1, e2 := <-r1, <-r2
	if !errors.Is(e2, ErrAuxUncertain) || !errors.Is(e2, ErrAuxNotSent) {
		t.Errorf("ErrAuxUncertain と ErrAuxNotSent の両方のはずが %v", e2)
	}
	if !errors.Is(e1, ErrAuxUncertain) || errors.Is(e1, ErrAuxNotSent) {
		t.Errorf("goobs に渡したあとに捨てられた1本目は ErrAuxUncertain だけのはずが %v", e1)
	}
	if n := len(s.requests()); n != 1 {
		t.Errorf("2本目は相手に届かないはずが %d 本", n)
	}
}

// 4. gate を取った直後の確かめで、捨てられていたとき（goobs には入れない）。
// afterGate で、gate を取った直後に接続を捨てる。
func TestAuxNotSentWhenDroppedRightAfterGate(t *testing.T) {
	s, _ := collFixture(t)
	a := newTestAux(t, s.config(t), 2*time.Second)
	a.afterGate = func(c *auxConn) { a.drop(c, ErrAuxUnavailable) }
	a.SetMainConnected(true)
	_, err := a.GetSceneList()
	if !errors.Is(err, ErrAuxUncertain) || !errors.Is(err, ErrAuxNotSent) || !errors.Is(err, ErrAuxUnavailable) {
		t.Fatalf("ErrAuxUncertain・ErrAuxNotSent・ErrAuxUnavailable のはずが %v", err)
	}
	if n := len(s.requests()); n != 0 {
		t.Fatalf("相手に届いた: %d 本", n)
	}
}

// goobs に渡したあとの期限切れには、ErrAuxNotSent を付けない。
func TestAuxNotSentAbsentOnTimeoutAfterHandOff(t *testing.T) {
	s, _ := collFixture(t)
	s.setHandler(func(auxReq) auxReply { return auxReply{Skip: true} })
	a := newTestAux(t, s.config(t), 300*time.Millisecond)
	a.SetMainConnected(true)
	_, err := a.GetSceneList()
	if !errors.Is(err, ErrAuxTimeout) || errors.Is(err, ErrAuxNotSent) {
		t.Fatalf("ErrAuxTimeout だけのはずが %v", err)
	}
}

// goobs に渡したあとに捨てられたときも、ErrAuxNotSent を付けない。
func TestAuxNotSentAbsentOnDropAfterHandOff(t *testing.T) {
	s, _, a := stuckAux(t, newScriptClock())
	r := make(chan error, 1)
	go func() { _, err := a.GetSceneList(); r <- err }()
	waitFor(t, "要求が相手に届く", func() bool { return len(s.requests()) == 1 })
	a.SetMainConnected(false)
	if err := <-r; !errors.Is(err, ErrAuxUncertain) || errors.Is(err, ErrAuxNotSent) {
		t.Fatalf("ErrAuxUncertain だけのはずが %v", err)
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

// 応答を書く前に補助の接続が落ちても（切替が始まると本体が落とす）、受け付け。
// ここは hook で応答を横取りして、落ちる場面だけを作る（Changing が先の順の試験は、下の
// TestSwitchCollectionThroughMainConnection）。
func TestAuxSwitchCollectionAcceptedWhenAuxDropsBeforeReply(t *testing.T) {
	s, f := collFixture(t)
	a := newTestAux(t, s.config(t), time.Second)
	f.setHook(func(r auxReq) (auxReply, bool) {
		if r.Type == "SetCurrentSceneCollection" {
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

// 本物の順序: 本体の接続も動かし、setCollection を通って Changing が出る。補助の接続は、
// 本体が Changing を読んで（beginSwitch）落とす。応答が先でも、Changing が先でも、受け付け。
// 切替のあとの OBSConnected の地図が、新しいコレクションになる。
func TestSwitchCollectionThroughMainConnection(t *testing.T) {
	for _, tc := range []struct {
		name          string
		changingFirst bool
	}{
		{"応答が先", false},
		{"Changing が先", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, f := collFixture(t)
			f.update(func(f *fakeOBS) { f.changingFirst = tc.changingFirst })
			h := startWSHarness(t, s, f, nil)
			h.awaitConnected(1)
			res, err := h.w.Aux().SwitchCollection("練習")
			if res != CollectionSwitchAccepted || err != nil {
				t.Fatalf("受け付けのはずが %v / %v", res, err)
			}
			evs := h.await("切替のあとの OBSConnected", func(evs []switcher.Event) bool {
				return countOf[switcher.OBSConnected](evs) >= 2
			})
			c, _ := lastOf[switcher.OBSConnected](evs)
			if c.Map == nil || c.Map.Collection != "練習" {
				t.Fatalf("切替のあとの地図: %v", c.Map)
			}
			if got, want := f.switchOrder(), []string{"changing", "changed"}; !slices.Equal(got, want) {
				t.Fatalf("偽の OBS が流した順: %v（want %v）", got, want)
			}
			if n := f.count("SetCurrentSceneCollection"); n != 1 {
				t.Fatalf("要求が %d 本", n)
			}
		})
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
func TestAuxSwitchCollectionNotSentWhenDroppedWhileWaitingForGate(t *testing.T) {
	clk := newScriptClock()
	s, f, a := stuckAux(t, clk)
	go func() { _, _ = a.GetSceneList() }()
	clk.waitCall(t, 1)
	waitFor(t, "先の要求が相手に届く", func() bool { return len(s.requests()) == 1 })
	type out struct {
		res CollectionSwitchResult
		err error
	}
	ch := make(chan out, 1)
	go func() { r, err := a.SwitchCollection("練習"); ch <- out{r, err} }()
	clk.waitCall(t, 2)
	a.SetMainConnected(false)
	o := <-ch
	if o.res != CollectionSwitchNotSent || !errors.Is(o.err, ErrAuxNotSent) {
		t.Fatalf("送れていないのはずが %v / %v", o.res, o.err)
	}
	if n := f.count("SetCurrentSceneCollection"); n != 0 {
		t.Fatalf("相手に届いた: %d", n)
	}
}

// gate を取った直後の確かめで捨てられていたときも、送れていない。断る。
func TestAuxSwitchCollectionNotSentWhenDroppedRightAfterGate(t *testing.T) {
	s, f := collFixture(t)
	a := newTestAux(t, s.config(t), 2*time.Second)
	a.afterGate = func(c *auxConn) { a.drop(c, ErrAuxUnavailable) }
	res, err := switchOn(a, "練習")
	if res != CollectionSwitchNotSent || !errors.Is(err, ErrAuxNotSent) {
		t.Fatalf("送れていないのはずが %v / %v", res, err)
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

// SI-7: 管理ページが使う WS の窓口（core の collectionAccess）が、補助の接続の一覧と切替に届く。
func TestWSCollectionListAndSwitchReachAux(t *testing.T) {
	s, f := collFixture(t)
	h := startWSHarness(t, s, f, nil)
	h.awaitConnected(1)
	list, err := h.w.CollectionList()
	if err != nil || len(list.Names) == 0 || list.Current == "" {
		t.Fatalf("%+v %v", list, err)
	}
	res, err := h.w.SwitchCollection("練習")
	if res != CollectionSwitchAccepted || err != nil {
		t.Fatalf("%v %v", res, err)
	}
	// 切替のあとのつなぎ直しが終わるまで待つ（途中で止めると goobs の終了が競る）。
	h.await("切替のあとの OBSConnected", func(evs []switcher.Event) bool {
		return countOf[switcher.OBSConnected](evs) >= 2
	})
}
