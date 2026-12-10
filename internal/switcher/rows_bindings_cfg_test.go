package switcher

import (
	"slices"
	"testing"

	"github.com/teru358/irl-live-keeper/internal/scenemap"
)

// SI-15 の続き: 設定の比べ（SB-SQ-05、06）と、切断の間（SB-SQ-07、08、08a）。fixture と部品は rows_bindings_test.go。

// ---- SB-SQ-05 ----

func TestSB_SQ05_AllNamesRenamedSameUUID(t *testing.T) {
	rows := hbFB(fbRow(camera, deskScene), fbRow(camera2, deskScene))
	for _, tc := range []struct {
		name  string
		names map[string]string // UUID → 新しい名前
	}{
		{"入れ替え", map[string]string{camera: "Camera2", camera2: "Camera", deskScene: nmDesk, standby: nmStandby}},
		{"玉突き", map[string]string{camera: "Camera2", camera2: "Camera3", deskScene: nmDesk, standby: nmStandby}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newSB(t, rows, hbStart(deskScene))
			s.toSAD(1000)
			before := s.own()
			nb := SceneBindings{Bindings: map[string]string{}}
			for u, n := range tc.names {
				nb.Bindings[n] = u
			}
			c := s.cfg
			c.At = at(9000)
			c.Standby = tc.names[standby]
			c.StartScene = sp(tc.names[deskScene])
			// 行は並べ替える（後の行を先に）。名前は同じ UUID の新しい名前。
			c.SceneFallbacks = []FallbackRow{{Scene: tc.names[camera2], Fallback: tc.names[deskScene]}, {Scene: tc.names[camera], Fallback: tc.names[deskScene]}}
			bs := s.cfgEv(c, bp(nb))
			if len(bs) != 0 {
				t.Fatalf("出力が出た: %s", pdescs(bs))
			}
			s.wantOwn(before) // ConfigEpoch 不変、持ち主も保つ
			if s.m.st.Standby != c.Standby || *s.m.st.StartScene != *c.StartScene || !slices.Equal(s.m.st.Fallbacks, c.SceneFallbacks) {
				t.Fatalf("名前と行順が新しくなっていない: %q %q %+v", s.m.st.Standby, *s.m.st.StartScene, s.m.st.Fallbacks)
			}
		})
	}
}

// SB-SQ-05 の続き: fallback が違う2行で入れ替え・玉突きをする。行の (scene, fallback) の組が保たれていれば同値、
// fallback を交差させて組を崩したら実変更。scene と fallback を別々の集合で比べる実装では、交差を同値にしてしまう。
func TestSB_SQ05b_PairsKeptAcrossRename(t *testing.T) {
	const nmTalk = "話R"
	rows := hbFB(fbRow(camera, deskScene), fbRow(camera2, talk))
	for _, tc := range []struct {
		name  string
		names map[string]string // UUID → 新しい名前
	}{
		{"入れ替え", map[string]string{camera: "Camera2", camera2: "Camera", deskScene: nmTalk, talk: nmDesk, standby: nmStandby}},
		{"玉突き", map[string]string{camera: "Camera2", camera2: "Camera3", deskScene: "Talk", talk: nmDesk, standby: nmStandby}},
	} {
		prep := func(t *testing.T) (*sb, Batch, ScenesConfigured, SceneBindings) {
			s := newSB(t, rows)
			s.mapB(20, s.mapNow(), bp(bnd("Standby", standby, "Camera", camera, "Desk", deskScene, "Camera2", camera2, "Talk", talk)))
			pb := sbOwners[3].setup(s)
			nb := SceneBindings{Bindings: map[string]string{}}
			for u, n := range tc.names {
				nb.Bindings[n] = u
			}
			c := s.cfg
			c.At = at(9000)
			c.Standby = tc.names[standby]
			return s, *pb, c, nb
		}
		t.Run(tc.name+"/組が保たれる", func(t *testing.T) {
			s, pb, c, nb := prep(t)
			before := s.own()
			// 行は並べ替える。camera→desk、camera2→talk の組は名前が替わっても保たれる。
			c.SceneFallbacks = []FallbackRow{{Scene: tc.names[camera2], Fallback: tc.names[talk]}, {Scene: tc.names[camera], Fallback: tc.names[deskScene]}}
			if bs := s.cfgEv(c, bp(nb)); len(bs) != 0 {
				t.Fatalf("出力が出た: %s", pdescs(bs))
			}
			s.wantOwn(before)
			if r := s.m.Approve(pb.BatchID, SetScene{SceneUUID: camera}, OverrideNone{}, at(9100)); !isProceed(r) {
				t.Fatalf("同値のあとの Approve = %#v, want Proceed", r)
			}
		})
		t.Run(tc.name+"/fallback を交差させる", func(t *testing.T) {
			s, pb, c, nb := prep(t)
			ce := s.m.st.ConfigEpoch
			// scene の集合も fallback の集合も同じだが、組が交差している（camera→talk、camera2→desk）。
			c.SceneFallbacks = []FallbackRow{{Scene: tc.names[camera], Fallback: tc.names[talk]}, {Scene: tc.names[camera2], Fallback: tc.names[deskScene]}}
			s.cfgEv(c, bp(nb))
			s.wantEpoch(ce + 1)
			s.wantOwner(OwnerAuto, camera)
			if r := s.m.Approve(pb.BatchID, SetScene{SceneUUID: camera}, OverrideNone{}, at(9100)); !isReject(r) {
				t.Fatalf("旧い世代の Approve = %#v, want Reject", r)
			}
		})
	}
}

// ---- SB-SQ-06 ----

func TestSB_SQ06_RealChangeBumpsEpoch(t *testing.T) {
	// 持ち主 auto・S、未完了の R(A)。
	prep := func(t *testing.T, opts ...hbOpt) (*sb, Batch) {
		s := newSB(t, opts...)
		pb := sbOwners[3].setup(s)
		return s, *pb
	}
	type tc struct {
		name         string
		mod          func(c *ScenesConfigured)
		b            SceneBindings
		standbyMoves bool // 待機が別のシーンになる（C）
	}
	base := baseBind
	cases := []tc{
		{"同じ名前で既知 UUID が違う", nil, bnd("Standby", standby2, "Camera", camera, "Desk", deskScene, "Camera2", camera2), true},
		{"名前も UUID も違う", func(c *ScenesConfigured) { c.Standby = "Standby2" },
			bnd("Standby", standby, "Standby2", standby2, "Camera", camera, "Desk", deskScene), true},
		{"未知側の名前の変更", func(c *ScenesConfigured) { c.Standby = "Unknown" }, base, true},
		{"auto を止める", func(c *ScenesConfigured) { c.AutoEnabled = false }, base, true},
		{"開始時のシーンを有効にする", func(c *ScenesConfigured) { c.StartScene = sp("Desk") }, base, false},
		{"Studio Mode の扱い", func(c *ScenesConfigured) { c.StudioModeHide = StudioHideIgnore }, base, false},
		{"カメラの内容", func(c *ScenesConfigured) {
			c.Cameras = slices.Clone(c.Cameras)
			c.Cameras[0].OnBad = scenemap.MotionHide
		}, base, false},
		{"カメラの並び", func(c *ScenesConfigured) {
			c.Cameras = []CameraConfig{c.Cameras[1], c.Cameras[0]}
		}, base, false},
		{"待機先の行を足す", func(c *ScenesConfigured) {
			c.SceneFallbacks = append(slices.Clone(c.SceneFallbacks), fbRow(camera2, deskScene))
		}, base, false},
		{"待機先の fallback の既知 UUID が違う", nil, bnd("Standby", standby, "Camera", camera, "Desk", standby2, "Camera2", camera2), false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s, pb := prep(t)
			ce := s.m.st.ConfigEpoch
			s.cfgB(9500, c.mod, bp(c.b))
			s.wantEpoch(ce + 1)
			if c.standbyMoves {
				s.wantOwner(OwnerNone, "")
			} else {
				s.wantOwner(OwnerAuto, camera)
			}
			if r := s.m.Approve(pb.BatchID, SetScene{SceneUUID: camera}, OverrideNone{}, at(9600)); !isReject(r) {
				t.Fatalf("旧い世代の Approve = %#v, want Reject", r)
			}
		})
	}
	// 開始時のシーンが有効のまま、同じ名前で結び付きの UUID だけが変わる（Camera2 は開始時のシーンにしか使わない）。
	// 待機・待機先は同じ。開始時のシーンの比べを省くと同値になってしまう。
	t.Run("開始時のシーン: 同じ名前で既知 UUID だけが違う", func(t *testing.T) {
		s, pb := prep(t, hbStart(camera2))
		ce := s.m.st.ConfigEpoch
		s.cfgB(9500, nil, bp(bnd("Standby", standby, "Camera", camera, "Desk", deskScene, "Camera2", standby2)))
		s.wantEpoch(ce + 1)
		s.wantOwner(OwnerAuto, camera)
		if r := s.m.Approve(pb.BatchID, SetScene{SceneUUID: camera}, OverrideNone{}, at(9600)); !isReject(r) {
			t.Fatalf("旧い世代の Approve = %#v, want Reject", r)
		}
	})
	// 待機先の行の scene 側の既知の UUID だけが変わる（名前は同じ。Camera は行の scene 側にしか使わない）。
	t.Run("待機先の scene 側の既知 UUID だけが違う", func(t *testing.T) {
		s, pb := prep(t)
		ce := s.m.st.ConfigEpoch
		s.cfgB(9500, nil, bp(bnd("Standby", standby, "Camera", camera2, "Desk", deskScene, "Camera2", camera2)))
		s.wantEpoch(ce + 1)
		s.wantOwner(OwnerAuto, camera)
		if r := s.m.Approve(pb.BatchID, SetScene{SceneUUID: camera}, OverrideNone{}, at(9600)); !isReject(r) {
			t.Fatalf("旧い世代の Approve = %#v, want Reject", r)
		}
	})
	t.Run("未知どうしで同じ名前は同値", func(t *testing.T) {
		s, pb := prep(t)
		before := s.own()
		s.cfgB(9500, nil, bp(bnd("Camera", camera, "Desk", deskScene, "Camera2", camera2))) // Standby の結び付きを消す
		s.wantOwn(before)
		s.cfgB(9510, nil, bp(bnd("Camera", camera, "Desk", deskScene, "Camera2", camera2))) // 両側とも未知
		s.wantOwn(before)
		if r := s.m.Approve(pb.BatchID, SetScene{SceneUUID: camera}, OverrideNone{}, at(9600)); !isProceed(r) {
			t.Fatalf("同値のあとの Approve = %#v, want Proceed", r)
		}
	})
	rows2 := hbFB(fbRow(camera, deskScene), fbRow(camera2, deskScene))
	rowsCfg := func(rs ...FallbackRow) func(*ScenesConfigured) {
		return func(c *ScenesConfigured) { c.SceneFallbacks = rs }
	}
	partial := bnd("Standby", standby, "Camera", camera, "Camera2", camera2) // Desk は表にない（未知）
	t.Run("待機先: 片端が未知で並べ替えても名前が同じなら同値", func(t *testing.T) {
		s := newSB(t, rows2)
		before := s.own()
		s.cfgB(9500, rowsCfg(fbRow(camera2, deskScene), fbRow(camera, deskScene)), bp(partial))
		s.wantOwn(before)
	})
	t.Run("待機先: 未知側の名前が違えば非同値", func(t *testing.T) {
		s := newSB(t, rows2)
		ce := s.m.st.ConfigEpoch
		s.cfgB(9500, rowsCfg(FallbackRow{Scene: "Camera2", Fallback: "Desk2"}, fbRow(camera, deskScene)), bp(partial))
		s.wantEpoch(ce + 1)
	})
	t.Run("待機先: 貪欲な先着の対応では決めない", func(t *testing.T) {
		s := newSB(t, hbFB(FallbackRow{Scene: "A", Fallback: "F"}, FallbackRow{Scene: "A2", Fallback: "F"}))
		s.mapB(600, s.mapNow(), bp(bnd("A", camera))) // 旧い表: A は既知、A2 は未知
		before := s.own()
		// 新しい表: A2 が同じ UUID に結び付き、A は未知。行の順も入れ替わる。
		s.cfgB(9500, rowsCfg(FallbackRow{Scene: "A2", Fallback: "F"}, FallbackRow{Scene: "A", Fallback: "F"}), bp(bnd("A2", camera)))
		s.wantOwn(before)
	})
}

// ---- SB-SQ-07 / 08 / 08a ----

// disconnectedAfter は持ち主 o の fixture を切断し、切断の直後の状態の要約と、切断前の改名後の地図を返す。
func disconnectedAfter(t *testing.T, o sbOwner, opts ...hbOpt) (*sb, string, *scenemap.Map) {
	s := newSB(t, opts...)
	o.setup(s)
	rm := s.renamedMap(true)
	s.ev(disc(9000))
	if s.m.st.Connected || s.m.st.Map != nil || s.m.st.StandbyUUID != "" {
		t.Fatalf("切断していない")
	}
	return s, s.own(), rm
}

func TestSB_SQ07_DisconnectedRename(t *testing.T) {
	for _, o := range []sbOwner{sbOwners[0], sbOwners[2], sbOwners[3], sbOwners[4]} {
		t.Run(o.name, func(t *testing.T) {
			s := newSB(t)
			o.setup(s)
			ce := s.m.st.ConfigEpoch
			pendBefore := len(s.m.st.Pending)
			bs := s.ev(disc(9000))
			if len(bs) != 0 {
				t.Fatalf("切断で出力: %s", pdescs(bs))
			}
			if len(s.m.st.Expectations) != 0 || len(s.m.st.Pending) != pendBefore || s.m.st.ConnEpoch == 0 {
				t.Fatalf("切断: 期待 %d、P %d→%d、ConnEpoch %d", len(s.m.st.Expectations), pendBefore, len(s.m.st.Pending), s.m.st.ConnEpoch)
			}
			if !sameBindings(s.m.st.SceneBindings, baseBind) {
				t.Fatalf("切断で表を捨てた")
			}
			after, conn := s.own(), s.m.st.ConnEpoch
			bs = s.cfgEv(s.cfgRenamed(9100), bp(newBind)) // 切断中に届いた、書けた改名
			if len(bs) != 0 {
				t.Fatalf("出力: %s", pdescs(bs))
			}
			s.wantOwn(after)
			s.wantEpoch(ce)
			if s.m.st.ConnEpoch != conn {
				t.Fatalf("ConnEpoch が進んだ")
			}
			if s.m.st.Map != nil || s.m.st.StandbyUUID != "" || s.m.st.Standby != nmStandby || !sameBindings(s.m.st.SceneBindings, newBind) {
				t.Fatalf("切断中の状態: Map=%v StandbyUUID=%q Standby=%q", s.m.st.Map != nil, s.m.st.StandbyUUID, s.m.st.Standby)
			}
		})
	}
}

func TestSB_SQ08_DisconnectedOtherScene(t *testing.T) {
	t.Run("待機を別の名前に", func(t *testing.T) {
		s, _, _ := disconnectedAfter(t, sbOwners[0])
		s.cfgEv(s.cfgRenamed(9100), bp(newBind))
		ce := s.m.st.ConfigEpoch
		c := s.cfgRenamed(9200)
		c.Standby = "別の待機" // 記録とも表とも合わない名前
		bs := s.cfgEv(c, bp(newBind))
		if len(bs) != 0 {
			t.Fatalf("出力: %s", pdescs(bs))
		}
		s.wantEpoch(ce + 1)
		s.wantOwner(OwnerNone, "")
	})
	t.Run("待機先の fallback を別の名前に", func(t *testing.T) {
		s, _, _ := disconnectedAfter(t, sbOwners[0])
		ce := s.m.st.ConfigEpoch
		c := s.cfg
		c.At = at(9200)
		c.SceneFallbacks = []FallbackRow{{Scene: "Camera", Fallback: "別の先"}}
		s.cfgEv(c, bp(baseBind))
		s.wantEpoch(ce + 1)
		s.wantOwner(OwnerAuto, camera) // 待機は同じ
	})
	t.Run("開始時のシーンを別の名前に", func(t *testing.T) {
		s, _, _ := disconnectedAfter(t, sbOwners[0], hbStart(deskScene))
		ce := s.m.st.ConfigEpoch
		c := s.cfg
		c.At = at(9200)
		c.StartScene = sp("別の開始")
		s.cfgEv(c, bp(baseBind))
		s.wantEpoch(ce + 1)
	})
	t.Run("旧い表も未受信", func(t *testing.T) {
		h := &sb{newHB(t, fbAD)}
		sbOwners[0].setup(h)
		h.ev(disc(9000))
		ce := h.m.st.ConfigEpoch
		c := h.cfg
		c.At = at(9100)
		h.cfgEv(c, nil) // 同じ名前は未知どうしでも同値
		h.wantEpoch(ce)
		h.wantOwner(OwnerAuto, camera)
		c.Standby = "別の待機"
		h.cfgEv(c, nil)
		h.wantEpoch(ce + 1)
		h.wantOwner(OwnerNone, "")
	})
}

func TestSB_SQ08a_DisconnectedKnownOtherUUID(t *testing.T) {
	t.Run("待機先の fallback 側の名前へ", func(t *testing.T) {
		s, _, _ := disconnectedAfter(t, sbOwners[0])
		s.cfgEv(s.cfgRenamed(9100), bp(newBind))
		ce := s.m.st.ConfigEpoch
		c := s.cfgRenamed(9200)
		c.Standby = nmDesk // 表では別の UUID（Desk）。両側既知
		bs := s.cfgEv(c, bp(newBind))
		if len(bs) != 0 {
			t.Fatalf("出力: %s", pdescs(bs))
		}
		s.wantEpoch(ce + 1)
		s.wantOwner(OwnerNone, "")
	})
	t.Run("開始時のシーンの名前へ", func(t *testing.T) {
		s, _, _ := disconnectedAfter(t, sbOwners[0], hbStart(camera2))
		ce := s.m.st.ConfigEpoch
		c := s.cfg
		c.At = at(9200)
		c.Standby = "Camera2" // 開始時のシーンの記録にある名前。Standby とは別の UUID
		s.cfgEv(c, bp(baseBind))
		s.wantEpoch(ce + 1)
		s.wantOwner(OwnerNone, "")
	})
}
