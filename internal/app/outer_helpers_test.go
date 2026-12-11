package app

import (
	"context"
	"io"
	"log/slog"
	"sync"
	"testing"

	"github.com/teru358/irl-live-keeper/internal/core"
	"github.com/teru358/irl-live-keeper/internal/i18n"
	"github.com/teru358/irl-live-keeper/internal/scenemap"
	"github.com/teru358/irl-live-keeper/internal/switcher"
	"github.com/teru358/irl-live-keeper/internal/web"
)

// SI-6 の試験の道具。URL の書き換えの印の意味を調べる既存の試験は、古い OBS（legacy。コレクションを比べない）の
// 形で updateOBSInputs を呼ぶ。門の試験は、制御情報を持つ偽の core と、接続中の地図を持つ偽の OBS の層を使う。

// updateOBSInputsLegacy は、古い OBS として印の写しを取って書き換える（コレクションの比較と再検査なし）。
func (a *App) updateOBSInputsLegacy(client any, e switcher.OBSConnected) {
	a.mu.Lock()
	snap := a.snapshotOBSInputsLocked()
	a.mu.Unlock()
	e.Legacy = true
	a.updateOBSInputs(client, e, "", snap, nil)
}

// captureMatched は、保存の前後・core・地図がすべて同じコレクションに一致している通常の OBS として UUID を控える。
func (a *App) captureMatched(m *scenemap.Map, saved *savedSettings) {
	m.Collection = "col"
	saved.Old.OBS.SceneCollection, saved.Next.OBS.SceneCollection = "col", "col"
	vc := &viewCore{view: core.OBSControlView{State: core.CollectionMatch, Setting: "col", Map: m}}
	a.captureOBSInputUUIDs(&generation{obs: &cameraMapOBS{m: m}, core: vc}, saved)
}

// viewCore は制御情報と開門の通知を持つ偽の core。ApplySettings は onApply（なければ成功）。
type viewCore struct {
	coreRunner
	mu      sync.Mutex
	view    core.OBSControlView
	opened  chan struct{}
	onRead  func()                          // 制御情報を読むたび（読む前）に呼ぶ。同期点
	onApply func(core.SettingsChange) error // ApplySettings の中身
	reads   int
}

func (c *viewCore) OBSControlView() core.OBSControlView {
	if c.onRead != nil {
		c.onRead()
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.reads++
	return c.view
}

func (c *viewCore) CollectionGateOpened() <-chan struct{} { return c.opened }

func (c *viewCore) set(f func(*core.OBSControlView)) {
	c.mu.Lock()
	f(&c.view)
	c.mu.Unlock()
}

func (c *viewCore) ApplySettings(_ context.Context, ch core.SettingsChange) error {
	if c.onApply != nil {
		return c.onApply(ch)
	}
	return nil
}

// callRec は書き換えの1回の呼び出し。coll は呼ばれたときの OBS の層の接続のコレクション。
type callRec struct{ uuid, url, coll string }

// recOBS は OBS の層の偽物。書き換えの呼び出しを記録し、接続中の地図を持つ。
type recOBS struct {
	obsRunner
	mu     sync.Mutex
	conn   bool
	m      *scenemap.Map
	calls  []callRec
	before func(uuid string) error // 書き込みの直前に呼ぶ。エラーを返すと書き込みは記録されず失敗する
	after  func(uuid string)       // 書き込みを記録したあとに呼ぶ
	names  []string
}

func (r *recOBS) UpdateScenes(_ uint64, v []string) { r.names = v }

func (r *recOBS) ConnectedMap() (*scenemap.Map, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.m, r.conn && r.m != nil
}

func (r *recOBS) setConn(conn bool, m *scenemap.Map) {
	r.mu.Lock()
	r.conn, r.m = conn, m
	r.mu.Unlock()
}

func (r *recOBS) SetMediaInputURL(uuid, url string) error {
	r.mu.Lock()
	before := r.before
	r.mu.Unlock()
	if before != nil {
		if err := before(uuid); err != nil {
			return err
		}
	}
	r.mu.Lock()
	coll := ""
	if r.m != nil {
		coll = r.m.Collection
	}
	r.calls = append(r.calls, callRec{uuid, url, coll})
	after := r.after
	r.mu.Unlock()
	if after != nil {
		after(uuid) // 記録のあと、応答を返す前に起きること
	}
	return nil
}

func (r *recOBS) Calls() []callRec {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]callRec(nil), r.calls...)
}

// 例の2つのコレクション。入力 u1 は cam1、u2 は cam2 のメディアソース。
const (
	collA = "C1"
	collB = "C2"
)

func collMap(name string) *scenemap.Map {
	return &scenemap.Map{Collection: name, Inputs: map[string]scenemap.Input{
		"u1": {Name: "one", CameraID: "cam1"}, "u2": {Name: "two", CameraID: "cam2"},
	}}
}

// outerRig は、通常の OBS が C1 に一致して接続し、cam1・cam2 の書き換えの印が残っている状態。
type outerRig struct {
	t  *testing.T
	a  *App
	g  *generation
	vc *viewCore
	ob *recOBS
}

func newOuterRig(t *testing.T) *outerRig {
	t.Helper()
	a := &App{auth: web.NewAuth(nil), opts: Options{BaseDir: t.TempDir()}, apply: Apply{State: ApplyApplied}}
	a.obsInputGen = 1
	a.updateOBSInput = true
	a.obsInputURLs = map[string]string{"cam1": "rtsp://new/cam1", "cam2": "rtsp://new/cam2"}
	a.obsInputUUIDs = map[string][]string{"cam1": {"u1"}, "cam2": {"u2"}}
	a.obsInputWarning.Store(pendingWarn)
	m := collMap(collA)
	vc := &viewCore{opened: make(chan struct{}, 1)}
	vc.view = core.OBSControlView{State: core.CollectionMatch, Setting: collA, ConnSeq: 1, Map: m}
	ob := &recOBS{conn: true, m: collMap(collA)}
	g := &generation{target: collA, inputWake: make(chan struct{}, 1), core: vc, obs: ob, logger: testLogHandle()}
	return &outerRig{t: t, a: a, g: g, vc: vc, ob: ob}
}

func (r *outerRig) try(hook *switcher.OBSConnected) {
	r.t.Helper()
	r.a.tryOBSInputs(r.g, r.ob, r.vc, hook)
}

// reconnect は、OBS が別の接続になったことを core と OBS の層の両方に反映する。
func (r *outerRig) reconnect(coll string) {
	r.vc.set(func(v *core.OBSControlView) {
		v.ConnSeq++
		v.Map = collMap(coll)
		switch {
		case coll == v.Setting:
			v.State = core.CollectionMatch
		default:
			v.State = "mismatch"
		}
	})
	r.ob.setConn(true, collMap(coll))
}

func (r *outerRig) markers() []string {
	r.a.mu.Lock()
	defer r.a.mu.Unlock()
	var out []string
	for _, id := range []string{"cam1", "cam2"} {
		if _, ok := r.a.obsInputURLs[id]; ok {
			out = append(out, id)
		}
	}
	return out
}

func (r *outerRig) wantMarkers(what string, want ...string) {
	r.t.Helper()
	got := r.markers()
	if len(got) != len(want) {
		r.t.Errorf("%s: 印 = %v, want %v", what, got, want)
		return
	}
	for i := range got {
		if got[i] != want[i] {
			r.t.Errorf("%s: 印 = %v, want %v", what, got, want)
			return
		}
	}
}

func (r *outerRig) wantCalls(what string, n int) []callRec {
	r.t.Helper()
	got := r.ob.Calls()
	if len(got) != n {
		r.t.Errorf("%s: 書き込み = %v, want %d 回", what, got, n)
	}
	return got
}

func (r *outerRig) hookFor(coll string) *switcher.OBSConnected {
	return &switcher.OBSConnected{Map: collMap(coll)}
}

var pendingWarn = i18n.New("app.obs_url_pending")

// testLogHandle は捨てる先の世代のログ（updateOBSInputs が a.current のログへ書くため、Slog が必要）。
func testLogHandle() logHandle {
	return &generationLog{log: slog.New(slog.NewTextHandler(io.Discard, nil)), r: &generationRecord{}}
}
