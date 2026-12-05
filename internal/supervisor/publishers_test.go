package supervisor

import (
	"strconv"
	"strings"
	"testing"

	"github.com/teru358/irl-live-keeper/internal/i18n"
)

func newPubLW(secrets ...string) (*lineWriter, *syncBuf) {
	lw, buf, _ := newTestLW(secrets...)
	lw.pubs = newPublisherTracker(func(p string) string {
		if p == "live/cam2" {
			return "cam2"
		}
		return ""
	})
	return lw, buf
}

func feed(lw *lineWriter, lines ...string) {
	for _, l := range lines {
		_, _ = lw.Write([]byte("2026/12/05 10:00:00 INF " + l + "\n"))
	}
}

func failures(buf *syncBuf) []string {
	var out []string
	for _, l := range strings.Split(buf.String(), "\n") {
		if strings.Contains(l, `msg="camera send failed"`) {
			out = append(out, l)
		}
	}
	return out
}

func TestSendFailureReasons(t *testing.T) {
	const c = "192.0.2.5:5000"
	pre := "[RTMP] [conn " + c + "] opened"
	pub := "[RTMP] [conn " + c + "] is publishing to path 'live/cam2'"
	closed := func(r string) string { return "[RTMP] [conn " + c + "] closed: " + r }
	cases := []struct {
		name   string
		lines  []string
		reason string
		camera bool
	}{
		{"auth", []string{pre, closed("failed to authenticate: authentication failed")}, "auth", false},
		{"no_data", []string{pre, closed("read tcp 192.0.2.1:1935->" + c + ": i/o timeout")}, "no_data", false},
		{"video", []string{pre, pub, closed("received a packet for video track 0, but track is not set up")}, "video_not_set_up", true},
		{"video not configured", []string{pre, closed("video track 1 not configured")}, "video_not_set_up", false},
		{"audio", []string{pre, pub, closed("received a packet for audio track 0, but track is not set up")}, "audio_not_set_up", true},
		{"no_tracks", []string{pre, closed("no tracks found")}, "no_tracks", false},
		{"codec", []string{pre, closed("the stream doesn't contain any supported codec, which are currently AV1, VP9")}, "codec", false},
		{"codec params", []string{pre, closed("H265 parameters not provided")}, "codec", false},
		{"path", []string{pre, closed("path 'x/y' is not configured")}, "path", false},
		{"other", []string{pre, closed("someone is already publishing to path 'live/cam2'")}, "other", false},
		{"timeout after publishing", []string{pre, pub, closed("read tcp 1:2->3:4: i/o timeout")}, "lost", true},
		{"srt", []string{"[SRT] [conn " + c + "] opened", "[SRT] [conn " + c + "] is publishing to path 'live/cam2', 1 track (H264)", "[SRT] [conn " + c + "] closed: boom"}, "other", true},
	}
	for _, tc := range cases {
		lw, buf := newPubLW()
		feed(lw, tc.lines...)
		got := failures(buf)
		if len(got) != 1 {
			t.Fatalf("%s: %d lines\n%s", tc.name, len(got), buf.String())
		}
		l := got[0]
		if !strings.Contains(l, "level=WARN") || !strings.Contains(l, "reason="+tc.reason+" ") || !strings.Contains(l, "from="+c) || !strings.Contains(l, "hint=") || !strings.Contains(l, "detail=") {
			t.Errorf("%s: %s", tc.name, l)
		}
		if strings.Contains(l, "camera=cam2") != tc.camera {
			t.Errorf("%s: camera wrong: %s", tc.name, l)
		}
	}
}

func TestSendFailureIgnored(t *testing.T) {
	const c = "192.0.2.5:5000"
	open := "[RTMP] [conn " + c + "] opened"
	pub := "[RTMP] [conn " + c + "] is publishing to path 'live/cam2'"
	closed := func(r string) string { return "[RTMP] [conn " + c + "] closed: " + r }
	cases := map[string][]string{
		"unpublished":       {open, pub, closed("stream unpublished")},
		"eof":               {open, pub, closed("EOF")},
		"terminated":        {open, pub, closed("terminated")},
		"terminated early":  {open, closed("terminated")},
		"reader":            {open, "[RTMP] [conn " + c + "] is reading from path 'live/cam2', 1 track", closed("read tcp: i/o timeout")},
		"reader no stream":  {open, closed("no stream is available on path 'live/cam2'")},
		"rtsp conn":         {"[RTSP] [conn " + c + "] opened", "[RTSP] [conn " + c + "] closed: failed to authenticate: authentication failed"},
		"closed w/o opened": {closed("failed to authenticate: authentication failed")},
	}
	for name, lines := range cases {
		lw, buf := newPubLW()
		feed(lw, lines...)
		if got := failures(buf); len(got) != 0 {
			t.Errorf("%s: %v", name, got)
		}
	}
}

func TestSendFailureRepeatsAreEachLogged(t *testing.T) {
	lw, buf := newPubLW()
	for i := 0; i < 2; i++ {
		feed(lw, "[RTMP] [conn 192.0.2.5:5000] opened", "[RTMP] [conn 192.0.2.5:5000] closed: no tracks found")
	}
	feed(lw, "[RTMP] [conn 192.0.2.5:5000] closed: no tracks found") // 始まりのない closed は出さない
	if n := len(failures(buf)); n != 2 {
		t.Errorf("failures = %d, want 2", n)
	}
}

func TestSendFailureCapEvictsOldest(t *testing.T) {
	lw, buf := newPubLW()
	for i := 0; i < maxPublisherConns+5; i++ {
		feed(lw, "[RTMP] [conn 10.0.0.1:"+strconv.Itoa(i)+"] opened")
	}
	lw.pubs.mu.Lock()
	n, o := len(lw.pubs.conns), len(lw.pubs.order)
	lw.pubs.mu.Unlock()
	if n != maxPublisherConns || o != maxPublisherConns {
		t.Fatalf("conns = %d, order = %d", n, o)
	}
	feed(lw, "[RTMP] [conn 10.0.0.1:0] closed: no tracks found") // 忘れた接続は出さない
	feed(lw, "[RTMP] [conn 10.0.0.1:"+strconv.Itoa(maxPublisherConns+4)+"] closed: no tracks found")
	if n := len(failures(buf)); n != 1 {
		t.Errorf("failures = %d, want 1", n)
	}
}

func TestSendFailureResetForgets(t *testing.T) {
	lw, buf := newPubLW()
	feed(lw, "[RTMP] [conn 192.0.2.5:5000] opened")
	lw.pubs.Reset()
	feed(lw, "[RTMP] [conn 192.0.2.5:5000] closed: no tracks found")
	if n := len(failures(buf)); n != 0 {
		t.Errorf("failures = %d", n)
	}
}

func TestSendFailureMasksSecrets(t *testing.T) {
	lw, buf := newPubLW("hunter2pw")
	feed(lw, "[RTMP] [conn 192.0.2.5:5000] opened", "[RTMP] [conn 192.0.2.5:5000] closed: weird error with hunter2pw inside")
	got := failures(buf)
	if len(got) != 1 || strings.Contains(buf.String(), "hunter2pw") || !strings.Contains(got[0], "***") {
		t.Errorf("secret leaked or not masked:\n%s", buf.String())
	}
}

func TestSendFailureHintLanguage(t *testing.T) {
	for _, tc := range []struct {
		lang i18n.Lang
		want string
	}{{i18n.JA, "確認してください"}, {i18n.EN, "Check that"}} {
		lw, buf := newPubLW()
		lang := tc.lang
		lw.lang = func() i18n.Lang { return lang }
		feed(lw, "[RTMP] [conn 192.0.2.5:5000] opened", "[RTMP] [conn 192.0.2.5:5000] closed: no tracks found")
		if got := failures(buf); len(got) != 1 || !strings.Contains(got[0], tc.want) {
			t.Errorf("%s: %v", tc.lang, got)
		}
	}
	for _, r := range []string{ReasonAuth, ReasonNoData, ReasonVideoNotSetUp, ReasonAudioNotSetUp, ReasonNoTracks, ReasonCodec, ReasonPath, ReasonLost, ReasonOther} {
		for _, lang := range []i18n.Lang{i18n.JA, i18n.EN} {
			code := "send_failed.hint_" + r
			if got := i18n.Render(lang, i18n.New(code)); got == code || got == "" {
				t.Errorf("%s %s: no hint", lang, r)
			}
		}
	}
}

func TestCameraOfPath(t *testing.T) {
	s, _ := newSup(t, "exit")
	id := s.cfg.Cameras[0].ID
	if got := s.cameraOfPath(s.cfg.CameraPath(id)); got != id {
		t.Errorf("cameraOfPath = %q, want %q", got, id)
	}
	if got := s.cameraOfPath("nope/x"); got != "" {
		t.Errorf("cameraOfPath(unknown) = %q", got)
	}
}
