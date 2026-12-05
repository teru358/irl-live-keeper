package web

import (
	"encoding/json"
	"testing"

	"github.com/teru358/irl-live-keeper/internal/config"
	"github.com/teru358/irl-live-keeper/internal/settings"
)

// S2-109: the third page (switching), and the values that only config.yaml changes.
func TestSwitchingPageOwnsItsFieldsAndConfigFileValuesStay(t *testing.T) {
	b := settingsFixture(t)
	cfg, _ := config.Parse(b.store.Raw)
	cfg.Stream.PublishHost = "keeper.example.net"
	cfg.Stream.PublishRTMPPort = 11935
	cfg.Stream.PublishSRTPort = 18890
	cfg.Switch.AverageSec = 7
	b.store.Raw = configBytes(t, cfg)
	b.store.Current = cfg
	hashOf := func(page string) string {
		cur, _ := config.Parse(b.store.Raw)
		return settings.PageHash(cur, page)
	}
	call := func(method, page, values string) int {
		body, _ := json.Marshal(map[string]any{"page": page, "hash": hashOf(page), "values": json.RawMessage(values)})
		path := "/api/settings"
		if method == "POST" {
			path += "/preview"
		}
		return settingsCall(b, method, path, string(body), "127.0.0.1:4", true).Code
	}
	// The values of the screen that moved to the switching page are owned by it, and only by it.
	if code := call("POST", "switching", `{"switch":{"auto_enabled":false},"obs":{"studio_mode_hide":"ignore"},"on_stream_start":{"enabled":false}}`); code != 200 {
		t.Fatalf("switching preview: %d", code)
	}
	if code := call("POST", "cameras", `{"switch":{"auto_enabled":true}}`); code != 400 {
		t.Fatalf("auto_enabled on the camera page: %d", code)
	}
	if code := call("POST", "settings", `{"obs":{"standby_scene":"x"}}`); code != 400 {
		t.Fatalf("standby_scene on the settings page: %d", code)
	}
	// The values that config.yaml alone changes are on no page.
	for _, page := range []string{"cameras", "switching", "settings"} {
		for _, values := range []string{`{"stream":{"publish_host":"x"}}`, `{"stream":{"publish_rtmp_port":1}}`, `{"stream":{"publish_srt_port":1}}`, `{"switch":{"average_sec":5}}`} {
			if code := call("POST", page, values); code != 400 {
				t.Fatalf("%s %s: %d", page, values, code)
			}
		}
	}
	// The receiving switches and the app name are on the settings page now, not on the camera page.
	if code := call("POST", "settings", `{"mediamtx":{"rtmp_enabled":true,"srt_enabled":true},"stream":{"app":"live"}}`); code != 200 {
		t.Fatalf("mediamtx group: %d", code)
	}
	if code := call("POST", "cameras", `{"mediamtx":{"rtmp_enabled":true}}`); code != 400 {
		t.Fatalf("rtmp_enabled on the camera page: %d", code)
	}
	// A save from each page leaves the config.yaml-only values as they are.
	if code := call("PUT", "switching", `{"obs":{"studio_mode_hide":"ignore"}}`); code != 202 {
		t.Fatalf("switching save: %d", code)
	}
	if code := call("PUT", "settings", `{"log":{"keep_days":3}}`); code != 202 {
		t.Fatalf("settings save: %d", code)
	}
	if code := call("PUT", "cameras", `{"switch":{"fail_kbps":999}}`); code != 202 {
		t.Fatalf("cameras save: %d", code)
	}
	saved, _ := config.Parse(b.store.Raw)
	if saved.Stream.PublishHost != "keeper.example.net" || saved.Stream.PublishRTMPPort != 11935 || saved.Stream.PublishSRTPort != 18890 {
		t.Fatalf("config.yaml-only values changed: %+v", saved.Stream)
	}
	if saved.Switch.AverageSec != 7 {
		t.Fatalf("average_sec lost by a page save: %d", saved.Switch.AverageSec)
	}
	if saved.Switch.FailKbps != 999 || saved.Log.KeepDays != 3 || saved.OBS.StudioModeHide != "ignore" {
		t.Fatal("a page save lost a value")
	}
}
