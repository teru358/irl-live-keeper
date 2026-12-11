package app

import (
	"context"
	"errors"
	"fmt"
	"github.com/teru358/irl-live-keeper/internal/core"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"crypto/sha256"
	"github.com/teru358/irl-live-keeper/internal/config"
	"github.com/teru358/irl-live-keeper/internal/scenemap"
	"github.com/teru358/irl-live-keeper/internal/settings"
	"github.com/teru358/irl-live-keeper/internal/switcher"
	"github.com/teru358/irl-live-keeper/internal/web"
)

type fakeMediaURLWriter struct {
	calls [][2]string
	err   error
}

func (f *fakeMediaURLWriter) SetMediaInputURL(uuid, url string) error {
	f.calls = append(f.calls, [2]string{uuid, url})
	return f.err
}

// 書き換えるのは、保存の前の地図で控えた入力（路 1）だけ。新しい設定の地図で CameraID が合うだけの入力は書き換えない。
func TestOBSInputURLRewriteUsesPinnedInputsAndClearsMarkerAfterSuccess(t *testing.T) {
	const secretURL = "rtsp://user:secret@host/live/cam1"
	a := &App{obsInputURLs: map[string]string{"cam1": secretURL}, obsInputUUIDs: map[string][]string{"cam1": {"uuid-a", "uuid-a2"}}}
	f := &fakeMediaURLWriter{}
	a.updateOBSInputsLegacy(f, switcher.OBSConnected{Map: &scenemap.Map{Inputs: map[string]scenemap.Input{
		"uuid-a": {CameraID: "cam1"}, "uuid-b": {CameraID: "cam1"}, "uuid-a2": {CameraID: "cam1"},
	}}})
	if len(f.calls) != 2 || f.calls[0] != [2]string{"uuid-a", secretURL} || f.calls[1] != [2]string{"uuid-a2", secretURL} {
		t.Fatalf("writes = %v", f.calls)
	}
	if len(a.obsInputURLs) != 0 || a.obsInputWarning.Load().Code != "" {
		t.Fatalf("marker/warning remains: %#v %#v", a.obsInputURLs, a.obsInputWarning.Load())
	}
}

// 資格情報が今の設定と違う入力（StaleCameraID）は、そのカメラのソースではないので、地図からの探索では書き換えない。
func TestOBSInputURLRewriteDoesNotTouchStaleInputs(t *testing.T) {
	a := &App{obsInputURLs: map[string]string{"cam1": "rtsp://reader:new@host/live/cam1"}, updateOBSInput: true}
	f := &fakeMediaURLWriter{}
	a.updateOBSInputsLegacy(f, switcher.OBSConnected{Map: &scenemap.Map{Inputs: map[string]scenemap.Input{
		"uuid-stale": {Name: "メイン", StaleCameraID: "cam1"},
	}}})
	if len(f.calls) != 0 {
		t.Fatalf("stale の入力を書き換えた: %v", f.calls)
	}
}

type fakeOldMatchWriter struct {
	fakeMediaURLWriter
	inputs map[string]string // uuid -> URL
}

func (f *fakeOldMatchWriter) SetMediaInputURL(uuid, url string) error {
	if f.err == nil {
		f.inputs[uuid] = url
	}
	return f.fakeMediaURLWriter.SetMediaInputURL(uuid, url)
}

func (f *fakeOldMatchWriter) SetMediaInputURLByOldMatch(id string, paths []scenemap.CameraPath, port int, cred scenemap.Credentials, newURL string, before func(string) error) ([]string, error) {
	var written []string
	local := false
	uuids := make([]string, 0, len(f.inputs))
	for uuid := range f.inputs {
		uuids = append(uuids, uuid)
	}
	sort.Strings(uuids) // 処理の順を固定する
	for _, uuid := range uuids {
		if got, ok := scenemap.MatchCamera(f.inputs[uuid], &local, port, paths, cred); ok && got == id {
			if before != nil {
				if err := before(uuid); err != nil {
					return written, err
				}
			}
			f.calls = append(f.calls, [2]string{uuid, newURL})
			f.inputs[uuid] = newURL
			written = append(written, uuid)
		}
	}
	return written, nil
}

// OBS 未接続で保存し（UUID の控えなし）、読み取りのパスワードを old から new に作り直したとき、
// 保存の前の資格情報で一致した入力だけを書き換える。同じ path でも別の資格情報の入力は書き換えない。
func TestOBSInputURLRewriteByOldCredentialsOnly(t *testing.T) {
	const newURL = "rtsp://reader:new@relay:8554/live/cam1"
	a := &App{obsInputURLs: map[string]string{"cam1": newURL}, updateOBSInput: true,
		obsInputOld: map[string]obsOldMatch{"cam1": {Path: "live/cam1", Port: 8554, Cred: scenemap.Credentials{User: "reader", Pass: "old"}}}}
	f := &fakeOldMatchWriter{inputs: map[string]string{
		"uuid-own":     "rtsp://reader:old@relay:8554/live/cam1",
		"uuid-foreign": "rtsp://other:foreign@elsewhere:8554/live/cam1",
		"uuid-nocred":  "rtsp://relay:8554/live/cam1",
	}}
	// 地図では、新しい資格情報にどれも一致しない（stale）
	a.updateOBSInputsLegacy(f, switcher.OBSConnected{Map: &scenemap.Map{Inputs: map[string]scenemap.Input{
		"uuid-own": {StaleCameraID: "cam1"}, "uuid-foreign": {StaleCameraID: "cam1"}, "uuid-nocred": {StaleCameraID: "cam1"},
	}}})
	if len(f.calls) != 1 || f.calls[0] != [2]string{"uuid-own", newURL} {
		t.Fatalf("writes = %v", f.calls)
	}
	if a.updateOBSInput || a.obsInputOld != nil {
		t.Fatalf("marker remains: %+v", a)
	}
}

// 保存の前から資格情報が違う入力は、path・ポートの変更でも書き換わらない（意図した変化）。
func TestOBSInputURLRewriteStaleBeforeSaveStaysWhenPortChanges(t *testing.T) {
	a := &App{obsInputURLs: map[string]string{"cam1": "rtsp://reader:pass@relay:9554/live/cam1"}, updateOBSInput: true,
		obsInputOld: map[string]obsOldMatch{"cam1": {Path: "live/cam1", Port: 8554, Cred: scenemap.Credentials{User: "reader", Pass: "pass"}}}}
	f := &fakeOldMatchWriter{inputs: map[string]string{"uuid-stale": "rtsp://reader:older@relay:8554/live/cam1"}}
	a.updateOBSInputsLegacy(f, switcher.OBSConnected{Map: &scenemap.Map{Inputs: map[string]scenemap.Input{"uuid-stale": {StaleCameraID: "cam1"}}}})
	if len(f.calls) != 0 {
		t.Fatalf("書き換えた: %v", f.calls)
	}
}

func TestOBSInputURLRewriteRetainsMarkerOnAuxFailure(t *testing.T) {
	const secretURL = "rtsp://user:secret@host/live/cam1"
	a := &App{obsInputURLs: map[string]string{"cam1": secretURL}, obsInputUUIDs: map[string][]string{"cam1": {"uuid-a"}}}
	f := &fakeMediaURLWriter{err: errors.New("deadline")}
	a.updateOBSInputsLegacy(f, switcher.OBSConnected{Map: &scenemap.Map{Inputs: map[string]scenemap.Input{"uuid-a": {CameraID: "cam1"}}}})
	if a.obsInputURLs["cam1"] != secretURL || a.obsInputWarning.Load().Code != "app.obs_url_pending" {
		t.Fatalf("failure state: %#v %#v", a.obsInputURLs, a.obsInputWarning.Load())
	}
	if strings.Contains(fmt.Sprint(a.obsInputWarning.Load()), "secret") {
		t.Fatal("warning leaked URL password")
	}
}

func TestOBSInputURLRewriteDropsMissingInputAndWarns(t *testing.T) {
	a := &App{obsInputURLs: map[string]string{"cam1": "rtsp://host/live/cam1"}, updateOBSInput: true}
	f := &fakeMediaURLWriter{}
	a.updateOBSInputsLegacy(f, switcher.OBSConnected{Map: &scenemap.Map{Inputs: map[string]scenemap.Input{}}})
	if a.updateOBSInput || a.obsInputWarning.Load().Code != "app.obs_url_missing" || len(f.calls) != 0 {
		t.Fatalf("missing state: %+v calls=%v", a, f.calls)
	}
}

func TestOBSInputURLRewriteHonorsUncheckedSave(t *testing.T) {
	a := &App{obsInputURLs: map[string]string{"old": "stale"}, updateOBSInput: true}
	f := &fakeMediaURLWriter{}
	(&pageBackend{app: a}).ApplySaved(nil, &config.Config{}, settings.ChangeSummary{}, false)
	if a.updateOBSInput || len(a.obsInputURLs) != 0 {
		t.Fatalf("unchecked save left marker: %#v", a.obsInputURLs)
	}
	a.updateOBSInputsLegacy(f, switcher.OBSConnected{Map: &scenemap.Map{Inputs: map[string]scenemap.Input{"u": {CameraID: "old"}}}})
	if len(f.calls) != 0 {
		t.Fatalf("unchecked save wrote OBS: %v", f.calls)
	}
}

func TestOBSInputURLMarkerTracksLatestSavedURLInProcess(t *testing.T) {
	a := &App{}
	old := &config.Config{Cameras: []config.Camera{{PublishPass: "publishpass", ID: "cam1"}}}
	next := &config.Config{Cameras: []config.Camera{{PublishPass: "publishpass", ID: "cam1"}}}
	next.Stream.App = "live"
	b := &pageBackend{app: a}
	b.ApplySaved(old, next, settings.ChangeSummary{}, true)
	if a.obsInputURLs["cam1"] == "" || len(a.obsInputURLs) != 1 {
		t.Fatalf("marker not set for new camera id: %#v", a.obsInputURLs)
	}
	first := a.obsInputURLs["cam1"]
	third := *next
	third.Stream.ObsReadHost = "obs.example"
	b.ApplySaved(next, &third, settings.ChangeSummary{}, true)
	if a.obsInputURLs["cam1"] == "" || a.obsInputURLs["cam1"] == first {
		t.Fatalf("marker did not follow changed URL: %#v", a.obsInputURLs)
	}
}

func TestSettingsTransactionAndHandoff(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, configName)
	cfg, err := config.Generate(path)
	if err != nil {
		t.Fatal(err)
	}
	a := &App{opts: Options{BaseDir: dir}}
	b := &pageBackend{app: a, senderConfig: cfg}
	err = b.SettingsTransaction(func(s *web.SettingsStore) {
		out, e := settings.Rewrite(s.Raw, []settings.Change{{Path: "log.keep_days", Value: 3}})
		if e != nil {
			t.Fatal(e)
		}
		if e = s.Write(out); e != nil {
			t.Fatal(e)
		}
		next, e := config.Parse(out)
		if e != nil {
			t.Fatal(e)
		}
		s.ApplySaved(cfg, next, settings.ClassifyChanges(cfg, next, true), true)
	})
	if err != nil {
		t.Fatal(err)
	}
	if a.pendingSettings == nil || !a.pendingSettings.UpdateOBSInput || a.pendingSettings.Next.Log.KeepDays != 3 || a.apply.State != ApplyApplying {
		t.Fatal("missing handoff")
	}
	if err = b.SettingsTransaction(func(s *web.SettingsStore) {
		if !s.Applying {
			t.Fatal("save must start applying")
		}
		raw, _ := os.ReadFile(path)
		if settings.Hash(raw) != settings.Hash(s.Raw) {
			t.Fatal("stale bytes")
		}
	}); err != nil {
		t.Fatal(err)
	}
}

func TestSettingsBackupOnlyCurrentGeneration(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, configName)
	cfg, err := config.Generate(path)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	a := &App{opts: Options{BaseDir: dir}, hash: sha256.Sum256(raw)}
	b := &pageBackend{app: a, senderConfig: cfg}
	callBackup := func() error {
		return b.SettingsTransaction(func(s *web.SettingsStore) {
			if e := s.Backup(); e != nil {
				t.Error(e)
			}
		})
	}
	if err = callBackup(); err != nil {
		t.Fatal(err)
	}
	bak, _ := os.ReadFile(settings.BackupPath(path))
	if string(bak) != string(raw) {
		t.Fatal("current generation was not backed up")
	}
	if _, statErr := os.Stat(path + ".bak"); !os.IsNotExist(statErr) {
		t.Fatal("the backup must be in state/, not next to config.yaml")
	}
	external := append(append([]byte(nil), raw...), []byte("# external edit\n")...)
	if err = os.WriteFile(path, external, 0600); err != nil {
		t.Fatal(err)
	}
	if err = callBackup(); err != nil {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(settings.BackupPath(path))
	if string(after) != string(bak) {
		t.Fatal("external edit replaced backup")
	}
}

func TestRestoreBackupSwapsFilesAndSchedulesRevert(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, configName)
	old, err := config.Generate(path)
	if err != nil {
		t.Fatal(err)
	}
	oldRaw, _ := os.ReadFile(path)
	next := *old
	next.Log.KeepDays++
	nextRaw, err := settings.Rewrite(oldRaw, []settings.Change{{Path: "log.keep_days", Value: next.Log.KeepDays}})
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, nextRaw, 0600); err != nil {
		t.Fatal(err)
	}
	if err = putBackup(t, path, oldRaw); err != nil {
		t.Fatal(err)
	}
	store, notices := core.NewSceneIDsStore(), core.NewNoticesStore()
	genBefore := store.Generation()
	a := &App{opts: Options{BaseDir: dir}, apply: Apply{State: ApplyFailed, Kind: ApplyRestart}, restarts: make(chan struct{}, 1), sceneIDsStore: store, noticesStore: notices}
	if err = a.RestoreBackup(); err != nil {
		t.Fatal(err)
	}
	if store.Generation() == genBefore {
		t.Error("控えから戻しても、記録の入れ物を捨てていない")
	}
	if a.noticesStore != notices {
		t.Error("お知らせの入れ物は捨てない")
	}
	got, _ := os.ReadFile(path)
	rotated, _ := os.ReadFile(settings.BackupPath(path))
	restored, parseErr := config.Parse(got)
	if parseErr != nil || restored.Log.KeepDays != old.Log.KeepDays || restored.Cameras[0].PublishPass != old.Cameras[0].PublishPass || string(rotated) != string(nextRaw) || a.apply.State != ApplyApplying || a.apply.Kind != ApplyRevert || len(a.restarts) != 1 {
		t.Fatal("backup was not swapped and restart scheduled")
	}
}

type settingsCore struct {
	coreRunner
	change core.SettingsChange
	err    error
}

func (c *settingsCore) ApplySettings(_ context.Context, v core.SettingsChange) error {
	c.change = v
	return c.err
}

type settingsOBS struct {
	obsRunner
	names   []string
	version uint64
	calls   int
}

func (o *settingsOBS) UpdateScenes(ver uint64, v []string) {
	o.version, o.names, o.calls = ver, v, o.calls+1
}

type settingsLog struct {
	logHandle
	secrets []string
	days    int
}

func (l *settingsLog) AddSecrets(v ...string) { l.secrets = append(l.secrets, v...) }
func (l *settingsLog) SetKeepDays(v int)      { l.days = v }
func TestApplyLiveDeliveryAndFailure(t *testing.T) {
	for _, fail := range []bool{false, true} {
		t.Run(fmt.Sprint(fail), func(t *testing.T) {
			cfg := testConfig(t)
			cfg.GUI.CloseAction = "exit"
			cfg.Log.KeepDays = 3
			cfg.OBS.StandbyScene = "new-scene"
			c := &settingsCore{}
			if fail {
				c.err = errors.New("secret must not appear")
			}
			o, l := &settingsOBS{}, &settingsLog{}
			a := &App{auth: web.NewAuth(nil), apply: Apply{State: ApplyApplying}, opts: Options{BaseDir: t.TempDir()}}
			g := &generation{ctx: context.Background(), core: c, obs: o, logger: l}
			a.applyLive(g, &savedSettings{Next: cfg})
			if fail {
				if a.Apply().State != ApplyFailed || strings.Contains(a.Apply().Reason, "secret") {
					t.Fatal(a.Apply())
				}
				return
			}
			if a.Apply().State != ApplyApplied || a.windowClose != "exit" || l.days != 3 || len(l.secrets) != 1 || o.names[0] != "new-scene" {
				t.Fatal("届け先の不一致")
			}
			if c.change.Scenes.Standby != "new-scene" || len(c.change.Cameras) != len(cfg.Cameras) || len(c.change.URLs) != len(cfg.Cameras) {
				t.Fatal("core の反映が不足")
			}
		})
	}
}

func TestSavedSettingsRoutesAndBusy(t *testing.T) {
	for _, restart := range []bool{false, true} {
		t.Run(fmt.Sprint(restart), func(t *testing.T) {
			old := testConfig(t)
			next := *old
			next.Admin.Password = "changed-password"
			next.Log.KeepDays = 3
			if restart {
				next.Admin.Port++
			}
			a := &App{running: true, restarts: make(chan struct{}, 1)}
			b := &pageBackend{app: a}
			b.ApplySaved(old, &next, settings.ClassifyChanges(old, &next, true), true)
			want := ApplyKind("live")
			if restart {
				want = ApplyRestart
			}
			if a.apply.State != ApplyApplying || a.apply.Kind != want || a.updateOBSInput {
				t.Fatal(a.apply)
			}
			if err := a.Restart(); err != ErrApplying {
				t.Fatal("反映中の再起動", err)
			}
			if len(a.restarts) != 0 {
				t.Fatal("202 より前に実行を開始した")
			}
		})
	}
}

func TestOBSURLRewriteOnlySharedIDs(t *testing.T) {
	for _, connected := range []bool{false, true} {
		t.Run(fmt.Sprint(connected), func(t *testing.T) {
			old := &config.Config{Cameras: []config.Camera{{PublishPass: "publishpass", ID: "cam1"}, {ID: "cam2"}, {ID: "cam3"}}}
			old.Stream.App = "before"
			old.MediaMTX.RTSPPort = 8554
			next := *old
			next.Stream.App = "after"
			next.Cameras = []config.Camera{{PublishPass: "publishpass", ID: "cam3"}, {ID: "cam4"}, {ID: "cam1"}}
			a := &App{}
			(&pageBackend{app: a}).ApplySaved(old, &next, settings.ClassifyChanges(old, &next, true), true)
			if len(a.obsInputURLs) != 2 || a.obsInputURLs["cam2"] != "" || a.obsInputURLs["cam4"] != "" {
				t.Fatalf("targets: %v", a.obsInputURLs)
			}
			for _, id := range []string{"cam1", "cam3"} {
				if a.obsInputOld[id].Path != "before/"+id || a.obsInputOld[id].Port != 8554 {
					t.Fatalf("old conditions: %v", a.obsInputOld)
				}
			}
			m := &scenemap.Map{Inputs: map[string]scenemap.Input{"removed": {CameraID: "cam2"}, "one": {CameraID: "cam1"}, "three": {CameraID: "cam3"}, "new": {CameraID: "cam4"}}}
			f := &fakeOldMatchWriter{inputs: map[string]string{
				"one": "rtsp://h:8554/before/cam1", "three": "rtsp://h:8554/before/cam3",
				"removed": "rtsp://h:8554/before/cam2", "new": "rtsp://h:8554/before/cam4", "other-app": "rtsp://h:8554/after/cam1",
			}}
			if connected {
				a.captureMatched(m, &savedSettings{Old: old, Next: &next, MarkerGen: a.obsInputGen})
			} else {
				m = &scenemap.Map{Inputs: map[string]scenemap.Input{}}
			}
			a.updateOBSInputsLegacy(f, switcher.OBSConnected{Map: m})
			if len(f.calls) != 2 {
				t.Fatalf("calls=%v", f.calls)
			}
			for _, call := range f.calls {
				if call[0] == "removed" || call[0] == "new" || strings.HasSuffix(call[1], "/cam2") || strings.HasSuffix(call[1], "/cam4") {
					t.Fatalf("calls=%v", f.calls)
				}
			}
		})
	}
}

type cameraMapOBS struct {
	obsRunner
	m *scenemap.Map
}

func (f *cameraMapOBS) ConnectedMap() (*scenemap.Map, bool) { return f.m, true }

func TestOBSURLRewriteWhenCameraCountChanges(t *testing.T) {
	old := &config.Config{Cameras: []config.Camera{{PublishPass: "publishpass", ID: "cam1"}, {ID: "cam2"}, {ID: "cam3"}}}
	old.Stream.App = "before"
	next := *old
	next.Stream.App = "after"
	next.Cameras = []config.Camera{{PublishPass: "publishpass", ID: "cam3"}}
	a := &App{}
	(&pageBackend{app: a}).ApplySaved(old, &next, settings.ClassifyChanges(old, &next, true), true)
	m := &scenemap.Map{Inputs: map[string]scenemap.Input{"deleted": {CameraID: "cam1"}, "retained": {CameraID: "cam3"}}}
	a.captureMatched(m, &savedSettings{Old: old, Next: &next, MarkerGen: a.obsInputGen})
	if len(a.obsInputUUIDs) != 1 || len(a.obsInputUUIDs["cam3"]) != 1 || a.obsInputUUIDs["cam3"][0] != "retained" {
		t.Fatalf("pinned=%v", a.obsInputUUIDs)
	}
	f := &fakeMediaURLWriter{}
	a.updateOBSInputsLegacy(f, switcher.OBSConnected{Map: m})
	if len(f.calls) != 1 || f.calls[0][0] != "retained" || !strings.HasSuffix(f.calls[0][1], "/after/cam3") {
		t.Fatalf("calls=%v", f.calls)
	}
}

func TestWindowRestoreUnreadableConfigRegeneratesCredentials(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, configName)
	old, err := config.Generate(path)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = putBackup(t, path, raw); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, []byte("invalid: ["), 0600); err != nil {
		t.Fatal(err)
	}
	a := &App{opts: Options{BaseDir: dir}, apply: Apply{State: ApplyFailed, Kind: ApplyRestart}, restarts: make(chan struct{}, 1)}
	if err = a.RestoreBackup(); err != nil {
		t.Fatal(err)
	}
	next, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if next.Cameras[0].PublishPass == old.Cameras[0].PublishPass || next.Stream.ReadPass == old.Stream.ReadPass || !a.WindowState().CredentialReset {
		t.Fatal("window restore reused credentials or omitted notice")
	}
}
