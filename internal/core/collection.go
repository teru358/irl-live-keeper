package core

import (
	"github.com/teru358/irl-live-keeper/internal/i18n"
	"github.com/teru358/irl-live-keeper/internal/switcher"
)

// コレクションの状態（status の obs.collection_state）。spec v1.04 第4.1節。
const (
	collLegacy   = "legacy"
	collUnset    = "unset"
	collOffline  = "offline"
	collMatch    = "match"
	collMismatch = "mismatch"
)

// collectionView は、ある時点の設定・接続・地図から core が決めたコレクションの判定結果。
// 入力ごとに1回作り、Machine に渡す門と status の項目が同じ結果を使う（Machine や web に再比較させない）。
type collectionView struct {
	// State は5つの状態のどれか。
	State string
	// Name は今の OBS のコレクションの名前。今の接続で確かめた名前だけで、それ以外は空（最後の名前を残さない）。
	Name string
	// Setting は今反映している対象の名前。空は未指定。
	Setting string
	// Gate は Machine に渡す門の値。未接続なら必ず GateNone（Machine の持ち主と戻り先を保つため）。
	Gate switcher.CollectionGate
}

// known は今の接続で名前を確かめられたか。
func (v collectionView) known() bool { return v.Name != "" }

// collectionView は今の状態の判定結果（表 §1。上の行ほど先に見る）。
func (c *Core) collectionView() collectionView {
	v := collectionView{Setting: c.collectionSetting}
	if c.connected && !c.legacy && c.mapCopy != nil {
		v.Name = c.mapCopy.Collection
	}
	switch {
	case c.connected && c.legacy:
		// 古い OBS は名前を問い合わせない。対象が空でもこの行が先
		v.State, v.Gate, v.Name = collLegacy, switcher.GateOpen, ""
	case c.collectionSetting == "":
		v.State, v.Gate = collUnset, switcher.GateClosed
	case !c.connected:
		v.State = collOffline
	case v.known() && v.Name == c.collectionSetting:
		v.State, v.Gate = collMatch, switcher.GateOpen
	default:
		// 名前が違う。名前を読めない（Collection が空）接続も、対象があるなら不一致として閉じる（CC-D07）
		v.State, v.Gate = collMismatch, switcher.GateClosed
	}
	if !c.connected {
		// 切断の間は門を渡さない。閉じると clearOwner が働き、再接続まで持ち主を保つ決まりを壊す（CC-D02）
		v.Gate = switcher.GateNone
	}
	return v
}

// attachGate は、地図に関わる接続の入口（OBSConnected、SceneMapChanged）の元イベントに門の値を添える。
// prepareMap のあと、Machine.Handle の前に呼ぶ（新しい地図と門を同時に渡すため。CC-I04）。
func (c *Core) attachGate(ev switcher.Event) switcher.Event {
	switch e := ev.(type) {
	case switcher.OBSConnected:
		e.CollectionGate = c.collectionView().Gate
		return e
	case switcher.SceneMapChanged:
		e.CollectionGate = c.collectionView().Gate
		return e
	}
	return ev
}

// noteGate は、Machine に渡した open / closed の門を控える。none は変えない（切断の間も保つ）。
func (c *Core) noteGate(ev switcher.Event) {
	g := switcher.GateNone
	switch e := ev.(type) {
	case switcher.OBSConnected:
		g = e.CollectionGate
	case switcher.SceneMapChanged:
		g = e.CollectionGate
	case switcher.ScenesConfigured:
		g = e.CollectionGate
	}
	if g != switcher.GateNone {
		c.gateSent = g
	}
}

// message は status の注意の先頭に置くコレクションの文（なければ空の Msg）。
// 未指定は未接続でも出す。既知の不一致だけ不一致の文を出し、名前を読めない不一致は unknown にする。
func (v collectionView) message() i18n.Msg {
	switch {
	case v.State == collUnset:
		return i18n.New("obs.collection_unset")
	case v.State == collMismatch && v.known():
		return i18n.New("obs.collection_mismatch", "current", v.Name, "setting", v.Setting)
	case v.State == collMismatch:
		return i18n.New("obs.collection_unknown")
	}
	return i18n.Msg{}
}

// sceneWarningCodes は、門が閉じている間は出さない注意の code（違うコレクションの地図で引いた結果で、意味がないため。CC-D06）。
// シーン名の注意と、地図とシーンから作るソースの注意。Studio Mode、読み手が遅い、hidden、MediaMTX、obs.map などは残す。
var sceneWarningCodes = map[string]bool{
	"fallback.scene": true, "fallback.target": true, "obs.standby_unset": true,
	"obs.scene_missing": true, "obs.scene_list": true,
	"obs.source_missing": true, "obs.legacy_url": true, "obs.stale_credentials": true,
	// 結び付きで評価したシーン名の注意（SI-16）も、閉じている間は出さない
	"notice.scene_unresolvable": true, "notice.scene_rename_blocked": true, "notice.scene_rename_overlap": true,
}

// suppressSceneWarnings は、シーン名とソースの注意を外す条件（表示状態が未指定・不一致、または core の控えの門が閉じている）。
func (c *Core) suppressSceneWarnings(v collectionView) bool {
	return v.State == collUnset || v.State == collMismatch || c.gateSent == switcher.GateClosed
}

// applyCollectionWarnings は、コレクションの文を先頭に足し、条件によってシーン名とソースの注意を外した列を返す。
// 元の列は変えない。
func (c *Core) applyCollectionWarnings(warnings []i18n.Msg, v collectionView) []i18n.Msg {
	out := make([]i18n.Msg, 0, len(warnings)+1)
	if m := v.message(); m.Code != "" {
		out = append(out, m)
	}
	suppress := c.suppressSceneWarnings(v)
	for _, w := range warnings {
		if suppress && sceneWarningCodes[w.Code] {
			continue
		}
		out = append(out, w)
	}
	return out
}
