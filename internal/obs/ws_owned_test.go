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
	for _, tt := range []struct {
		uuid, last string
		owned      bool
	}{
		{"old", "", true}, // 保存の前の条件に合う
		{"written", "rtsp://reader:mid@relay:8554/live/cam1", true},  // 本体が最後に書いた URL のまま
		{"written", "rtsp://reader:zzz@relay:8554/live/cam1", false}, // 書いた URL と違い、条件にも合わない
		{"elsewhere", "rtsp://reader:mid@relay:8554/live/cam1", false},
		{"file", "", false},
	} {
		owned, err := h.w.SetMediaInputURLIfOwned("cam1", tt.uuid, tt.last, paths, 8554, cred, newURL)
		if err != nil || owned != tt.owned {
			t.Fatalf("%s: owned=%v err=%v", tt.uuid, owned, err)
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
