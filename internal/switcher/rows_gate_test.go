package switcher

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/teru358/irl-live-keeper/internal/i18n"
	"github.com/teru358/irl-live-keeper/internal/scenemap"
)

// SI-4: 門の値と GateEpoch（表 docs/superpowers/plans/2026-12-10-switcher-table-gate.md v0.2 の §3〜§6）。
// GT-SQ-01〜21 は各々独立した試験で、名前に行の番号を入れる。
// 項目の fixture は hb（接続・配信中、A=camera は m と s、S=standby、対象 Collection=collectionX、記録 x:H あり）。
// 持ち主の fixture は seq（単独のカメラ cam1）。どちらも「A は監視、S は待機」の形。

// gt は門の試験用の hb。newGT は x:H の記録（地図は false、s は OK）を持つ。
type gt struct{ *hb }

func newGT(t *testing.T, opts ...hbOpt) *gt {
	t.Helper()
	g := &gt{newHB(t, opts...)}
	g.seedH(kx)
	return g
}

func (g *gt) mapNow() *scenemap.Map { return cloneTestMap(g.m.st.Map) }

// gate は今の地図のまま、門の値だけ渡す（SceneMapChanged）。
func (g *gt) gate(ms int, v CollectionGate) []Batch {
	g.t.Helper()
	return g.ev(SceneMapChanged{At: at(ms), Map: g.mapNow(), CollectionGate: v})
}

// cfgGate は今の設定のまま、門の値だけ渡す（ScenesConfigured）。
func (g *gt) cfgGate(ms int, v CollectionGate) []Batch {
	g.t.Helper()
	c := g.cfg
	c.At = at(ms)
	c.CollectionGate = v
	return g.ev(c)
}

func (g *gt) wantGate(closed bool, epoch int) {
	g.t.Helper()
	want := GateOpen
	if closed {
		want = GateClosed
	}
	if g.m.st.CollectionGate != want || g.m.st.GateEpoch != epoch {
		g.t.Fatalf("門: got %v / GateEpoch %d, want %v / %d", g.m.st.CollectionGate, g.m.st.GateEpoch, want, epoch)
	}
}

func (g *gt) cmdAt(ms int, k CommandKind) ([]Batch, error) {
	return g.evErr(Command{At: at(ms), Kind: k})
}

// hasPurpose は列にその Purpose のバッチがあるか。
func hasPurpose(bs []Batch, p Purpose) bool {
	for _, b := range bs {
		if b.Purpose == p {
			return true
		}
	}
	return false
}

func wantProceed(t *testing.T, r ApproveResult) {
	t.Helper()
	if _, ok := r.(Proceed); !ok {
		t.Fatalf("Approve = %#v, want Proceed", r)
	}
}

func wantReject(t *testing.T, r ApproveResult) {
	t.Helper()
	if _, ok := r.(Reject); !ok {
		t.Fatalf("Approve = %#v, want Reject", r)
	}
}

func (g *gt) wantUnchanged(before state) {
	g.t.Helper()
	if d := diffState(g.m.st, before); d != "" {
		g.t.Fatalf("状態が変わった:%s", d)
	}
}

// ---- GT-SQ-01 閉中の全内部経路 ----

func TestGT_SQ01_ClosedInternalPaths(t *testing.T) {
	type tc struct {
		name   string
		before func(g *gt) // 開いている間にする準備
		run    func(t *testing.T, g *gt)
	}
	cases := []tc{
		{name: "CamerasChanged", run: func(t *testing.T, g *gt) {
			g.out(g.cams(1000, LOW, OK), "")
			if g.m.st.CameraStates[camMain] != LOW {
				t.Fatalf("回線の状態は更新する: %v", g.m.st.CameraStates)
			}
		}},
		{name: "Tick", run: func(t *testing.T, g *gt) {
			for ms := 1000; ms <= 9000; ms += 2000 {
				g.out(g.tick(ms), "")
			}
		}},
		{name: "SceneMapChanged/closed", run: func(t *testing.T, g *gt) {
			m := editMap(g.mapNow(), func(m *scenemap.Map) { setItem(m, deskScene, 1, false) })
			g.out(g.ev(SceneMapChanged{At: at(1000), Map: m, CollectionGate: GateClosed}), "")
			g.wantMap(ky, false)
		}},
		{name: "SceneMapChanged/none", run: func(t *testing.T, g *gt) {
			m := editMap(g.mapNow(), func(m *scenemap.Map) { setItem(m, deskScene, 1, false) })
			g.out(g.ev(SceneMapChanged{At: at(1000), Map: m}), "")
			g.wantMap(ky, false)
		}},
		{name: "StudioModeChanged", run: func(t *testing.T, g *gt) {
			g.out(g.ev(StudioModeChanged{At: at(1000), Enabled: true}), "")
			if !g.m.st.StudioMode {
				t.Fatal("Studio Mode は更新する")
			}
		}},
		{name: "BatchDone", before: func(g *gt) {
			g.out(g.tick(900), "Sc(s)[x]")
		}, run: func(t *testing.T, g *gt) {
			g.out(g.bdone(1000, g.lastBatch.BatchID, BatchRejected, nil), "")
			if len(g.m.st.Pending) != 0 {
				t.Fatalf("Pending は BatchDone で解消する: %v", g.m.st.Pending)
			}
		}},
		{name: "StreamStateChanged/false", before: func(g *gt) {
			g.m.st.UserShown[camSub] = true
		}, run: func(t *testing.T, g *gt) {
			se := g.m.st.StreamEpoch
			g.out(g.ev(StreamStateChanged{At: at(1000), Streaming: false}), "")
			if g.m.st.StreamEpoch != se+1 || len(g.m.st.UserShown) != 0 || g.m.st.Streaming {
				t.Fatalf("配信停止の取り込み: StreamEpoch %d (前 %d) UserShown %v", g.m.st.StreamEpoch, se, g.m.st.UserShown)
			}
		}},
		{name: "ScenesConfigured/同値closed", run: func(t *testing.T, g *gt) {
			g.out(g.cfgGate(1000, GateClosed), "")
		}},
		{name: "ScenesConfigured/同値none", run: func(t *testing.T, g *gt) {
			g.out(g.cfgGate(1000, GateNone), "")
		}},
		{name: "ScenesConfigured/auto無効closed", run: func(t *testing.T, g *gt) {
			c := g.cfg
			c.At, c.AutoEnabled, c.CollectionGate = at(1000), false, GateClosed
			ce := g.m.st.ConfigEpoch
			g.out(g.ev(c), "")
			if g.m.st.AutoEnabled || g.m.st.ConfigEpoch != ce+1 {
				t.Fatal("設定は取り込む")
			}
		}},
		{name: "ScenesConfigured/auto無効none", run: func(t *testing.T, g *gt) {
			c := g.cfg
			c.At, c.AutoEnabled = at(1000), false
			g.out(g.ev(c), "")
			if g.m.st.AutoEnabled {
				t.Fatal("設定は取り込む")
			}
		}},
		{name: "ScenesConfigured/カメラ削除", run: func(t *testing.T, g *gt) {
			c := g.cfg
			c.At, c.Cameras = at(1000), c.Cameras[:1]
			g.out(g.ev(c), "")
			if len(g.m.st.Cameras) != 1 {
				t.Fatal("設定は取り込む")
			}
		}},
		{name: "ItemEnabledChanged", run: func(t *testing.T, g *gt) {
			g.out(g.itemEv(1000, ky, false), "")
			g.wantMap(ky, false)
		}},
		{name: "HumanSceneSelected/Cancel", run: func(t *testing.T, g *gt) {
			before := cloneState(g.m.st)
			g.out(g.ev(HumanSceneSelected{ID: 1, Cancel: true, At: at(1000)}), "")
			g.wantUnchanged(before)
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			g := newGT(t)
			if c.before != nil {
				c.before(g)
			}
			g.out(g.gate(500, GateClosed), "")
			// A が不良の監視対象。開いていれば AutoFail が出る状態。
			g.out(g.cams(600, LOW, OK), "")
			g.wantGate(true, 1)
			c.run(t, g)
			g.wantGate(true, 1) // 閉じた1回分だけ
			g.wantEntries("x:H")
			g.wantMap(kx, false) // 戻しなし
		})
	}
}

// ---- GT-SQ-02 閉中の人の経路 ----

func TestGT_SQ02_ClosedHumanPaths(t *testing.T) {
	closedFixture := func(t *testing.T) *gt {
		g := newGT(t)
		g.out(g.gate(500, GateClosed), "")
		g.out(g.cams(600, LOW, OK), "")
		return g
	}
	t.Run("対照: 開いていれば ON と ShowAll は通る", func(t *testing.T) {
		g := newGT(t)
		bs, err := g.cmdAt(1000, CmdStandbyOn)
		if err != nil || len(bs) != 1 || bs[0].Purpose != PurposeStandbyOn {
			t.Fatalf("ON: %v %v", bs, err)
		}
		g2 := newGT(t)
		bs, err = g2.cmdAt(1000, CmdShowAllCameras)
		if err != nil || len(bs) != 1 || bs[0].Purpose != PurposeRestoreAll {
			t.Fatalf("ShowAll: %v %v", bs, err)
		}
	})
	for _, k := range []CommandKind{CmdStandbyOn, CmdStandbyOff, CmdShowAllCameras} {
		t.Run("Command/"+k.String(), func(t *testing.T) {
			g := closedFixture(t)
			before := cloneState(g.m.st)
			bs, err := g.cmdAt(1000, k)
			if len(bs) != 0 {
				t.Fatalf("バッチなし: %v", bs)
			}
			g.wantReason(err, ReasonCollectionLocked)
			g.wantUnchanged(before)
			var e ErrInvalidState
			if !errors.As(err, &e) {
				t.Fatal("ErrInvalidState")
			}
			ja, en := i18n.Render(i18n.JA, e.Message()), i18n.Render(i18n.EN, e.Message())
			if !strings.Contains(ja, "シーンコレクションが設定と違うため") || !strings.Contains(en, "scene collection does not match") {
				t.Fatalf("Message(): ja=%q en=%q", ja, en)
			}
			if strings.Contains(en, e.Reason) || strings.Contains(ja, e.Reason) {
				t.Fatalf("内部の理由の文を直接出さない: ja=%q en=%q", ja, en)
			}
		})
	}
	t.Run("配信の開始・停止は門を見ない", func(t *testing.T) {
		g := closedFixture(t)
		bs, err := g.cmdAt(1000, CmdStreamStop)
		if err != nil || len(bs) != 1 || bs[0].Purpose != PurposeStopStream {
			t.Fatalf("StreamStop: %v %v", bs, err)
		}
	})
	t.Run("未接続かつ closed は ErrNotConnected", func(t *testing.T) {
		g := closedFixture(t)
		g.ev(OBSDisconnected{At: at(700)})
		for _, k := range []CommandKind{CmdStandbyOn, CmdStandbyOff, CmdShowAllCameras} {
			before := cloneState(g.m.st)
			_, err := g.cmdAt(800, k)
			if !hbErrIs(err, ErrNotConnected{}) {
				t.Fatalf("%v: got %v, want ErrNotConnected", k, err)
			}
			g.wantUnchanged(before)
		}
	})
	t.Run("Stopping が先なら ReasonStopping", func(t *testing.T) {
		g := closedFixture(t)
		g.out(g.ev(Stopping{At: at(700)}), "")
		for _, k := range []CommandKind{CmdStandbyOn, CmdStandbyOff, CmdShowAllCameras} {
			_, err := g.cmdAt(800, k)
			g.wantReason(err, ReasonStopping)
		}
	})
	for _, h := range []struct {
		name string
		ev   HumanSceneSelected
	}{
		{"同一UUID", HumanSceneSelected{ID: 1, SceneUUID: camera}},
		{"別UUID", HumanSceneSelected{ID: 2, SceneUUID: camera2}},
		{"Cancel", HumanSceneSelected{ID: 3, Cancel: true}},
	} {
		t.Run("HumanSceneSelected/"+h.name, func(t *testing.T) {
			g := closedFixture(t)
			g.m.st.LateRelease = true // 触られたら分かる印
			g.m.st.UserShown[camSub] = true
			before := cloneState(g.m.st)
			e := h.ev
			e.At, e.Deadline = at(1000), at(60000)
			g.out(g.ev(e), "")
			g.wantUnchanged(before) // SceneEpoch・AdminSceneEpoch・HumanIntents・owner を含む
		})
	}
}

// ---- GT-SQ-03 閉中の終了 ----

func TestGT_SQ03_ClosedStopping(t *testing.T) {
	g := newGT(t)
	entries := cloneEntries(g.m.st.Hidden)
	g.out(g.gate(500, GateClosed), "")
	g.out(g.ev(Stopping{At: at(1000)}), "")
	if !g.m.st.StoppingReceived || g.m.st.RestoreIssued {
		t.Fatalf("StoppingReceived=%v RestoreIssued=%v", g.m.st.StoppingReceived, g.m.st.RestoreIssued)
	}
	g.wantEntries("x:H")
	g.wantMap(kx, false)
	g.wantPendingNone()
	// 次の起動: 記録を渡し、一致の OBSConnected で通常の判断をする。
	h2 := newHB(t, hbNoConn())
	setItem(h2.mp, camera, 2, false)
	h2.ev(HiddenRestored{At: at(1), Entries: entries})
	bs := h2.connect(10, true, camera, false)
	if !strings.Contains(descs(bs), "Sc(s)[x]") {
		t.Fatalf("次の起動で戻す判断: %q", descs(bs))
	}
}

// ---- GT-SQ-04 配信の例外 ----

func TestGT_SQ04_StreamExceptions(t *testing.T) {
	noStartScene := func(t *testing.T, bs []Batch) {
		t.Helper()
		if hasPurpose(bs, PurposeStartScene) {
			t.Fatalf("StartScene を出した: %s", descs(bs))
		}
	}
	t.Run("開始", func(t *testing.T) {
		g := newGT(t, hbStart(opening))
		g.ev(StreamStateChanged{At: at(100), Streaming: false}) // 開いている間なので Show の判断は出る
		g.out(g.gate(500, GateClosed), "")
		bs, err := g.cmdAt(1000, CmdStreamStart)
		if err != nil || len(bs) != 1 || bs[0].Purpose != PurposeStartStream {
			t.Fatalf("StreamStart: %v %v", bs, err)
		}
		b := bs[0]
		wantProceed(t, g.m.Approve(b.BatchID, StartStream{}, OverrideNone{}, at(1000)))
		g.out(g.ev(StreamStateChanged{At: at(1100), Streaming: true}), "")
		noStartScene(t, g.bdone(1200, b.BatchID, BatchCompleted, nil))
		if g.m.hasPending(PurposeStartScene) {
			t.Fatal("StartScene の未完了がある")
		}
		noStartScene(t, g.gate(2000, GateOpen)) // 開いたあとも StartScene なし
		noStartScene(t, g.tick(3000))
		g.out(g.ev(StreamStateChanged{At: at(4000), Streaming: true}), "") // 重複
		if g.m.hasPending(PurposeStartScene) {
			t.Fatal("開いたあとに StartScene の未完了")
		}
	})
	t.Run("停止", func(t *testing.T) {
		g := newGT(t)
		g.m.st.UserShown[camSub] = true
		g.out(g.gate(500, GateClosed), "")
		bs, err := g.cmdAt(1000, CmdStreamStop)
		if err != nil || len(bs) != 1 || bs[0].Purpose != PurposeStopStream {
			t.Fatalf("StreamStop: %v %v", bs, err)
		}
		wantProceed(t, g.m.Approve(bs[0].BatchID, StopStream{}, OverrideNone{}, at(1000)))
		se := g.m.st.StreamEpoch
		g.out(g.ev(StreamStateChanged{At: at(1100), Streaming: false}), "")
		if g.m.st.StreamEpoch != se+1 || len(g.m.st.UserShown) != 0 {
			t.Fatalf("StreamEpoch %d (前 %d) UserShown %v", g.m.st.StreamEpoch, se, g.m.st.UserShown)
		}
		g.wantEntries("x:H")
	})
	t.Run("配信のバッチも古い StreamEpoch は却下し、通知は残す", func(t *testing.T) {
		g := newGT(t, hbStart(opening))
		g.ev(StreamStateChanged{At: at(100), Streaming: false}) // 開いている間なので Show の判断は出る
		g.out(g.gate(500, GateClosed), "")
		bs, _ := g.cmdAt(1000, CmdStreamStart)
		g.out(g.ev(StreamStateChanged{At: at(1100), Streaming: true}), "")
		wantReject(t, g.m.Approve(bs[0].BatchID, StartStream{}, OverrideNone{}, at(1200)))
		if g.m.st.Pending[bs[0].BatchID].ManualRejected {
			t.Fatal("配信は門で却下していない（ManualRejected を立てない）")
		}
		g.bdone(1300, bs[0].BatchID, BatchRejected, nil)
		if g.m.st.LastError == nil {
			t.Fatal("門以外の却下は今までどおり記録する")
		}
	})
}

// ---- GT-SQ-05 承認前の却下 ----

// gateApprove は b の最初の Action を「閉じたあと」と「開いたあと」の2回 Approve し、ともに Reject なことを確かめる。
// 開いたあとは、門と GateEpoch 以外の条件なら Proceed になる fixture であることを呼び側が用意する。
func (g *gt) gateRejectTwice(b Batch, a Action) {
	g.t.Helper()
	g.out(g.gate(2000, GateClosed), "")
	wantReject(g.t, g.m.Approve(b.BatchID, a, OverrideNone{}, at(2100)))
	g.gate(2200, GateOpen)
	if g.m.st.GateEpoch != 1 {
		g.t.Fatalf("GateEpoch=%d", g.m.st.GateEpoch)
	}
	// 対照: 開いたあとの状態を独立した Machine に複製し、Pending の GateEpoch だけを今の値に合わせると Proceed になる。
	// 2回目の却下が、世代の違いだけによることを切り分ける。
	ctl := &Machine{cfg: g.m.cfg, ep: g.m.ep, st: cloneState(g.m.st)}
	cpb := ctl.st.Pending[b.BatchID]
	cpb.GateEpoch = ctl.st.GateEpoch
	ctl.st.Pending[b.BatchID] = cpb
	wantProceed(g.t, ctl.Approve(b.BatchID, a, OverrideNone{}, at(2300)))
	wantReject(g.t, g.m.Approve(b.BatchID, a, OverrideNone{}, at(2300)))
	pb := g.m.st.Pending[b.BatchID]
	if pb.GateEpoch != 0 {
		g.t.Fatalf("古いバッチの GateEpoch を書き換えた: %d", pb.GateEpoch)
	}
	if !pb.ManualRejected {
		g.t.Fatal("ManualRejected=true にする")
	}
	if len(g.m.st.Expectations) != 0 || len(g.m.st.ItemExpectations) != 0 || len(g.m.st.ItemReceipts) != 0 {
		g.t.Fatal("期待・台帳を新規登録した")
	}
	before := g.m.st.LastError
	g.bdone(2400, b.BatchID, BatchRejected, nil)
	if g.m.st.LastError != before {
		g.t.Fatalf("門の却下は LastError を変えない: %s", show(g.m.st.LastError))
	}
}

func TestGT_SQ05_RejectBeforeApprove(t *testing.T) {
	t.Run("AutoFail", func(t *testing.T) {
		g := &gt{newHB(t)}
		bs := g.cams(1000, LOW, OK)
		g.out(bs, "F(A)")
		g.gateRejectTwice(bs[0], set(standby))
		if g.m.st.LastError != nil {
			t.Fatal("LastError")
		}
	})
	t.Run("StandbyOn", func(t *testing.T) {
		g := &gt{newHB(t)}
		bs, err := g.cmdAt(1000, CmdStandbyOn)
		if err != nil || len(bs) != 1 || bs[0].Purpose != PurposeStandbyOn {
			t.Fatalf("ON: %v %v", bs, err)
		}
		g.gateRejectTwice(bs[0], set(standby))
	})
	t.Run("Hide", func(t *testing.T) {
		g := &gt{newHB(t)}
		b := g.hide(1000)
		g.gateRejectTwice(b, g.itemAct(kx, false))
	})
	t.Run("Show", func(t *testing.T) {
		g := newGT(t)
		bs := g.tick(1000)
		g.out(bs, "Sc(s)[x]")
		g.gateRejectTwice(bs[0], g.itemAct(kx, true))
	})
	t.Run("手動RestoreAll", func(t *testing.T) {
		g := newGT(t)
		bs, err := g.cmdAt(1000, CmdShowAllCameras)
		if err != nil || len(bs) != 1 {
			t.Fatalf("ShowAll: %v %v", bs, err)
		}
		g.out(bs, "MA[x]")
		g.gateRejectTwice(bs[0], g.itemAct(kx, true))
	})
	t.Run("終了RestoreAll", func(t *testing.T) {
		g := newGT(t)
		bs := g.ev(Stopping{At: at(1000)})
		g.out(bs, "RA[x]")
		g.gateRejectTwice(bs[0], g.itemAct(kx, true))
	})
	t.Run("Skip の候補より門が先: 同一シーン", func(t *testing.T) {
		g := newHB(t)
		g.m.st.Pending[9] = PendingBatch{BatchID: 9, Purpose: PurposeAutoRecover, ConnEpoch: g.m.st.ConnEpoch,
			StreamEpoch: g.m.st.StreamEpoch, ConfigEpoch: g.m.st.ConfigEpoch, SceneEpoch: g.m.st.SceneEpoch, GateEpoch: 0}
		g.m.st.GateEpoch = 1 // 閉じて開いたあと
		wantReject(t, g.m.Approve(9, set(camera), OverrideNone{}, at(1000)))
	})
	t.Run("Skip の候補より門が先: 既表示の項目", func(t *testing.T) {
		g := &gt{newHB(t)}
		b := g.hide(1000)
		g.out(g.itemEv(1050, kx, false), "") // 人が先に隠した（門がなければ Skip）
		g.out(g.gate(1100, GateClosed), "")
		g.gate(1200, GateOpen)
		wantReject(t, g.m.Approve(b.BatchID, g.itemAct(kx, false), OverrideNone{}, at(1300)))
	})
}

// ---- GT-SQ-06 Restart の抜け道 ----

func TestGT_SQ06_RestartPath(t *testing.T) {
	t.Run("AutoRecover の RestartMedia", func(t *testing.T) {
		q := newSeq(t).PA(camera)
		b := q.batch(lc(1000, OK), 2, PurposeAutoRecover, camera, "")
		if len(b.Actions) != 2 {
			t.Fatalf("Actions: %v", b.Actions)
		}
		q.none(SceneMapChanged{At: at(1100), Map: cloneTestMap(q.m.st.Map), CollectionGate: GateClosed})
		q.approve(2, restart, 1200, Reject{})
		q.none(SceneMapChanged{At: at(1300), Map: cloneTestMap(q.m.st.Map), CollectionGate: GateOpen})
		q.approve(2, restart, 1400, Reject{}) // 親の Purpose ごと却下
		q.approve(2, set(camera), 1500, Reject{})
		if len(q.m.st.Expectations) != 0 {
			t.Fatal("期待を作った")
		}
	})
	t.Run("Show の RestartMedia", func(t *testing.T) {
		g := newGT(t, hbNoY())
		bs := g.tick(1000)
		g.out(bs, "Sc(s)[R(is),x]")
		g.gateRejectTwice(bs[0], bs[0].Actions[0])
	})
}

// ---- GT-SQ-07/08 承認後・送った後の到着 ----

func TestGT_SQ07_ApprovedThenClosed(t *testing.T) {
	for _, name := range []string{"F(D)", "ON(S)"} {
		t.Run(name, func(t *testing.T) {
			q := newSeq(t).P(camera, true, OK)
			var to string
			if name == "ON(S)" {
				q.batch(cmd(100, CmdStandbyOn), 1, PurposeStandbyOn, standby, camera)
				to = standby
			} else {
				q.batch(lc(100, LOW), 1, PurposeAutoFail, standby, camera)
				to = standby
			}
			q.approve(1, set(to), 100, Proceed{ReqID: 1})
			q.exps(to, 1)
			q.none(SceneMapChanged{At: at(200), Map: cloneTestMap(q.m.st.Map), CollectionGate: GateClosed})
			q.exps() // X は空
			se := q.m.st.SceneEpoch
			q.none(sc(300, to))
			q.scene(to)
			if q.m.st.SceneEpoch != se+1 {
				t.Fatalf("SceneEpoch %d, want %d", q.m.st.SceneEpoch, se+1)
			}
			q.owner(OwnerNone, "")
			if len(q.m.st.Stack) != 0 || len(q.m.st.Rest) != 0 || q.m.st.Last != nil {
				t.Fatalf("stack/rest/last: %v %v %v", q.m.st.Stack, q.m.st.Rest, q.m.st.Last)
			}
		})
	}
}

func TestGT_SQ08_ArrivalAfterSent(t *testing.T) {
	for _, late := range []bool{false, true} {
		name := "送った後に閉じる"
		if late {
			name = "閉じて開いてから遅着"
		}
		t.Run(name, func(t *testing.T) {
			q := newSeq(t).P(camera, true, OK)
			q.batch(lc(100, LOW), 1, PurposeAutoFail, standby, camera)
			q.approve(1, set(standby), 100, Proceed{ReqID: 1})
			q.none(srd(110, 1, RequestOK))
			q.none(SceneMapChanged{At: at(200), Map: cloneTestMap(q.m.st.Map), CollectionGate: GateClosed})
			q.none(srd(250, 1, RequestOK)) // 応答が遅れて届いても X を復元しない
			q.exps()
			if late {
				q.none(SceneMapChanged{At: at(260), Map: cloneTestMap(q.m.st.Map), CollectionGate: GateOpen})
				q.exps()
			}
			se := q.m.st.SceneEpoch
			b, _ := handle1(q.m, sc(300, standby))
			_ = b
			if q.m.st.SceneEpoch != se+1 {
				t.Fatalf("外部の到着として SceneEpoch+1: %d (前 %d)", q.m.st.SceneEpoch, se)
			}
			q.owner(OwnerNone, "")
			if len(q.m.st.Stack) != 0 || q.m.st.Last != nil {
				t.Fatal("古い ArrivalPlan を当てた")
			}
		})
	}
}

// ---- GT-SQ-09 つないだ時点で closed ----

func TestGT_SQ09_ConnectClosed(t *testing.T) {
	g := &gt{newHB(t, hbNoConn(), hbStart(opening))}
	g.seedH(kx)
	g.out(g.cams(5, LOW, OK), "")
	conn := func(ms int, gate CollectionGate) OBSConnected {
		return OBSConnected{At: at(ms), Streaming: true, Scene: nameOf(camera), SceneUUID: camera, TransitionMs: ip(300),
			Map: cloneTestMap(g.mp), CollectionGate: gate}
	}
	g.out(g.ev(conn(10, GateClosed)), "") // 不良の監視・戻せる項目・開始時のシーンがあってもバッチなし
	g.wantGate(true, 1)
	s := &g.m.st
	if !s.Connected || !s.Streaming || s.Scene != camera || s.Map == nil || s.StandbyOwner != OwnerNone {
		t.Fatalf("受信値・区切りの更新: %+v", s.Scene)
	}
	if s.StreamEpoch != 1 {
		t.Fatalf("配信の差分は取り込む: StreamEpoch=%d", s.StreamEpoch)
	}
	g.ev(OBSDisconnected{At: at(20)})
	g.out(g.ev(conn(30, GateClosed)), "")
	g.wantGate(true, 1) // closed の再接続でも追加加算なし
	g.wantEntries("x:H")
}

// ---- GT-SQ-10 切断では門も持ち主も保つ ----

func TestGT_SQ10_Disconnect(t *testing.T) {
	for _, manual := range []bool{false, true} {
		name := "auto"
		if manual {
			name = "manual"
		}
		t.Run(name, func(t *testing.T) {
			q := newSeq(t)
			ret := camera
			if manual {
				q.PM(ret, OK)
			} else {
				q.PA(ret)
			}
			o := q.m.st.StandbyOwner
			stack := append([]string(nil), q.m.st.Stack...)
			last := q.m.st.Last
			q.none(disc(1000))
			if q.m.st.CollectionGate != GateOpen || q.m.st.GateEpoch != 0 || len(q.m.st.Expectations) != 0 {
				t.Fatal("切断で門・GateEpoch は変わらず、X は空")
			}
			ce := q.m.st.ConnEpoch
			c := cfgOf(1100) // 同じシーン設定、門は none（対象だけ空にした保存）
			q.none(c)
			c.At, c.CollectionGate = at(1200), GateNone
			q.none(c) // 元へ戻した保存
			if q.m.st.StandbyOwner != o || q.m.st.ReturnScene != ret {
				t.Fatalf("保存で C しない: %v %q", q.m.st.StandbyOwner, q.m.st.ReturnScene)
			}
			re := conn(1300, true, standby, ip(300)).(OBSConnected)
			re.CollectionGate = GateOpen
			q.none(re)
			q.owner(o, ret)
			if q.m.st.GateEpoch != 0 || q.m.st.ConnEpoch != ce || q.m.st.CollectionGate != GateOpen {
				t.Fatalf("門/世代: %v %d ConnEpoch %d (前 %d)", q.m.st.CollectionGate, q.m.st.GateEpoch, q.m.st.ConnEpoch, ce)
			}
			if !manual {
				if len(q.m.st.Stack) != len(stack) || (last == nil) != (q.m.st.Last == nil) {
					t.Fatalf("スタック・L: %v %v", q.m.st.Stack, q.m.st.Last)
				}
			}
		})
	}
}

// ---- GT-SQ-11/12 同値の保存・地図でも門を処理する ----

// sq1112 は seq で auto の待機（owner auto、X と人の意図つき）を作り、gateEv で門だけを渡して閉じ→同値→開く。
func sq1112(t *testing.T, gateEv func(q *seq, ms int, v CollectionGate)) {
	q := newSeq(t).PA(camera)
	q.m.st.Expectations = append(q.m.st.Expectations, answered(waiting(&q.m.st, 90, camera, PurposeAutoRecover, ""), RequestOK, 0, 60000))
	q.none(HumanSceneSelected{ID: 5, SceneUUID: camera2, At: at(900), Deadline: at(60000)})
	if len(q.m.st.HumanIntents) != 1 {
		t.Fatal("意図を積めていない")
	}
	ep := q.epochs()
	gateEv(q, 1000, GateClosed)
	s := &q.m.st
	if s.CollectionGate != GateClosed || s.GateEpoch != 1 {
		t.Fatalf("閉じる: %v %d", s.CollectionGate, s.GateEpoch)
	}
	q.owner(OwnerNone, "")
	if len(s.Stack) != 0 || s.Last != nil || len(s.Expectations) != 0 || len(s.HumanIntents) != 0 {
		t.Fatalf("C・X・意図の消去: %+v", s)
	}
	gateEv(q, 1100, GateClosed) // 同値
	if s.GateEpoch != 1 {
		t.Fatalf("同値で加算した: %d", s.GateEpoch)
	}
	gateEv(q, 1200, GateOpen)
	if s.CollectionGate != GateOpen || s.GateEpoch != 1 {
		t.Fatalf("開く: %v %d", s.CollectionGate, s.GateEpoch)
	}
	q.owner(OwnerNone, "") // 復元しない
	q.epochDelta(ep, 0, 0, 0, 0)
}

func TestGT_SQ11_SameConfigGate(t *testing.T) {
	sq1112(t, func(q *seq, ms int, v CollectionGate) {
		c := cfgOf(ms)
		c.CollectionGate = v
		q.none(c)
	})
}

func TestGT_SQ12_SameMapGate(t *testing.T) {
	sq1112(t, func(q *seq, ms int, v CollectionGate) {
		q.none(SceneMapChanged{At: at(ms), Map: cloneTestMap(q.m.st.Map), CollectionGate: v})
	})
	t.Run("地図だけでは現在 UUID を変えない", func(t *testing.T) {
		g := newGT(t)
		g.out(g.gate(500, GateClosed), "")
		g.gate(600, GateOpen)
		if g.m.st.Scene != camera {
			t.Fatalf("Scene=%s", g.m.st.Scene)
		}
	})
}

// ---- GT-SQ-13 開いた際の判断（3入口で別試験） ----

// sq13 は x:H の記録・A が不良・待機の UUID が新しい地図で変わる、閉じた状態を作る。
func sq13Fixture(t *testing.T) (*gt, *scenemap.Map) {
	g := newGT(t)
	g.out(g.gate(500, GateClosed), "")
	g.out(g.cams(600, LOW, OK), "")
	nm := editMap(g.mapNow(), func(m *scenemap.Map) {
		c := m.Scenes[standby]
		delete(m.Scenes, standby)
		m.Scenes["uuid-standby-b"] = c
	})
	return g, nm
}

func sq13Check(t *testing.T, g *gt, bs []Batch) {
	t.Helper()
	if len(bs) != 2 || bs[0].Purpose != PurposeAutoFail || bs[1].Purpose != PurposeShowCamera {
		t.Fatalf("出力: %q", descs(bs))
	}
	if got := bs[0].Actions[0].(SetScene).SceneUUID; got != "uuid-standby-b" {
		t.Fatalf("新しい地図で解決した行先だけ: %s", got)
	}
	if bs[0].GateEpoch != 1 || bs[1].GateEpoch != 1 {
		t.Fatalf("新しいバッチの GateEpoch: %d %d", bs[0].GateEpoch, bs[1].GateEpoch)
	}
	if g.m.st.StandbyOwner != OwnerNone {
		t.Fatal("旧 owner を復活させた")
	}
}

// sq13Zone は、開くときの resplit・reconcile を3入口それぞれで確かめる。
//   - 区切り: 閉中に C1 の記録 x:H と、別 Collection（C2）の同じ UUID・ItemID の記録 x:H（Retained）がある。開く地図は C2。
//     C2 の記録だけを Hidden に戻し、C1 の記録は Retained へ移す。Show は C2 の記録の項目に出し、旧記録から誤って出さない。
//   - 照合: 地図で表示済みの項目の記録 y:H と、地図にない項目の記録を置く。開くとき両方を消し、x:H だけが残る。
//
// ScenesConfigured の入口は地図を運ばないので、閉中に受けた最新の地図が state にある形を直接作る（resplit 前の状態）。
func sq13Zone(t *testing.T, entrance string) {
	const other = "collection-y"
	gone := scenemap.ItemKey{ContainerUUID: talk, ItemID: 7}
	for _, scenario := range []string{"区切り", "照合"} {
		t.Run(scenario, func(t *testing.T) {
			g := newGT(t)
			g.out(g.gate(500, GateClosed), "")
			c1 := g.mapNow()
			open := c1
			if scenario == "区切り" {
				open = editMap(c1, func(m *scenemap.Map) { m.Collection = other })
				o := g.entryOf(kx, HiddenH)
				o.Collection = other
				g.m.st.Retained = append(g.m.st.Retained, o)
			} else {
				g.m.st.Hidden = append(g.m.st.Hidden, g.entryOf(ky, HiddenH), g.entryOf(gone, HiddenH))
				g.m.sortHidden()
			}
			var bs []Batch
			switch entrance {
			case "OBSConnected":
				g.ev(OBSDisconnected{At: at(600)})
				bs = g.ev(OBSConnected{At: at(700), Streaming: true, Scene: nameOf(camera), SceneUUID: camera, TransitionMs: ip(300),
					Map: cloneTestMap(open), CollectionGate: GateOpen})
			case "SceneMapChanged":
				bs = g.ev(SceneMapChanged{At: at(700), Map: cloneTestMap(open), CollectionGate: GateOpen})
			default:
				g.m.st.Map = copyMap(open)
				bs = g.cfgGate(700, GateOpen)
			}
			g.out(bs, "Sc(s)[x]")
			g.wantEntries("x:H")
			if scenario == "区切り" {
				if h := g.m.st.Hidden[0]; h.Collection != other || h.Key() != kx {
					t.Fatalf("Hidden は C2 の記録だけ: %+v", g.m.st.Hidden)
				}
				if len(g.m.st.Retained) != 1 || g.m.st.Retained[0].Collection != collectionX {
					t.Fatalf("C1 の記録は Retained へ: %+v", g.m.st.Retained)
				}
				if pb := g.m.st.Pending[bs[0].BatchID]; pb.Z.Collection != other {
					t.Fatalf("バッチの区切りは新しい Collection: %+v", pb.Z)
				}
			} else {
				g.wantRetained("")
			}
			if len(bs[0].Items) != 1 || bs[0].Items[0].SceneUUID != kx.ContainerUUID || bs[0].Items[0].ItemID != kx.ItemID {
				t.Fatalf("Show の対象は x だけ: %+v", bs[0].Items)
			}
		})
	}
}

func TestGT_SQ13_OpenResplitReconcile(t *testing.T) {
	for _, e := range []string{"OBSConnected", "SceneMapChanged", "ScenesConfigured"} {
		t.Run(e, func(t *testing.T) { sq13Zone(t, e) })
	}
}

func TestGT_SQ13_OpenJudgement_OBSConnected(t *testing.T) {
	for _, prev := range []string{"同一", "異なる"} {
		t.Run("PrevConn/"+prev, func(t *testing.T) {
			g, nm := sq13Fixture(t)
			g.ev(OBSDisconnected{At: at(700)})
			if prev == "異なる" {
				g.m.st.PrevConnScene, g.m.st.PrevConnStreaming, g.m.st.PrevConnCollection = talk, false, "other"
				g.m.st.PrevConnStandby = "uuid-standby-old"
			}
			bs := g.ev(OBSConnected{At: at(800), Streaming: true, Scene: nameOf(camera), SceneUUID: camera, TransitionMs: ip(300),
				Map: nm, CollectionGate: GateOpen})
			sq13Check(t, g, bs)
		})
	}
}

func TestGT_SQ13_OpenJudgement_SceneMapChanged(t *testing.T) {
	g, nm := sq13Fixture(t)
	bs := g.ev(SceneMapChanged{At: at(800), Map: nm, CollectionGate: GateOpen})
	sq13Check(t, g, bs)
}

func TestGT_SQ13_OpenJudgement_ScenesConfigured(t *testing.T) {
	g, nm := sq13Fixture(t)
	g.out(g.ev(SceneMapChanged{At: at(700), Map: nm}), "") // 閉じたまま最新の地図を受ける
	bs := g.cfgGate(800, GateOpen)
	sq13Check(t, g, bs)
}

// ---- GT-SQ-14 今の状態から開始 ----

func TestGT_SQ14_StartFromNow(t *testing.T) {
	t.Run("S にいて旧 owner=auto", func(t *testing.T) {
		q := newSeq(t).PA(camera)
		q.none(SceneMapChanged{At: at(1000), Map: cloneTestMap(q.m.st.Map), CollectionGate: GateClosed})
		q.none(lc(1100, OK)) // 閉中は AutoRecover を出さない
		q.none(SceneMapChanged{At: at(1200), Map: cloneTestMap(q.m.st.Map), CollectionGate: GateOpen})
		q.owner(OwnerNone, "")
		q.none(tick(5000))
	})
	t.Run("S にいて旧 owner=manual", func(t *testing.T) {
		q := newSeq(t).PM(camera, OK)
		q.none(SceneMapChanged{At: at(1000), Map: cloneTestMap(q.m.st.Map), CollectionGate: GateClosed})
		q.none(SceneMapChanged{At: at(1200), Map: cloneTestMap(q.m.st.Map), CollectionGate: GateOpen})
		q.owner(OwnerNone, "")
		q.none(tick(5000))
	})
	t.Run("A が新たに不良で開く", func(t *testing.T) {
		q := newSeq(t).PA(camera)
		q.none(SceneMapChanged{At: at(1000), Map: cloneTestMap(q.m.st.Map), CollectionGate: GateClosed})
		q.none(sc(1100, camera)) // 閉中に人が A へ
		q.none(lc(1200, LOW))
		b := q.batch(SceneMapChanged{At: at(1300), Map: cloneTestMap(q.m.st.Map), CollectionGate: GateOpen}, 2, PurposeAutoFail, standby, camera)
		if b.GateEpoch != 1 {
			t.Fatalf("GateEpoch=%d", b.GateEpoch)
		}
	})
	t.Run("旧 P があれば BatchDone のあとの判断", func(t *testing.T) {
		q := newSeq(t).P(camera, true, OK)
		q.batch(lc(100, LOW), 1, PurposeAutoFail, standby, camera)
		q.none(SceneMapChanged{At: at(200), Map: cloneTestMap(q.m.st.Map), CollectionGate: GateClosed})
		q.none(SceneMapChanged{At: at(300), Map: cloneTestMap(q.m.st.Map), CollectionGate: GateOpen}) // 旧 P が抑止
		q.approve(1, set(standby), 400, Reject{})
		b := q.batch(bd(500, 1, BatchRejected), 2, PurposeAutoFail, standby, camera)
		if b.GateEpoch != 1 {
			t.Fatalf("GateEpoch=%d", b.GateEpoch)
		}
	})
}

// ---- GT-SQ-15 隠した項目 ----

func TestGT_SQ15_HiddenItems(t *testing.T) {
	g := newGT(t, hbNoY())
	g.out(g.gate(500, GateClosed), "")
	for ms := 1000; ms <= 4000; ms += 1000 {
		g.out(g.tick(ms), "")
		g.wantEntries("x:H")
		g.wantMap(kx, false)
	}
	bs := g.gate(5000, GateOpen)
	g.out(bs, "Sc(s)[R(is),x]")
	b := bs[0]
	if b.GateEpoch != 1 {
		t.Fatalf("GateEpoch=%d", b.GateEpoch)
	}
	wantProceed(t, g.m.Approve(b.BatchID, b.Actions[0], OverrideNone{}, at(5100)))
	g.sendTrue(b, 5200, kx)
	g.bdone(5300, b.BatchID, BatchCompleted, nil)
	g.wantEntries("")
}

// ---- GT-SQ-16 別 Collection ----

func TestGT_SQ16_OtherCollection(t *testing.T) {
	g := newGT(t)
	c1 := g.mapNow()
	g.out(g.gate(500, GateClosed), "")
	c2 := editMap(c1, func(m *scenemap.Map) { m.Collection = "collection-y" })
	g.out(g.ev(SceneMapChanged{At: at(600), Map: c2, CollectionGate: GateOpen}), "")
	g.wantEntries("")
	g.wantRetained("x:H")
	if g.m.st.Retained[0].Collection != collectionX {
		t.Fatalf("C1 の記録の中身を C2 へ移した: %+v", g.m.st.Retained[0])
	}
	g.out(g.tick(700), "")                            // C1 の記録を根拠に C2 の項目を Show しない
	bs := g.ev(SceneMapChanged{At: at(800), Map: c1}) // C1 へ戻る
	g.out(bs, "Sc(s)[x]")
	g.wantEntries("x:H")
	g.wantRetained("")
}

// ---- GT-SQ-17 閉じる前の項目送信 ----

func TestGT_SQ17_ItemSendBeforeClose(t *testing.T) {
	t.Run("Hide", func(t *testing.T) {
		g := &gt{newHB(t)}
		b := g.hide(1000)
		p := g.proceed(b, 1100, kx, false)
		g.out(g.gate(1200, GateClosed), "")
		if len(g.m.st.ItemExpectations) == 0 || len(g.m.st.ItemReceipts) == 0 {
			t.Fatal("Q・台帳を門で捨てた")
		}
		g.out(g.itemDone(1300, p.ItemReqID, ItemOK), "")
		g.out(g.itemEv(1310, kx, false), "")
		g.wantEntries("x:H,y:P")
		wantReject(t, g.m.Approve(b.BatchID, g.itemAct(ky, false), OverrideNone{}, at(1400))) // 同バッチの未承認 Action
		g.out(g.bdone(1500, b.BatchID, BatchCompleted, nil), "")
		g.wantEntries("x:H")
	})
	t.Run("Show", func(t *testing.T) {
		g := newGT(t)
		bs := g.tick(1000)
		g.out(bs, "Sc(s)[x]")
		p := g.proceed(bs[0], 1100, kx, true)
		g.out(g.gate(1200, GateClosed), "")
		g.out(g.itemDone(1300, p.ItemReqID, ItemOK), "")
		g.out(g.itemEv(1310, kx, true), "")
		g.wantEntries("")
		g.out(g.bdone(1400, bs[0].BatchID, BatchCompleted, nil), "")
	})
}

// ---- GT-SQ-18 none と古い OBS の契約 ----

func TestGT_SQ18_NoneAndLegacy(t *testing.T) {
	t.Run("初期状態から open/Legacy", func(t *testing.T) {
		g := &gt{newHB(t, hbNoConn())}
		g.wantGate(false, 0)
		g.ev(OBSConnected{At: at(10), Streaming: true, Scene: nameOf(camera), SceneUUID: camera, TransitionMs: ip(300),
			Map: cloneTestMap(g.mp), CollectionGate: GateOpen, Legacy: true})
		g.wantGate(false, 0)
	})
	t.Run("closed→切断→none の保存→open/Legacy", func(t *testing.T) {
		g := newGT(t)
		g.out(g.gate(500, GateClosed), "")
		g.ev(OBSDisconnected{At: at(600)})
		g.out(g.cfgGate(700, GateNone), "")
		g.wantGate(true, 1) // none では変わらない
		g.out(g.ev(OBSConnected{At: at(800), Streaming: true, Scene: nameOf(camera), SceneUUID: camera, TransitionMs: ip(300),
			Map: cloneTestMap(g.mp), Legacy: true}), "") // Legacy だけでは門を判定しない
		g.wantGate(true, 1)
		g.ev(OBSDisconnected{At: at(850)})
		g.ev(OBSConnected{At: at(900), Streaming: true, Scene: nameOf(camera), SceneUUID: camera, TransitionMs: ip(300),
			Map: cloneTestMap(g.mp), CollectionGate: GateOpen, Legacy: true})
		g.wantGate(false, 1) // 古い OBS では core が open を渡す。GateEpoch は不変
	})
}

// ---- GT-SQ-19 閉中の終了後 ----

func TestGT_SQ19_StoppingThenOpen(t *testing.T) {
	g := newGT(t)
	g.out(g.gate(500, GateClosed), "")
	g.out(g.ev(Stopping{At: at(1000)}), "")
	g.out(g.gate(1100, GateOpen), "")
	g.out(g.tick(1200), "")
	if !g.m.st.StoppingReceived || g.m.st.RestoreIssued {
		t.Fatalf("StoppingReceived=%v RestoreIssued=%v", g.m.st.StoppingReceived, g.m.st.RestoreIssued)
	}
	g.wantEntries("x:H")
	g.wantMap(kx, false)
}

// ---- GT-SQ-20 接続の配信差分 ----

func TestGT_SQ20_ConnectedStreamDiff(t *testing.T) {
	type gcase struct {
		name  string
		start CollectionGate // 受信の前の門
		recv  CollectionGate
		dGate int
	}
	gates := []gcase{
		{"open→closed", GateOpen, GateClosed, 1},
		{"closed→open", GateClosed, GateOpen, 0},
		{"open同値", GateOpen, GateOpen, 0},
		{"closed同値", GateClosed, GateClosed, 0},
		{"none", GateOpen, GateNone, 0},
	}
	for _, gc := range gates {
		for _, prev := range []bool{true, false} {
			for _, recv := range []bool{true, false} {
				name := gc.name + "/prev=" + map[bool]string{true: "T", false: "F"}[prev] + "/recv=" + map[bool]string{true: "T", false: "F"}[recv]
				t.Run(name, func(t *testing.T) {
					g := newGT(t)
					if gc.start == GateClosed {
						g.out(g.gate(500, GateClosed), "")
					}
					g.m.st.Streaming = true // s.Streaming と PrevConnStreaming は食い違ってよい
					g.m.st.PrevConnStreaming = prev
					g.m.st.UserShown[camSub] = true
					se, ge := g.m.st.StreamEpoch, g.m.st.GateEpoch
					g.ev(OBSConnected{At: at(1000), Streaming: recv, Scene: nameOf(camera), SceneUUID: camera, TransitionMs: ip(300),
						Map: g.mapNow(), CollectionGate: gc.recv})
					wantSE := se
					if prev != recv {
						wantSE++ // +2 にならない
					}
					if g.m.st.StreamEpoch != wantSE {
						t.Fatalf("StreamEpoch=%d, want %d", g.m.st.StreamEpoch, wantSE)
					}
					if cleared := !g.m.st.UserShown[camSub]; cleared != (prev != recv && !recv) {
						t.Fatalf("UserShown 消去=%v (prev=%v recv=%v)", cleared, prev, recv)
					}
					if g.m.st.GateEpoch != ge+gc.dGate {
						t.Fatalf("GateEpoch=%d, want %d", g.m.st.GateEpoch, ge+gc.dGate)
					}
				})
			}
		}
	}
	t.Run("門が変わる道では PrevConn の差分で C しない", func(t *testing.T) {
		g := newGT(t)
		g.out(g.gate(500, GateClosed), "")
		// 閉中に owner を置く（本来は作られない形）。PrevConn との差分があっても、開く道は C を足さない。
		g.m.st.StandbyOwner, g.m.st.ReturnScene, g.m.st.Stack = OwnerAuto, camera, []string{camera}
		g.m.st.PrevConnScene, g.m.st.PrevConnStreaming = talk, true
		g.ev(OBSConnected{At: at(1000), Streaming: true, Scene: nameOf(standby), SceneUUID: standby, TransitionMs: ip(300),
			Map: g.mapNow(), CollectionGate: GateOpen})
		if g.m.st.StandbyOwner != OwnerAuto {
			t.Fatalf("PrevConn の差分で C した: %v", g.m.st.StandbyOwner)
		}
	})
}

// ---- GT-CN-01 open→closed の OBSConnected ----

func TestGT_CN01_ConnectedClosedFromOpen(t *testing.T) {
	q := newSeq(t).P(camera, true, OK)
	q.batch(lc(100, LOW), 1, PurposeAutoFail, standby, camera)
	q.approve(1, set(standby), 100, Proceed{ReqID: 1})
	q.exps(standby, 1)
	q.m.st.Expectations[0].Responded = false
	re := conn(300, true, camera, ip(300)).(OBSConnected)
	re.CollectionGate = GateClosed
	q.none(re)
	if q.m.st.GateEpoch != 1 || q.m.st.CollectionGate != GateClosed {
		t.Fatal("閉じる")
	}
	q.exps() // X 消去
	q.owner(OwnerNone, "")
	q.pending(1) // P 維持
	q.approve(1, set(standby), 400, Reject{})
}

// ---- GT-SQ-21 門による通知の抑止 ----

func TestGT_SQ21_NoRejectedNotice(t *testing.T) {
	closeOpen := func(q *seq) {
		q.none(SceneMapChanged{At: at(200), Map: cloneTestMap(q.m.st.Map), CollectionGate: GateClosed})
	}
	check := func(q *seq, id int, a Action) {
		t.Helper()
		q.approve(id, a, 300, Reject{})
		if !q.m.st.Pending[id].ManualRejected {
			t.Fatal("ManualRejected=true にする")
		}
		before := q.err()
		q.m.Handle(bd(400, id, BatchRejected))
		q.sameErr(before)
		q.noErr()
	}
	t.Run("ON", func(t *testing.T) {
		q := newSeq(t).P(camera, true, OK)
		q.batch(cmd(100, CmdStandbyOn), 1, PurposeStandbyOn, standby, camera)
		closeOpen(q)
		check(q, 1, set(standby))
	})
	t.Run("OFF", func(t *testing.T) {
		q := newSeq(t).PM(camera, OK)
		b, err := handle1(q.m, cmd(1000, CmdStandbyOff))
		if err != nil || b == nil || b.Purpose != PurposeStandbyOffMonitored {
			t.Fatalf("OFF: %v %v", b, err)
		}
		closeOpen(q)
		check(q, b.BatchID, set(camera))
	})
	t.Run("StartScene", func(t *testing.T) {
		q := newSeq(t).P(camera, false, OK, withStart(opening))
		q.batch(ssc(100, true), 1, PurposeStartScene, opening, "")
		closeOpen(q)
		check(q, 1, set(opening))
	})
	t.Run("対照: 門以外の却下は今までどおり通知する", func(t *testing.T) {
		q := newSeq(t).P(camera, true, OK)
		q.batch(cmd(100, CmdStandbyOn), 1, PurposeStandbyOn, standby, camera)
		q.none(disc(150))
		q.none(conn(160, true, camera, ip(300)))
		q.approve(1, set(standby), 300, Reject{})
		q.none(bd(400, 1, BatchRejected))
		if q.err() == nil {
			t.Fatal("switch.rejected を記録しない")
		}
	})
}

// ---- GT-CN/MP/CF/SC 行の補足: 門の変化は世代を進めない ----

func TestGT_INV06_GateDoesNotBumpOtherEpochs(t *testing.T) {
	for name, run := range map[string]func(g *gt, v CollectionGate){
		"map": func(g *gt, v CollectionGate) { g.gate(1000, v) },
		"cfg": func(g *gt, v CollectionGate) { g.cfgGate(1000, v) },
	} {
		t.Run(name, func(t *testing.T) {
			g := newGT(t)
			s := g.m.st
			run(g, GateClosed)
			if g.m.st.ConfigEpoch != s.ConfigEpoch || g.m.st.ConnEpoch != s.ConnEpoch || g.m.st.SceneEpoch != s.SceneEpoch {
				t.Fatal("門だけの変化で他の世代を進めた")
			}
		})
	}
}

var _ = time.Second
