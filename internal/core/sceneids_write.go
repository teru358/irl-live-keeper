package core

import (
	"slices"

	"github.com/teru358/irl-live-keeper/internal/i18n"
	"github.com/teru358/irl-live-keeper/internal/sceneids"
	"github.com/teru358/irl-live-keeper/internal/settings"
	"github.com/teru358/irl-live-keeper/internal/switcher"
)

// 改名の設定ファイルへの書き込み（SI-17。表 docs/superpowers/plans/2026-12-11-rename-write-table.md v0.2、
// spec 第5.2節・第5.5節・第6.2節）。core は、控え（writing）を作って scene-ids.json に保存し、保存が済んでから
// app へ書き込みを頼み、app の結果（EnqueueRenameResult の列）で記録を移す。中核ループだけが触る。

// RenameRequest は core が app へ頼む、設定ファイルへの改名の書き込み（表 §2）。
// ID は控えの番号（その core の中で数える。結果と突き合わせる）。Target は頼んだ時点の対象、
// Before・After は書く前と書いたあとのシーンの名前の要約。
type RenameRequest struct {
	ID int
	// SaveSeq は依頼を送る時点で core が処理していた、通常の保存の最新の番号。app は今の番号と違えば書かない
	// （送信済みの依頼が、そのあとの人の保存をまたいで、選び直した設定を上書きしないため）。
	SaveSeq uint64
	Target  sceneids.Target
	Before  settings.SceneNames
	After   settings.SceneNames
}

// renamePhase は控えの段階（RW-D01）。
type renamePhase uint8

const (
	phaseNone   renamePhase = iota
	phaseSaving             // 控えを scene-ids.json に保存している（保存待ち）
	phaseAsk                // 保存が済んだ。app へ頼む（依頼の送り先が満杯なら待つ）
	phaseSent               // app へ頼んだ。結果待ち
)

// renameState は改名の書き込みの状態（RW-D01）。
type renameState struct {
	// sink は app が世代ごとに作る依頼の送り先（容量1）。nil なら頼まず、控えも作らない。wake は app が依頼を
	// 取り出したあとの起床（満杯で待っていた依頼を送り直す）。
	sink chan<- RenameRequest
	wake <-chan struct{}

	nextID     int         // 控えの番号の発行（その core の中で1から。再利用しない）
	writingRev uint64      // 今の控えを作った revision
	phase      renamePhase // 今の控えの段階
	deferred   int         // 「あとで」「前提が変わった」の続けた回数（上限5）
	latch      bool        // 「書けませんでした」の注意を出すか
	inputSeq   uint64      // 処理した通常の保存の最新の番号（SettingsChange.SaveSeq。起動時は Deps.SaveSeq）

	// sendProbe は依頼を送る直前に呼ぶ試験用の観測点（nil なら呼ばない）。
	sendProbe func(RenameRequest)
}

const deferredLimit = 5

func cloneNames(n settings.SceneNames) settings.SceneNames {
	n.Fallbacks = slices.Clone(n.Fallbacks)
	return n
}

// dropWriting は控えを捨てる。revision を進め（古い保存の完了を無効にする）、回数には数えない（RW-D04）。
func (c *Core) dropWriting() {
	st := &c.ids
	if st.file.Writing == nil {
		return
	}
	st.file.Writing = nil
	st.rev++
	c.rn.phase = phaseNone
}

// dropStaleWriting は、今のシーンの名前の要約が控えの before と違えば、全段階で控えを捨てる（RW-D04。
// 通常の設定入力と、id の合わない Written の名前の取り込みのあと）。
func (c *Core) dropStaleWriting() {
	if w := c.ids.file.Writing; w != nil && !c.sceneNames().Equal(w.Before) {
		c.dropWriting()
	}
}

// resetWriteFailed は「書けませんでした」の注意の回数と印を消す。
func (c *Core) resetWriteFailed() {
	c.rn.deferred, c.rn.latch = 0, false
	c.setWriteFailed(false)
}

// restoreWriteFailed は起動のとき、保存した notices に書込失敗の条件があれば、印を戻す（RW-D06）。
// 最初の評価までは、status もベルも並べない。書けたと分かっている起動（対象の変更・控えが after）では戻さない。
func (c *Core) restoreWriteFailed() {
	if c.notices.findCond(condKey(condSceneWriteFailed, map[string]any{})) == nil {
		return
	}
	switch c.ids.startup {
	case sceneids.StartupTargetChanged, sceneids.StartupApplied:
		return
	}
	c.rn.latch = true
	c.notices.wfWanted = true
}

// afterResolve は一致の引き直し（resolveMatch）のあとに、書き込みの控えを決める（RW-E01・E02・D04・D05）。
// 候補が全部なくなっていれば、書込失敗の印を消す。控えのない一致の引き直しが書き込みを頼むなら、控えを作る。
// 保存待ち・依頼待ちの控えは、候補が変われば捨てて作り直す。結果待ちは、地図だけでは捨てない。
func (c *Core) afterResolve(res sceneids.Result, names settings.SceneNames) {
	st, rn := &c.ids, &c.rn
	if len(res.Candidates) == 0 {
		c.resetWriteFailed()
	}
	if rn.sink == nil || c.stop.started {
		return
	}
	want := len(res.Candidates) > 0 && !res.Blocked
	if w := st.file.Writing; w != nil {
		if rn.phase == phaseSent {
			return
		}
		if want {
			nw := sceneids.NewWriting(w.ID, names, res)
			if nw.After.Equal(w.After) && slices.Equal(nw.Changes, w.Changes) {
				return // 同じ控えを保つ
			}
		}
		c.dropWriting()
	}
	if !want {
		return
	}
	rn.nextID++
	nw := sceneids.NewWriting(rn.nextID, names, res)
	st.file.Writing = &nw
	st.rev++
	rn.writingRev = st.rev
	rn.phase = phaseSaving
}

// advanceRename は、控えの保存が済んだら app へ頼む（RW-D02・D03）。保存の完了（onSceneIDsSaved）と、
// app が依頼を取り出した起床から呼ぶ。送り先が満杯なら依頼待ちのまま待つ。停止の開始後は頼まない。
func (c *Core) advanceRename() {
	rn := &c.rn
	if rn.sink == nil || c.stop.started {
		return
	}
	w := c.ids.file.Writing
	if w == nil {
		rn.phase = phaseNone
		return
	}
	if rn.phase == phaseSaving && c.ids.savedRev >= rn.writingRev {
		rn.phase = phaseAsk
	}
	if rn.phase != phaseAsk {
		return
	}
	req := RenameRequest{ID: w.ID, SaveSeq: rn.inputSeq, Target: c.ids.file.Target, Before: cloneNames(w.Before), After: cloneNames(w.After)}
	if rn.sendProbe != nil {
		rn.sendProbe(req)
	}
	select {
	case rn.sink <- req:
		rn.phase = phaseSent
	default:
	}
}

// onRenameFreed は app が依頼を取り出した起床。満杯で待っていた依頼を送り直す。
func (c *Core) onRenameFreed() { c.advanceRename() }

// onRenameResult は app の改名の結果を、列の順に処理する（RW-R01〜R06）。中核ループだけが呼ぶ。
func (c *Core) onRenameResult(r RenameResult) {
	st, rn := &c.ids, &c.rn
	w := st.file.Writing
	match := w != nil && w.ID == r.ID
	switch r.Outcome {
	case RenameWritten:
		var changes []sceneids.Change
		if match {
			// 控えのとおりに記録を移す（移す前の記録から、まとめて作り直す）
			wr := *w
			st.file.Writing = nil
			st.rev++
			rn.phase = phaseNone
			c.setEntries(sceneids.ApplyWriting(st.file.Entries, wr))
			c.resetWriteFailed()
			changes = wr.Changes
		}
		// 古い結果（id が合わない）でも、書けたファイルの名前は、列の順に取り入れる
		c.adoptNames(r.Names)
		for _, ch := range changes {
			if ch.From != ch.To {
				c.addEvent(evRenamed, i18n.New("notice.scene_renamed", "from", ch.From, "to", ch.To), pageSwitching)
			}
		}
	case RenameFailed:
		if !match {
			return
		}
		c.dropWriting()
		rn.latch = true
		c.setWriteFailed(true)
	case RenameLater, RenamePreconditionsChanged:
		if !match {
			return
		}
		c.dropWriting()
		if rn.deferred < deferredLimit {
			rn.deferred++
		}
		if rn.deferred >= deferredLimit {
			rn.latch = true
		}
		c.setWriteFailed(rn.latch)
	}
}

// adoptNames は書けたファイルのシーンの名前を取り入れる。カメラ・自動切替の有効・無効・Studio Mode の設定は変えず、
// settings_applied も出さない（表 §3。通常の保存の「名前を新しくする」道を分けて使う）。
func (c *Core) adoptNames(n settings.SceneNames) {
	prev := c.outerState
	c.standbyName = n.Standby
	c.fallbackRows = make([]switcher.FallbackRow, 0, len(n.Fallbacks))
	for _, row := range n.Fallbacks {
		c.fallbackRows = append(c.fallbackRows, switcher.FallbackRow{Scene: row.Scene, Fallback: row.Fallback})
	}
	c.startName = n.Start
	if c.startScene != nil {
		v := n.Start
		c.startScene = &v
	}
	c.finishScenes(prev, c.currentScenes(), true)
}

// currentScenes は今の名前と設定から作ったシーンの設定（独立した写し）。
func (c *Core) currentScenes() SceneSettings {
	return cloneScenes(SceneSettings{Standby: c.standbyName, SceneFallbacks: c.fallbackRows, AutoEnabled: c.autoEnabled,
		StartScene: c.startScene, StartSceneName: c.startName, StudioModeHide: c.studioHide})
}
