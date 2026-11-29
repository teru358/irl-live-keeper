package app

import (
	"slices"
	"testing"

	"github.com/teru358/irl-live-keeper/internal/config"
	"github.com/teru358/irl-live-keeper/internal/scenemap"
	"github.com/teru358/irl-live-keeper/internal/settings"
	"github.com/teru358/irl-live-keeper/internal/switcher"
)

// ownedWriter は SetMediaInputURLIfOwned を持つ偽の書き手。入力の今の URL が、本体が最後に書いた URL か、
// 保存の前の条件に合うときだけ書き換える（実際の WS と同じ規則）。
type ownedWriter struct {
	fakeOldMatchWriter
	hook func(uuid string) // 応答を待っている間に起きること
}

func (f *ownedWriter) SetMediaInputURLIfOwned(id, uuid, lastWritten string, paths []scenemap.CameraPath, port int, cred scenemap.Credentials, newURL string) (bool, error) {
	if f.hook != nil {
		h := f.hook
		f.hook = nil
		h(uuid)
	}
	local := false
	cur := f.inputs[uuid]
	got, ok := scenemap.MatchCamera(cur, &local, port, paths, cred)
	if !(lastWritten != "" && cur == lastWritten) && !(ok && got == id) {
		return false, nil
	}
	f.calls = append(f.calls, [2]string{uuid, newURL})
	f.inputs[uuid] = newURL
	return true, nil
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
	a := &App{obsInputURLs: map[string]string{"cam1": "rtsp://x/b/cam1"}, updateOBSInput: true}
	m := &scenemap.Map{Inputs: map[string]scenemap.Input{"one": {CameraID: "cam1"}, "two": {CameraID: "cam2"}}}
	a.captureOBSInputUUIDs(&generation{obs: &cameraMapOBS{m: m}}, &savedSettings{Old: old, Next: next})
	if !slices.Equal(a.obsInputUUIDs["cam1"], []string{"one"}) || len(a.obsInputUUIDs) != 1 {
		t.Fatalf("set = %v", a.obsInputUUIDs)
	}
	// 印がまったくないとき（URL を変えない保存）は、何も控えない
	a = &App{}
	a.captureOBSInputUUIDs(&generation{obs: &cameraMapOBS{m: m}}, &savedSettings{Old: old, Next: next})
	if len(a.obsInputUUIDs) != 0 {
		t.Fatalf("set without a marker = %v", a.obsInputUUIDs)
	}
}
