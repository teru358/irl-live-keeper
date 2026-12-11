package core

import (
	"github.com/teru358/irl-live-keeper/internal/scenemap"
	"github.com/teru358/irl-live-keeper/internal/switcher"
	"reflect"
	"testing"
)

func TestSceneDetails(t *testing.T) {
	m := &scenemap.Map{Scenes: map[string]scenemap.Container{}, Inputs: map[string]scenemap.Input{"input": {CameraID: "cam1"}}}
	for _, name := range []string{"Camera", "OtherCamera", "Wait", "Image", "Talk"} {
		sc := scenemap.Container{Name: name}
		if name == "Camera" || name == "OtherCamera" {
			sc.Items = []scenemap.Item{{SourceUUID: "input", SourceKind: scenemap.InputSource, Enabled: true}}
		}
		m.Scenes[name] = sc
	}
	for _, tc := range []struct {
		name    string
		rows    []switcher.FallbackRow
		target  string
		kind    string
		parents []string
	}{
		{"共通", nil, "Wait", "standby", []string{"Camera", "OtherCamera"}},
		{"個別カメラあり", []switcher.FallbackRow{{Scene: "Camera", Fallback: "OtherCamera"}}, "OtherCamera", "camera", []string{"Camera"}},
		{"個別カメラなし", []switcher.FallbackRow{{Scene: "Camera", Fallback: "Image"}}, "Image", "standby", []string{"Camera"}},
		{"ただのカメラなし", nil, "Talk", "none", []string{}},
		{"共通から個別を除く", []switcher.FallbackRow{{Scene: "Camera", Fallback: "Image"}}, "Wait", "standby", []string{"OtherCamera"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := sceneDetails(m, "Wait", tc.rows, nil, switcher.SceneBindings{})[tc.target]
			if got.Kind != tc.kind || !reflect.DeepEqual(got.FallbackOf, tc.parents) {
				t.Fatalf("%+v", got)
			}
			if got.Kind == "camera" && !reflect.DeepEqual(got.Cameras, []string{"cam1"}) {
				t.Fatal(got)
			}
		})
	}
}

// S2-107: 本体が隠した項目（on_bad=隠す）も映ると数える（switcher の「映る」と同じ）。シーンの種類と待機先の親は、隠す前後で変わらない。
func TestSceneDetailsCountsToolHiddenAsShown(t *testing.T) {
	// cam2Enabled が false のとき、Camera2 の項目は OBS で非表示。
	build := func(cam2Enabled bool) *scenemap.Map {
		return &scenemap.Map{
			Scenes: map[string]scenemap.Container{
				"u-cam":  {Name: "Camera", Items: []scenemap.Item{{ID: 7, SourceUUID: "input", SourceKind: scenemap.InputSource, Enabled: true}}},
				"u-cam2": {Name: "Camera2", Items: []scenemap.Item{{ID: 8, SourceUUID: "input2", SourceKind: scenemap.InputSource, Enabled: cam2Enabled}}},
				"u-wait": {Name: "Wait"},
			},
			Inputs: map[string]scenemap.Input{"input": {CameraID: "cam1"}, "input2": {CameraID: "cam2"}},
		}
	}
	entry := switcher.HiddenEntry{CameraID: "cam2", ContainerUUID: "u-cam2", ItemID: 8, SourceUUID: "input2", State: switcher.HiddenH}
	before := sceneDetails(build(true), "Wait", nil, nil, switcher.SceneBindings{})
	after := sceneDetails(build(false), "Wait", nil, []switcher.HiddenEntry{entry}, switcher.SceneBindings{})
	if got := after["u-cam2"]; got.Kind != "camera" || !reflect.DeepEqual(got.Cameras, []string{"cam2"}) {
		t.Fatalf("本体が隠した項目が映ると数えられない: %+v", got)
	}
	if got := after["u-wait"]; got.Kind != "standby" || !reflect.DeepEqual(got.FallbackOf, []string{"Camera", "Camera2"}) {
		t.Fatalf("待機先の親が変わった: %+v", got)
	}
	for _, uuid := range []string{"u-cam", "u-cam2", "u-wait"} {
		if !reflect.DeepEqual(before[uuid], after[uuid]) {
			t.Fatalf("隠す前後で変わった %s: %+v / %+v", uuid, before[uuid], after[uuid])
		}
	}
	// 人が隠した項目（記録なし）は映らない。
	if got := sceneDetails(build(false), "Wait", nil, nil, switcher.SceneBindings{})["u-cam2"]; got.Kind != "none" || len(got.Cameras) != 0 {
		t.Fatalf("人が隠した項目が映ると数えられた: %+v", got)
	}
	// 記録と合わない項目（入力が違う、カメラが違う）は、本体が隠したものと数えない。
	other := entry
	other.SourceUUID = "other"
	wrongCamera := entry
	wrongCamera.CameraID = "cam1"
	for name, e := range map[string]switcher.HiddenEntry{"入力が違う": other, "カメラが違う": wrongCamera} {
		if got := sceneDetails(build(false), "Wait", nil, []switcher.HiddenEntry{e}, switcher.SceneBindings{})["u-cam2"]; len(got.Cameras) != 0 {
			t.Fatalf("%s: 合わない記録で映ると数えられた: %+v", name, got)
		}
	}
}

// 待機シーンが空（選んでいない）のとき、名前が空のシーンを待機用にしない。
func TestSceneDetailsEmptyStandbyDoesNotMatchEmptyNamedScene(t *testing.T) {
	m := &scenemap.Map{Scenes: map[string]scenemap.Container{
		"cam":   {Name: "Camera", Items: []scenemap.Item{{SourceUUID: "input", SourceKind: scenemap.InputSource, Enabled: true}}},
		"empty": {Name: ""},
	}, Inputs: map[string]scenemap.Input{"input": {CameraID: "cam1"}}}
	got := sceneDetails(m, "", nil, nil, switcher.SceneBindings{})["empty"]
	if got.Kind != "none" || len(got.FallbackOf) != 0 {
		t.Fatalf("空の名前のシーン: %+v", got)
	}
	got = sceneDetails(m, "", []switcher.FallbackRow{{Scene: "Camera", Fallback: "Camera2"}}, nil, switcher.SceneBindings{})["empty"]
	if got.Kind != "none" || len(got.FallbackOf) != 0 {
		t.Fatalf("行があっても: %+v", got)
	}
}
