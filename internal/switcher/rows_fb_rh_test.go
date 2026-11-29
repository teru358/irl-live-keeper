package switcher

import (
	"strings"
	"testing"

	"github.com/teru358/irl-live-keeper/internal/i18n"
	"github.com/teru358/irl-live-keeper/internal/scenemap"
)

// S2-101a（0c spec v0.7、差分表 v0.3）: 手動の待機の戻り先 R・休止履歴 H・直前の実到着の記録 L。
// 行の ID は表 0c v0.3 のもの。裁定9（ON の戻り先はスタックの一番下）を置き換える。

// wantRest は manual の休止履歴 H が want（"A,D"。空は ""）であること。manual 以外は H を持たない。
func (h *hb) wantRest(want string) {
	h.t.Helper()
	if got := letters(h.m.st.Rest); got != want {
		h.t.Fatalf("H: got [%s], want [%s]", got, want)
	}
	if h.m.st.StandbyOwner != OwnerManual && len(h.m.st.Rest) != 0 {
		h.t.Fatalf("manual でないのに H を持つ: %v", h.m.st.Rest)
	}
}

// wantLast は直前の実到着の記録 L（R と区切り）。r が空なら記録なし。
func (h *hb) wantLast(r, cut string) {
	h.t.Helper()
	l := h.m.st.Last
	if r == "" {
		if l != nil {
			h.t.Fatalf("L があるはずがない: %+v", l)
		}
		return
	}
	if l == nil || l.R != r || letters(l.Cut) != cut {
		h.t.Fatalf("L: got %+v, want R=%s 区切り[%s]", l, letter(r), cut)
	}
}

// wantManual は manual・R・H であること（K は空、L なし）。
func (h *hb) wantManual(r, rest string) {
	h.t.Helper()
	h.wantOwner(OwnerManual, r)
	h.wantStack("")
	h.wantRest(rest)
	h.wantLast("", "")
}

// toSviaD は A → D → S（D を実際にたどる）: 現在 S、auto/[A,D]、L=D・区切り[A]。ms から。
func (h *hb) toSviaD(ms int) {
	h.t.Helper()
	h.toDAuto(ms)
	f := h.cams(ms+1000, DOWN, DOWN)
	if len(f) == 0 || pdesc(f[0]) != "F(S;+D)" {
		h.t.Fatalf("F(S;+D) でない: %s", pdescs(f))
	}
	out := h.settle(f[0], ms+1100)
	for _, b := range out {
		if b.Purpose == PurposeHideCamera {
			h.hideAll(b, ms+1200)
		}
	}
	h.wantScene(standby)
	h.wantStack("A,D")
}

// onPlain は A → D（auto/[A]）で ON を押し、待機に着いて manual/D{[A]}（A は不良、D は OK）にする。
func (h *hb) onPlain(ms int) {
	h.t.Helper()
	h.toDAuto(ms)
	bs := h.mustCmd(h.cmdOn(ms + 1000))
	h.settle(bs[0], ms+1100)
	h.wantScene(standby)
	h.wantManual(deskScene, "A")
}

// approveSetAll は Restart も含めて承認し、SetScene の期待まで登録する（SRD・BD・SC は流さない）。
func (h *hb) approveSetAll(b Batch, ms int) {
	h.t.Helper()
	for _, a := range b.Actions {
		switch a := a.(type) {
		case RestartMedia:
			if r := h.m.Approve(b.BatchID, a, OverrideNone{}, at(ms)); !isProceed(r) && r != (Skip{}) {
				h.t.Fatalf("Approve(Restart) = %#v", r)
			}
		case SetScene:
			if r := h.m.Approve(b.BatchID, a, OverrideNone{}, at(ms+1)); !isProceed(r) {
				h.t.Fatalf("Approve(SetScene) = %#v", r)
			}
		}
	}
}

// directManual は現在 S、manual/R{rest} を直接作る。
func (h *hb) directManual(r string, rest ...string) {
	h.t.Helper()
	h.m.st.Scene = standby
	h.m.st.StandbyOwner = OwnerManual
	h.m.st.ReturnScene = r
	h.m.st.Stack = nil
	h.m.st.Rest = append([]string(nil), rest...)
}

func TestFBON_RH(t *testing.T) {
	runHB(t, []hbRow{
		{"FB-ON-01/v0.3", func(t *testing.T) {
			// D、auto/[A] → ON(D;[A]): 到着までは auto/[A]、到着で manual/D{[A]}、K=[]。
			h := newHB(t, fbAD)
			h.toDAuto(1000)
			bs := h.mustCmd(h.cmdOn(2000))
			if len(bs) != 1 || bs[0].Purpose != PurposeStandbyOn || bs[0].ReturnScene != deskScene || letters(bs[0].Plan.Rest) != "A" ||
				len(bs[0].Actions) != 1 || bs[0].Actions[0] != (SetScene{SceneUUID: standby}) {
				t.Fatalf("ON(D;[A]) でない: %+v", bs)
			}
			h.wantOwner(OwnerAuto, camera)
			h.wantStack("A")
			h.wantRest("")
			h.settle(bs[0], 2100)
			h.wantScene(standby)
			h.wantManual(deskScene, "A")
		}},
		{"FB-ON-02/v0.3", func(t *testing.T) {
			// T（画像終端）、auto/[A,D] → ON(T;[A,D]): T を R、既存の K を H。
			h := newHB(t, fbAD)
			h.setAuto(talk, camera, deskScene)
			bs := h.mustCmd(h.cmdOn(2000))
			if len(bs) != 1 || bs[0].ReturnScene != talk || letters(bs[0].Plan.Rest) != "A,D" {
				t.Fatalf("ON(T;[A,D]) でない: %+v", bs)
			}
			h.settle(bs[0], 2100)
			h.wantManual(talk, "A,D")
		}},
		{"FB-ON-02/monitored", func(t *testing.T) {
			// 監視対象の途中 B、auto/[A] でも同じ（途中の逃がし先の健康は ON の条件でない）。
			h := newHB(t, hbFB(fbRow(camera, camera2)))
			h.setAuto(camera2, camera)
			bs := h.mustCmd(h.cmdOn(2000))
			if len(bs) != 1 || bs[0].ReturnScene != camera2 || letters(bs[0].Plan.Rest) != "A" {
				t.Fatalf("ON(B;[A]) でない: %+v", bs)
			}
			h.settle(bs[0], 2100)
			h.wantManual(camera2, "A")
		}},
		{"FB-ON-03/v0.3", func(t *testing.T) {
			// T、none → ON: ReasonOnUnmonitored（本体でも拒否）。manual 化なし。
			h := newHB(t, fbAD)
			h.scene(1000, talk)
			bs, err := h.cmdOn(2000)
			h.wantInvalid(bs, err, ReasonOnUnmonitored)
			h.wantOwner(OwnerNone, "")
			// 監視対象の none は受け付ける: R=今のシーン、H=[]。
			h2 := newHB(t, fbAD)
			bs = h2.mustCmd(h2.cmdOn(2000))
			if len(bs) != 1 || bs[0].ReturnScene != camera || len(bs[0].Plan.Rest) != 0 {
				t.Fatalf("ON(A;[]) でない: %+v", bs)
			}
			h2.settle(bs[0], 2100)
			h2.wantManual(camera, "")
		}},
		{"FB-ON-04/v0.3", func(t *testing.T) {
			// A → D → S（L=D・区切り[A]）、auto/[A,D]、期待あり → ON: Handle の中で manual/D{[A]}、K=[]、L 消去、自動期待の作用を無効化。
			h := newHB(t, fbAD)
			h.toSviaD(1000)
			h.wantLast(deskScene, "A")
			r := h.cams(8000, OK, OK)
			sc := h.showAll(r[0], 8100)
			h.outP(sc, "R(A)")
			h.approveSet(sc[0], 8800)
			if len(h.m.st.Expectations) != 1 {
				t.Fatalf("前提の期待: %+v", h.m.st.Expectations)
			}
			e := h.m.st.SceneEpoch
			bs, err := h.cmdOn(8900)
			if err != nil || len(bs) != 0 {
				t.Fatalf("ON = %v %v, want [] / nil", bs, err)
			}
			h.wantManual(deskScene, "A")
			if h.m.st.SceneEpoch != e {
				t.Fatalf("SceneEpoch が進んだ")
			}
			x := h.m.st.Expectations
			if len(x) != 1 || !x[0].Plan.EffectsDisabled || !x[0].Plan.DisabledByOn {
				t.Fatalf("期待の作用を無効にしていない: %+v", x)
			}
			h.wantNoErr()
		}},
		{"FB-ON-04/skipped", func(t *testing.T) {
			// A → S（D は飛ばした）、auto/[A,D] → ON: R=A、H=[]。D を戻り先にしない（実到着を区別）。
			h := newHB(t, fbAD)
			h.toSAD(1000)
			h.wantLast(camera, "")
			bs, err := h.cmdOn(2000)
			if err != nil || len(bs) != 0 {
				t.Fatalf("ON = %v %v", bs, err)
			}
			h.wantManual(camera, "")
		}},
		{"FB-ON-05/v0.3", func(t *testing.T) {
			// D/T、auto/[A]、切替の期待・未完了あり → ReasonSwitchInProcess。状態不変（待機中 auto の特例は広げない）。
			h := newHB(t, fbAD)
			h.toDAuto(1000)
			f := h.cams(2000, DOWN, DOWN)
			h.outP(f, "F(S;+D)")
			bs, err := h.cmdOn(2100)
			h.wantInvalid(bs, err, ReasonSwitchInProcess)
			h.approveSet(f[0], 2200)
			h.ev(BatchDone{At: at(2300), BatchID: f[0].BatchID, Result: BatchCompleted})
			bs, err = h.cmdOn(2400)
			h.wantInvalid(bs, err, ReasonSwitchInProcess)
			h.wantOwner(OwnerAuto, camera)
			h.wantStack("A")
			// 途中の画像終端でも同じ。
			h2 := newHB(t, fbAD)
			h2.setAuto(talk, camera)
			h2.m.st.Expectations = []Expectation{{ReqID: 9, Scene: camera, Purpose: PurposeAutoRecover, ConfigEpoch: h2.m.st.ConfigEpoch}}
			bs, err = h2.cmdOn(2000)
			h2.wantInvalid(bs, err, ReasonSwitchInProcess)
		}},
		{"FB-ON-06/v0.3", func(t *testing.T) {
			// S、none → ReasonOnUnmonitored（ReasonAlreadyStandby にしない）。manual → ReasonAlreadyStandby。
			h := newHB(t, fbAD)
			h.scene(1000, standby)
			bs, err := h.cmdOn(2000)
			h.wantInvalid(bs, err, ReasonOnUnmonitored)
			h.wantOwner(OwnerNone, "")
			h2 := newHB(t, fbAD)
			h2.onPlain(1000)
			bs, err = h2.cmdOn(3000)
			h2.wantInvalid(bs, err, ReasonAlreadyStandby)
			h2.wantManual(deskScene, "A")
		}},
		{"FB-ON-10", func(t *testing.T) {
			// S、auto/[A,D]、L 未記録（直接の状態）→ ON: 整理後 K の上端 D を R、[A] を H。
			h := newHB(t, fbAD)
			h.setAuto(standby, camera, deskScene)
			bs, err := h.cmdOn(2000)
			if err != nil || len(bs) != 0 {
				t.Fatalf("ON = %v %v", bs, err)
			}
			h.wantManual(deskScene, "A")
			// K=[A] なら R=A、H=[]。
			h2 := newHB(t, fbAD)
			h2.setAuto(standby, camera)
			if _, err := h2.cmdOn(2000); err != nil {
				t.Fatal(err)
			}
			h2.wantManual(camera, "")
			// 記録の R が消えた（A → D → S のあと D が OBS から消える）: 記録を消して上端の代替。D は K からも外れ、K=[A] → R=A。
			h3 := newHB(t, fbAD)
			h3.toSviaD(1000)
			h3.smc(5000, editMap(h3.mp, func(m *scenemapMap) { delete(m.Scenes, deskScene) }))
			h3.wantLast("", "")
			h3.wantStack("A")
			if _, err := h3.cmdOn(6000); err != nil {
				t.Fatal(err)
			}
			h3.wantManual(camera, "")
		}},
		{"FB-ON-11", func(t *testing.T) {
			// S、auto なのに L も K もない（直接の状態）→ ReasonOnNoReturnTarget。通常の整理では none になり ReasonOnUnmonitored。
			h := newHB(t, fbAD)
			h.m.st.Scene = standby
			h.m.st.StandbyOwner = OwnerAuto
			bs, err := h.cmdOn(2000)
			h.wantInvalid(bs, err, ReasonOnNoReturnTarget)
			if h.m.st.StandbyOwner != OwnerAuto {
				t.Fatalf("持ち主が変わった")
			}
			h2 := newHB(t, fbAD)
			h2.setAuto(standby)
			bs, err = h2.cmdOn(2000)
			h2.wantInvalid(bs, err, ReasonOnUnmonitored)
		}},
		{"FB-ON-12", func(t *testing.T) {
			// none、現在カメラなし / 不明 → ReasonOnUnmonitored。共通条件の不正はそちらを先に返す。
			h := newHB(t, fbAD)
			h.scene(1000, talk)
			bs, err := h.cmdOn(2000)
			h.wantInvalid(bs, err, ReasonOnUnmonitored)
			h.ev(StreamStateChanged{At: at(2100), Streaming: false})
			bs, err = h.cmdOn(2200)
			h.wantInvalid(bs, err, ReasonNotStreaming)
			h2 := newHB(t, fbAD, hbNoStandby())
			h2.scene(1000, talk)
			bs, err = h2.cmdOn(2000)
			h2.wantInvalid(bs, err, ReasonStandbyNotFound)
			// 同じ ON の未完了も、none の監視対象の条件の後。
			h3 := newHB(t, fbAD)
			h3.mustCmd(h3.cmdOn(1000))
			bs, err = h3.cmdOn(1100)
			h3.wantInvalid(bs, err, ReasonSamePending)
		}},
		{"FB-AP-08/v0.3", func(t *testing.T) {
			// ON の生成後に R / H / 待機 UUID / 受付条件が変わる、または none の現在が管理外になる → Reject。manual 化しない。
			// 1: auto/[A]・現在 D の ON のあと、K が変わる（H の写しが違う）。
			h := newHB(t, fbAD)
			h.toDAuto(1000)
			bs := h.mustCmd(h.cmdOn(2000))
			h.m.st.Stack = []string{camera, camera2}
			if r := h.m.Approve(bs[0].BatchID, SetScene{SceneUUID: standby}, OverrideNone{}, at(2100)); r != (Reject{}) {
				t.Fatalf("H が変わった ON = %#v", r)
			}
			// 2: none の現在が管理外になる（UUID・ConfigEpoch は同じ）。
			h2 := newHB(t, fbAD)
			bs = h2.mustCmd(h2.cmdOn(2000))
			h2.smc(2050, editMap(h2.mp, func(m *scenemapMap) {
				c := m.Scenes[camera]
				c.Items = nil
				m.Scenes[camera] = c
			}))
			if r := h2.m.Approve(bs[0].BatchID, SetScene{SceneUUID: standby}, OverrideNone{}, at(2100)); r != (Reject{}) {
				t.Fatalf("管理外になった none の ON = %#v", r)
			}
			h2.wantOwner(OwnerNone, "")
			// 3: 変わらなければ Proceed。
			h3 := newHB(t, fbAD)
			h3.toDAuto(1000)
			bs = h3.mustCmd(h3.cmdOn(2000))
			if r := h3.m.Approve(bs[0].BatchID, SetScene{SceneUUID: standby}, OverrideNone{}, at(2100)); !isProceed(r) {
				t.Fatalf("ON = %#v", r)
			}
			// 4: 別の自動切替の期待が増えたら Reject（自分自身の ON は数えない）。
			h4 := newHB(t, fbAD)
			h4.toDAuto(1000)
			bs = h4.mustCmd(h4.cmdOn(2000))
			h4.m.st.Expectations = append(h4.m.st.Expectations, Expectation{ReqID: 99, Scene: camera, Purpose: PurposeAutoRecover, ConfigEpoch: h4.m.st.ConfigEpoch})
			if r := h4.m.Approve(bs[0].BatchID, SetScene{SceneUUID: standby}, OverrideNone{}, at(2100)); r != (Reject{}) {
				t.Fatalf("切替中の ON = %#v", r)
			}
		}},
	})
}

func TestFBSC_RH(t *testing.T) {
	runHB(t, []hbRow{
		{"FB-SC-04/v0.3", func(t *testing.T) {
			// ON(D;[A]) の期待 → S: manual/D{[A]}、K=[]。L を消す。
			h := newHB(t, fbAD)
			h.onPlain(1000)
			h.wantLast("", "")
		}},
		{"FB-SC-01/v0.3", func(t *testing.T) {
			// F(D;+[A]) → D（待機以外）: auto/[A]、L なし。待機に着いたときだけ L を持つ。
			h := newHB(t, fbAD)
			h.toDAuto(1000)
			h.wantLast("", "")
			f := h.cams(2000, DOWN, DOWN) // D も悪くなり、待機へ
			h.outP(f, "F(S;+D)")
			h.settle(f[0], 2100)
			h.wantStack("A,D")
			h.wantLast(deskScene, "A")
		}},
		{"FB-SC-06/v0.3", func(t *testing.T) {
			// A から F(D;+[A]) と F(S;+[A,D]) の期待があり、S だけが届く: auto/[A,D]。実在した元 A を L、区切り[]。D にいたと推定しない。
			h := newHB(t, fbAD)
			f1 := h.cams(1000, DOWN, OK)
			h.outP(f1, "F(D;+A)")
			p1 := h.approveSet(f1[0], 1100)
			h.completeBatch(f1[0], p1.ReqID, 1200)
			f2 := h.cams(2000, DOWN, DOWN)
			if len(f2) == 0 || pdesc(f2[0]) != "F(S;+A,D)" {
				t.Fatalf("F(S;+A,D) でない: %s", pdescs(f2))
			}
			p2 := h.approveSet(f2[0], 2100)
			h.completeBatch(f2[0], p2.ReqID, 2200)
			h.scene(2300, standby) // D は届かず S だけ
			h.wantStack("A,D")
			h.wantLast(camera, "")
			bs, err := h.cmdOn(3000)
			if err != nil || len(bs) != 0 {
				t.Fatalf("ON = %v %v", bs, err)
			}
			h.wantManual(camera, "")
		}},
		{"FB-SC-14/v0.3", func(t *testing.T) {
			// F(D;+[A]) と F(S;+[A,D]) の期待、SC(D) → SC(S): [A] → [A,D]。実際に直前にいた D を L（区切り[A]）。F(S) の退避元は A だが使わない。
			h := newHB(t, fbAD)
			f1 := h.cams(1000, DOWN, OK)
			h.outP(f1, "F(D;+A)")
			p1 := h.approveSet(f1[0], 1100)
			h.completeBatch(f1[0], p1.ReqID, 1200)
			f2 := h.cams(2000, DOWN, DOWN)
			if len(f2) == 0 || pdesc(f2[0]) != "F(S;+A,D)" {
				t.Fatalf("F(S;+A,D) でない: %s", pdescs(f2))
			}
			p2 := h.approveSet(f2[0], 2100)
			h.completeBatch(f2[0], p2.ReqID, 2200)
			h.scene(2300, deskScene)
			h.wantStack("A")
			h.scene(2400, standby)
			h.wantStack("A,D")
			h.wantLast(deskScene, "A")
			if _, err := h.cmdOn(3000); err != nil {
				t.Fatal(err)
			}
			h.wantManual(deskScene, "A")
		}},
		{"FB-SC-16", func(t *testing.T) {
			// ON が無効にした F の期待 → 待機以外に到着: 全解除（none）、到着先名と押し直しの last_error。SceneEpoch 不変、再送なし。
			want := "「待機へ切替」の前に送った切替が届いたため、「" + nameOf(deskScene) + "」に移りました。待機にするには、もう一度「待機へ切替」を押してください。"
			h := newHB(t, fbAD)
			h.toSAD(1000)
			h.m.st.Expectations = []Expectation{{ReqID: 77, Scene: deskScene, Purpose: PurposeAutoFail, ConfigEpoch: h.m.st.ConfigEpoch,
				Plan: ArrivalPlan{Plan: Plan{Kind: PlanEscape, Target: deskScene, Append: []string{camera}}}}}
			e := h.m.st.SceneEpoch
			bs, err := h.cmdOn(2000)
			if err != nil || len(bs) != 0 {
				t.Fatalf("ON = %v %v", bs, err)
			}
			if !h.m.st.Expectations[0].Plan.DisabledByOn {
				t.Fatalf("ON の印がない")
			}
			h.scene(2100, deskScene)
			h.wantOwner(OwnerNone, "")
			h.wantStack("")
			h.wantRest("")
			if h.m.st.SceneEpoch != e {
				t.Fatalf("SceneEpoch が進んだ")
			}
			if le := h.m.Snapshot().LastError; le == nil || le.Msg != want {
				t.Fatalf("last_error = %+v, want %q", le, want)
			}
			// 古い ConfigEpoch の期待でも ON の印で通知する。
			h2 := newHB(t, fbAD)
			h2.toSAD(1000)
			h2.m.st.Expectations = []Expectation{{ReqID: 77, Scene: deskScene, Purpose: PurposeAutoFail, ConfigEpoch: h2.m.st.ConfigEpoch - 1,
				Plan: ArrivalPlan{Plan: Plan{Kind: PlanEscape, Target: deskScene, Append: []string{camera}}}}}
			if _, err := h2.cmdOn(2000); err != nil {
				t.Fatal(err)
			}
			h2.scene(2100, deskScene)
			if le := h2.m.Snapshot().LastError; le == nil || le.Msg != want {
				t.Fatalf("古い世代の last_error = %+v", le)
			}
			// 無効化した F が待機へ届くなら manual・R・H を保つ。通知もしない。
			h3 := newHB(t, fbAD)
			h3.toSAD(1000)
			h3.m.st.Expectations = []Expectation{{ReqID: 77, Scene: standby, Purpose: PurposeAutoFail, ConfigEpoch: h3.m.st.ConfigEpoch,
				Plan: ArrivalPlan{Plan: Plan{Kind: PlanEscape, Target: standby, Append: []string{camera}}}}}
			if _, err := h3.cmdOn(2000); err != nil {
				t.Fatal(err)
			}
			h3.scene(2100, standby)
			h3.wantManual(camera, "")
			h3.wantNoErr()
		}},
		{"FB-SC-17", func(t *testing.T) {
			// 古い ConfigEpoch の F(S) が待機へ届く、既存 K=[A,D]: K 追加なし、L なし。次の ON は代替の D・H=[A]。
			h := newHB(t, fbAD)
			h.setAuto(standby, camera, deskScene)
			h.m.st.Last = &lastScene{R: camera}
			h.m.st.Expectations = []Expectation{{ReqID: 5, Scene: standby, Purpose: PurposeAutoFail, ConfigEpoch: h.m.st.ConfigEpoch - 1,
				Plan: ArrivalPlan{Plan: Plan{Kind: PlanEscape, Target: standby, Append: []string{camera, deskScene, camera2}}}}}
			h.scene(2000, standby)
			h.wantStack("A,D")
			h.wantLast("", "")
			if _, err := h.cmdOn(3000); err != nil {
				t.Fatal(err)
			}
			h.wantManual(deskScene, "A")
		}},
		{"FB-SC-18", func(t *testing.T) {
			// OFF の承認後に H=[A,C] の最下段 A を削除、R=D への一致到着: 現 H=[C] を K へ移し auto。期待の写しの A を復活させない。
			h := newHB(t, fbAD, hbMapEdit(addSceneCs))
			h.directManual(deskScene, camera, sceneC)
			bs := h.mustCmd(h.cmdOff(2000))
			if len(bs) != 1 || bs[0].Purpose != PurposeStandbyOffMonitored || letters(bs[0].Plan.Rest) != "A,C" {
				t.Fatalf("OFF(D;[A,C]) でない: %s", pdescs(bs))
			}
			h.approveSetAll(bs[0], 2100)
			h.smc(2200, editMap(h.mp, func(m *scenemapMap) { delete(m.Scenes, camera) }))
			h.wantRest("C") // H の元の削除は要素だけ外す
			h.wantOwner(OwnerManual, deskScene)
			h.ev(SceneRequestDone{At: at(2300), ReqID: h.m.st.Expectations[0].ReqID, Result: RequestOK})
			h.ev(BatchDone{At: at(2310), BatchID: bs[0].BatchID, Result: BatchCompleted})
			h.scene(2400, deskScene)
			h.wantOwner(OwnerAuto, sceneC)
			h.wantStack("C")
			h.wantRest("")
		}},
		{"FB-SC-19", func(t *testing.T) {
			// owner が manual でない、旧 OFF の一致到着（古い ConfigEpoch も含む）: 照合だけ。所有権・R・H・K に作用なし。
			// manual が解かれたあとに別の auto（待機で K=[A]）になっている状態で OFF の期待が届く。旧実装（無条件の全解除）なら none になる。
			for _, stale := range []bool{false, true} {
				h := newHB(t, fbAD)
				h.onPlain(1000)
				h.setStates(OK, OK)
				bs := h.mustCmd(h.cmdOff(3000))
				h.approveSetAll(bs[0], 3100)
				if stale {
					h.m.st.ConfigEpoch++
				}
				h.setAuto(standby, camera) // manual が解かれ、待機の auto/[A] に変わっている（直接）
				h.ev(SceneRequestDone{At: at(3200), ReqID: h.m.st.Expectations[0].ReqID, Result: RequestOK})
				h.scene(3300, deskScene)
				h.wantOwner(OwnerAuto, camera)
				h.wantStack("A")
				h.wantRest("")
				h.wantNoExpectations()
			}
		}},
	})
}

func TestFBOFF_RH(t *testing.T) {
	runHB(t, []hbRow{
		{"FB-OFF-01/v0.3", func(t *testing.T) {
			// manual/D{[A]}、D が戻る方向で可 → OFF(D;[A]): D 到着で現 H=[A] を K へ移し auto。A も可なら以後 R(A;[])。
			h := newHB(t, fbAD)
			h.onPlain(1000)
			h.setStates(OK, OK)
			bs := h.mustCmd(h.cmdOff(3000))
			h.outP(bs, "M(D)")
			h.wantManual(deskScene, "A")
			out := h.settle(bs[0], 3100)
			h.wantScene(deskScene)
			h.outP(out, "R(A)")
			h.wantOwner(OwnerAuto, camera)
			h.wantStack("A")
			h.wantRest("")
			h.settle(out[0], 3500)
			h.wantScene(camera)
			h.wantOwner(OwnerNone, "")
			h.wantStack("")
		}},
		{"FB-OFF-01/A_bad", func(t *testing.T) {
			// 同、D は入れるが A は悪い: D で auto/[A] を保つ。
			h := newHB(t, fbAD)
			h.onPlain(1000)
			bs := h.mustCmd(h.cmdOff(3000))
			h.settle(bs[0], 3100)
			h.wantScene(deskScene)
			h.wantOwner(OwnerAuto, camera)
			h.wantStack("A")
			h.wantRest("")
		}},
		{"FB-OFF-02/v0.3", func(t *testing.T) {
			// manual/D{[A]}、D 不可、D の列の次 T（画像）が可、T は H 外 → OFF(T;H+[D])。到着で現 H に D を足して auto/[A,D]。移動を通知。
			h := newHB(t, hbFB(fbRow(camera, deskScene), fbRow(deskScene, talk)))
			h.onPlain(1000)
			h.setStates(DOWN, DOWN)
			bs := h.mustCmd(h.cmdOff(3000))
			h.outP(bs, "M(T)")
			if bs[0].Plan.Plan.Kind != PlanEscape || letters(bs[0].Plan.Plan.Append) != "D" || letters(bs[0].Plan.Rest) != "A" {
				t.Fatalf("計画 = %+v", bs[0].Plan)
			}
			h.wantManual(deskScene, "A")
			h.settle(bs[0], 3100)
			h.wantScene(talk)
			h.wantOwner(OwnerAuto, camera)
			h.wantStack("A,D")
			want := "「" + nameOf(deskScene) + "」の回線が良くないため、「" + nameOf(talk) + "」に移りました。良くなったら自動で戻ります。"
			if le := h.m.Snapshot().LastError; le == nil || le.Msg != want {
				t.Fatalf("last_error = %+v, want %q", le, want)
			}
		}},
		{"FB-OFF-03/v0.3", func(t *testing.T) {
			// manual/D{[A]}、D 不良、S が最初の可候補 → 切替なしで auto/[A,D]（200）。L=D・区切り[A]を継承、待機のまま自動復帰待ちを通知。
			h := newHB(t, fbAD)
			h.onPlain(1000)
			h.setStates(DOWN, DOWN)
			bs, err := h.cmdOff(3000)
			if err != nil || len(bs) != 0 {
				t.Fatalf("OFF = %v %v, want [] / nil", bs, err)
			}
			h.wantScene(standby)
			h.wantOwner(OwnerAuto, camera)
			h.wantStack("A,D")
			h.wantRest("")
			h.wantLast(deskScene, "A")
			want := "「" + nameOf(deskScene) + "」の回線が良くないため、待機のまま、良くなったら自動で戻ります。"
			if le := h.m.Snapshot().LastError; le == nil || le.Msg != want || !le.At.Equal(at(3000)) {
				t.Fatalf("last_error = %+v, want %q", le, want)
			}
		}},
		{"FB-OFF-03/wait", func(t *testing.T) {
			// D は OK だが、OK のカメラの非表示の記録が残っていて入れない（健康以外）: 「にまだ戻れないため」の形。不調と断定しない。
			h := newHB(t, fbAD)
			h.onPlain(1000)
			h.setStates(DOWN, OK)
			h.yOff()
			h.seedH(ky)
			bs, err := h.cmdOff(3000)
			if err != nil || len(bs) != 0 {
				t.Fatalf("OFF = %v %v", bs, err)
			}
			h.wantStack("A,D")
			want := "「" + nameOf(deskScene) + "」にまだ戻れないため、待機のまま、戻れるようになったら自動で戻ります。"
			if le := h.m.Snapshot().LastError; le == nil || le.Msg != want {
				t.Fatalf("last_error = %+v, want %q", le, want)
			}
		}},
		{"FB-OFF-04/v0.3", func(t *testing.T) {
			// manual/D{[A]}、途中の T が可（H 外）: T は終端。到着で現 H に D を足して auto、代替先への移動を通知。
			h := newHB(t, hbFB(fbRow(camera, deskScene), fbRow(deskScene, talk), fbRow(talk, camera2)))
			h.onPlain(1000)
			h.setStates(DOWN, DOWN)
			bs := h.mustCmd(h.cmdOff(3000))
			h.outP(bs, "M(T)")
			h.settle(bs[0], 3100)
			h.wantScene(talk)
			h.wantStack("A,D")
		}},
		{"FB-OFF-05/v0.3", func(t *testing.T) {
			// manual/T{[A]}、T 存在 → StandbyOffOther[SetScene(T)]: 再起動なし。到着で auto/[A]、A が入れれば通常復帰。
			h := newHB(t, fbAD)
			h.setAuto(talk, camera)
			bs := h.mustCmd(h.cmdOn(1000))
			h.settle(bs[0], 1100)
			h.wantManual(talk, "A")
			bs = h.mustCmd(h.cmdOff(2000))
			if len(bs) != 1 || bs[0].Purpose != PurposeStandbyOffOther || len(bs[0].Actions) != 1 ||
				bs[0].Actions[0] != (SetScene{SceneUUID: talk}) || letters(bs[0].Plan.Rest) != "A" {
				t.Fatalf("OFF(T) でない: %+v", bs)
			}
			out := h.settle(bs[0], 2100)
			h.wantScene(talk)
			h.outP(out, "R(A)") // A は健康。画像終端から戻る既存の auto の規則
			h.wantOwner(OwnerAuto, camera)
			h.wantStack("A")
			// H 空なら none。
			h2 := newHB(t, fbAD)
			h2.directManual(talk)
			bs = h2.mustCmd(h2.cmdOff(2000))
			h2.settle(bs[0], 2100)
			h2.wantOwner(OwnerNone, "")
		}},
		{"FB-OFF-06/v0.3", func(t *testing.T) {
			// manual/D{[A]}、auto_enabled=false、D 不良・待ちあり → OFF(D): 入場の健康条件を無視、到着で R・H・L を消し none。
			h := newHB(t, fbAD, hbAutoOff())
			h.directManual(deskScene, camera)
			h.setStates(DOWN, DOWN)
			h.yOff()
			h.seedH(ky)
			bs := h.mustCmd(h.cmdOff(2000))
			h.outP(bs, "M(D)")
			h.settle(bs[0], 2100)
			h.wantScene(deskScene)
			h.wantOwner(OwnerNone, "")
			h.wantStack("")
			h.wantRest("")
			h.wantLast("", "")
		}},
		{"FB-OFF-08/v0.3", func(t *testing.T) {
			// manual/D{[A]}、D の UUID は存在（OBS で改名）→ OFF: 到着で現 H があれば auto。
			h := newHB(t, fbAD)
			h.onPlain(1000)
			h.smc(1500, editMap(h.mp, func(m *scenemapMap) {
				c := m.Scenes[deskScene]
				c.Name = "Renamed"
				m.Scenes[deskScene] = c
			}))
			h.wantManual(deskScene, "A")
			bs := h.mustCmd(h.cmdOff(2000))
			h.outP(bs, "M(D)")
			h.settle(bs[0], 2100)
			h.wantOwner(OwnerAuto, camera)
			h.wantStack("A")
		}},
		{"FB-OFF-10", func(t *testing.T) {
			// ON 特例のあと、DisabledByOn の自動期待が残る間の OFF → ReasonSwitchInProcess。Immediate も送出もしない。R・H は保つ。
			h := newHB(t, fbAD)
			h.toSviaD(1000)
			r := h.cams(8000, OK, OK)
			sc := h.showAll(r[0], 8100)
			h.outP(sc, "R(A)")
			p := h.approveSet(sc[0], 8800)
			if _, err := h.cmdOn(8900); err != nil {
				t.Fatal(err)
			}
			h.wantManual(deskScene, "A")
			h.setStates(DOWN, DOWN) // D が不良なら Immediate になる状況
			bs, err := h.cmdOff(9000)
			h.wantInvalid(bs, err, ReasonSwitchInProcess)
			h.wantManual(deskScene, "A")
			h.wantNoErr()
			// 古い ConfigEpoch の期待でも断る。
			h.m.st.Expectations[0].ConfigEpoch--
			bs, err = h.cmdOff(9100)
			h.wantInvalid(bs, err, ReasonSwitchInProcess)
			// 期待が消えたら（SRD Error）押し直せる。
			h.ev(SceneRequestDone{At: at(9200), ReqID: p.ReqID, Result: RequestError})
			h.wantNoExpectations()
			if _, err = h.cmdOff(9300); err != nil {
				t.Fatalf("押し直し: %v", err)
			}
		}},
		{"FB-OFF-11", func(t *testing.T) {
			// manual/D{[A]}、D 不可、D の列が D→A で A が戻る方向で可 → OFF(A;[])。H 内へは戻る方向の Restart・待ちを付け、到着時 H を切り詰め none。
			// 代替先の通知に自動復帰の約束を付けない。
			h := newHB(t, hbFB(fbRow(deskScene, camera)))
			h.directManual(deskScene, camera)
			h.seedH(kx)
			h.setStates(OK, DOWN) // D（s）は不良、A（m と s）は m が OK で s が悪い hide（隠した記録で逆向きの待ちなし）
			bs := h.mustCmd(h.cmdOff(2000))
			if len(bs) != 1 || bs[0].Plan.Plan.Kind != PlanReturn || bs[0].Plan.Plan.Target != camera {
				t.Fatalf("OFF(A) でない: %s", pdescs(bs))
			}
			if _, ok := bs[0].Actions[0].(RestartMedia); !ok {
				t.Fatalf("H 内候補へ戻る方向の OFF に Restart がない: %+v", bs[0].Actions)
			}
			h.settle(bs[0], 2100)
			h.wantScene(camera)
			h.wantOwner(OwnerNone, "")
			h.wantStack("")
			want := "「" + nameOf(deskScene) + "」の回線が良くないため、「" + nameOf(camera) + "」に移りました。"
			if le := h.m.Snapshot().LastError; le == nil || le.Msg != want {
				t.Fatalf("last_error = %+v, want %q", le, want)
			}
		}},
		{"FB-OFF-12", func(t *testing.T) {
			// manual/D{[A]}、D/C 不可、D の列が D→C→S（Immediate）→ auto/[A,D,C]、L=D・区切り[A]。次の ON は manual/D{[A]}。C を戻り先にしない。
			h := newHB(t, hbFB(fbRow(camera, deskScene), fbRow(deskScene, sceneC)), hbMapEdit(addSceneCs))
			h.onPlain(1000)
			h.setStates(DOWN, DOWN)
			bs, err := h.cmdOff(3000)
			if err != nil || len(bs) != 0 {
				t.Fatalf("OFF = %v %v", bs, err)
			}
			h.wantOwner(OwnerAuto, camera)
			h.wantStack("A,D,C")
			h.wantLast(deskScene, "A")
			bs, err = h.cmdOn(4000)
			if err != nil || len(bs) != 0 {
				t.Fatalf("ON = %v %v", bs, err)
			}
			h.wantManual(deskScene, "A")
		}},
		{"FB-OFF-07/v0.3", func(t *testing.T) {
			// どこにも入れない（直接の状態）: 切替も所有権変更もせず manual・R・H を保ち、警告して押し直せる。
			h := newHB(t, fbAD)
			h.onPlain(1000)
			h.setStates(DOWN, DOWN)
			delete(h.m.st.Map.Scenes, standby)
			h.m.st.StandbyUUID = ""
			bs, err := h.cmdOff(3000)
			h.wantInvalid(bs, err, ReasonOffNoTarget)
			h.wantErrContains("切替先が OBS にないため、待機のままです")
			h.wantManual(deskScene, "A")
		}},
	})
}

func TestFBAP_RH(t *testing.T) {
	last := func(b Batch) Action { return b.Actions[len(b.Actions)-1] }
	runHB(t, []hbRow{
		{"FB-AP-13", func(t *testing.T) {
			// OFF の生成後に H が変わる → Reject。DisabledByOn の期待が残っても Reject。自分の OFF は数えない。
			h := newHB(t, fbAD)
			h.onPlain(1000)
			h.setStates(OK, OK)
			bs := h.mustCmd(h.cmdOff(3000))
			if r := h.m.Approve(bs[0].BatchID, last(bs[0]), OverrideNone{}, at(3100)); !isProceed(r) {
				t.Fatalf("自分の OFF を数えた: %#v", r)
			}
			h2 := newHB(t, fbAD)
			h2.onPlain(1000)
			h2.setStates(OK, OK)
			bs = h2.mustCmd(h2.cmdOff(3000))
			h2.m.st.Rest = []string{camera2}
			if r := h2.m.Approve(bs[0].BatchID, last(bs[0]), OverrideNone{}, at(3100)); r != (Reject{}) {
				t.Fatalf("H が変わった OFF = %#v", r)
			}
			h3 := newHB(t, fbAD)
			h3.onPlain(1000)
			h3.setStates(OK, OK)
			bs = h3.mustCmd(h3.cmdOff(3000))
			h3.m.st.Expectations = []Expectation{{ReqID: 50, Scene: camera, Purpose: PurposeAutoRecover, ConfigEpoch: h3.m.st.ConfigEpoch,
				Plan: ArrivalPlan{DisabledByOn: true, EffectsDisabled: true}}}
			if r := h3.m.Approve(bs[0].BatchID, last(bs[0]), OverrideNone{}, at(3100)); r != (Reject{}) {
				t.Fatalf("DisabledByOn が残る OFF = %#v", r)
			}
		}},
		{"FB-AP-12/v0.3", func(t *testing.T) {
			// H 内候補へ戻る方向の OFF は R と同じ再起動・除外・待ちを付ける。逃がす方向は SetScene のみ（FB-OFF-02）。
			h := newHB(t, hbFB(fbRow(deskScene, camera)))
			h.directManual(deskScene, camera)
			h.seedH(kx)
			h.setStates(OK, DOWN)
			bs := h.mustCmd(h.cmdOff(2000))
			if len(bs) != 1 || len(bs[0].Actions) < 2 {
				t.Fatalf("H 内候補への OFF に Restart がない: %+v", bs)
			}
			if _, ok := bs[0].Actions[0].(RestartMedia); !ok {
				t.Fatalf("先頭が RestartMedia でない: %+v", bs[0].Actions)
			}
		}},
		{"FB-BD-03/v0.3", func(t *testing.T) {
			// manual/D{[A]}、OFF の BatchDone Failed / Rejected、全 OK: manual・R・H を保持、last_error で押し直し案内。
			for _, res := range []BatchResult{BatchFailed, BatchRejected} {
				h := newHB(t, fbAD)
				h.onPlain(1000)
				h.setStates(OK, OK)
				bs := h.mustCmd(h.cmdOff(3000))
				h.bdone(3100, bs[0].BatchID, res, errTest)
				h.wantManual(deskScene, "A")
				if h.m.st.LastError == nil {
					t.Fatalf("last_error がない")
				}
			}
		}},
		{"FB-BD-07", func(t *testing.T) {
			// 防御の直接状態: OFF 生成後に旧自動の遅着で manual が解かれ、承認前の Reject → BD Rejected。
			// 解除で無効になった OFF に印を付け、switch.rejected で遅着の last_error を上書きしない。
			h := newHB(t, fbAD)
			h.onPlain(1000)
			h.setStates(OK, OK)
			bs := h.mustCmd(h.cmdOff(3000))
			h.m.clearOwner() // 遅着による解除（直接）
			h.m.st.LateRelease = true
			h.m.recordError(at(3050), i18n.Text("遅着の知らせ"))
			if r := h.m.Approve(bs[0].BatchID, last(bs[0]), OverrideNone{}, at(3100)); r != (Reject{}) {
				t.Fatalf("OFF = %#v", r)
			}
			h.bdone(3200, bs[0].BatchID, BatchRejected, nil)
			if le := h.m.Snapshot().LastError; le == nil || !strings.Contains(le.Msg, "遅着の知らせ") {
				t.Fatalf("遅着の last_error を上書きした: %+v", le)
			}
		}},
	})
}

func TestFBST_RH(t *testing.T) {
	runHB(t, []hbRow{
		{"FB-ST-17", func(t *testing.T) {
			// manual/D{[A,C]}、H の最下段 A または途中 C の削除: 当該要素だけ H から除き manual/R を保持。SceneEpoch・期待は保持。H 空でも manual 維持。
			for _, drop := range []string{camera, sceneC} {
				h := newHB(t, fbAD, hbMapEdit(addSceneCs))
				h.directManual(deskScene, camera, sceneC)
				h.m.st.Expectations = []Expectation{{ReqID: 3, Scene: talk, Purpose: PurposeStartScene, ConfigEpoch: h.m.st.ConfigEpoch}}
				e := h.m.st.SceneEpoch
				h.smc(2000, editMap(h.mp, func(m *scenemapMap) { delete(m.Scenes, drop) }))
				h.wantOwner(OwnerManual, deskScene)
				want := map[string]string{camera: "C", sceneC: "A"}[drop]
				h.wantRest(want)
				if h.m.st.SceneEpoch != e || len(h.m.st.Expectations) != 1 {
					t.Fatalf("SceneEpoch・期待が変わった: %d %+v", h.m.st.SceneEpoch, h.m.st.Expectations)
				}
			}
			// H が空になっても manual を保つ。
			h := newHB(t, fbAD)
			h.onPlain(1000)
			h.smc(2000, editMap(h.mp, func(m *scenemapMap) { delete(m.Scenes, camera) }))
			h.wantManual(deskScene, "")
			// R の削除は全解除（対照）。
			h2 := newHB(t, fbAD)
			h2.onPlain(1000)
			e := h2.m.st.SceneEpoch
			h2.smc(2000, editMap(h2.mp, func(m *scenemapMap) { delete(m.Scenes, deskScene) }))
			h2.wantOwner(OwnerNone, "")
			h2.wantRest("")
			if h2.m.st.SceneEpoch != e+1 {
				t.Fatalf("R の削除で SceneEpoch が進まない")
			}
		}},
		{"FB-ST-17/tidy", func(t *testing.T) {
			// H の要素が管理外化: H から外す。重複・待機・R・OBS にない要素を含む入力は整理される。
			h := newHB(t, fbAD)
			h.onPlain(1000)
			h.smc(2000, editMap(h.mp, func(m *scenemapMap) {
				c := m.Scenes[camera]
				c.Items = nil
				m.Scenes[camera] = c
			}))
			h.wantManual(deskScene, "")
			h2 := newHB(t, fbAD)
			h2.onPlain(1000)
			h2.m.st.Rest = []string{camera, camera, standby, "uuid-none", camera2, deskScene, camera2}
			h2.m.refine()
			h2.wantRest("A,B")
			// R より上（R を含む）は切り詰める。
			h2.m.st.Rest = []string{camera, deskScene, camera2}
			h2.m.refine()
			h2.wantRest("A")
		}},
		{"FB-ST-18", func(t *testing.T) {
			// 待機以外への到着、または clearOwner の経路で L を消す。auto 無効・停止・人の切替等で旧 R を持ち越さない。
			h := newHB(t, fbAD)
			h.toSviaD(1000)
			h.wantLast(deskScene, "A")
			h.scene(5000, camera) // 待機以外への到着（人の切替）
			h.wantLast("", "")
			h.wantOwner(OwnerNone, "")
			h2 := newHB(t, fbAD)
			h2.toSviaD(1000)
			c := h2.cfg
			c.At = at(5000)
			c.AutoEnabled = false
			h2.ev(c)
			h2.wantLast("", "")
			h3 := newHB(t, fbAD)
			h3.toSviaD(1000)
			h3.ev(StreamStateChanged{At: at(5000), Streaming: false})
			h3.wantLast("", "")
			// 同じ4条件の再接続は L を保持する。
			h4 := newHB(t, fbAD)
			h4.toSviaD(1000)
			h4.ev(OBSDisconnected{At: at(5000)})
			h4.connect(5100, true, standby, false)
			h4.wantLast(deskScene, "A")
		}},
		{"FB-ST-08/v0.3", func(t *testing.T) {
			// auto_enabled=false: manual/D{[A]} は R・H を保持（休止中で自動の判断には使わない）、K=[]。
			h := newHB(t, fbAD)
			h.onPlain(1000)
			c := h.cfg
			c.At = at(5000)
			c.AutoEnabled = false
			h.ev(c)
			h.wantManual(deskScene, "A")
		}},
	})
}

func TestFBRH_extra(t *testing.T) {
	runHB(t, []hbRow{
		{"FB-BD-07/not_late", func(t *testing.T) {
			// 遅着以外の原因（OFF の Restart 待ちの間に待機シーンを改名し、地図の更新で manual が解かれる）の却下は、利用者に知らせる。
			h := newHB(t, fbAD)
			h.onPlain(1000)
			h.setStates(OK, OK)
			bs := h.mustCmd(h.cmdOff(3000))
			h.smc(3050, editMap(h.mp, func(m *scenemapMap) {
				c := m.Scenes[standby]
				c.Name = "Renamed-Standby"
				m.Scenes[standby] = c
			}))
			h.wantOwner(OwnerNone, "")
			h.wantNoErr()
			if r := h.m.Approve(bs[0].BatchID, bs[0].Actions[len(bs[0].Actions)-1], OverrideNone{}, at(3100)); r != (Reject{}) {
				t.Fatalf("OFF = %#v", r)
			}
			h.bdone(3200, bs[0].BatchID, BatchRejected, nil)
			if le := h.m.Snapshot().LastError; le == nil || !le.At.Equal(at(3200)) {
				t.Fatalf("却下が知らされていない: %+v", le)
			}
		}},
		{"FB-OFF-02/wait_end", func(t *testing.T) {
			// manual/D{[B]}、D は OK だが非表示の記録が残って入れない（健康以外）、D の列の次 B は H 内で入れる → OFF(B)（B は m だけが映る）。
			// 「にまだ戻れないため」の形で、H が空になるので「自動で戻ります」を付けない。
			h := newHB(t, hbFB(fbRow(deskScene, camera2)))
			h.directManual(deskScene, camera2)
			h.yOff()
			h.seedH(ky)
			bs := h.mustCmd(h.cmdOff(2000))
			if len(bs) != 1 || bs[0].Plan.Plan.Kind != PlanReturn || bs[0].Plan.Plan.Target != camera2 || bs[0].Plan.OffNote != OffNoteWait {
				t.Fatalf("OFF(A) でない: %s %+v", pdescs(bs), bs[0].Plan)
			}
			h.wantNoErr() // 送出だけでは移動を知らせない
			h.settle(bs[0], 2100)
			h.wantScene(camera2)
			h.wantOwner(OwnerNone, "")
			want := "「" + nameOf(deskScene) + "」にまだ戻れないため、「" + nameOf(camera2) + "」に移りました。"
			if le := h.m.Snapshot().LastError; le == nil || le.Msg != want {
				t.Fatalf("last_error = %+v, want %q", le, want)
			}
		}},
		{"FB-OFF-02/wait_moved", func(t *testing.T) {
			// 同、H 内でない候補 T へ出る（健康以外）: 「にまだ戻れないため、T に移りました。戻れるようになったら自動で戻ります。」
			h := newHB(t, hbFB(fbRow(camera, deskScene), fbRow(deskScene, talk)))
			h.onPlain(1000)
			h.yOff()
			h.seedH(ky)
			h.setStates(DOWN, OK)
			bs := h.mustCmd(h.cmdOff(3000))
			h.outP(bs, "M(T)")
			h.settle(bs[0], 3100)
			want := "「" + nameOf(deskScene) + "」にまだ戻れないため、「" + nameOf(talk) + "」に移りました。戻れるようになったら自動で戻ります。"
			if le := h.m.Snapshot().LastError; le == nil || le.Msg != want {
				t.Fatalf("last_error = %+v, want %q", le, want)
			}
		}},
		{"FB-OFF-02/skip_untenable_H", func(t *testing.T) {
			// D の列の次 A は H 内だが入れない: 飛ばして先へ。A を積み直さず（重複なし）、Immediate で auto/[A,D]、L=D・区切り[A]。
			h := newHB(t, hbFB(fbRow(deskScene, camera)))
			h.directManual(deskScene, camera)
			h.setStates(DOWN, DOWN)
			bs, err := h.cmdOff(2000)
			if err != nil || len(bs) != 0 {
				t.Fatalf("OFF = %v %v", bs, err)
			}
			h.wantOwner(OwnerAuto, camera)
			h.wantStack("A,D")
			h.wantLast(deskScene, "A")
		}},
		{"FB-OFF-emit_and_fail", func(t *testing.T) {
			// 送出・失敗で移動を知らせない。失敗は既存の失敗通知で、manual・R・H を保つ。
			h := newHB(t, hbFB(fbRow(camera, deskScene), fbRow(deskScene, talk)))
			h.onPlain(1000)
			h.setStates(DOWN, DOWN)
			bs := h.mustCmd(h.cmdOff(3000))
			h.outP(bs, "M(T)")
			h.wantNoErr()
			p := h.approveSet(bs[0], 3100)
			h.failBatch(bs[0], p.ReqID, 3200)
			h.wantManual(deskScene, "A")
			if le := h.m.Snapshot().LastError; le == nil || strings.Contains(le.Msg, "に移りました") {
				t.Fatalf("失敗なのに移動を知らせた: %+v", le)
			}
		}},
		{"FB-ST-03/manual_H", func(t *testing.T) {
			// 同じ4条件の再接続は manual の R・H を保つ。コレクションが違えば全解除。
			h := newHB(t, fbAD)
			h.onPlain(1000)
			h.ev(OBSDisconnected{At: at(5000)})
			h.connect(5100, true, standby, false)
			h.wantManual(deskScene, "A")
			h2 := newHB(t, fbAD)
			h2.onPlain(1000)
			h2.ev(OBSDisconnected{At: at(5000)})
			h2.mp.Collection = "collection-y"
			h2.connect(5100, true, standby, false)
			h2.wantOwner(OwnerNone, "")
			h2.wantRest("")
		}},
		{"FB-ST-06/manual_H", func(t *testing.T) {
			// scene_fallbacks の変更だけでは R・H を捨てない。OFF は新しい列を使う（D の行き先が変わる）。
			h := newHB(t, fbAD)
			h.onPlain(1000)
			c := h.cfg
			c.At = at(5000)
			c.SceneFallbacks = []FallbackRow{fbRow(camera, deskScene), fbRow(deskScene, talk)}
			h.ev(c)
			h.wantManual(deskScene, "A")
			h.setStates(DOWN, DOWN)
			bs := h.mustCmd(h.cmdOff(6000))
			h.outP(bs, "M(T)") // 新しい列（D → T）
		}},
	})
}

var _ = scenemap.StateOK
