package app

import (
	"crypto/sha256"
	"errors"
	"os"
	"path/filepath"

	"github.com/teru358/irl-live-keeper/internal/config"
	"github.com/teru358/irl-live-keeper/internal/core"
	"github.com/teru358/irl-live-keeper/internal/redact"
	"github.com/teru358/irl-live-keeper/internal/settings"
)

// 改名の設定ファイルへの書き込み（SI-17。表 docs/superpowers/plans/2026-12-11-rename-write-table.md v0.2 §2 の A01〜A09、
// spec 第5.5節）。世代ごとの worker が core の依頼（core.RenameRequest）を受け、App.mu の中で config.yaml を書いて、
// 結果を頼んだ core の列へ入れる。通常の保存（SettingsTransaction・applyLive）の道は通らない。
// 頼みには必ず結果が1件返る。捨てるのは、結果を入れる先が止まっている（ErrStopped）ときだけ。

// renameSink は core が持つ、改名の結果を列へ入れる受け口（core.Core.EnqueueRenameResult）。試験の偽の core はなくてよい。
type renameSink interface {
	EnqueueRenameResult(core.RenameResult) error
}

// openRename は、世代の commit と反映の完了のあとに呼ぶ（g.wakeInputs() と同じ所）。それまでの依頼は、
// チャネルに保たれたまま待つ。何度呼んでもよい。
func (g *generation) openRename() {
	g.renameOpenOnce.Do(func() { close(g.renameOpen) })
}

// wakeRename は core へ「依頼を取り出した」と知らせる（容量1、止まらない）。満杯のため待っていた依頼が送り直される。
func (g *generation) wakeRename() {
	select {
	case g.renameWake <- struct{}{}:
	default:
	}
}

// isStopping は、この世代の停止が始まったか（g.mu は短く持つだけ。App.mu → g.mu の順だけで、逆はない）。
func (g *generation) isStopping() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.stopped
}

// runRenameWorker は世代ごとの改名の書き込みの worker。受付の開始（openRename）と依頼の受信を、取り消しと一緒に待つ。
// 取り消されたら、チャネルに残った依頼にも「あとで」を元の core へ返して終わる。
func (a *App) runRenameWorker(g *generation) {
	ctx := g.ctx
	select {
	case <-ctx.Done():
		a.drainRenames(g)
		return
	case <-g.renameOpen:
	}
	for {
		select {
		case <-ctx.Done():
			a.drainRenames(g)
			return
		case req := <-g.rename:
			g.wakeRename()
			a.handleRename(g, req)
		}
	}
}

// drainRenames は残った依頼ごとに、書かずに「あとで」を元の core へ返す（RW-I08。ErrStopped のときだけ捨てる）。
func (a *App) drainRenames(g *generation) {
	for {
		select {
		case req := <-g.rename:
			a.enqueueRenameResult(g, core.RenameResult{ID: req.ID, Outcome: core.RenameLater})
		default:
			return
		}
	}
}

// enqueueRenameResult は結果を、頼んだ core の列に入れる（a.current の core ではなく、世代が持つ core）。
func (a *App) enqueueRenameResult(g *generation, r core.RenameResult) {
	if sink, ok := g.core.(renameSink); ok {
		_ = sink.EnqueueRenameResult(r) // ErrStopped なら、返す先の core がもうない。捨てる
	}
}

// handleRename は依頼1件を処理する。結果の投入までは App.mu の中、OBS の層への反映（A09）は外。
func (a *App) handleRename(g *generation, req core.RenameRequest) {
	a.mu.Lock()
	res := a.writeRenameLocked(g, req)
	var scenes []string
	var version uint64
	if res.Outcome == core.RenameWritten {
		scenes, version = obsConfig(a.liveConfig).Scenes, a.settingsVersion
	}
	a.enqueueRenameResult(g, res) // A08。App.mu を持ったまま、core の応答は待たない
	a.mu.Unlock()
	// A09。書けたときだけ、取り消されていなければ、捕捉した世代の OBS の層へ（新しい世代へは呼び直さない）
	if res.Outcome == core.RenameWritten && g.ctx.Err() == nil {
		g.obs.UpdateScenes(version, scenes)
	}
}

// writeRenameLocked は A01〜A07。App.mu を持って呼ぶ。返す結果の Names は、書けたときだけ入る。
func (a *App) writeRenameLocked(g *generation, req core.RenameRequest) core.RenameResult {
	res := core.RenameResult{ID: req.ID}
	// A01: 元の世代が今の世代で、止まり始めていなくて、反映中でないこと。反映の失敗・再起動待ちの間は書く
	if a.current != g || g.isStopping() || g.ctx.Err() != nil || a.apply.State == ApplyApplying {
		res.Outcome = core.RenameLater
		return res
	}
	// A01b: 依頼を作った core が処理した通常の保存の番号が、今と違えば、そのあとに人の保存があった。
	// 送信済みの依頼が選び直した設定を上書きしないよう、書かずに前提が変わったと返す
	if req.SaveSeq != a.saveSeq {
		res.Outcome = core.RenamePreconditionsChanged
		return res
	}
	// A02: 今の設定の対象が、頼みと同じか（Password は対象に含めない）
	if a.liveConfig == nil || targetOf(a.liveConfig) != req.Target {
		res.Outcome = core.RenamePreconditionsChanged
		return res
	}
	// A03: 今の config.yaml を読み、ディスクの対象と、シーンの名前の要約を、頼みと照合する
	path := filepath.Join(a.opts.BaseDir, configName)
	raw, err := os.ReadFile(path)
	if err != nil {
		return a.renameFailed(g, res, err)
	}
	old, err := config.Parse(raw)
	if err != nil {
		return a.renameFailed(g, res, err)
	}
	if targetOf(old) != req.Target || !settings.SceneNamesOf(old).Equal(req.Before) {
		res.Outcome = core.RenamePreconditionsChanged
		return res
	}
	// A04: 要約と同じ並びの所（添字）へ、まとめて入れる。コメントと並びは残る
	out, err := settings.ApplySceneNames(raw, req.Before, req.After)
	if errors.Is(err, settings.ErrSceneNamesChanged) {
		res.Outcome = core.RenamePreconditionsChanged
		return res
	}
	if err != nil {
		return a.renameFailed(g, res, err)
	}
	// A05: 通常の保存と同じ設定の検証（old は読み直したファイル。ポートは変えないので CheckPorts は呼ばない）
	next, err := config.Parse(out)
	if err == nil {
		err = next.ValidateChanged(old)
	}
	if err != nil {
		return a.renameFailed(g, res, err)
	}
	// A06: 一時ファイルに書いて名前を替える。控え（state/config.yaml.bak）は取らない
	if err := settings.WriteFile(path, out); err != nil {
		return a.renameFailed(g, res, err)
	}
	// A07: 次の人の保存が、改名のあとの内容を控えに取れるよう hash を進め、設定の版を進め、
	// liveConfig の名前の項目を After から作り直す（反映の失敗の間も。ほかの項目は触らない）
	a.hash = sha256.Sum256(out)
	a.settingsVersion++
	a.liveConfig = withSceneNames(a.liveConfig, req.After)
	a.renameFailReason = ""
	res.Outcome = core.RenameWritten
	res.Names = settings.SceneNames{Standby: req.After.Standby, Start: req.After.Start, Fallbacks: append([]settings.SceneNameRow(nil), req.After.Fallbacks...)}
	return res
}

// renameFailed は「書けなかった」を返す。理由が前と変わったときだけ、ログに1行出す（30秒ごとの再試行で増やさない）。
// App.mu の中なので、世代の logger を使う（windowLogMessage は App.mu を取り直すので呼ばない）。
func (a *App) renameFailed(g *generation, res core.RenameResult, err error) core.RenameResult {
	res.Outcome = core.RenameFailed
	reason := redact.New(a.secrets...).Mask(err.Error())
	if reason != a.renameFailReason {
		a.renameFailReason = reason
		g.logger.Slog().Warn("could not write the scene rename to config.yaml", "error", reason)
	}
	return res
}

// withSceneNames は c の写しに、シーンの名前の項目を n から作り直して入れる（待機・開始時のシーン〔無効でも〕・待機先の行）。
// 旧い行の添字には合わせない。Enabled・自動切替・カメラ・接続先などはそのまま。
func withSceneNames(c *config.Config, n settings.SceneNames) *config.Config {
	cp := *c
	cp.OBS.StandbyScene = n.Standby
	cp.OnStreamStart.Scene = n.Start
	rows := make([]config.SceneFallback, 0, len(n.Fallbacks))
	for _, r := range n.Fallbacks {
		rows = append(rows, config.SceneFallback{Scene: r.Scene, Fallback: r.Fallback})
	}
	cp.OBS.SceneFallbacks = rows
	return &cp
}
