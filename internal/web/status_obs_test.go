package web

import "testing"

// S2-110: 本体の値（obs）と世代の値（obs.password_set）は、同じ obs の入れ物にまとまる。
type obsDisplayFake struct{ fakeBackend }

func (b *obsDisplayFake) DisplayStatus() map[string]any {
	return map[string]any{"obs": map[string]any{"password_set": false}}
}

func TestStatusValueMergesOBS(t *testing.T) {
	b := &obsDisplayFake{}
	out := statusValue(b, map[string]any{"obs": map[string]any{"connected": true}, "mediamtx": "running"}).(map[string]any)
	obs, _ := out["obs"].(map[string]any)
	if obs["connected"] != true || obs["password_set"] != false || out["mediamtx"] != "running" {
		t.Fatalf("obs: %v", out)
	}
}
