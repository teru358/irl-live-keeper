package app

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"path/filepath"
	"sync"
	"testing"

	"github.com/teru358/irl-live-keeper/internal/config"
	"github.com/teru358/irl-live-keeper/internal/core"
	"github.com/teru358/irl-live-keeper/internal/i18n"
	"github.com/teru358/irl-live-keeper/internal/obs"
	"github.com/teru358/irl-live-keeper/internal/settings"
	"github.com/teru358/irl-live-keeper/internal/web"
)

// SI-16: app から core への一本の列（表 bindings-wiring-table v0.2 の BW-T04〜T07 の app 側）。

func newApplyApp(t *testing.T) *App {
	t.Helper()
	return &App{auth: web.NewAuth(nil), apply: Apply{State: ApplyApplying}, opts: Options{BaseDir: t.TempDir()}}
}

// BW-T05 AllNames: カメラだけ・対象だけ・無効な開始時のシーンだけの保存でも、シーンの名前を全部運ぶ。
func TestBWT05AllNames(t *testing.T) {
	old := testConfig(t)
	old.OBS.StandbyScene = "Wait"
	old.OBS.SceneFallbacks = []config.SceneFallback{{Scene: "A", Fallback: "B"}, {Scene: "C", Fallback: "Wait"}}
	old.OnStreamStart.Enabled, old.OnStreamStart.Scene = false, "Opening"
	mod := map[string]func(*config.Config){
		"カメラだけ":     func(c *config.Config) { c.Cameras[0].Name = "別の名前" },
		"対象だけ":      func(c *config.Config) { c.OBS.SceneCollection = "Other" },
		"無効な開始時だけ":  func(c *config.Config) { c.OnStreamStart.Scene = "Intro" },
		"何も変わらない保存": func(c *config.Config) {},
		"待機先の行の順だけ": func(c *config.Config) {
			c.OBS.SceneFallbacks[0], c.OBS.SceneFallbacks[1] = c.OBS.SceneFallbacks[1], c.OBS.SceneFallbacks[0]
		},
	}
	for name, f := range mod {
		t.Run(name, func(t *testing.T) {
			next := *old
			next.Cameras = append([]config.Camera(nil), old.Cameras...)
			next.OBS.SceneFallbacks = append([]config.SceneFallback(nil), old.OBS.SceneFallbacks...)
			f(&next)
			c := &settingsCore{}
			a := newApplyApp(t)
			g := &generation{ctx: context.Background(), core: c, obs: &settingsOBS{}, logger: &settingsLog{}}
			a.applyLive(g, &savedSettings{Old: old, Next: &next})
			sc := c.change.Scenes
			if sc == nil {
				t.Fatalf("Scenes を送っていない")
			}
			if sc.Standby != "Wait" || len(sc.SceneFallbacks) != 2 || sc.SceneFallbacks[0].Scene != next.OBS.SceneFallbacks[0].Scene {
				t.Errorf("全行と順が運ばれない: %+v", sc)
			}
			if sc.StartScene != nil || sc.StartSceneName != next.OnStreamStart.Scene {
				t.Errorf("無効な開始時のシーンの名前が欠ける: %+v", sc)
			}
		})
	}
	t.Run("coreDeps が開始時のシーンの名前を運ぶ", func(t *testing.T) {
		on := *old
		on.OnStreamStart.Enabled, on.OnStreamStart.Scene = true, "Opening"
		d := coreDeps(&on, buildCameraURLs(&on, ""))
		if d.StartScene == nil || *d.StartScene != "Opening" || d.StartSceneName != "Opening" {
			t.Errorf("有効: %v %q", d.StartScene, d.StartSceneName)
		}
		d = coreDeps(old, buildCameraURLs(old, ""))
		if d.StartScene != nil || d.StartSceneName != "Opening" {
			t.Errorf("無効: %v %q", d.StartScene, d.StartSceneName)
		}
	})
}

// BW-T06（app 側）: 設定版は設定ファイルを書けたときだけ進み、UpdateScenes に保存の版が渡る。
func TestBWT06SettingsVersion(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, configName)
	cfg, err := config.Generate(path)
	if err != nil {
		t.Fatal(err)
	}
	a := &App{opts: Options{BaseDir: dir}}
	b := &pageBackend{app: a, senderConfig: cfg}
	save := func(days int) {
		t.Helper()
		err := b.SettingsTransaction(func(s *web.SettingsStore) {
			out, e := settings.Rewrite(s.Raw, []settings.Change{{Path: "log.keep_days", Value: days}})
			if e != nil {
				t.Fatal(e)
			}
			if e = s.Write(out); e != nil {
				t.Fatal(e)
			}
			next, e := config.Parse(out)
			if e != nil {
				t.Fatal(e)
			}
			s.ApplySaved(cfg, next, settings.ClassifyChanges(cfg, next, true), true)
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	// 控えだけの取引は版を進めない
	if err := b.SettingsTransaction(func(s *web.SettingsStore) { _ = s.Backup() }); err != nil {
		t.Fatal(err)
	}
	if a.settingsVersion != 0 {
		t.Fatalf("控えで版が進んだ: %d", a.settingsVersion)
	}
	save(3)
	v1 := a.pendingSettings.Version
	save(4)
	v2 := a.pendingSettings.Version
	if v1 != 1 || v2 != 2 {
		t.Errorf("保存の版 = %d, %d, want 1, 2（書くたびに1つずつ）", v1, v2)
	}
	// 反映は、その保存の版を obs へ渡す
	o := &settingsOBS{}
	g := &generation{ctx: context.Background(), core: &settingsCore{}, obs: o, logger: &settingsLog{}}
	a2 := newApplyApp(t)
	a2.applyLive(g, &savedSettings{Next: cfg, Version: 7})
	if o.version != 7 || o.calls != 1 {
		t.Errorf("UpdateScenes の版 = %d (%d回), want 7", o.version, o.calls)
	}
}

// lateCore は ApplySettings を受け取ったあと、呼び出し側の期限切れまで返さない。受け取った変更は、あとで反映されたものとして残す。
type lateCore struct {
	settingsCore
	entered chan struct{}
	mu      sync.Mutex
	applied []core.SettingsChange
}

func (c *lateCore) ApplySettings(ctx context.Context, v core.SettingsChange) error {
	c.mu.Lock()
	c.applied = append(c.applied, v)
	c.mu.Unlock()
	if c.entered != nil {
		close(c.entered)
		<-ctx.Done()
		return ctx.Err()
	}
	return nil
}

// BW-T04（app 側）: 受理のあとの期限切れ。core はあとで反映し、app は失敗・旧値のまま。次の保存が成功すれば、全値と OBS の名前が収束する。
func TestBWT04ExpiredAfterAcceptance(t *testing.T) {
	old := testConfig(t)
	old.OBS.StandbyScene = "Old"
	next := *old
	next.OBS.StandbyScene = "Mid"
	third := *old
	third.OBS.StandbyScene = "New"
	a := newApplyApp(t)
	a.liveConfig = old
	ctx, cancel := context.WithCancel(context.Background())
	late := &lateCore{entered: make(chan struct{})}
	o := &settingsOBS{}
	g := &generation{ctx: ctx, core: late, obs: o, logger: &settingsLog{}, target: old.OBS.SceneCollection}
	done := make(chan struct{})
	go func() { a.applyLive(g, &savedSettings{Old: old, Next: &next, Version: 1}); close(done) }()
	<-late.entered
	cancel() // 受理のあとの期限切れ
	<-done
	a.mu.Lock()
	state, live := a.apply.State, a.liveConfig
	a.mu.Unlock()
	if state != ApplyFailed || live != old {
		t.Fatalf("期限切れ: state=%v 旧値のまま=%v", state, live == old)
	}
	if o.calls != 0 {
		t.Errorf("失敗なのに OBS の名前を更新した")
	}
	if len(late.applied) != 1 || late.applied[0].Scenes.Standby != "Mid" {
		t.Fatalf("core は受理した変更を持つ: %+v", late.applied)
	}
	// 次の保存が成功すると、全値（Old を使わない全部の Scenes）と OBS の名前が収束する
	late2 := &lateCore{}
	g2 := &generation{ctx: context.Background(), core: late2, obs: o, logger: &settingsLog{}, target: old.OBS.SceneCollection}
	a.apply = Apply{State: ApplyApplying}
	a.applyLive(g2, &savedSettings{Old: &next, Next: &third, Version: 2})
	a.mu.Lock()
	state, live = a.apply.State, a.liveConfig
	a.mu.Unlock()
	if state != ApplyApplied || live != &third {
		t.Errorf("次の保存で収束しない: state=%v", state)
	}
	if len(late2.applied) != 1 || late2.applied[0].Scenes.Standby != "New" || o.names[0] != "New" || o.version != 2 {
		t.Errorf("全値と OBS の名前: %+v names=%v ver=%d", late2.applied, o.names, o.version)
	}
}

// BW-T07 FinishAtomic: 反映が終わるまで Applying。成功の区間で liveConfig と世代の対象を同時に替える。失敗では替えない。
func TestBWT07FinishAtomic(t *testing.T) {
	for _, fail := range []bool{false, true} {
		old := testConfig(t)
		old.OBS.SceneCollection = "A"
		next := *old
		next.OBS.SceneCollection = "B"
		a := newApplyApp(t)
		a.liveConfig = old
		blocked := &blockCore{entered: make(chan struct{}), release: make(chan struct{})}
		if fail {
			blocked.err = errors.New("failed")
		}
		g := &generation{ctx: context.Background(), core: blocked, obs: &settingsOBS{}, logger: &settingsLog{}, target: "A"}
		done := make(chan struct{})
		go func() { a.applyLive(g, &savedSettings{Old: old, Next: &next}); close(done) }()
		<-blocked.entered
		a.mu.Lock()
		if a.apply.State != ApplyApplying || a.liveConfig != old || g.target != "A" {
			t.Errorf("応答の前: state=%v", a.apply.State)
		}
		a.mu.Unlock()
		// 区間の外から、liveConfig と対象がずれて見えないかを見続ける
		stop, bad := make(chan struct{}), make(chan string, 1)
		go func() {
			for {
				select {
				case <-stop:
					return
				default:
				}
				a.mu.Lock()
				if (a.liveConfig == old) != (g.target == "A") {
					select {
					case bad <- "liveConfig と対象がずれた":
					default:
					}
				}
				a.mu.Unlock()
			}
		}()
		close(blocked.release)
		<-done
		close(stop)
		select {
		case m := <-bad:
			t.Error(m)
		default:
		}
		a.mu.Lock()
		if fail && (a.apply.State != ApplyFailed || a.liveConfig != old || g.target != "A") {
			t.Errorf("失敗で値が替わった: %v", a.apply.State)
		}
		if !fail && (a.apply.State != ApplyApplied || a.liveConfig != &next || g.target != "B") {
			t.Errorf("成功で値が揃わない: %v target=%q", a.apply.State, g.target)
		}
		a.mu.Unlock()
	}
}

type blockCore struct {
	settingsCore
	entered chan struct{}
	release chan struct{}
	err     error
}

func (c *blockCore) ApplySettings(context.Context, core.SettingsChange) error {
	close(c.entered)
	<-c.release
	return c.err
}

// BW-V02（app 側）: 新しい世代の OBS の層は、app の今の版を初期値にして作る（app 内の再起動で版を巻き戻さない）。
func TestBWV02GenerationStartsAtCurrentVersion(t *testing.T) {
	f := newFailureFixture(t)
	f.a.settingsVersion = 7
	var got []uint64
	orig := f.a.deps.newOBS
	f.a.deps.newOBS = func(c obs.Config, l *slog.Logger) obsRunner { got = append(got, c.SceneVersion); return orig(c, l) }
	second := &failureHTTP{generationHTTP: generationHTTP{make(chan struct{}), make(chan struct{}), f.r}, serveError: http.ErrServerClosed}
	n := 0
	f.a.deps.newHTTP = func(coreRunner, string, i18n.Lang) servingHTTP {
		n++
		if n == 1 {
			return f.h
		}
		return second
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan int, 1)
	go func() { done <- f.a.run(ctx) }()
	<-f.h.started
	for _, p := range f.parts {
		<-p.started
	}
	waitApplyState(t, f.a, ApplyApplied)
	f.a.mu.Lock()
	f.a.settingsVersion = 9 // 保存が進んだあとの再起動
	f.a.mu.Unlock()
	if err := f.a.Restart(); err != nil {
		t.Fatal(err)
	}
	<-second.started
	cancel()
	if code := <-done; code != 0 {
		t.Fatal(code)
	}
	if len(got) != 2 || got[0] != 7 || got[1] != 9 {
		t.Errorf("世代ごとの初期の版 = %v, want [7 9]", got)
	}
}
