package app

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"github.com/teru358/irl-live-keeper/internal/core"
	"github.com/teru358/irl-live-keeper/internal/i18n"
	"github.com/teru358/irl-live-keeper/internal/obs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"sync"
	"time"

	"github.com/teru358/irl-live-keeper/internal/config"
	"github.com/teru358/irl-live-keeper/internal/scenemap"
	"github.com/teru358/irl-live-keeper/internal/settings"
	"github.com/teru358/irl-live-keeper/internal/switcher"
	"github.com/teru358/irl-live-keeper/internal/web"
)

// updateOBSInputs handles a main-connection notification. Aux calls run with
// no App.mu held, so a slow OBS response cannot block settings or status reads.
//
// The inputs to rewrite are found in two ways only: (a) the input UUIDs kept from the map before the save,
// (b) the inputs of OBS now that the settings before the save (credentials, app, rtsp_port, id) recognised as
// the source of the camera (MatchCamera, is_local_file false, ffmpeg_source). An input that does not match the
// settings before the save is never touched. A retry searches again, so an input already rewritten falls out.
//
// SI-6（表 outer-gate-table OG-U01・U13）: 呼び出し側は obsInputRunMu を持って呼ぶ。targetCollection は明示した対象、
// in は同じ App.mu の区間で写した印。通常の OBS は、地図の Collection が対象と一致しなければ何もせず印を残す
// （古い OBS はコレクションの比較だけをしない）。recheck は各カメラの前と、書き込み・印の消去・UUID の整理・注意の更新の
// 直前に呼ぶ再検査で、false なら処理全体をやめて未完了の印を残す（nil は検査しない。試験用）。
// 補助要求が送る前に失敗した（ErrAuxNotSent、ErrAuxUnavailable）ときは、残りのカメラへ進まない。
func (a *App) updateOBSInputs(client any, connected switcher.OBSConnected, targetCollection string, in obsInputSnapshot, recheck func() bool) {
	targets, olds, pinned, sent, gen := in.targets, in.olds, in.pinned, in.sent, in.gen
	if len(targets) == 0 || connected.Map == nil {
		return
	}
	if !connected.Legacy && (targetCollection == "" || connected.Map.Collection != targetCollection) {
		return
	}
	provider, ok := client.(interface{ SetMediaInputURL(string, string) error })
	if !ok {
		return
	}
	byMatch, canMatch := client.(interface {
		SetMediaInputURLByOldMatch(string, []scenemap.CameraPath, int, scenemap.Credentials, string, func(string) error) ([]string, error)
	})
	owner, canOwn := client.(interface {
		SetMediaInputURLIfOwned(string, string, []string, []scenemap.CameraPath, int, scenemap.Credentials, string, func() error) (bool, bool, error)
	})
	ids := make([]string, 0, len(targets))
	for id := range targets {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	ok2 := func() bool { return recheck == nil || recheck() }
	// 補助の呼びの中の各書き込みの直前に呼ぶ。再検査が false なら送らず（送る前の失敗）、true なら送る URL を覚える
	beforeWrite := func(id, uuid string) error {
		if !ok2() {
			return errInputStopped
		}
		a.noteOBSInputSent(id, targets[id], uuid)
		return nil
	}
	missing, failed := false, false
cameras:
	for _, id := range ids {
		if !ok2() {
			return
		}
		// 集まり（そのカメラのものと分かった入力）のうち、OBS に残っているもの。消えたものは集まりから外す
		var uuids, gone []string
		for _, uuid := range pinned[id] {
			if _, ok := connected.Map.Inputs[uuid]; ok {
				uuids = append(uuids, uuid)
			} else {
				gone = append(gone, uuid)
			}
		}
		if len(gone) > 0 {
			if !ok2() {
				return
			}
			a.removeOBSInputUUIDs(id, gone, gen)
		}
		sort.Strings(uuids)
		updated, inputFailed := 0, false
		var notOwned []string
		for _, uuid := range uuids {
			if !ok2() {
				return
			}
			if old, ok := olds[id]; ok && canOwn {
				// 集まりの入力の用途が変わっていないときだけ書き換える（本体が送った URL か、保存の前の条件に合う）。
				// 今の書き換え先と同じなら、書き換え済み
				paths := []scenemap.CameraPath{{ID: id, Path: old.Path}}
				owned, done, err := owner.SetMediaInputURLIfOwned(id, uuid, sent[id][uuid], paths, old.Port, old.Cred, targets[id], func() error { return beforeWrite(id, uuid) })
				if err != nil {
					if !errors.Is(err, errInputStopped) {
						a.windowLogMessage("obs media input update failed", "camera", id)
					}
					inputFailed = true
					if notSent(err) {
						failed = true
						break cameras
					}
					continue
				}
				if !owned {
					notOwned = append(notOwned, uuid)
					continue
				}
				_ = done
			} else {
				a.noteOBSInputSent(id, targets[id], uuid)
				if err := provider.SetMediaInputURL(uuid, targets[id]); err != nil {
					a.windowLogMessage("obs media input update failed", "camera", id)
					inputFailed = true
					if notSent(err) {
						failed = true
						break cameras
					}
					continue
				}
			}
			updated++
		}
		if len(notOwned) > 0 {
			if !ok2() {
				return
			}
			a.removeOBSInputUUIDs(id, notOwned, gen)
		}
		if old, ok := olds[id]; ok && canMatch {
			if !ok2() {
				return
			}
			written, err := byMatch.SetMediaInputURLByOldMatch(id, []scenemap.CameraPath{{ID: id, Path: old.Path}}, old.Port, old.Cred, targets[id], func(uuid string) error { return beforeWrite(id, uuid) })
			updated += len(written)
			if err != nil {
				if !errors.Is(err, errInputStopped) {
					a.windowLogMessage("obs media input update failed", "camera", id)
				}
				inputFailed = true
				if notSent(err) {
					failed = true
					break cameras
				}
			}
		}
		if !ok2() {
			return
		}
		switch {
		case inputFailed:
			failed = true // 印を残す。次の接続で、集まりの入力と保存の前の条件に合う入力を書き換え直す
		case updated > 0:
			// 集まりに入力があれば、条件に合うものが残っていなくても成功（手で直した場合など）
			a.windowLogMessage("obs media input updated", "camera", id, "count", updated)
			a.dropOBSInputMarker(id, gen)
		default:
			missing = true
			a.dropOBSInputMarker(id, gen)
		}
	}
	if !ok2() {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.obsInputGen != gen {
		return // 処理の間に新しい保存が印を置き換えた。注意の文は新しい印のもの
	}
	switch {
	case failed:
		a.obsInputWarning.Store(i18n.New("app.obs_url_pending"))
	case missing:
		a.obsInputWarning.Store(i18n.New("app.obs_url_missing"))
	default:
		a.obsInputWarning.Store(i18n.Msg{})
	}
}

// errInputStopped は、書き込みの直前の再検査が false で、書き込みを送らなかったことを表す。送る前の失敗として扱う。
var errInputStopped = fmt.Errorf("%w: 書き換えを中止した（接続・反映の状態が変わった）", obs.ErrAuxNotSent)

// notSent は、補助要求が OBS へ送る前に失敗したか（残りのカメラへ進まない判定）。
func notSent(err error) bool {
	return errors.Is(err, obs.ErrAuxNotSent) || errors.Is(err, obs.ErrAuxUnavailable)
}

// dropOBSInputMarker は、書き換えを済ませた（探しても無かった）カメラの印を消す。世代が違えば（処理の間に
// 新しい保存が印を置き換えた）何もしない。
func (a *App) dropOBSInputMarker(id string, gen uint64) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.obsInputGen != gen {
		return
	}
	delete(a.obsInputURLs, id)
	delete(a.obsInputOld, id)
	delete(a.obsInputUUIDs, id)
	delete(a.obsInputSent, id)
	if len(a.obsInputURLs) == 0 {
		a.updateOBSInput = false
		a.obsInputOld = nil
	}
}

// noteOBSInputSent は、本体が入力へ url を送る前に、今の印のそのカメラの集まりに足し、送る URL を覚える
// （成功を待たない。応答が失われても、次の保存や再接続でその入力を取り残さないため。
// 印の世代が変わっていても。そのカメラの印が今なければ何もしない）。
func (a *App) noteOBSInputSent(id, url, uuid string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if _, ok := a.obsInputURLs[id]; !ok {
		return
	}
	if a.obsInputUUIDs == nil {
		a.obsInputUUIDs = make(map[string][]string)
	}
	if a.obsInputSent == nil {
		a.obsInputSent = make(map[string]map[string][]string)
	}
	if a.obsInputSent[id] == nil {
		a.obsInputSent[id] = make(map[string][]string)
	}
	if !slices.Contains(a.obsInputUUIDs[id], uuid) {
		a.obsInputUUIDs[id] = append(a.obsInputUUIDs[id], uuid)
	}
	if !slices.Contains(a.obsInputSent[id][uuid], url) {
		a.obsInputSent[id][uuid] = append(a.obsInputSent[id][uuid], url)
	}
}

// removeOBSInputUUIDs は、この処理で「集まりの入力ではない」「OBS から消えた」と分かった入力だけを、今の印の
// そのカメラの集まりから外す。gen はこの処理が印を写した世代で、App.mu の中で今の世代と照合する（処理の間に保存が
// 印を新しくしていたら、新しい世代の UUID と送った履歴は古い処理の判断で消さない）。そのカメラの印が今なければ
// 何もしない（印の消去と重なっても nil の map に書かない）。
func (a *App) removeOBSInputUUIDs(id string, uuids []string, gen uint64) {
	if len(uuids) == 0 {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.obsInputGen != gen {
		return
	}
	if _, ok := a.obsInputURLs[id]; !ok {
		return
	}
	if cur, ok := a.obsInputUUIDs[id]; ok {
		a.obsInputUUIDs[id] = slices.DeleteFunc(cur, func(u string) bool { return slices.Contains(uuids, u) })
	}
	delete(a.obsInputSent[id], uuids[0])
	for _, u := range uuids[1:] {
		delete(a.obsInputSent[id], u)
	}
}

// clearOBSInputMarker は書き換えの印をすべて消し、世代を進める。App.mu を持って呼ぶ。
func (a *App) clearOBSInputMarker() {
	a.obsInputGen++
	a.updateOBSInput = false
	a.obsInputURLs, a.obsInputOld, a.obsInputUUIDs, a.obsInputSent = nil, nil, nil, nil
	a.obsInputWarning.Store(i18n.Msg{})
}

// captureOBSInputUUIDs preserves save-time inputs for IDs present before and after saving.
// 前の保存の印が残っているカメラは、控えを足す（書き換えていない入力の控えを失わない）。
func (a *App) captureOBSInputUUIDs(g *generation, saved *savedSettings) {
	if saved.Old == nil || saved.Next == nil {
		return
	}
	oldMapProvider, ok := g.obs.(interface{ ConnectedMap() (*scenemap.Map, bool) })
	if !ok {
		return
	}
	m, connected := oldMapProvider.ConnectedMap()
	if !connected || m == nil {
		return
	}
	// 通常の OBS で表示状態が match のときだけ控える（SI-6）。保存の前後の対象、core の対象、今の地図の Collection が
	// すべて同じでなければ、既存の控えを保ち、新しく足さない（違うコレクションの入力を控えない）
	ctl, ok := g.core.(outerControl)
	if !ok {
		return
	}
	if v := ctl.OBSControlView(); v.State != core.CollectionMatch || v.Stopping || v.Legacy ||
		v.Setting == "" || v.Setting != saved.Old.OBS.SceneCollection || v.Setting != saved.Next.OBS.SceneCollection || m.Collection != v.Setting {
		return
	}
	nextIDs := make(map[string]bool)
	for _, cam := range saved.Next.Cameras {
		nextIDs[cam.ID] = true
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	// 今回の保存が印を作った・書き換え先を新しくしたとき（同じ世代）だけ控える。URL を変えない保存では控えない
	if saved.MarkerGen == 0 || saved.MarkerGen != a.obsInputGen {
		return
	}
	if a.obsInputUUIDs == nil {
		a.obsInputUUIDs = make(map[string][]string)
	}
	for _, oldCam := range saved.Old.Cameras {
		if _, marked := a.obsInputURLs[oldCam.ID]; !marked || !nextIDs[oldCam.ID] {
			continue // 印のないカメラの集まりは作らない
		}
		for uuid, in := range m.Inputs {
			if in.CameraID == oldCam.ID && !slices.Contains(a.obsInputUUIDs[oldCam.ID], uuid) {
				a.obsInputUUIDs[oldCam.ID] = append(a.obsInputUUIDs[oldCam.ID], uuid)
			}
		}
	}
}

func (b *pageBackend) SettingsTransaction(fn func(*web.SettingsStore)) error {
	a := b.app
	a.mu.Lock()
	defer a.mu.Unlock()
	path := filepath.Join(a.opts.BaseDir, configName)
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	current := b.senderConfig
	if a.liveConfig != nil {
		current = a.liveConfig
	}
	// core の Snapshot（atomic）を1回だけ読む。変更のまとめの文とページの断りに使う読み取りで、あとの保存や
	// OBS 制御の可否を保証する値ではない。App.mu の中で pageBackend.Snapshot を呼び直さない（core を直接読む）。
	var snap core.Snapshot
	if b.Backend != nil {
		snap = b.Backend.Snapshot()
	}
	collection, known := obsCollectionKnown(snap)
	rev := a.settingsRevLocked()
	fn(&web.SettingsStore{Rev: &rev, Raw: raw, Current: current, Applying: a.apply.State == ApplyApplying,
		OBSCollectionState: snap.OBS.CollectionState, OBSCollection: collection, OBSCollectionKnown: known,
		Owned: ownedSettingsPorts(current), Backup: func() error {
			if sha256.Sum256(raw) != a.hash {
				return nil
			}
			return settings.WriteBackup(path, raw)
		},
		Write: func(out []byte) error {
			err := settings.WriteFile(path, out)
			if err == nil {
				a.saveSeq++
				a.settingsVersion++ // App.mu の中で、書けたときだけ進める（失敗・控え・UUID の記録では進めない）
			}
			return err
		}, MarkHash: func(raw []byte) { a.hash = sha256.Sum256(raw) },
		ApplySaved: b.ApplySaved, StartApply: func() { a.settingsReady <- struct{}{} }})
	return nil
}

// obsCollectionKnown は、Snapshot の OBS の今のコレクションの名前と、それが分かっているか。
// 分かっているのは、つながっていて、古い OBS でなく、名前が空でないとき。接続中の未指定でも、名前があれば分かっている。
func obsCollectionKnown(s core.Snapshot) (string, bool) {
	if !s.OBS.Connected || s.OBS.CollectionState == "legacy" || s.OBS.Collection == "" {
		return "", false
	}
	return s.OBS.Collection, true
}

// ApplySaved は保存に成功したあと App.mu 内で呼ぶ。版と印を保持し、反映中にする。
func (b *pageBackend) ApplySaved(old, next *config.Config, summary settings.ChangeSummary, updateOBSInput bool) {
	b.app.rememberSecrets(next.Secrets()...)
	if b.app.current != nil {
		b.app.current.logger.AddSecrets(next.Secrets()...)
	}
	b.app.pendingSettings = &savedSettings{Old: old, Next: next, Summary: summary, UpdateOBSInput: updateOBSInput, Version: b.app.settingsVersion, SaveSeq: b.app.saveSeq}
	kind := ApplyKind("live")
	if summary.Apply == settings.ApplyRestart {
		kind = ApplyRestart
	}
	b.app.apply = Apply{State: ApplyApplying, Kind: kind}
	// The marker belongs to the process. A save that does not change an OBS URL keeps the pending marker.
	// A save that changes one replaces it (an unchecked save clears it). The conditions of the settings before
	// the save are those of the first save that is not rewritten yet (A->B pending, then B->C: still A).
	oldURLs := make(map[string]string)
	if old != nil {
		for _, u := range buildCameraURLs(old, "") {
			oldURLs[u.ID] = u.OBSRead
		}
	}
	changed, changedIDs := old == nil, map[string]bool{}
	for _, u := range buildCameraURLs(next, "") {
		if oldURL, ok := oldURLs[u.ID]; ok && oldURL != u.OBSRead {
			changed, changedIDs[u.ID] = true, true
		}
	}
	if !changed {
		return
	}
	if !updateOBSInput {
		b.app.clearOBSInputMarker()
		return
	}
	host, _, _ := choosePublishHost("", systemInterfaces)
	prevURLs, prevOld, prevUUIDs, prevWritten := b.app.obsInputURLs, b.app.obsInputOld, b.app.obsInputUUIDs, b.app.obsInputSent
	b.app.obsInputGen++
	b.app.obsInputURLs = make(map[string]string)
	b.app.obsInputOld = make(map[string]obsOldMatch)
	b.app.obsInputUUIDs = nil
	b.app.obsInputSent = nil
	for _, u := range buildCameraURLs(next, host) {
		_, shared := oldURLs[u.ID]
		_, pending := prevURLs[u.ID]
		if !shared || (!changedIDs[u.ID] && !pending) {
			continue
		}
		b.app.obsInputURLs[u.ID] = u.OBSRead
		if cond, ok := prevOld[u.ID]; ok && pending {
			b.app.obsInputOld[u.ID] = cond
		} else if cond, ok := newOBSOldMatch(old, u.ID); ok {
			b.app.obsInputOld[u.ID] = cond
		}
		if pending && len(prevUUIDs[u.ID]) > 0 {
			if b.app.obsInputUUIDs == nil {
				b.app.obsInputUUIDs = make(map[string][]string)
			}
			b.app.obsInputUUIDs[u.ID] = append([]string(nil), prevUUIDs[u.ID]...)
			if len(prevWritten[u.ID]) > 0 {
				if b.app.obsInputSent == nil {
					b.app.obsInputSent = make(map[string]map[string][]string)
				}
				b.app.obsInputSent[u.ID] = make(map[string][]string, len(prevWritten[u.ID]))
				for uuid, urls := range prevWritten[u.ID] {
					b.app.obsInputSent[u.ID][uuid] = slices.Clone(urls)
				}
			}
		}
	}
	b.app.updateOBSInput = len(b.app.obsInputURLs) > 0
	if !b.app.updateOBSInput {
		b.app.obsInputOld = nil
		b.app.obsInputWarning.Store(i18n.Msg{})
		return
	}
	b.app.pendingSettings.MarkerGen = b.app.obsInputGen
	b.app.obsInputWarning.Store(i18n.New("app.obs_url_pending"))
}

// obsOldMatch は、保存の前の設定でそのカメラのメディアソースの URL を照合する条件（path・RTSP のポート・読み取りの資格情報）。
// 書き換えの対象は、これでそのカメラのソースと認められた入力だけ。
type obsOldMatch struct {
	Path string
	Port int
	Cred scenemap.Credentials
}

// newOBSOldMatch は設定 c でのカメラ id の照合の条件。c にそのカメラがなければ ok は false。
func newOBSOldMatch(c *config.Config, id string) (obsOldMatch, bool) {
	if c == nil {
		return obsOldMatch{}, false
	}
	for _, cam := range c.Cameras {
		if cam.ID == id {
			return obsOldMatch{Path: c.CameraPath(id), Port: c.MediaMTX.RTSPPort, Cred: scenemap.Credentials{User: c.Stream.ReadUser, Pass: c.Stream.ReadPass}}, true
		}
	}
	return obsOldMatch{}, false
}

type savedSettings struct {
	Old, Next      *config.Config
	Summary        settings.ChangeSummary
	UpdateOBSInput bool
	// Version はこの保存が設定ファイルを書いたときの版（obs の UpdateScenes に渡す）。
	Version uint64
	// SaveSeq はこの保存が書いたときの通常の保存の番号（core へ渡す。改名の依頼の照合に使う）。
	SaveSeq uint64
	// MarkerGen は、この保存が作った（書き換え先を新しくした）印の世代。印を作らなかった保存は 0。
	MarkerGen uint64
}

func ownedSettingsPorts(c *config.Config) []settings.ListeningPort {
	if c == nil {
		return nil
	}
	var out []settings.ListeningPort
	add := func(protocol string, port int) {
		out = append(out, settings.ListeningPort{Protocol: protocol, Address: fmt.Sprintf("0.0.0.0:%d", port)}, settings.ListeningPort{Protocol: protocol, Address: fmt.Sprintf(":%d", port)})
	}
	if c.MediaMTX.RTMPEnabled {
		add("tcp", c.MediaMTX.RTMPPort)
	}
	if c.MediaMTX.SRTEnabled {
		add("udp", c.MediaMTX.SRTPort)
	}
	add("tcp", c.MediaMTX.RTSPPort)
	return append(out, settings.ListeningPort{Protocol: "tcp", Address: fmt.Sprintf("127.0.0.1:%d", c.MediaMTX.APIPort)})
}

// 保存の callback は App.mu 内。開始通知は 202 の flush と unlock のあと。
func (b *pageBackend) KeepSettingsSession(token string) { b.app.savedSession = token }
func (b *pageBackend) AdminPassword() string {
	b.app.mu.Lock()
	defer b.app.mu.Unlock()
	return b.app.adminPassword
}
func (a *App) applyLive(g *generation, saved *savedSettings) {
	cfg := saved.Next
	d := coreDeps(cfg, buildCameraURLs(cfg, ""))
	// シーンの設定は、同じでも省かず、いつも全部運ぶ（開始時のシーンの名前は、配信開始時の切替が無効のときも別の項目で運ぶ。spec 第5.5節）
	change := core.SettingsChange{SaveSeq: saved.SaveSeq, Scenes: &core.SceneSettings{Standby: d.StandbyScene, SceneFallbacks: d.SceneFallbacks, AutoEnabled: d.AutoEnabled, StartScene: d.StartScene, StartSceneName: d.StartSceneName, StudioModeHide: d.StudioModeHide}}
	// 対象のコレクションは常に渡す（nil は変更なし、空への変更は空文字のポインタ）。同値なら core の門は変わらず、ScenesConfigured も出ない
	collection := d.SceneCollection
	change.SceneCollection = &collection
	for _, c := range d.Cameras {
		change.Cameras = append(change.Cameras, core.CameraSettings{ID: c.ID, Name: c.Name, OnBad: c.OnBad, Thresholds: c.Thresholds})
	}
	if saved.Old != nil {
		old := coreDeps(saved.Old, buildCameraURLs(saved.Old, ""))
		var cameras []core.CameraSettings
		for _, c := range old.Cameras {
			cameras = append(cameras, core.CameraSettings{ID: c.ID, Name: c.Name, OnBad: c.OnBad, Thresholds: c.Thresholds})
		}
		if reflect.DeepEqual(change.Cameras, cameras) {
			change.Cameras = nil
		}
	}
	change.URLs = core.BuildSettingsURLs(cfg, func() string { h, _, _ := choosePublishHost("", systemInterfaces); return h })
	ctx, cancel := context.WithTimeout(g.ctx, 2*time.Second)
	defer cancel()
	var err error
	if target, ok := g.core.(interface {
		ApplySettings(context.Context, core.SettingsChange) error
	}); ok {
		err = target.ApplySettings(ctx, change)
	} else {
		err = errors.New("core settings unavailable")
	}
	if err == nil {
		// OBS への問い合わせ（補助の接続、最大2秒）は App.mu の外で。持ったままだと窓と管理ページの状態の読み取りが止まる
		g.obs.UpdateScenes(saved.Version, obsConfig(cfg).Scenes)
		if ctl, ok := g.core.(outerControl); ok {
			// URL の書き換え。直列にして、対象は旧 liveConfig ではなく保存した新しい設定のものを、印と同じ区間で写す
			a.obsInputRunMu.Lock()
			a.mu.Lock()
			snap := a.snapshotOBSInputsLocked()
			a.mu.Unlock()
			a.attemptOBSInputs(g.obs, ctl, attemptScope{g: g, target: cfg.OBS.SceneCollection, own: saved}, snap, nil)
			a.obsInputRunMu.Unlock()
		}
	}
	if a.finishApplyLive(g, cfg, err) {
		g.wakeInputs() // 反映中に消費した通知や hook を、完了のあとに1回再確認する
	}
}

// finishApplyLive は反映の結果を App.mu の1つの区間で確定する。liveConfig と世代ごとの対象は同時に替える。
// 反映中に worker が消費した起床が残っていれば true（呼び出し側が App.mu を放してから起こす）。
func (a *App) finishApplyLive(g *generation, cfg *config.Config, err error) (wake bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	wake, g.retryPending = g.retryPending, false
	if err != nil {
		a.apply = Apply{State: ApplyFailed, Kind: ApplyKind("live"), Reason: i18n.Render(a.windowLang, i18n.New("app.settings_apply_failed"))}
		return wake
	}
	a.rememberSecrets(cfg.Admin.Password)
	g.logger.AddSecrets(cfg.Admin.Password)
	if cfg.Admin.Password != a.adminPassword {
		a.auth.KeepSession(a.savedSession)
	}
	a.adminPassword = cfg.Admin.Password
	a.savedSession = ""
	if l, ok := g.logger.(interface{ SetKeepDays(int) }); ok {
		l.SetKeepDays(cfg.Log.KeepDays)
	}
	a.windowClose = cfg.GUI.CloseAction
	a.windowPasswordUnset = cfg.Admin.Password == ""
	if raw, e := os.ReadFile(filepath.Join(a.opts.BaseDir, configName)); e == nil {
		a.hash = sha256.Sum256(raw)
	}
	a.liveConfig = cfg
	g.target = cfg.OBS.SceneCollection
	kind := a.apply.Kind
	a.apply = Apply{State: ApplyApplied, Kind: kind}
	return wake
}

// configureProcess は世代の作る順5。保存した Cookie の識別子はここまで保持する。
func (a *App) configureProcess(cfg *config.Config) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.adminPassword != cfg.Admin.Password {
		a.auth.KeepSession(a.savedSession)
	}
	a.adminPassword = cfg.Admin.Password
	a.savedSession = ""
	a.adminPort = cfg.Admin.Port
	a.windowClose = cfg.GUI.CloseAction
}

// msgBox は1つの i18n.Msg を、ほかの lock と独立に読み書きする箱。
type msgBox struct {
	mu sync.Mutex
	m  i18n.Msg
}

func (b *msgBox) Load() i18n.Msg {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.m
}

func (b *msgBox) Store(m i18n.Msg) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.m = m
}
