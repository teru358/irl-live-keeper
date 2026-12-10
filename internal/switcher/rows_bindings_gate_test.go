package switcher

import (
	"slices"
	"testing"

	"github.com/teru358/irl-live-keeper/internal/scenemap"
)

// SI-15 の続き: 門との同時入力（SB-SQ-09）、表の置き換え（SB-SQ-10）、再接続（SB-SQ-11）。fixture と部品は rows_bindings_test.go。

const zzzStandby = "uuid-zzz-standby" // 「Standby」と同名で、辞書順で後のシーン

// connB は OBSConnected（配信中、Studio Mode オフ）。
func (s *sb) connB(ms int, m *scenemap.Map, scene string, b *SceneBindings, gate CollectionGate) []Batch {
	s.t.Helper()
	return s.ev(OBSConnected{At: at(ms), Streaming: true, Scene: nameOf(scene), SceneUUID: scene, TransitionMs: ip(300),
		Map: cloneTestMap(m), SceneBindings: b, CollectionGate: gate})
}

// zzzFixture は「Standby」が2つ（standby と zzz）ある fixture。結び付きは standby、zzz へ結び直すのが BΔ。
func zzzFixture(t *testing.T) *sb {
	s := newSB(t, hbMapEdit(func(m *scenemap.Map) { m.Scenes[zzzStandby] = scenemap.Container{Name: "Standby"} }))
	s.mapB(500, s.mapNow(), bp(baseBind))
	s.wantStandby(standby)
	return s
}

var zzzBind = bnd("Standby", zzzStandby, "Camera", camera, "Desk", deskScene, "Camera2", camera2)

// ---- SB-SQ-09 ----

func TestSB_SQ09_BindingsAndGateTogether(t *testing.T) {
	type entry struct {
		name string
		// send は BΔ（結び付きの変更 b）と門 g を同時に渡す。
		send func(s *sb, ms int, b SceneBindings, g CollectionGate) []Batch
	}
	entries := []entry{
		{"SceneMapChanged（地図は同じ）", func(s *sb, ms int, b SceneBindings, g CollectionGate) []Batch {
			return s.ev(SceneMapChanged{At: at(ms), Map: s.mapNow(), SceneBindings: bp(b), CollectionGate: g})
		}},
		{"ScenesConfigured", func(s *sb, ms int, b SceneBindings, g CollectionGate) []Batch {
			c := s.cfg
			c.At = at(ms)
			c.SceneBindings = bp(b)
			c.CollectionGate = g
			return s.ev(c)
		}},
	}
	for _, e := range entries {
		t.Run(e.name+"/閉じる", func(t *testing.T) {
			s := zzzFixture(t)
			s.toSAD(1000)
			ge := s.m.st.GateEpoch
			bs := e.send(s, 5000, zzzBind, GateClosed)
			if len(bs) != 0 {
				t.Fatalf("閉じる入口で出力: %s", pdescs(bs))
			}
			s.wantStandby(zzzStandby) // 最新の結び付きで引く
			if !s.m.gateClosed() || s.m.st.GateEpoch != ge+1 {
				t.Fatalf("門: closed=%v GateEpoch %d→%d", s.m.gateClosed(), ge, s.m.st.GateEpoch)
			}
			s.wantOwner(OwnerNone, "")
		})
		t.Run(e.name+"/閉じる/設定も地図も同値", func(t *testing.T) {
			s := zzzFixture(t)
			s.toSAD(1000)
			ce, ge := s.m.st.ConfigEpoch, s.m.st.GateEpoch
			// 待機に関係ない結び付きの追加（BΔ）と門の閉じを同時に。
			bs := e.send(s, 5000, bnd("Standby", standby, "Camera", camera, "Desk", deskScene, "Camera2", camera2, "Other", standby2), GateClosed)
			if len(bs) != 0 || s.m.st.ConfigEpoch != ce || s.m.st.GateEpoch != ge+1 {
				t.Fatalf("out %s, ConfigEpoch %d→%d, GateEpoch %d→%d", pdescs(bs), ce, s.m.st.ConfigEpoch, ge, s.m.st.GateEpoch)
			}
			if got := s.m.st.SceneBindings.Bindings["Other"]; got != standby2 {
				t.Fatalf("結び付きが取り込まれていない")
			}
		})
		t.Run(e.name+"/開く", func(t *testing.T) {
			s := zzzFixture(t)
			s.mapB(1000, s.mapNow(), nil)
			s.ev(SceneMapChanged{At: at(1100), Map: s.mapNow(), CollectionGate: GateClosed})
			s.cams(2000, DOWN, DOWN) // 閉じている間は何も出ない
			ge, ce := s.m.st.GateEpoch, s.m.st.ConfigEpoch
			bs := e.send(s, 5000, zzzBind, GateOpen)
			s.wantStandby(zzzStandby)
			if s.m.gateClosed() || s.m.st.GateEpoch != ge {
				t.Fatalf("門: closed=%v GateEpoch %d→%d", s.m.gateClosed(), ge, s.m.st.GateEpoch)
			}
			if got := setScenes(bs); !slices.Equal(got, []string{zzzStandby}) {
				t.Fatalf("開いた判断が最新の表で出ていない: %v (%s)", got, pdescs(bs))
			}
			if e.name == "ScenesConfigured" && s.m.st.ConfigEpoch != ce+1 {
				t.Fatalf("既知の UUID の変更で ConfigEpoch が進まない: %d→%d", ce, s.m.st.ConfigEpoch)
			}
		})
	}
	t.Run("OBSConnected/閉じる", func(t *testing.T) {
		s := zzzFixture(t)
		s.toSAD(1000)
		m := s.mapNow()
		s.ev(disc(2000))
		ge := s.m.st.GateEpoch
		bs := s.connB(5000, m, standby, bp(zzzBind), GateClosed)
		if len(bs) != 0 {
			t.Fatalf("出力: %s", pdescs(bs))
		}
		s.wantStandby(zzzStandby)
		if !s.m.gateClosed() || s.m.st.GateEpoch != ge+1 {
			t.Fatalf("門: closed=%v GateEpoch %d→%d", s.m.gateClosed(), ge, s.m.st.GateEpoch)
		}
		s.wantOwner(OwnerNone, "")
	})
	t.Run("OBSConnected/開く", func(t *testing.T) {
		s := zzzFixture(t)
		s.ev(SceneMapChanged{At: at(1100), Map: s.mapNow(), CollectionGate: GateClosed})
		s.cams(2000, DOWN, DOWN)
		m := s.mapNow()
		s.ev(disc(2500))
		bs := s.connB(5000, m, camera, bp(zzzBind), GateOpen)
		s.wantStandby(zzzStandby)
		if s.m.gateClosed() {
			t.Fatalf("門が閉じたまま")
		}
		if got := setScenes(bs); !slices.Equal(got, []string{zzzStandby}) {
			t.Fatalf("開いた判断が最新の表で出ていない: %v (%s)", got, pdescs(bs))
		}
	})
}

// ---- SB-SQ-10 ----

// sq10 は「持ち主 auto・S、OBS で改名して旧名の別シーンを作り直した」状態。表は baseBind（Standby→standby）。
// 表を空にして名前で引き直すと、待機は作り直したシーンになり、持ち主が消える。
func sq10(t *testing.T) *sb {
	s := newSB(t)
	s.toSAD(1000)
	s.mapB(2000, s.renamedMap(true), bp(baseBind))
	s.wantStandby(standby)
	s.wantOwner(OwnerAuto, camera)
	return s
}

func TestSB_SQ10_ReplaceWholeTable(t *testing.T) {
	// 入口ごとに、表を添えて入れる。Connected は切断してから入れる。
	type entry struct {
		name string
		send func(s *sb, ms int, b *SceneBindings) []Batch
	}
	entries := []entry{
		{"SceneMapChanged", func(s *sb, ms int, b *SceneBindings) []Batch { return s.mapB(ms, s.mapNow(), b) }},
		{"ScenesConfigured", func(s *sb, ms int, b *SceneBindings) []Batch { return s.cfgB(ms, nil, b) }},
		{"OBSConnected", func(s *sb, ms int, b *SceneBindings) []Batch {
			m := s.mapNow()
			s.ev(disc(ms - 1))
			return s.connB(ms, m, standby, b, GateNone)
		}},
	}
	for _, e := range entries {
		t.Run(e.name+"/nil は前の表を保つ", func(t *testing.T) {
			s := sq10(t)
			before := s.own()
			e.send(s, 2500, nil)
			if !sameBindings(s.m.st.SceneBindings, baseBind) {
				t.Fatalf("nil で表が変わった: %+v", s.m.st.SceneBindings)
			}
			s.wantStandby(standby)
			s.wantOwn(before)
		})
		t.Run(e.name+"/非nilの空は全部消して置き換える", func(t *testing.T) {
			s := sq10(t)
			e.send(s, 2500, &SceneBindings{})
			if !sameBindings(s.m.st.SceneBindings, SceneBindings{}) {
				t.Fatalf("空にならない: %+v", s.m.st.SceneBindings)
			}
			s.wantStandby(standbyNew) // 名前で引き直し、作り直したシーンへ
			s.wantOwner(OwnerNone, "")
		})
		t.Run(e.name+"/内容同値の全量は変えず、入力の複製を取る", func(t *testing.T) {
			s := sq10(t)
			before := s.own()
			in := bnd("Standby", standby, "Camera", camera, "Desk", deskScene, "Camera2", camera2).unres("Gone")
			e.send(s, 2500, bp(in))
			if s.m.st.SceneBindings.Unresolvable == nil {
				t.Fatalf("引けない名前が入っていない")
			}
			// 前の表は「引けない名前なし」。Gone の追加は内容の変更なので BΔ。そのあと同値を再添付する。
			s.wantOwn(before)
			e.send(s, 2600, bp(in)) // 内容同値
			// 受けたあとに入力を書き換えても、状態は変わらない。
			in.Bindings["Standby"] = standbyNew
			delete(in.Unresolvable, "Gone")
			in.Unresolvable["Standby"] = struct{}{}
			s.wantStandby(standby)
			if _, bad := s.m.st.SceneBindings.Unresolvable["Gone"]; !bad || s.m.st.SceneBindings.Bindings["Standby"] != standby {
				t.Fatalf("入力の変更が状態へ漏れた: %+v", s.m.st.SceneBindings)
			}
		})
	}
	t.Run("同値の全量（同値判定）で地図・設定は早戻り", func(t *testing.T) {
		s := sq10(t)
		before := cloneState(s.m.st)
		if bs := s.mapB(2500, s.mapNow(), bp(baseBind)); len(bs) != 0 {
			t.Fatalf("出力: %s", pdescs(bs))
		}
		if d := diffState(s.m.st, before); d != "" {
			t.Fatalf("地図入口で状態が変わった:%s", d)
		}
		if bs := s.cfgB(2550, nil, bp(baseBind)); len(bs) != 0 {
			t.Fatalf("出力: %s", pdescs(bs))
		}
		if d := diffState(s.m.st, before); d != "" {
			t.Fatalf("設定入口で状態が変わった:%s", d)
		}
	})
	t.Run("空から空の全量は変わらない", func(t *testing.T) {
		s := sq10(t)
		s.mapB(2500, s.mapNow(), &SceneBindings{})
		before := cloneState(s.m.st)
		s.mapB(2550, s.mapNow(), &SceneBindings{Bindings: map[string]string{}, Unresolvable: map[string]struct{}{}})
		if d := diffState(s.m.st, before); d != "" {
			t.Fatalf("状態が変わった:%s", d)
		}
	})
	t.Run("無効な地図入力は表も無視する（D-09）", func(t *testing.T) {
		s := sq10(t)
		before := cloneState(s.m.st)
		s.ev(SceneMapChanged{At: at(2500), Map: nil, SceneBindings: &SceneBindings{}})
		if d := diffState(s.m.st, before); d != "" {
			t.Fatalf("Map=nil で状態が変わった:%s", d)
		}
		rm := s.renamedMap(false)
		s.ev(disc(2550))
		s.ev(SceneMapChanged{At: at(2560), Map: rm, SceneBindings: &SceneBindings{}})
		if !sameBindings(s.m.st.SceneBindings, baseBind) {
			t.Fatalf("未接続の地図入力で表が変わった")
		}
	})
}

// ---- SB-SQ-11 / 11a / 11b ----

func TestSB_SQ11_ReconnectAfterRename(t *testing.T) {
	t.Run("改名後も同じ UUID なら持ち主を保つ", func(t *testing.T) {
		s := newSB(t)
		s.toSAD(1000)
		rm := s.renamedMap(true)
		s.ev(disc(2000))
		s.cfgEv(s.cfgRenamed(2100), bp(newBind)) // SQ-07: 切断中に書けた改名
		ce := s.m.st.ConfigEpoch
		bs := s.connB(3000, rm, standby, bp(newBind), GateNone)
		s.noSetTo(bs, standbyNew, deskNew, cameraNew)
		s.wantStandby(standby)
		s.wantOwner(OwnerAuto, camera)
		s.wantStack("A,D")
		s.wantEpoch(ce)
	})
	t.Run("待機を作り直して別の UUID なら C", func(t *testing.T) {
		s := newSB(t)
		s.toSAD(1000)
		rm := s.renamedMap(true)
		delete(rm.Scenes, standby) // 元の待機は消え、新しい待機（nmStandby と同名）がある
		nameScene(rm, standbyNew, nmStandby)
		s.ev(disc(2000))
		s.cfgEv(s.cfgRenamed(2100), bp(newBind)) // 表は nmStandby→standby（地図にない）
		bs := s.connB(3000, rm, standby, bp(newBind), GateNone)
		s.noSetTo(bs, deskNew, cameraNew)
		s.wantStandby(standbyNew) // 地図にない結び付きは名前の検索へ（D-05）
		s.wantOwner(OwnerNone, "")
	})
}

// sq11a は「自動で S にいる → 切断 → OBS で改名と作り直しがあった」状態の、再接続で使う地図を返す。
func sq11a(t *testing.T) (*sb, *scenemap.Map) {
	s := newSB(t)
	s.toSAD(1000)
	m := s.mapNow()
	nameScene(m, standby, "Standby-B") // u1（standby）は改名された
	m.Scenes[standbyNew] = scenemap.Container{Name: "Standby"}
	s.ev(disc(2000))
	return s, m
}

func TestSB_SQ11a_ReconnectBeforeWriting(t *testing.T) {
	s, m := sq11a(t)
	ce := s.m.st.ConfigEpoch
	bs := s.connB(3000, m, standby, bp(baseBind), GateNone) // 設定は Standby のまま。表は Standby→u1
	s.noSetTo(bs, standbyNew)
	s.wantStandby(standby)
	s.wantOwner(OwnerAuto, camera)
	s.wantStack("A,D")
	s.wantEpoch(ce)
	if s.m.st.PrevConnStandby != standby {
		t.Fatalf("PrevConnStandby = %q", s.m.st.PrevConnStandby)
	}
}

func TestSB_SQ11b_ReconnectUsesNewTableFirst(t *testing.T) {
	s, m := sq11a(t)
	// 切断中の表は Standby→u1。新しい表では Standby が引けない名前。
	bs := s.connB(3000, m, standby, bp(baseBind.unres("Standby")), GateNone)
	s.noSetTo(bs, standbyNew, standby)
	s.wantStandby("")
	s.wantOwner(OwnerNone, "") // PrevConnStandby との差分で C
	w := s.m.Snapshot().FallbackWarnings
	if len(w) == 0 || w[len(w)-1].Field != "standby" {
		t.Fatalf("待機の警告がない: %+v", w)
	}
}
