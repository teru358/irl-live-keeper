package app

import (
	"os"
	"slices"
	"testing"

	"github.com/teru358/irl-live-keeper/internal/config"
	"github.com/teru358/irl-live-keeper/internal/scenemap"
	"github.com/teru358/irl-live-keeper/internal/settings"
	"github.com/teru358/irl-live-keeper/internal/switcher"
)

// ownedWriter は SetMediaInputURLIfOwned を持つ偽の書き手。入力の今の URL が、本体が送った URL か、
// 保存の前の条件に合うときだけ書き換える（実際の WS と同じ規則）。lose が true の間は、書き換えは OBS に届くが
// 応答が失われて失敗になる。
type ownedWriter struct {
	fakeOldMatchWriter
	hook func(uuid string) // 応答を待っている間に起きること
	lose bool
}

func (f *ownedWriter) SetMediaInputURLIfOwned(id, uuid string, sent []string, paths []scenemap.CameraPath, port int, cred scenemap.Credentials, newURL string, before func()) (bool, bool, error) {
	if f.hook != nil {
		h := f.hook
		f.hook = nil
		h(uuid)
	}
	local := false
	cur := f.inputs[uuid]
	if cur == newURL {
		return true, true, nil
	}
	got, ok := scenemap.MatchCamera(cur, &local, port, paths, cred)
	if !slices.Contains(sent, cur) && !(ok && got == id) {
		return false, false, nil
	}
	if before != nil {
		before()
	}
	f.calls = append(f.calls, [2]string{uuid, newURL})
	f.inputs[uuid] = newURL
	if f.lose {
		return true, false, os.ErrDeadlineExceeded
	}
	return true, false, nil
}

// 更新処理が OBS の応答を待つ間に、URL を変える保存を「OBS 書き換えなし」で行って印を消しても、
// 古い処理が集まりから外すときに panic しない（nil の map に書かない）。`-race` でも確かめる。
func TestOBSInputRemoveAfterMarkerClearedDoesNotPanic(t *testing.T) {
	a0, b0, c0 := markerConfig("a"), markerConfig("b"), markerConfig("c")
	a := &App{}
	be := &pageBackend{app: a}
	be.ApplySaved(a0, b0, settings.ChangeSummary{}, true)
	a.obsInputUUIDs = map[string][]string{"cam1": {"x"}}
	f := &ownedWriter{fakeOldMatchWriter: fakeOldMatchWriter{inputs: map[string]string{"x": "rtsp://unrelated/elsewhere"}}}
	f.hook = func(string) {
		a.mu.Lock()
		be.ApplySaved(b0, c0, settings.ChangeSummary{}, false) // 印を消す（obsInputUUIDs が nil になる）
		a.mu.Unlock()
	}
	a.updateOBSInputs(f, switcher.OBSConnected{Map: &scenemap.Map{Inputs: map[string]scenemap.Input{"x": {}}}}) // x は「集まりの入力ではない」と分かる
	if a.obsInputUUIDs != nil || len(a.obsInputURLs) != 0 {
		t.Fatalf("marker = %v %v", a.obsInputURLs, a.obsInputUUIDs)
	}
}

// 古い処理が外すのは、自分の処理で分かった UUID だけ。新しい印の集まりに足された別の UUID は外さない。
func TestOBSInputRemoveOnlyOwnUUIDs(t *testing.T) {
	a0, b0, c0 := markerConfig("a"), markerConfig("b"), markerConfig("c")
	a := &App{}
	be := &pageBackend{app: a}
	be.ApplySaved(a0, b0, settings.ChangeSummary{}, true)
	a.obsInputUUIDs = map[string][]string{"cam1": {"x"}}
	f := &ownedWriter{fakeOldMatchWriter: fakeOldMatchWriter{inputs: map[string]string{"x": "rtsp://unrelated/elsewhere"}}}
	f.hook = func(string) {
		a.mu.Lock()
		be.ApplySaved(b0, c0, settings.ChangeSummary{}, true) // 新しい印（集まりは {x} を引き継ぐ）
		a.obsInputUUIDs["cam1"] = append(a.obsInputUUIDs["cam1"], "z")
		a.mu.Unlock()
	}
	a.updateOBSInputs(f, switcher.OBSConnected{Map: &scenemap.Map{Inputs: map[string]scenemap.Input{"x": {}, "z": {}}}})
	if !slices.Equal(a.obsInputUUIDs["cam1"], []string{"z"}) {
		t.Fatalf("set = %v", a.obsInputUUIDs)
	}
}

// 集まりの入力を利用者が別の URL に変えたら、書き換えずに集まりから外す。本体が最後に書いた URL のままなら書き換える。
func TestOBSInputRepurposedInputIsNotRewritten(t *testing.T) {
	a0, b0, c0 := markerConfig("a"), markerConfig("b"), markerConfig("c")
	a := &App{}
	be := &pageBackend{app: a}
	be.ApplySaved(a0, b0, settings.ChangeSummary{}, true)
	f := &ownedWriter{fakeOldMatchWriter: fakeOldMatchWriter{inputs: map[string]string{
		"x": "rtsp://reader:readpass1@h:8554/a/cam1", "y": "rtsp://reader:readpass1@h:8554/a/cam1",
	}}}
	m := &scenemap.Map{Inputs: map[string]scenemap.Input{"x": {}, "y": {}}}
	a.obsInputUUIDs = map[string][]string{"cam1": {"x", "y"}}
	a.updateOBSInputs(f, switcher.OBSConnected{Map: m}) // x と y が B になる
	bURL := f.inputs["x"]
	if bURL == "" || f.inputs["y"] != bURL {
		t.Fatalf("inputs=%v", f.inputs)
	}
	be.ApplySaved(b0, c0, settings.ChangeSummary{}, true) // 集まりと書いた URL を引き継ぐ
	cURL := a.obsInputURLs["cam1"]
	f.inputs["y"] = "rtsp://other-camera:8554/somewhere" // 利用者が別の用途に変えた
	f.calls = nil
	a.updateOBSInputs(f, switcher.OBSConnected{Map: m})
	if f.inputs["x"] != cURL || f.inputs["y"] != "rtsp://other-camera:8554/somewhere" {
		t.Fatalf("inputs=%v", f.inputs)
	}
	if len(a.obsInputURLs) != 0 {
		t.Fatalf("marker must be gone: %v", a.obsInputURLs)
	}
}

// 印がなければ集まりもない: 印のないカメラの UUID は控えない。
func TestOBSInputCaptureOnlyForMarkedCameras(t *testing.T) {
	old := markerConfig("a")
	old.Cameras = []config.Camera{{PublishPass: "publishpass", ID: "cam1"}, {PublishPass: "publishpass", ID: "cam2"}}
	next := markerConfig("b")
	next.Cameras = old.Cameras
	a := &App{obsInputURLs: map[string]string{"cam1": "rtsp://x/b/cam1"}, updateOBSInput: true, obsInputGen: 1}
	m := &scenemap.Map{Inputs: map[string]scenemap.Input{"one": {CameraID: "cam1"}, "two": {CameraID: "cam2"}}}
	a.captureOBSInputUUIDs(&generation{obs: &cameraMapOBS{m: m}}, &savedSettings{Old: old, Next: next, MarkerGen: a.obsInputGen})
	if !slices.Equal(a.obsInputUUIDs["cam1"], []string{"one"}) || len(a.obsInputUUIDs) != 1 {
		t.Fatalf("set = %v", a.obsInputUUIDs)
	}
	// 印がまったくないとき（URL を変えない保存）は、何も控えない
	a = &App{}
	a.captureOBSInputUUIDs(&generation{obs: &cameraMapOBS{m: m}}, &savedSettings{Old: old, Next: next, MarkerGen: a.obsInputGen})
	if len(a.obsInputUUIDs) != 0 {
		t.Fatalf("set without a marker = %v", a.obsInputUUIDs)
	}
}

// 書き換えは OBS に届いたが応答が失われて失敗したとき、本体が送った URL を覚えているので、次の保存のあとの
// 再接続でも、次の保存がなくても、その入力を用途の変更と見なさず、今の書き換え先へ書き換える（取り残さない）。
func TestOBSInputLostResponseDoesNotStrandInput(t *testing.T) {
	for _, nextSave := range []bool{true, false} {
		a0, b0, c0 := markerConfig("a"), markerConfig("b"), markerConfig("c")
		a := &App{}
		be := &pageBackend{app: a}
		be.ApplySaved(a0, b0, settings.ChangeSummary{}, true)
		f := &ownedWriter{fakeOldMatchWriter: fakeOldMatchWriter{inputs: map[string]string{"x": "rtsp://reader:readpass1@h:8554/a/cam1"}}}
		m := &scenemap.Map{Inputs: map[string]scenemap.Input{"x": {}}}
		a.obsInputUUIDs = map[string][]string{"cam1": {"x"}}
		f.lose = true
		a.updateOBSInputs(f, switcher.OBSConnected{Map: m}) // x は B になるが応答が失われる
		bURL := a.obsInputURLs["cam1"]
		if f.inputs["x"] != bURL || len(a.obsInputURLs) != 1 || a.obsInputWarning.Load().Code != "app.obs_url_pending" {
			t.Fatalf("nextSave=%v inputs=%v", nextSave, f.inputs)
		}
		f.lose = false
		want := bURL
		if nextSave {
			be.ApplySaved(b0, c0, settings.ChangeSummary{}, true)
			want = a.obsInputURLs["cam1"]
		}
		a.updateOBSInputs(f, switcher.OBSConnected{Map: m})
		if f.inputs["x"] != want || len(a.obsInputURLs) != 0 || a.obsInputWarning.Load().Code != "" {
			t.Fatalf("nextSave=%v: x=%q want %q warning=%v", nextSave, f.inputs["x"], want, a.obsInputWarning.Load())
		}
	}
}

// 印を作らない保存（OBS 用 URL が変わらない保存）では UUID を控えない。印を作った保存でも、世代が進んだあとは控えない。
func TestOBSInputCaptureOnlyForTheSaveThatMadeTheMarker(t *testing.T) {
	old, next := markerConfig("a"), markerConfig("b")
	m := &scenemap.Map{Inputs: map[string]scenemap.Input{"one": {CameraID: "cam1"}}}
	a := &App{}
	be := &pageBackend{app: a}
	be.ApplySaved(old, next, settings.ChangeSummary{}, true)
	first := a.pendingSettings
	unrelated := *next
	unrelated.Log.KeepDays = 99
	be.ApplySaved(next, &unrelated, settings.ChangeSummary{}, true) // URL は変わらない。印は残るが、この保存は印を作っていない
	if a.pendingSettings.MarkerGen != 0 {
		t.Fatalf("MarkerGen = %d", a.pendingSettings.MarkerGen)
	}
	a.captureOBSInputUUIDs(&generation{obs: &cameraMapOBS{m: m}}, a.pendingSettings)
	if len(a.obsInputUUIDs) != 0 {
		t.Fatalf("a save that did not make the marker captured: %v", a.obsInputUUIDs)
	}
	// 印を作った保存は控える（同じ世代のとき）
	if first.MarkerGen == 0 || first.MarkerGen != a.obsInputGen {
		t.Fatalf("first.MarkerGen=%d gen=%d", first.MarkerGen, a.obsInputGen)
	}
	a.captureOBSInputUUIDs(&generation{obs: &cameraMapOBS{m: m}}, first)
	if !slices.Equal(a.obsInputUUIDs["cam1"], []string{"one"}) {
		t.Fatalf("set = %v", a.obsInputUUIDs)
	}
	// 世代が進んだあと（別の保存が印を置き換えた）は控えない
	a.obsInputUUIDs = nil
	be.ApplySaved(next, markerConfig("c"), settings.ChangeSummary{}, true)
	a.captureOBSInputUUIDs(&generation{obs: &cameraMapOBS{m: m}}, first)
	if len(a.obsInputUUIDs) != 0 {
		t.Fatalf("an old save captured: %v", a.obsInputUUIDs)
	}
}
