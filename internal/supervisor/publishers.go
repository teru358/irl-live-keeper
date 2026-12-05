package supervisor

import (
	"regexp"
	"strings"
	"sync"
)

// 送信の失敗の理由の符号（spec v0.67）。
const (
	ReasonAuth          = "auth"
	ReasonNoData        = "no_data"
	ReasonVideoNotSetUp = "video_not_set_up"
	ReasonAudioNotSetUp = "audio_not_set_up"
	ReasonNoTracks      = "no_tracks"
	ReasonCodec         = "codec"
	ReasonPath          = "path"
	ReasonLost          = "lost"
	ReasonOther         = "other"

	// maxPublisherConns は覚える接続の数の上限（maxReaders と同じ考え）。
	maxPublisherConns = 256
)

var (
	// 接続の始まり（RTMP と SRT だけ）。
	connOpenedRe = regexp.MustCompile(`^\[(RTMP|SRT)\] \[conn ([^\]]+)\] opened$`)
	// 送信の開始（MediaMTX v1.21.4 の path.go）。
	publishingRe = regexp.MustCompile(`^\[(RTMP|SRT)\] \[conn ([^\]]+)\] is publishing to path '([^']*)'`)
	// 読み手になった接続（readers.go の readingRe と同じ形）。
	connReadingRe = regexp.MustCompile(`^\[(RTMP|SRT)\] \[conn ([^\]]+)\] is reading from path '`)
	// 接続の終わり。
	connClosedRe = regexp.MustCompile(`^\[(RTMP|SRT)\] \[conn ([^\]]+)\] closed: (.*)$`)
)

// SendFailure は、カメラの送信が失敗して閉じた接続。
type SendFailure struct {
	Protocol string // RTMP / SRT
	From     string // 送り元（アドレス:ポート）
	Camera   string // path から分かったカメラの id。分からなければ空
	Reason   string // 理由の符号
	Detail   string // MediaMTX の理由の文（資格情報を伏せる前）
}

type pubConn struct {
	path       string
	publishing bool
}

// publisherTracker は MediaMTX の行から、RTMP・SRT の接続の送信の失敗を見つける。
// 資格情報を伏せる前の行を渡す（readerTracker と同じ）。Detail は伏せる前なので、呼ぶ側が伏せてから出す。
type publisherTracker struct {
	// cameraOf は path からカメラの id を返す（なければ空）。nil なら返さない。
	cameraOf func(path string) string

	mu    sync.Mutex
	conns map[string]*pubConn // 「プロトコル 送り元」→ 状態。読み手になった接続は持たない
	order []string
}

func newPublisherTracker(cameraOf func(path string) string) *publisherTracker {
	return &publisherTracker{cameraOf: cameraOf, conns: map[string]*pubConn{}}
}

// Reset は覚えたものを全部忘れる（MediaMTX を起動し直したとき）。
func (t *publisherTracker) Reset() {
	if t == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.conns = map[string]*pubConn{}
	t.order = nil
}

// Observe は行を1行読み、送信の失敗で閉じた接続ならそれを返す。
func (t *publisherTracker) Observe(rest string) *SendFailure {
	if t == nil {
		return nil
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if m := connOpenedRe.FindStringSubmatch(rest); m != nil {
		t.add(m[1] + " " + m[2])
		return nil
	}
	if m := publishingRe.FindStringSubmatch(rest); m != nil {
		if c := t.conns[m[1]+" "+m[2]]; c != nil {
			c.publishing = true
			c.path = m[3]
		}
		return nil
	}
	if m := connReadingRe.FindStringSubmatch(rest); m != nil {
		t.drop(m[1] + " " + m[2])
		return nil
	}
	m := connClosedRe.FindStringSubmatch(rest)
	if m == nil {
		return nil
	}
	key := m[1] + " " + m[2]
	c := t.conns[key]
	if c == nil {
		return nil // 始まりを見ていない（起動し直しの前から続く接続）、または読み手
	}
	t.drop(key)
	detail := strings.TrimSpace(m[3])
	reason, ok := classifySendClose(detail, c.publishing)
	if !ok {
		return nil
	}
	f := &SendFailure{Protocol: m[1], From: m[2], Reason: reason, Detail: detail}
	if c.publishing && t.cameraOf != nil {
		f.Camera = t.cameraOf(c.path)
	}
	return f
}

func (t *publisherTracker) add(key string) {
	t.drop(key)
	t.conns[key] = &pubConn{}
	t.order = append(t.order, key)
	for len(t.order) > maxPublisherConns {
		delete(t.conns, t.order[0])
		t.order = t.order[1:]
	}
}

func (t *publisherTracker) drop(key string) {
	if _, ok := t.conns[key]; !ok {
		return
	}
	delete(t.conns, key)
	for i, k := range t.order {
		if k == key {
			t.order = append(t.order[:i], t.order[i+1:]...)
			break
		}
	}
}

// classifySendClose は閉じた理由の文を符号にする。出さないもの（ふつうの終わり、読み手の失敗）は ok=false。
// 文は MediaMTX v1.21.4 と gortmplib v1.0.6 の元のコードの文に合わせる。
func classifySendClose(detail string, published bool) (reason string, ok bool) {
	has := func(s string) bool { return strings.Contains(detail, s) }
	switch {
	case has("no stream is available on path"):
		return "", false // 読み手が、送信が始まっていない path を読もうとした
	case has("terminated"):
		return "", false // 本体か MediaMTX が止めた。送り直しで置き換えられた古い接続もここ
	case published && (has("stream unpublished") || detail == "EOF" || strings.HasSuffix(detail, ": EOF")):
		return "", false // 送る側が止めた
	case has("failed to authenticate"):
		return ReasonAuth, true
	case has("is not configured") || has("invalid stream ID"):
		return ReasonPath, true
	case has("no tracks found"):
		return ReasonNoTracks, true
	case has("video track") && (has("not set up") || has("not configured")):
		return ReasonVideoNotSetUp, true
	case has("audio track") && (has("not set up") || has("not configured")):
		return ReasonAudioNotSetUp, true
	case has("doesn't contain any supported codec") || (has("parameter") && has("not provided")):
		return ReasonCodec, true
	case !published && has("i/o timeout"):
		return ReasonNoData, true
	case published && has("i/o timeout"):
		return ReasonLost, true // 送信の途中で届かなくなった（屋外の回線の途切れ）
	}
	return ReasonOther, true
}
