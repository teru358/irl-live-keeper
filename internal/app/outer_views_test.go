package app

import (
	"testing"

	"github.com/teru358/irl-live-keeper/internal/core"
	"github.com/teru358/irl-live-keeper/internal/obs"
	"github.com/teru358/irl-live-keeper/internal/scenemap"
	"github.com/teru358/irl-live-keeper/internal/switcher"
)

// 本物の core と OBS の層が、app の使う形（制御情報、開門の通知、接続中の地図）を満たす。
// 満たさなくなると app は黙って書かなくなる（通常の OBS は拒否が既定）ので、コンパイルで見つける。
var (
	_ outerControl                                        = (*core.Core)(nil)
	_ interface{ ConnectedMap() (*scenemap.Map, bool) }   = (*obs.WS)(nil)
	_ interface{ SetMediaInputURL(string, string) error } = (*obs.WS)(nil)
	_ interface {
		SetConnectedHook(func(switcher.OBSConnected))
	} = (*obs.WS)(nil)
)

// 古い OBS（legacy）は、コレクションを比べず、地図があれば今のまま書く。接続の識別が替わればやめる。
func TestOGQ14AppLegacy(t *testing.T) {
	legacyRig := func(t *testing.T) *outerRig {
		r := newOuterRig(t)
		r.vc.set(func(v *core.OBSControlView) {
			v.State, v.Legacy, v.Setting, v.Map = core.CollectionLegacy, true, "", collMap("")
		})
		r.ob.setConn(true, collMap(""))
		r.g.target = ""
		return r
	}
	r := legacyRig(t)
	r.try(&switcher.OBSConnected{Map: collMap(""), Legacy: true})
	r.wantCalls("legacy", 2)
	r.wantMarkers("legacy")

	// 途中で接続が替われば、残りは書かない
	r2 := legacyRig(t)
	attempts := 0
	r2.ob.before = func(string) error {
		attempts++
		r2.vc.set(func(v *core.OBSControlView) { v.ConnSeq++ })
		return nil
	}
	r2.try(nil)
	if attempts != 1 {
		t.Errorf("接続が替わったあとに進んだ: %d", attempts)
	}
	r2.wantMarkers("途中で替わった", "cam1", "cam2")
}

// 停止の開始・対象が空・未接続・名前が読めない不一致の制御情報では、書かない。
func TestOGQ01AppClosedViewsWriteNothing(t *testing.T) {
	for _, tc := range []struct {
		name string
		view func(v *core.OBSControlView)
	}{
		{"停止の開始", func(v *core.OBSControlView) { v.Stopping = true }},
		{"対象が空", func(v *core.OBSControlView) { v.State = "unset"; v.Setting = "" }},
		{"未接続", func(v *core.OBSControlView) { v.State = "offline"; v.Map = nil }},
		{"現在名が読めない不一致", func(v *core.OBSControlView) { v.State = "mismatch"; v.Map = collMap("") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newOuterRig(t)
			r.vc.set(tc.view)
			r.try(r.hookFor(collA))
			r.try(nil)
			r.wantCalls("閉中", 0)
			r.wantMarkers("閉中", "cam1", "cam2")
			saved := applyRig(t, r, collA, nil)
			r.a.applyLive(r.g, saved)
			r.wantCalls("閉中の applyLive", 0)
			r.wantMarkers("閉中の applyLive", "cam1", "cam2")
		})
	}
}

// 制御情報を持たない core（古い偽物や未対応の core）には書かない（OG-I01）。
func TestOGI01NoControlViewNeverWrites(t *testing.T) {
	r := newOuterRig(t)
	r.a.tryOBSInputs(r.g, r.ob, nil, r.hookFor(collA))
	r.wantCalls("制御情報なし", 0)
	r.wantMarkers("制御情報なし", "cam1", "cam2")
}
