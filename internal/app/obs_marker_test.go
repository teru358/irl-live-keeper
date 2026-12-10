package app

import (
	"os"
	"path/filepath"
	"sort"
	"testing"

	"github.com/teru358/irl-live-keeper/internal/config"
	"github.com/teru358/irl-live-keeper/internal/scenemap"
	"github.com/teru358/irl-live-keeper/internal/settings"
	"github.com/teru358/irl-live-keeper/internal/switcher"
)

func markerConfig(app string) *config.Config {
	c := &config.Config{Cameras: []config.Camera{{PublishPass: "publishpass", ID: "cam1"}}}
	c.Stream.App = app
	c.Stream.ReadUser, c.Stream.ReadPass = "reader", "readpass1"
	c.MediaMTX.RTSPPort = 8554
	return c
}

// 書き換えに失敗した入力が残る間は印を残し、やり直しでは探し直す。書き換え済みの入力は保存の前の条件に
// 合わないので外れ、残りだけを書き換えて印を消す。
func TestOBSInputURLRewriteRetriesAfterPartialSuccess(t *testing.T) {
	old, next := markerConfig("live"), markerConfig("next")
	a := &App{}
	(&pageBackend{app: a}).ApplySaved(old, next, settings.ChangeSummary{}, true)
	target := a.obsInputURLs["cam1"]
	f := &failOnceWriter{fakeOldMatchWriter: fakeOldMatchWriter{inputs: map[string]string{
		"a": "rtsp://reader:readpass1@h:8554/live/cam1", "b": "rtsp://reader:readpass1@h:8554/live/cam1",
		"foreign": "rtsp://reader:readpass1@h:8554/next/cam1",
	}}, failUUID: "b"}
	m := &scenemap.Map{Inputs: map[string]scenemap.Input{}}
	a.updateOBSInputsLegacy(f, switcher.OBSConnected{Map: m})
	if f.inputs["a"] != target || f.inputs["b"] == target || f.inputs["foreign"] == target {
		t.Fatalf("inputs = %v", f.inputs)
	}
	if len(a.obsInputURLs) != 1 || a.obsInputWarning.Load().Code != "app.obs_url_pending" {
		t.Fatalf("marker must stay after a failure: %v %v", a.obsInputURLs, a.obsInputWarning.Load())
	}
	f.failUUID = ""
	f.calls = nil
	a.updateOBSInputsLegacy(f, switcher.OBSConnected{Map: m})
	if len(f.calls) != 1 || f.calls[0][0] != "b" || f.inputs["b"] != target || f.inputs["foreign"] == target {
		t.Fatalf("retry calls = %v inputs = %v", f.calls, f.inputs)
	}
	if len(a.obsInputURLs) != 0 || a.updateOBSInput || a.obsInputWarning.Load().Code != "" {
		t.Fatalf("marker must be gone: %v", a.obsInputURLs)
	}
}

type failOnceWriter struct {
	fakeOldMatchWriter
	failUUID string
}

func (f *failOnceWriter) SetMediaInputURLByOldMatch(id string, paths []scenemap.CameraPath, port int, cred scenemap.Credentials, newURL string, before func(string) error) ([]string, error) {
	var written []string
	local := false
	uuids := make([]string, 0, len(f.inputs))
	for uuid := range f.inputs {
		uuids = append(uuids, uuid)
	}
	sort.Strings(uuids)
	for _, uuid := range uuids {
		if got, ok := scenemap.MatchCamera(f.inputs[uuid], &local, port, paths, cred); ok && got == id {
			if uuid == f.failUUID {
				return written, os.ErrDeadlineExceeded
			}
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

// 書き換えの処理の間に新しい保存が印を置き換えたら、古い処理の完了は新しい印を消さない。
func TestOBSInputMarkerGenerationProtectsNewMarker(t *testing.T) {
	old, next := markerConfig("live"), markerConfig("next")
	a := &App{}
	b := &pageBackend{app: a}
	b.ApplySaved(old, next, settings.ChangeSummary{}, true)
	third := markerConfig("third")
	f := &hookWriter{fakeOldMatchWriter: fakeOldMatchWriter{inputs: map[string]string{"a": "rtsp://reader:readpass1@h:8554/live/cam1"}}}
	f.hook = func() {
		a.mu.Lock()
		b.ApplySaved(next, third, settings.ChangeSummary{}, true) // 処理の途中の新しい保存
		a.mu.Unlock()
	}
	a.updateOBSInputsLegacy(f, switcher.OBSConnected{Map: &scenemap.Map{Inputs: map[string]scenemap.Input{}}})
	if len(a.obsInputURLs) != 1 || !a.updateOBSInput || a.obsInputWarning.Load().Code != "app.obs_url_pending" {
		t.Fatalf("the new marker was cleared: %v %v", a.obsInputURLs, a.obsInputWarning.Load())
	}
	// 探す条件は、まだ書き換えていない最初の保存の前（live）のまま
	if a.obsInputOld["cam1"].Path != "live/cam1" {
		t.Fatalf("old conditions: %v", a.obsInputOld)
	}
}

type hookWriter struct {
	fakeOldMatchWriter
	hook func()
}

func (f *hookWriter) SetMediaInputURLByOldMatch(id string, paths []scenemap.CameraPath, port int, cred scenemap.Credentials, newURL string, before func(string) error) ([]string, error) {
	if f.hook != nil {
		h := f.hook
		f.hook = nil
		h()
	}
	return f.fakeOldMatchWriter.SetMediaInputURLByOldMatch(id, paths, port, cred, newURL, before)
}

// A->B を保存して OBS 未接続のまま B->C を保存したら、探す条件は A のまま、書き換え先は C。
func TestOBSInputMarkerKeepsFirstUnrewrittenConditionAcrossSaves(t *testing.T) {
	a0, b0, c0 := markerConfig("a"), markerConfig("b"), markerConfig("c")
	a := &App{}
	be := &pageBackend{app: a}
	be.ApplySaved(a0, b0, settings.ChangeSummary{}, true)
	be.ApplySaved(b0, c0, settings.ChangeSummary{}, true)
	if a.obsInputOld["cam1"].Path != "a/cam1" || a.obsInputURLs["cam1"] == "" {
		t.Fatalf("marker: %v %v", a.obsInputOld, a.obsInputURLs)
	}
	f := &fakeOldMatchWriter{inputs: map[string]string{"in": "rtsp://reader:readpass1@h:8554/a/cam1", "other": "rtsp://reader:readpass1@h:8554/b/cam1"}}
	a.updateOBSInputsLegacy(f, switcher.OBSConnected{Map: &scenemap.Map{Inputs: map[string]scenemap.Input{}}})
	if len(f.calls) != 1 || f.calls[0][0] != "in" || f.inputs["other"] != "rtsp://reader:readpass1@h:8554/b/cam1" {
		t.Fatalf("calls = %v", f.calls)
	}
}

// OBS 用 URL が変わらない保存では、残っている印（書き換え先・保存の前の条件・warnings）を消さない。
// URL が変わる保存で update_obs_input が false なら消す。
func TestOBSInputMarkerSurvivesSaveThatDoesNotChangeURL(t *testing.T) {
	old, next := markerConfig("live"), markerConfig("next")
	a := &App{}
	b := &pageBackend{app: a}
	b.ApplySaved(old, next, settings.ChangeSummary{}, true)
	urls, cond := a.obsInputURLs["cam1"], a.obsInputOld["cam1"]
	unrelated := *next
	unrelated.Log.KeepDays = 99
	b.ApplySaved(next, &unrelated, settings.ChangeSummary{}, false)
	if a.obsInputURLs["cam1"] != urls || a.obsInputOld["cam1"] != cond || !a.updateOBSInput || a.obsInputWarning.Load().Code != "app.obs_url_pending" {
		t.Fatalf("marker was touched: %v %v", a.obsInputURLs, a.obsInputWarning.Load())
	}
	changed := markerConfig("again")
	b.ApplySaved(&unrelated, changed, settings.ChangeSummary{}, false)
	if a.updateOBSInput || len(a.obsInputURLs) != 0 || a.obsInputWarning.Load().Code != "" {
		t.Fatalf("unchecked URL change must clear: %v", a.obsInputURLs)
	}
}

// 元に戻したら、前の保存の書き換えの印を消す。パスワードを作り直したときだけ、作り直した資格情報で新しい印を作る。
func TestRestoreBackupClearsPendingOBSMarker(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, configName)
	cfg, err := config.Generate(path)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(path)
	if err = putBackup(t, path, raw); err != nil {
		t.Fatal(err)
	}
	a := &App{opts: Options{BaseDir: dir}, apply: Apply{State: ApplyFailed, Kind: ApplyRestart}, restarts: make(chan struct{}, 1),
		obsInputURLs: map[string]string{"cam1": "rtsp://x/next/cam1"}, obsInputOld: map[string]obsOldMatch{"cam1": {Path: "live/cam1"}}, updateOBSInput: true}
	gen := a.obsInputGen
	if err = a.RestoreBackup(); err != nil {
		t.Fatal(err)
	}
	if a.updateOBSInput || len(a.obsInputURLs) != 0 || len(a.obsInputOld) != 0 || a.obsInputGen == gen {
		t.Fatalf("marker remains after restore: %v", a.obsInputURLs)
	}
	// 読めない config を元に戻す（パスワードを作り直す）: 作り直した資格情報で新しい印、条件は元の設定
	if err = os.WriteFile(path, []byte("invalid: ["), 0600); err != nil {
		t.Fatal(err)
	}
	a.apply = Apply{State: ApplyFailed, Kind: ApplyRestart}
	if err = a.RestoreBackup(); err != nil {
		t.Fatal(err)
	}
	if !a.updateOBSInput || a.obsInputOld["cam1"].Cred.Pass != cfg.Stream.ReadPass || a.obsInputURLs["cam1"] == "" {
		t.Fatalf("regenerated marker: %v %v", a.obsInputURLs, a.obsInputOld)
	}
}

// 部分成功のあとに次の保存（A->B のあと B->C）をしても、書き換え済みの入力（x）は集まりに残り、新しい書き換え先になる。
func TestOBSInputRewrittenInputFollowsNextSave(t *testing.T) {
	a0, b0, c0 := markerConfig("a"), markerConfig("b"), markerConfig("c")
	a := &App{}
	be := &pageBackend{app: a}
	be.ApplySaved(a0, b0, settings.ChangeSummary{}, true)
	f := &failOnceWriter{fakeOldMatchWriter: fakeOldMatchWriter{inputs: map[string]string{
		"x": "rtsp://reader:readpass1@h:8554/a/cam1", "y": "rtsp://reader:readpass1@h:8554/a/cam1",
	}}, failUUID: "y"}
	m := &scenemap.Map{Inputs: map[string]scenemap.Input{"x": {}, "y": {}}}
	a.updateOBSInputsLegacy(f, switcher.OBSConnected{Map: m}) // x は B、y は失敗
	bURL := a.obsInputURLs["cam1"]
	if f.inputs["x"] != bURL || f.inputs["y"] == bURL || len(a.obsInputURLs) != 1 {
		t.Fatalf("inputs=%v", f.inputs)
	}
	be.ApplySaved(b0, c0, settings.ChangeSummary{}, true) // OBS 未接続のまま B->C
	cURL := a.obsInputURLs["cam1"]
	if a.obsInputOld["cam1"].Path != "a/cam1" || cURL == bURL {
		t.Fatalf("marker: %v", a.obsInputOld)
	}
	f.failUUID = ""
	a.updateOBSInputsLegacy(f, switcher.OBSConnected{Map: m})
	if f.inputs["x"] != cURL || f.inputs["y"] != cURL || len(a.obsInputURLs) != 0 {
		t.Fatalf("x must follow C: %v", f.inputs)
	}
}

// 処理の途中に次の保存が入っても、書き換えに成功した入力は新しい印の集まりに足され、新しい書き換え先になる。
func TestOBSInputSuccessDuringNextSaveJoinsNewMarker(t *testing.T) {
	a0, b0, c0 := markerConfig("a"), markerConfig("b"), markerConfig("c")
	a := &App{}
	be := &pageBackend{app: a}
	be.ApplySaved(a0, b0, settings.ChangeSummary{}, true)
	f := &afterWriter{fakeOldMatchWriter: fakeOldMatchWriter{inputs: map[string]string{"x": "rtsp://reader:readpass1@h:8554/a/cam1"}}}
	f.after = func() {
		a.mu.Lock()
		be.ApplySaved(b0, c0, settings.ChangeSummary{}, true)
		a.mu.Unlock()
	}
	m := &scenemap.Map{Inputs: map[string]scenemap.Input{"x": {}}}
	a.updateOBSInputsLegacy(f, switcher.OBSConnected{Map: m})
	if len(a.obsInputURLs) != 1 || len(a.obsInputUUIDs["cam1"]) != 1 || a.obsInputUUIDs["cam1"][0] != "x" {
		t.Fatalf("x must be in the new marker: %v %v", a.obsInputURLs, a.obsInputUUIDs)
	}
	cURL := a.obsInputURLs["cam1"]
	a.updateOBSInputsLegacy(f, switcher.OBSConnected{Map: m})
	if f.inputs["x"] != cURL || len(a.obsInputURLs) != 0 {
		t.Fatalf("x = %v", f.inputs["x"])
	}
}

type afterWriter struct {
	fakeOldMatchWriter
	after func()
}

func (f *afterWriter) SetMediaInputURLByOldMatch(id string, paths []scenemap.CameraPath, port int, cred scenemap.Credentials, newURL string, before func(string) error) ([]string, error) {
	w, err := f.fakeOldMatchWriter.SetMediaInputURLByOldMatch(id, paths, port, cred, newURL, before)
	if f.after != nil {
		h := f.after
		f.after = nil
		h() // 書き換えに成功したあと、まだ戻らないうちに次の保存が入る
	}
	return w, err
}

// 残りを手で直した（条件に合う入力がもう無い）とき、集まりに入力があれば失敗の注意を出さずに印を消す。
// 集まりも空で条件に合う入力も無いときだけ「見つかりません」。
func TestOBSInputFixedByHandIsNotAFailure(t *testing.T) {
	a0, b0 := markerConfig("a"), markerConfig("b")
	a := &App{}
	be := &pageBackend{app: a}
	be.ApplySaved(a0, b0, settings.ChangeSummary{}, true)
	f := &failOnceWriter{fakeOldMatchWriter: fakeOldMatchWriter{inputs: map[string]string{
		"x": "rtsp://reader:readpass1@h:8554/a/cam1", "y": "rtsp://reader:readpass1@h:8554/a/cam1",
	}}, failUUID: "y"}
	m := &scenemap.Map{Inputs: map[string]scenemap.Input{"x": {}, "y": {}}}
	a.updateOBSInputsLegacy(f, switcher.OBSConnected{Map: m})
	f.inputs["y"] = "rtsp://reader:readpass1@h:8554/b/cam1" // 手で直した
	f.failUUID = ""
	a.updateOBSInputsLegacy(f, switcher.OBSConnected{Map: m})
	if len(a.obsInputURLs) != 0 || a.obsInputWarning.Load().Code != "" {
		t.Fatalf("warning=%v", a.obsInputWarning.Load())
	}
	// 集まりも空で条件に合う入力も無い
	be.ApplySaved(b0, markerConfig("c"), settings.ChangeSummary{}, true)
	a.updateOBSInputsLegacy(&fakeOldMatchWriter{inputs: map[string]string{}}, switcher.OBSConnected{Map: &scenemap.Map{Inputs: map[string]scenemap.Input{}}})
	if a.obsInputWarning.Load().Code != "app.obs_url_missing" {
		t.Fatalf("warning=%v", a.obsInputWarning.Load())
	}
}
