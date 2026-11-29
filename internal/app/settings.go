package app

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"github.com/teru358/irl-live-keeper/internal/core"
	"github.com/teru358/irl-live-keeper/internal/i18n"
	"maps"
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
func (a *App) updateOBSInputs(client any, connected switcher.OBSConnected) {
	a.mu.Lock()
	gen := a.obsInputGen
	targets := make(map[string]string, len(a.obsInputURLs))
	for id, url := range a.obsInputURLs {
		targets[id] = url
	}
	olds := make(map[string]obsOldMatch, len(a.obsInputOld))
	for id, m := range a.obsInputOld {
		olds[id] = m
	}
	pinned := make(map[string][]string, len(a.obsInputUUIDs))
	for id, uuids := range a.obsInputUUIDs {
		pinned[id] = append([]string(nil), uuids...)
	}
	lastWritten := make(map[string]map[string]string, len(a.obsInputWritten))
	for id, m := range a.obsInputWritten {
		lastWritten[id] = maps.Clone(m)
	}
	a.mu.Unlock()
	if len(targets) == 0 || connected.Map == nil {
		return
	}
	provider, ok := client.(interface{ SetMediaInputURL(string, string) error })
	if !ok {
		return
	}
	byMatch, canMatch := client.(interface {
		SetMediaInputURLByOldMatch(string, []scenemap.CameraPath, int, scenemap.Credentials, string) ([]string, error)
	})
	owner, canOwn := client.(interface {
		SetMediaInputURLIfOwned(string, string, string, []scenemap.CameraPath, int, scenemap.Credentials, string) (bool, error)
	})
	ids := make([]string, 0, len(targets))
	for id := range targets {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	missing, failed := false, false
	for _, id := range ids {
		// 集まり（そのカメラのものと分かった入力）のうち、OBS に残っているもの。消えたものは集まりから外す
		var uuids, gone []string
		for _, uuid := range pinned[id] {
			if _, ok := connected.Map.Inputs[uuid]; ok {
				uuids = append(uuids, uuid)
			} else {
				gone = append(gone, uuid)
			}
		}
		a.removeOBSInputUUIDs(id, gone)
		sort.Strings(uuids)
		updated, inputFailed := 0, false
		var notOwned []string
		for _, uuid := range uuids {
			if old, ok := olds[id]; ok && canOwn {
				// 集まりの入力の用途が変わっていないときだけ書き換える（本体が最後に書いた URL か、保存の前の条件に合う）
				paths := []scenemap.CameraPath{{ID: id, Path: old.Path}}
				owned, err := owner.SetMediaInputURLIfOwned(id, uuid, lastWritten[id][uuid], paths, old.Port, old.Cred, targets[id])
				if err != nil {
					a.windowLogMessage("obs media input update failed", "camera", id)
					inputFailed = true
					continue
				}
				if !owned {
					notOwned = append(notOwned, uuid)
					continue
				}
			} else if err := provider.SetMediaInputURL(uuid, targets[id]); err != nil {
				a.windowLogMessage("obs media input update failed", "camera", id)
				inputFailed = true
				continue
			}
			a.recordOBSInputWritten(id, targets[id], uuid)
			updated++
		}
		a.removeOBSInputUUIDs(id, notOwned)
		if old, ok := olds[id]; ok && canMatch {
			written, err := byMatch.SetMediaInputURLByOldMatch(id, []scenemap.CameraPath{{ID: id, Path: old.Path}}, old.Port, old.Cred, targets[id])
			// 書き換えに成功した入力は、集まりに足す（途中の失敗でも、次の保存でその入力が取り残されないため）
			a.recordOBSInputWritten(id, targets[id], written...)
			updated += len(written)
			if err != nil {
				a.windowLogMessage("obs media input update failed", "camera", id)
				inputFailed = true
			}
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
	delete(a.obsInputWritten, id)
	if len(a.obsInputURLs) == 0 {
		a.updateOBSInput = false
		a.obsInputOld = nil
	}
}

// recordOBSInputWritten は、書き換えに成功した入力を、今の印のそのカメラの集まりに足し、書いた URL を覚える
// （印の世代が変わっていても。そのカメラの印が今なければ何もしない）。
func (a *App) recordOBSInputWritten(id, url string, uuids ...string) {
	if len(uuids) == 0 {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if _, ok := a.obsInputURLs[id]; !ok {
		return
	}
	if a.obsInputUUIDs == nil {
		a.obsInputUUIDs = make(map[string][]string)
	}
	if a.obsInputWritten == nil {
		a.obsInputWritten = make(map[string]map[string]string)
	}
	if a.obsInputWritten[id] == nil {
		a.obsInputWritten[id] = make(map[string]string)
	}
	for _, uuid := range uuids {
		if !slices.Contains(a.obsInputUUIDs[id], uuid) {
			a.obsInputUUIDs[id] = append(a.obsInputUUIDs[id], uuid)
		}
		a.obsInputWritten[id][uuid] = url
	}
}

// removeOBSInputUUIDs は、この処理で「集まりの入力ではない」「OBS から消えた」と分かった入力だけを、今の印の
// そのカメラの集まりから外す。そのカメラの印が今なければ何もしない（印の消去と重なっても nil の map に書かない）。
func (a *App) removeOBSInputUUIDs(id string, uuids []string) {
	if len(uuids) == 0 {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if _, ok := a.obsInputURLs[id]; !ok {
		return
	}
	if cur, ok := a.obsInputUUIDs[id]; ok {
		a.obsInputUUIDs[id] = slices.DeleteFunc(cur, func(u string) bool { return slices.Contains(uuids, u) })
	}
	delete(a.obsInputWritten[id], uuids[0])
	for _, u := range uuids[1:] {
		delete(a.obsInputWritten[id], u)
	}
}

// clearOBSInputMarker は書き換えの印をすべて消し、世代を進める。App.mu を持って呼ぶ。
func (a *App) clearOBSInputMarker() {
	a.obsInputGen++
	a.updateOBSInput = false
	a.obsInputURLs, a.obsInputOld, a.obsInputUUIDs, a.obsInputWritten = nil, nil, nil, nil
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
	nextIDs := make(map[string]bool)
	for _, cam := range saved.Next.Cameras {
		nextIDs[cam.ID] = true
	}
	a.mu.Lock()
	defer a.mu.Unlock()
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
	bakPath := path + ".bak"
	fn(&web.SettingsStore{Raw: raw, Current: current, Applying: a.apply.State == ApplyApplying,
		Owned: ownedSettingsPorts(current), Backup: func() error {
			if sha256.Sum256(raw) != a.hash {
				return nil
			}
			return settings.WriteFile(bakPath, raw)
		},
		Write: func(out []byte) error { return settings.WriteFile(path, out) }, MarkHash: func(raw []byte) { a.hash = sha256.Sum256(raw) },
		ApplySaved: b.ApplySaved, StartApply: func() { a.settingsReady <- struct{}{} }})
	return nil
}

// ApplySaved は保存に成功したあと App.mu 内で呼ぶ。版と印を保持し、反映中にする。
func (b *pageBackend) ApplySaved(old, next *config.Config, summary settings.ChangeSummary, updateOBSInput bool) {
	b.app.rememberSecrets(next.Secrets()...)
	if b.app.current != nil {
		b.app.current.logger.AddSecrets(next.Secrets()...)
	}
	b.app.pendingSettings = &savedSettings{old, next, summary, updateOBSInput}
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
	prevURLs, prevOld, prevUUIDs, prevWritten := b.app.obsInputURLs, b.app.obsInputOld, b.app.obsInputUUIDs, b.app.obsInputWritten
	b.app.obsInputGen++
	b.app.obsInputURLs = make(map[string]string)
	b.app.obsInputOld = make(map[string]obsOldMatch)
	b.app.obsInputUUIDs = nil
	b.app.obsInputWritten = nil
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
				if b.app.obsInputWritten == nil {
					b.app.obsInputWritten = make(map[string]map[string]string)
				}
				b.app.obsInputWritten[u.ID] = maps.Clone(prevWritten[u.ID])
			}
		}
	}
	b.app.updateOBSInput = len(b.app.obsInputURLs) > 0
	if !b.app.updateOBSInput {
		b.app.obsInputOld = nil
		b.app.obsInputWarning.Store(i18n.Msg{})
		return
	}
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
	change := core.SettingsChange{Scenes: &core.SceneSettings{Standby: d.StandbyScene, SceneFallbacks: d.SceneFallbacks, AutoEnabled: d.AutoEnabled, StartScene: d.StartScene, StudioModeHide: d.StudioModeHide}}
	for _, c := range d.Cameras {
		change.Cameras = append(change.Cameras, core.CameraSettings{ID: c.ID, Name: c.Name, OnBad: c.OnBad, Thresholds: c.Thresholds})
	}
	if saved.Old != nil {
		old := coreDeps(saved.Old, buildCameraURLs(saved.Old, ""))
		oldScenes := core.SceneSettings{Standby: old.StandbyScene, SceneFallbacks: old.SceneFallbacks, AutoEnabled: old.AutoEnabled, StartScene: old.StartScene, StudioModeHide: old.StudioModeHide}
		if reflect.DeepEqual(*change.Scenes, oldScenes) {
			change.Scenes = nil
		}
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
		g.obs.UpdateScenes(obsConfig(cfg).Scenes)
		if current, ok := g.obs.(interface{ ConnectedMap() (*scenemap.Map, bool) }); ok {
			if m, connected := current.ConnectedMap(); connected {
				a.updateOBSInputs(g.obs, switcher.OBSConnected{Map: m})
			}
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if err != nil {
		a.apply = Apply{State: ApplyFailed, Kind: ApplyKind("live"), Reason: i18n.Render(a.windowLang, i18n.New("app.settings_apply_failed"))}
		return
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
	kind := a.apply.Kind
	a.apply = Apply{State: ApplyApplied, Kind: kind}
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
