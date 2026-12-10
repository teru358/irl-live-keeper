package core

import (
	"github.com/teru358/irl-live-keeper/internal/scenemap"
)

// Machine の外の門（SI-6。表 outer-gate-table v0.2、spec v1.04 第4.2節）。
// 見張り・シーン選択・メディア URL の書き換えは Machine を通らないので、core が表示状態を見て自分で止める。
// 許すのは表示状態が match か legacy のときだけで、停止の開始後は新しく頼まない。

// コレクションの表示状態の名前（OBSControlView.State と status の obs.collection_state）。
const (
	CollectionMatch  = collMatch
	CollectionLegacy = collLegacy
)

// OBSControlView は、core が公開する読み取り専用の制御情報（app の URL 書き換えが使う）。
// 独立した写しで、Map は core の地図の写しとも別。ループだけが更新する。
// 未接続の間は Map=nil、Legacy=false。
type OBSControlView struct {
	// State は表示状態（match、legacy、unset、offline、mismatch）。
	State string
	// Setting は今反映している対象のコレクション（空は未指定）。
	Setting string
	// ConnSeq は接続の識別。接続と切断のたびに進む。古い作業の検査用で、Machine の門の世代とは別。
	ConnSeq uint64
	// Map は今の接続の地図の写し。
	Map *scenemap.Map
	// Legacy は今の接続が古い OBS か。
	Legacy bool
	// Stopping は停止が始まったか。
	Stopping bool
}

// outerOpen は、その表示状態が外の道を許すか。
func outerOpen(state string) bool { return state == collMatch || state == collLegacy }

// outerAllowed は今、外の道（見張り・シーン選択）を許すか。停止の開始後は許さない。
func (c *Core) outerAllowed() bool {
	return !c.stop.started && outerOpen(c.collectionView().State)
}

// outerTransition は、入力で表示状態が変わったときの外の道の取り消しと再依頼（表 OG-E05・E06）。
// prev は入力を処理する前の表示状態。force は、同じ状態でも新しい接続として頼み直すとき（OBSConnected）。
// 許しを失えば見張りを取り消し、match か legacy に入れば、今の地図とオンラインのカメラから頼み直して app に知らせる。
// 同じ状態のままの更新では何もしない。
func (c *Core) outerTransition(prev string, force bool) {
	cur := c.collectionView().State
	was := outerOpen(prev) && !c.stop.started
	now := outerOpen(cur) && !c.stop.started
	c.outerState = cur
	switch {
	case !now:
		if was && c.media != nil {
			c.media.cancelAll()
		}
	case force || !was || prev != cur:
		for _, cam := range c.cams {
			if cam.sample.Online {
				c.requestWatch(cam)
			}
		}
		c.notifyOpen = true
	}
}

// OBSControlView は最後に公開した制御情報の写しを返す。どの goroutine から呼んでもよい。
func (c *Core) OBSControlView() OBSControlView {
	v := *c.ctl.Load()
	v.Map = cloneMap(v.Map)
	return v
}

// CollectionGateOpened は、表示状態が match に入ったとき（古い OBS では接続の処理が終わったとき）に、
// 公開済みの制御情報を読み直すよう知らせる通知。容量1で、満杯なら1つにまとめる。
// 通知は「再確認せよ」の合図で、書いてよいという許可ではない。core は受け手を待たない。
func (c *Core) CollectionGateOpened() <-chan struct{} { return c.gateOpened }

// ctlKey は、制御情報を作り直すかを決める比べる値。地図は revision だけを比べる。
type ctlKey struct {
	state, setting string
	connSeq        uint64
	legacy         bool
	stopping       bool
	mapRev         uint64
}

// publishControl は、制御情報を Snapshot の公開のあとに公開し、保留の開門の通知を出す。ループだけが呼ぶ。
func (c *Core) publishControl() {
	view := c.collectionView()
	k := ctlKey{view.State, view.Setting, c.connSeq, c.legacy, c.stop.started, c.mapRev}
	if c.ctl.Load() == nil || k != c.ctlKey {
		c.ctlKey = k
		c.ctl.Store(&OBSControlView{
			State: view.State, Setting: view.Setting, ConnSeq: c.connSeq,
			Map: cloneMap(c.mapCopy), Legacy: c.legacy, Stopping: c.stop.started,
		})
	}
	if c.notifyOpen {
		c.notifyOpen = false
		select {
		case c.gateOpened <- struct{}{}:
		default:
		}
	}
}
