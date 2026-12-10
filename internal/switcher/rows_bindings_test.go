package switcher

import (
	"fmt"
	"slices"
	"testing"

	"github.com/teru358/irl-live-keeper/internal/scenemap"
)

// SI-15: 結び付き（SceneBindings）と UUID での比べ（表 docs/superpowers/plans/2026-12-10-switcher-table-bindings.md v0.2 の §8）。
// SB-SQ-01〜11b は各々独立した試験で、名前に行の番号を入れる。
// fixture は 0c の hb（接続・配信中、auto 有効、A=Camera、D=Desk、S=Standby、行 A→D）に、最初から結び付きを持たせたもの。

const (
	standbyNew = "uuid-standby-new" // OBS で作り直した「Standby」（別の UUID）
	deskNew    = "uuid-desk-new"    // 同じく「Desk」
	cameraNew  = "uuid-camera-new"  // 同じく「Camera」
	nmStandby  = "待機R"              // OBS で改名した新しい名前
	nmDesk     = "机R"
	nmCamera   = "カメラR"
)

// bnd は (名前, UUID) の並びから結び付きを作る。
func bnd(kv ...string) SceneBindings {
	b := SceneBindings{Bindings: map[string]string{}}
	for i := 0; i+1 < len(kv); i += 2 {
		b.Bindings[kv[i]] = kv[i+1]
	}
	return b
}

// unres は引けない名前を足した複製を返す。
func (b SceneBindings) unres(names ...string) SceneBindings {
	c := SceneBindings{Bindings: cloneMap(b.Bindings), Unresolvable: cloneMap(b.Unresolvable)}
	if c.Unresolvable == nil {
		c.Unresolvable = map[string]struct{}{}
	}
	for _, n := range names {
		c.Unresolvable[n] = struct{}{}
	}
	return c
}

func bp(b SceneBindings) *SceneBindings { return &b }

var (
	baseBind = bnd("Standby", standby, "Camera", camera, "Desk", deskScene, "Camera2", camera2)
	newBind  = bnd(nmStandby, standby, nmCamera, camera, nmDesk, deskScene, "Camera2", camera2)
)

type sb struct{ *hb }

// newSB は 0c の既定（行 A→D）で、最初から結び付き（baseBind）を持つ。
func newSB(t *testing.T, opts ...hbOpt) *sb {
	t.Helper()
	s := &sb{newHB(t, append([]hbOpt{fbAD}, opts...)...)}
	s.ev(SceneMapChanged{At: at(10), Map: cloneTestMap(s.m.st.Map), SceneBindings: bp(baseBind)})
	if !sameBindings(s.m.st.SceneBindings, baseBind) {
		t.Fatalf("前提: 結び付きが入っていない: %+v", s.m.st.SceneBindings)
	}
	return s
}

func nameScene(m *scenemap.Map, uuid, name string) {
	c := m.Scenes[uuid]
	c.Name = name
	m.Scenes[uuid] = c
}

// renamedMap は OBS で Standby・Camera・Desk を改名した今の地図。recreate なら古い名前で別の UUID のシーンを作り直す。
func (s *sb) renamedMap(recreate bool) *scenemap.Map {
	m := cloneTestMap(s.m.st.Map)
	nameScene(m, standby, nmStandby)
	nameScene(m, camera, nmCamera)
	nameScene(m, deskScene, nmDesk)
	if recreate {
		m.Scenes[standbyNew] = scenemap.Container{Name: "Standby"}
		m.Scenes[deskNew] = scenemap.Container{Name: "Desk"}
		m.Scenes[cameraNew] = scenemap.Container{Name: "Camera"}
	}
	return m
}

// cfgRenamed は書けた改名の設定（新しい名前、同じ内容）。
func (s *sb) cfgRenamed(ms int) ScenesConfigured {
	c := s.cfg
	c.At = at(ms)
	c.Standby = nmStandby
	c.SceneFallbacks = []FallbackRow{{Scene: nmCamera, Fallback: nmDesk}}
	return c
}

func (s *sb) mapB(ms int, m *scenemap.Map, b *SceneBindings) []Batch {
	s.t.Helper()
	return s.ev(SceneMapChanged{At: at(ms), Map: m, SceneBindings: b})
}

func (s *sb) mapNow() *scenemap.Map { return cloneTestMap(s.m.st.Map) }

// cfgB は最初の設定に mod を当てて、結び付き b を添えて渡す。
func (s *sb) cfgB(ms int, mod func(*ScenesConfigured), b *SceneBindings) []Batch {
	s.t.Helper()
	c := s.cfg
	c.At = at(ms)
	c.SceneBindings = b
	if mod != nil {
		mod(&c)
	}
	return s.ev(c)
}

func (s *sb) cfgEv(c ScenesConfigured, b *SceneBindings) []Batch {
	s.t.Helper()
	c.SceneBindings = b
	return s.ev(c)
}

// own は持ち主・履歴・世代・期待・未完了のバッチの要約。
func (s *sb) own() string {
	st := &s.m.st
	var pend []int
	for id := range st.Pending {
		pend = append(pend, id)
	}
	slices.Sort(pend)
	return fmt.Sprintf("owner=%v R=%q K=%v H=%v L=%+v cfg=%d scene=%d pend=%v exp=%d", st.StandbyOwner, st.ReturnScene, st.Stack,
		st.Rest, st.Last, st.ConfigEpoch, st.SceneEpoch, pend, len(st.Expectations))
}

func (s *sb) wantOwn(want string) {
	s.t.Helper()
	if got := s.own(); got != want {
		s.t.Fatalf("状態:\n got  %s\n want %s", got, want)
	}
}

// setScenes は列にある SetScene の行き先。
func setScenes(bs []Batch) []string {
	var out []string
	for _, b := range bs {
		for _, a := range b.Actions {
			if x, ok := a.(SetScene); ok {
				out = append(out, x.SceneUUID)
			}
		}
	}
	return out
}

// noSetTo は列のどの SetScene も uuids に向いていないことを確かめる。
func (s *sb) noSetTo(bs []Batch, uuids ...string) {
	s.t.Helper()
	for _, u := range setScenes(bs) {
		if slices.Contains(uuids, u) {
			s.t.Fatalf("別の UUID %s への切替が出た: %s", u, pdescs(bs))
		}
	}
}

func (s *sb) wantStandby(uuid string) {
	s.t.Helper()
	if got := s.m.st.StandbyUUID; got != uuid {
		s.t.Fatalf("待機の UUID: got %q, want %q", got, uuid)
	}
	if got := s.m.resolved().Standby; got != uuid {
		s.t.Fatalf("resolved の待機: got %q, want %q", got, uuid)
	}
}

func (s *sb) wantEpoch(cfg int) {
	s.t.Helper()
	if got := s.m.st.ConfigEpoch; got != cfg {
		s.t.Fatalf("ConfigEpoch: got %d, want %d", got, cfg)
	}
}

// sbOwner は持ち主の fixture。x は期待、p は未完了の R(A) のバッチを持つ。
type sbOwner struct {
	name  string
	setup func(s *sb) (pending *Batch)
}

var sbOwners = []sbOwner{
	{"autoでS", func(s *sb) *Batch { s.toSAD(1000); s.wantOwner(OwnerAuto, camera); return nil }},
	{"autoでD", func(s *sb) *Batch { s.toDAuto(1000); s.wantOwner(OwnerAuto, camera); return nil }},
	{"manualでS", func(s *sb) *Batch {
		s.toSAD(1000)
		s.mustCmd(s.cmdOn(2000))
		s.wantOwner(OwnerManual, camera)
		return nil
	}},
	{"autoでS+未完了R(A)", func(s *sb) *Batch {
		s.toSAD(1000)
		r := s.cams(8000, OK, OK)
		sc := s.showAll(r[0], 8100)
		s.outP(sc, "R(A)")
		b := sc[0]
		return &b
	}},
	{"autoでS+R(A)の期待", func(s *sb) *Batch {
		s.toSAD(1000)
		r := s.cams(8000, OK, OK)
		sc := s.showAll(r[0], 8100)
		s.outP(sc, "R(A)")
		s.approveSet(sc[0], 8800)
		if len(s.m.st.Expectations) != 1 {
			s.t.Fatalf("前提の期待: %+v", s.m.st.Expectations)
		}
		return nil
	}},
}

// ---- SB-SQ-01 ----

func TestSB_SQ01_RenameKeepsOwner(t *testing.T) {
	for _, o := range sbOwners {
		t.Run(o.name, func(t *testing.T) {
			s := newSB(t)
			pb := o.setup(s)
			before := s.own()
			// 書く前: OBS で改名され、旧名の別シーンが作られた。地図は旧名のまま、表は同じ UUID。
			bs := s.mapB(9000, s.renamedMap(true), bp(baseBind))
			s.noSetTo(bs, standbyNew, deskNew, cameraNew)
			s.wantOwn(before)
			s.wantStandby(standby)
			// 書けた設定: 新しい名前、同じ UUID の表。
			bs = s.cfgEv(s.cfgRenamed(9100), bp(newBind))
			s.noSetTo(bs, standbyNew, deskNew, cameraNew)
			s.wantOwn(before)
			s.wantStandby(standby)
			if s.m.st.Standby != nmStandby || s.m.st.Fallbacks[0].Scene != nmCamera || s.m.st.Fallbacks[0].Fallback != nmDesk {
				t.Fatalf("名前が新しくなっていない: %q %+v", s.m.st.Standby, s.m.st.Fallbacks)
			}
			if got := s.m.resolved().Next[camera]; got != deskScene {
				t.Fatalf("A→D: %q", got)
			}
			// 必要な Tick と Approve でも同じ UUID を使う。
			s.noSetTo(s.ev(Tick{At: at(9200)}), standbyNew, deskNew, cameraNew)
			s.wantOwn(before)
			if pb != nil {
				if r := s.m.Approve(pb.BatchID, SetScene{SceneUUID: camera}, OverrideNone{}, at(9300)); !isProceed(r) {
					t.Fatalf("改名のあとの Approve = %#v, want Proceed", r)
				}
			}
			if len(s.m.st.Expectations) == 1 && s.m.st.Expectations[0].Plan.EffectsDisabled {
				t.Fatalf("期待の作用が無効になった")
			}
		})
	}
}

// ---- SB-SQ-01a ----

func TestSB_SQ01a_SameConfigAfterMapRename(t *testing.T) {
	s := newSB(t)
	s.setup01a()
	before := cloneState(s.m.st)
	bs := s.cfgB(9150, nil, bp(baseBind)) // 古い名前のまま・同じ表・同じ設定
	if len(bs) != 0 {
		t.Fatalf("出力が出た: %s", pdescs(bs))
	}
	if d := diffState(s.m.st, before); d != "" {
		t.Fatalf("状態が変わった:%s", d)
	}
}

func (s *sb) setup01a() {
	s.toSAD(1000)
	r := s.cams(8000, OK, OK)
	sc := s.showAll(r[0], 8100)
	s.outP(sc, "R(A)")
	s.mapB(9000, s.renamedMap(true), bp(baseBind))
}

// ---- SB-SQ-01b ----

func TestSB_SQ01b_CamerasChangeBetween(t *testing.T) {
	s := newSB(t)
	s.toSAD(1000)
	r := s.cams(8000, OK, OK)
	sc := s.showAll(r[0], 8100)
	s.outP(sc, "R(A)")
	pb := sc[0]
	s.mapB(9000, s.renamedMap(true), bp(baseBind))
	before := s.own()
	extra := func(c *ScenesConfigured) { c.Cameras = append(slices.Clone(c.Cameras), cam("extra")) }
	s.cfgB(9150, extra, bp(baseBind)) // 古い名前のまま・同じ表でカメラだけ変える
	s.wantEpoch(1 + 1)
	if got := s.own(); got == before { // ConfigEpoch だけが違う
		t.Fatalf("ConfigEpoch が進んでいない")
	}
	s.wantOwner(OwnerAuto, camera)
	s.wantStack("A,D")
	if r := s.m.Approve(pb.BatchID, SetScene{SceneUUID: camera}, OverrideNone{}, at(9200)); !isReject(r) {
		t.Fatalf("旧い世代の Approve = %#v, want Reject", r)
	}
	// 書けた設定（変更後のカメラを保つ）。世代はもう進まない。
	c := s.cfgRenamed(9300)
	extra(&c)
	s.cfgEv(c, bp(newBind))
	s.wantEpoch(2)
	if len(s.m.st.Cameras) != 3 || s.m.st.Cameras[2].ID != "extra" || s.m.st.Standby != nmStandby {
		t.Fatalf("書けた設定が反映されていない: %+v %q", s.m.st.Cameras, s.m.st.Standby)
	}
	s.wantStandby(standby)
}

// SB-SQ-01b の続き: 改名とカメラの変更が同じ設定に入ったとき。世代は進むが、待機は同じ UUID なので持ち主は保つ。
func TestSB_SQ01b2_RenameAndCamerasTogether(t *testing.T) {
	s := newSB(t)
	s.toSAD(1000)
	ce := s.m.st.ConfigEpoch
	c := s.cfgRenamed(9000)
	c.Cameras = append(slices.Clone(c.Cameras), cam("extra"))
	s.cfgEv(c, bp(newBind))
	s.wantEpoch(ce + 1)
	s.wantOwner(OwnerAuto, camera)
	s.wantStack("A,D")
	s.wantStandby(standby)
}

func isReject(r ApproveResult) bool { _, ok := r.(Reject); return ok }

// ---- SB-SQ-02 ----

// dupFixture は名前で引くと別の UUID に当たる地図（古い名前の別シーンがあり、元のシーンは改名済み）で、
// 結び付きは元の UUID を指す。
func dupFixture(t *testing.T) *sb {
	s := newSB(t)
	s.mapB(500, s.renamedMap(true), bp(baseBind))
	s.wantStandby(standby)
	return s
}

func TestSB_SQ02_Unresolvable(t *testing.T) {
	t.Run("待機", func(t *testing.T) {
		s := dupFixture(t)
		s.mapB(600, s.mapNow(), bp(baseBind.unres("Standby"))) // Bindings にも同名がある
		s.wantStandby("")
		w := s.m.Snapshot().FallbackWarnings
		if len(w) == 0 || w[len(w)-1].Field != "standby" || w[len(w)-1].Name != "Standby" {
			t.Fatalf("待機の警告がない: %+v", w)
		}
		// 自動の退避: 別 UUID の「Standby」へは行かない。
		bs := s.cams(2000, DOWN, DOWN)
		s.noSetTo(bs, standbyNew, standby)
	})
	t.Run("待機先のscene側", func(t *testing.T) {
		s := dupFixture(t)
		s.mapB(600, s.mapNow(), bp(baseBind.unres("Camera")))
		r := s.m.resolved()
		if _, ok := r.Next[camera]; ok || len(r.Next) != 0 {
			t.Fatalf("引けないのに行が適用されている: %+v", r.Next)
		}
		if !hasWarning(r, 0, "scene", "Camera") {
			t.Fatalf("警告がない: %+v", r.Warnings)
		}
		if got := s.m.Snapshot().FallbackWarnings; !hasWarning(Resolved{Warnings: got}, 0, "scene", "Camera") {
			t.Fatalf("Snapshot の警告がない: %+v", got)
		}
	})
	t.Run("待機先のfallback側と自動・承認・手動OFF", func(t *testing.T) {
		s := dupFixture(t)
		// 引ける間: A が悪いと D へ逃がす。承認の前に Desk が引けなくなれば却下する。
		bs := s.cams(2000, DOWN, OK)
		s.outP(bs, "F(D;+A)")
		s.mapB(2100, s.mapNow(), bp(baseBind.unres("Desk"))) // 別 UUID の「Desk」があっても、名前で引かない
		r := s.m.resolved()
		if len(r.Next) != 0 || !hasWarning(r, 0, "fallback", "Desk") {
			t.Fatalf("fallback が引けないのに適用: %+v %+v", r.Next, r.Warnings)
		}
		if res := s.m.Approve(bs[0].BatchID, SetScene{SceneUUID: deskScene}, OverrideNone{}, at(2200)); !isReject(res) {
			t.Fatalf("Desk が引けなくなった承認 = %#v, want Reject", res)
		}
		// 自動の再判断: D を使わず共通の待機へ。
		nb := s.tick(8000)
		s.noSetTo(nb, deskNew, deskScene)
	})
	t.Run("手動OFF", func(t *testing.T) {
		off := func(b *SceneBindings) []Batch {
			s := dupFixture(t)
			s.standbyOnManual(t)
			s.setStates(DOWN, OK) // A は悪く、D は入れる
			if b != nil {
				s.mapB(1500, s.mapNow(), b)
			}
			bs, _ := s.cmdOff(2000)
			return bs
		}
		// 対照: 引ける表なら D へ逃がす。
		if got := setScenes(off(nil)); !slices.Equal(got, []string{deskScene}) {
			t.Fatalf("対照: 手動 OFF の逃がし先 %v, want [Desk]", got)
		}
		// Desk が引けなければ D にも、名前で当たる別の「Desk」にも行かない。
		bs := off(bp(baseBind.unres("Desk")))
		if got := setScenes(bs); len(got) != 0 {
			t.Fatalf("引けない Desk へ切替が出た: %v", got)
		}
	})
}

func hasWarning(r Resolved, idx int, field, name string) bool {
	return slices.Contains(r.Warnings, NameWarning{Index: idx, Field: field, Name: name})
}

// ---- SB-SQ-02a ----

func TestSB_SQ02a_StartSceneRevalidated(t *testing.T) {
	prep := func(t *testing.T) (*sb, Batch) {
		s := newSB(t, hbStart(deskScene))
		s.ev(StreamStateChanged{At: at(100), Streaming: false})
		bs := s.ev(StreamStateChanged{At: at(200), Streaming: true})
		var sb0 Batch
		for _, b := range bs {
			if b.Purpose == PurposeStartScene {
				sb0 = b
			}
		}
		if sb0.Purpose != PurposeStartScene || !slices.Equal(setScenes([]Batch{sb0}), []string{deskScene}) {
			t.Fatalf("前提: 開始時の切替がない: %s", pdescs(bs))
		}
		return s, sb0
	}
	for _, tc := range []struct {
		name string
		b    SceneBindings
		want bool // Proceed
	}{
		{"引けない名前にする", baseBind.unres("Desk"), false},
		{"別の UUID へ結び直す", bnd("Standby", standby, "Camera", camera, "Desk", standby2, "Camera2", camera2), false},
		{"変えない（同じ内容）", baseBind, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, b := prep(t)
			ce := s.m.st.ConfigEpoch
			bs := s.mapB(300, s.mapNow(), bp(tc.b)) // 地図は同じ・門は同じ
			if s.m.st.ConfigEpoch != ce {
				t.Fatalf("ConfigEpoch が進んだ")
			}
			s.noSetTo(bs, deskScene)
			r := s.m.Approve(b.BatchID, SetScene{SceneUUID: deskScene}, OverrideNone{}, at(400))
			if got := isProceed(r); got != tc.want {
				t.Fatalf("Approve = %#v, Proceed 想定 %v", r, tc.want)
			}
			if !tc.want && s.m.st.StartSceneUUID == deskScene {
				t.Fatalf("StartSceneUUID が古いまま")
			}
		})
	}
}

// ---- SB-SQ-03 ----

func TestSB_SQ03_DuplicateNameByBinding(t *testing.T) {
	const zzz = "uuid-zzz-standby"
	mk := func() *scenemap.Map {
		m := hbMap()
		m.Scenes[zzz] = scenemap.Container{Name: "Standby"} // 同名が2つ。辞書順では uuid-standby が先
		return m
	}
	rows := []FallbackRow{{Scene: "Camera", Fallback: "Standby"}}
	for _, tc := range []struct {
		name string
		b    SceneBindings
		want string
	}{
		{"表なし", SceneBindings{}, standby},
		{"空の結び付き", bnd(), standby},
		{"後の UUID を指定", bnd("Standby", zzz), zzz},
		{"地図にない UUID は名前で引く（D-05）", bnd("Standby", "uuid-gone"), standby},
		{"空の UUID は不明", bnd("Standby", ""), standby},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := ResolveFallbacks(mk(), "Standby", rows, tc.b)
			if r.Standby != tc.want || r.Next[camera] != tc.want {
				t.Fatalf("ResolveFallbacks: %+v, want %s", r, tc.want)
			}
			m := New(Config{})
			m.st.Map = mk()
			m.st.SceneBindings = copyBindings(tc.b)
			if got := m.resolve("Standby"); got != tc.want {
				t.Fatalf("resolve = %q, want %q", got, tc.want)
			}
		})
	}
	t.Run("地図なし", func(t *testing.T) {
		r := ResolveFallbacks(nil, "Standby", rows, bnd("Standby", zzz))
		if r.Known || r.Standby != "" || len(r.Warnings) != 0 {
			t.Fatalf("地図なしで引けた: %+v", r)
		}
		r = ResolveFallbacks(&scenemap.Map{}, "Standby", nil, bnd("Standby", zzz))
		if !r.Known || r.Standby != "" {
			t.Fatalf("空の地図: %+v", r)
		}
	})
	t.Run("Machine の経路", func(t *testing.T) {
		s := newSB(t, hbMapEdit(func(m *scenemap.Map) { m.Scenes[zzz] = scenemap.Container{Name: "Standby"} }))
		s.mapB(500, s.mapNow(), bp(bnd("Standby", zzz, "Camera", camera, "Desk", deskScene)))
		s.wantStandby(zzz)
		if got := s.m.resolved().NextOf(deskScene); got != zzz {
			t.Fatalf("D の先: %q", got)
		}
	})
}

// ---- SB-SQ-04 ----

// dupStandby は「Standby」が2つ（standby と、辞書順で後の zzz）ある fixture。
func dupStandby(t *testing.T, opts ...hbOpt) (*sb, string) {
	const zzz = "uuid-zzz-standby"
	s := newSB(t, append([]hbOpt{hbMapEdit(func(m *scenemap.Map) { m.Scenes[zzz] = scenemap.Container{Name: "Standby"} })}, opts...)...)
	s.mapB(500, s.mapNow(), bp(baseBind))
	s.wantStandby(standby)
	return s, zzz
}

func TestSB_SQ04_BindingsOnlyChange(t *testing.T) {
	t.Run("ScenesConfigured: Bindings だけ変える", func(t *testing.T) {
		s, zzz := dupStandby(t)
		s.toSAD(1000) // 持ち主 auto
		before := s.m.st.ConfigEpoch
		s.cfgB(5000, nil, bp(bnd("Standby", zzz, "Camera", camera, "Desk", deskScene, "Camera2", camera2)))
		s.wantStandby(zzz)
		s.wantEpoch(before + 1) // 既知の UUID の変更は実設定の変更
		s.wantOwner(OwnerNone, "")
	})
	t.Run("ScenesConfigured: Unresolvable の追加と解除", func(t *testing.T) {
		s, _ := dupStandby(t)
		s.cfgB(5000, nil, bp(baseBind.unres("Standby")))
		s.wantStandby("")
		s.cfgB(5100, nil, bp(baseBind)) // 解除。古い表（Bindings なし）に戻らない
		s.wantStandby(standby)
		s.cfgB(5200, nil, bp(bnd("Camera", camera, "Desk", deskScene))) // Standby の結び付きを消すと名前で引く
		s.wantStandby(standby)
	})
	t.Run("SceneMapChanged: sameMap で Bindings だけ変える", func(t *testing.T) {
		s, zzz := dupStandby(t)
		s.toSAD(1000)
		// 記録 x:H の項目を地図の上だけ true にする。reconcile を通れば記録が消えるが、結び付きだけの変更では通らない。
		s.setMap(kx, true)
		ce := s.m.st.ConfigEpoch
		rev := s.m.st.HiddenRevision
		hidden := fmt.Sprint(s.m.st.Hidden)
		if s.entry(kx) == nil {
			t.Fatalf("前提: x の記録がない")
		}
		s.mapB(2500, s.mapNow(), bp(bnd("Standby", zzz, "Camera", camera, "Desk", deskScene, "Camera2", camera2))) // 項目の期待の期限の前
		s.wantStandby(zzz)
		if s.m.st.ConfigEpoch != ce {
			t.Fatalf("地図の入口で ConfigEpoch が進んだ")
		}
		s.wantOwner(OwnerNone, "") // 実待機 UUID の変更で C
		if s.m.st.HiddenRevision != rev || fmt.Sprint(s.m.st.Hidden) != hidden {
			t.Fatalf("隠した項目の記録が変わった: rev %d→%d\n %s\n %s", rev, s.m.st.HiddenRevision, hidden, fmt.Sprint(s.m.st.Hidden))
		}
	})
	t.Run("SceneMapChanged: Unresolvable の追加と解除", func(t *testing.T) {
		s, _ := dupStandby(t)
		s.mapB(5000, s.mapNow(), bp(baseBind.unres("Standby")))
		s.wantStandby("")
		s.mapB(5100, s.mapNow(), bp(baseBind))
		s.wantStandby(standby)
	})
}
