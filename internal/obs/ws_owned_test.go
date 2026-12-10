package obs

import (
	"encoding/json"
	"testing"

	"github.com/teru358/irl-live-keeper/internal/scenemap"
)

// SetMediaInputURLIfOwned は、入力の URL が本体が最後に書いた URL か、保存の前の条件に合うときだけ書き換える。
// 別の URL、ローカルのファイルは書き換えない。
func TestSetMediaInputURLIfOwned(t *testing.T) {
	h := newMapHarness(t, nil)
	h.awaitConnected(1)
	waitFor(t, "補助の接続が開く", func() bool { return h.s.accepted() == 2 })
	h.f.update(func(f *fakeOBS) {
		f.inputs = []fakeInput{
			rtspInput("old", "Old", "rtsp://reader:old@relay:8554/live/cam1"),
			rtspInput("written", "Written", "rtsp://reader:mid@relay:8554/live/cam1"),
			rtspInput("elsewhere", "Elsewhere", "rtsp://other-camera:8554/somewhere"),
			{UUID: "file", Name: "File", Kind: "ffmpeg_source", Settings: map[string]any{"input": "rtsp://reader:old@relay:8554/live/cam1", "is_local_file": true}},
		}
	})
	paths := []scenemap.CameraPath{{ID: "cam1", Path: "live/cam1"}}
	cred := scenemap.Credentials{User: "reader", Pass: "old"}
	const newURL = "rtsp://reader:new@relay:8554/live/cam1"
	sentMid := []string{"rtsp://reader:mid@relay:8554/live/cam1"}
	for _, tt := range []struct {
		uuid        string
		sent        []string
		owned, done bool
	}{
		{"old", nil, true, false},         // 保存の前の条件に合う
		{"written", sentMid, true, false}, // 本体が送った URL のまま
		{"written", []string{"rtsp://reader:zzz@relay:8554/live/cam1"}, true, true}, // 前の回で書き換え済み（今の書き換え先と同じ）
		{"elsewhere", sentMid, false, false},                                        // 利用者が別の用途に変えた
		{"file", nil, false, false},
	} {
		called := false
		owned, done, err := h.w.SetMediaInputURLIfOwned("cam1", tt.uuid, tt.sent, paths, 8554, cred, newURL, func() error { called = true; return nil })
		if err != nil || owned != tt.owned || done != tt.done || called != (tt.owned && !tt.done) {
			t.Fatalf("%s: owned=%v done=%v called=%v err=%v", tt.uuid, owned, done, called, err)
		}
	}
	written := map[string]int{}
	for _, r := range h.s.requestsOf("SetInputSettings") {
		var q struct {
			InputUUID string `json:"inputUuid"`
		}
		_ = json.Unmarshal(r.Data, &q)
		written[q.InputUUID]++
	}
	if len(written) != 2 || written["old"] != 1 || written["written"] != 1 {
		t.Fatalf("written = %v", written)
	}
}
