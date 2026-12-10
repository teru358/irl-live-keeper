package app

import (
	"context"
	"slices"

	"github.com/teru358/irl-live-keeper/internal/core"
	"github.com/teru358/irl-live-keeper/internal/scenemap"
	"github.com/teru358/irl-live-keeper/internal/switcher"
)

// SI-6: メディア URL の書き換え（Machine の外の道）の門（表 outer-gate-table v0.2 §4）。
// 書き換えは core の表示状態が match（古い OBS は legacy）で、停止が始まっておらず、地図の Collection が
// 明示した対象と一致するときだけ。hook・開門の通知・applyLive の3つの入口は、同じ道（tryOBSInputs）を通る。

// outerControl は core が app に公開する制御情報と開門の通知。試験の偽の core はこれを持たなくてよく、
// 持たない core では書き換えない（通常の OBS は拒否が既定）。
type outerControl interface {
	OBSControlView() core.OBSControlView
	CollectionGateOpened() <-chan struct{}
}

// obsInputSnapshot は、書き換えの印の写し（obsInputRunMu を持ち、App.mu の1つの区間で取る）。
type obsInputSnapshot struct {
	gen     uint64
	targets map[string]string
	olds    map[string]obsOldMatch
	pinned  map[string][]string
	sent    map[string]map[string][]string
}

// snapshotOBSInputsLocked は印の写しを返す。App.mu を持って呼ぶ。
func (a *App) snapshotOBSInputsLocked() obsInputSnapshot {
	in := obsInputSnapshot{
		gen:     a.obsInputGen,
		targets: make(map[string]string, len(a.obsInputURLs)),
		olds:    make(map[string]obsOldMatch, len(a.obsInputOld)),
		pinned:  make(map[string][]string, len(a.obsInputUUIDs)),
		sent:    make(map[string]map[string][]string, len(a.obsInputSent)),
	}
	for id, url := range a.obsInputURLs {
		in.targets[id] = url
	}
	for id, m := range a.obsInputOld {
		in.olds[id] = m
	}
	for id, uuids := range a.obsInputUUIDs {
		in.pinned[id] = append([]string(nil), uuids...)
	}
	for id, m := range a.obsInputSent {
		in.sent[id] = make(map[string][]string, len(m))
		for uuid, urls := range m {
			in.sent[id][uuid] = slices.Clone(urls)
		}
	}
	return in
}

// wakeInputs は書き換えの worker を起こす（容量1、止まらない）。
func (g *generation) wakeInputs() {
	if g == nil || g.inputWake == nil {
		return
	}
	select {
	case g.inputWake <- struct{}{}:
	default:
	}
}

// runOBSInputWorker は世代ごとの書き換えの worker。接続の hook（起床の合図）、開門の通知、再確認の起床を同じ道で受ける。
// hook は送ってよいという許可ではない。hook 由来の試行は、hook の地図の Collection と対象の一致も確かめる。
func (a *App) runOBSInputWorker(ctx context.Context, g *generation, client any, ctl outerControl, hooks <-chan switcher.OBSConnected) {
	var opened <-chan struct{}
	if ctl != nil {
		opened = ctl.CollectionGateOpened()
	}
	for {
		var hook *switcher.OBSConnected
		select {
		case <-ctx.Done():
			return
		case e := <-hooks:
			hook = &e
		case <-opened:
		case <-g.inputWake:
		}
		a.tryOBSInputs(g, client, ctl, hook)
	}
}

// tryOBSInputs は worker の1回の試行（表 OG-U05）。URL の書き換えは obsInputRunMu で直列にする。
func (a *App) tryOBSInputs(g *generation, client any, ctl outerControl, hook *switcher.OBSConnected) {
	a.obsInputRunMu.Lock()
	defer a.obsInputRunMu.Unlock()
	// 反映中の判定・世代ごとの対象・印の中身を、1つの App.mu の区間で写す。ネットワークは待たない
	a.mu.Lock()
	switch {
	case a.apply.State == ApplyApplying && a.apply.Kind == ApplyKind("live"):
		// 反映中の hook・通知は書かず、反映の完了で再確認する（applyLive は新しい設定で自分で試す）
		g.retryPending = true
		a.mu.Unlock()
		return
	case a.apply.State == ApplyApplying && a.apply.Kind == ApplyRestart && a.current == g:
		// 再起動する保存を受理した旧世代。書かず印を残し、新世代が接続のあとに試す
		a.mu.Unlock()
		return
	}
	target := g.target
	snap := a.snapshotOBSInputsLocked()
	a.mu.Unlock()
	a.attemptOBSInputs(client, ctl, target, snap, hook)
}

// attemptOBSInputs は、制御情報と対象を確かめて書き換えを試みる。obsInputRunMu を持って呼ぶ。
// snap と target は同じ App.mu の区間で写したもの。
func (a *App) attemptOBSInputs(client any, ctl outerControl, target string, snap obsInputSnapshot, hook *switcher.OBSConnected) {
	if len(snap.targets) == 0 || ctl == nil {
		return
	}
	v := ctl.OBSControlView()
	if v.Map == nil {
		return
	}
	if hook != nil && !v.Legacy && (hook.Map == nil || hook.Map.Collection != target) {
		return // hook は許可ではない。hook の地図も対象と一致していること
	}
	recheck := a.newInputRecheck(client, ctl, v.ConnSeq, target, v.Legacy)
	if !recheck() {
		return
	}
	a.updateOBSInputs(client, switcher.OBSConnected{Map: v.Map, Legacy: v.Legacy}, target, snap, recheck)
}

// newInputRecheck は、試行の始めと途中で呼ぶ検査（表 OG-U13）。許すのは、停止前で、接続の識別が同じで、
// 表示状態が match（古い OBS は legacy）、通常の OBS は設定・core の地図・OBS の層の今の地図の Collection が
// 明示した対象と一致するとき。それ以外は false。
func (a *App) newInputRecheck(client any, ctl outerControl, connSeq uint64, target string, legacy bool) func() bool {
	mapper, hasMap := client.(interface{ ConnectedMap() (*scenemap.Map, bool) })
	return func() bool {
		v := ctl.OBSControlView()
		if v.ConnSeq != connSeq || v.Stopping || v.Legacy != legacy {
			return false
		}
		if legacy {
			return v.State == core.CollectionLegacy
		}
		if v.State != core.CollectionMatch || v.Setting != target || v.Map == nil || v.Map.Collection != target {
			return false
		}
		if !hasMap {
			return false // OBS の層の今の地図を確かめられない通常の OBS には書かない
		}
		m, connected := mapper.ConnectedMap()
		return connected && m != nil && m.Collection == target
	}
}
