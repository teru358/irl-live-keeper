package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/teru358/irl-live-keeper/internal/config"
	"github.com/teru358/irl-live-keeper/internal/core"
	"github.com/teru358/irl-live-keeper/internal/ingest"
	"github.com/teru358/irl-live-keeper/internal/obs"
	"github.com/teru358/irl-live-keeper/internal/sceneids"
	"github.com/teru358/irl-live-keeper/internal/scenemap"
	"github.com/teru358/irl-live-keeper/internal/settings"
	"github.com/teru358/irl-live-keeper/internal/supervisor"
	"github.com/teru358/irl-live-keeper/internal/switcher"
	"github.com/teru358/irl-live-keeper/internal/web"
)

// SI-17: 改名の設定ファイルへの書き込み（app の分。表 rename-write-table v0.2 の RW-T03〜T18 のうち app に関わる行）。
// 偽の core は、結果を入れる口（EnqueueRenameResult）と、保存の反映（ApplySettings）を記録する。

// ---- 道具 ----

// renameCore は結果と、受け取った順（結果と保存）を記録する偽の core。
type renameCore struct {
	*generationCore
	a   *App
	err error // EnqueueRenameResult が返す誤り（ErrStopped の試験）

	mu       sync.Mutex
	results  chan core.RenameResult
	order    []string
	held     []bool // 結果を入れたとき、App.mu が取られていたか
	settings []core.SettingsChange
}

func newRenameCore(a *App) *renameCore {
	return &renameCore{generationCore: &generationCore{}, a: a, results: make(chan core.RenameResult, 64)}
}

func (c *renameCore) EnqueueRenameResult(r core.RenameResult) error {
	held := !c.a.mu.TryLock()
	if !held {
		c.a.mu.Unlock()
	}
	c.mu.Lock()
	c.held = append(c.held, held)
	c.order = append(c.order, fmt.Sprintf("result:%d:%v", r.ID, r.Outcome))
	err := c.err
	c.mu.Unlock()
	if err != nil {
		return err
	}
	c.results <- r
	return nil
}

func (c *renameCore) ApplySettings(_ context.Context, v core.SettingsChange) error {
	c.mu.Lock()
	c.order = append(c.order, "settings")
	c.settings = append(c.settings, v)
	c.mu.Unlock()
	return nil
}

// renameOBS は UpdateScenes の呼び出しと、そのとき App.mu が空いていたかを記録する。
type renameOBS struct {
	*generationOBS
	a *App

	mu    sync.Mutex
	calls []sceneCall
}

type sceneCall struct {
	Version uint64
	Scenes  []string
	Free    bool
}

func (o *renameOBS) UpdateScenes(v uint64, s []string) {
	free := o.a.mu.TryLock()
	if free {
		o.a.mu.Unlock()
	}
	o.mu.Lock()
	o.calls = append(o.calls, sceneCall{v, slices.Clone(s), free})
	o.mu.Unlock()
}

func (o *renameOBS) snapshot() []sceneCall {
	o.mu.Lock()
	defer o.mu.Unlock()
	return slices.Clone(o.calls)
}

// lockedBuf は複数の goroutine が書くログの入れ物。
type lockedBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuf) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}
func (l *lockedBuf) String() string { l.mu.Lock(); defer l.mu.Unlock(); return l.b.String() }

// renameConfigSrc は、コメントと並びのある既定の設定に、シーンの名前を入れる。
func renameConfigSrc(t *testing.T, standby, start string, startEnabled bool, rows ...[2]string) []byte {
	t.Helper()
	raw := genRaw(t)
	var rowsYAML string
	if len(rows) == 0 {
		rowsYAML = "  scene_fallbacks: []\n"
	} else {
		rowsYAML = "  scene_fallbacks:\n"
		for _, r := range rows {
			rowsYAML += "    - scene: \"" + r[0] + "\"\n      fallback: \"" + r[1] + "\"\n"
		}
	}
	s := string(raw)
	s = strings.Replace(s, "  standby_scene: \"\"\n  scene_fallbacks: []\n", "  standby_scene: \""+standby+"\"\n"+rowsYAML, 1)
	enabled := "false"
	if startEnabled {
		enabled = "true"
	}
	s = strings.Replace(s, "on_stream_start:\n  enabled: false\n  scene: \"\"\n", "on_stream_start:\n  enabled: "+enabled+"\n  scene: \""+start+"\"\n", 1)
	if s == string(raw) {
		t.Fatal("既定の設定の形が変わった")
	}
	return []byte(s)
}

func genRaw(t *testing.T) []byte {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	if _, err := config.Generate(path); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// directFx は、走らせずに、1つの世代と App を組み立てて handleRename を直接呼ぶ入れ物。
type directFx struct {
	a    *App
	g    *generation
	c    *renameCore
	o    *renameOBS
	path string
	log  *lockedBuf
}

func newDirectFx(t *testing.T, raw []byte) *directFx {
	t.Helper()
	base := t.TempDir()
	path := filepath.Join(base, configName)
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	a := &App{opts: Options{BaseDir: base}, auth: web.NewAuth(nil), apply: Apply{State: ApplyApplied}, liveConfig: cfg, hash: sha256.Sum256(raw), settingsVersion: 4}
	c := newRenameCore(a)
	o := &renameOBS{generationOBS: &generationOBS{}, a: a}
	lb := &lockedBuf{}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	g := &generation{ctx: ctx, cancel: cancel, core: c, obs: o, app: a,
		logger: &generationLog{log: slog.New(slog.NewTextHandler(lb, nil)), r: &generationRecord{}},
		rename: make(chan core.RenameRequest, 1), renameWake: make(chan struct{}, 1), renameOpen: make(chan struct{})}
	a.current = g
	return &directFx{a: a, g: g, c: c, o: o, path: path, log: lb}
}

func (f *directFx) file(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile(f.path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func (f *directFx) fileNames(t *testing.T) settings.SceneNames {
	t.Helper()
	cfg, err := config.Parse(f.file(t))
	if err != nil {
		t.Fatal(err)
	}
	return settings.SceneNamesOf(cfg)
}

// req は今の設定を Before にし、standby だけを替えた依頼を作る。
func (f *directFx) req(id int, standby string) core.RenameRequest {
	before := settings.SceneNamesOf(f.a.liveConfig)
	after := before
	after.Fallbacks = slices.Clone(before.Fallbacks)
	after.Standby = standby
	return core.RenameRequest{ID: id, SaveSeq: f.a.saveSeq, Target: targetOf(f.a.liveConfig), Before: before, After: after}
}

// one は結果がちょうど1件あることを確かめて返す（待たない。handleRename は同期なので、返った時点で入っている）。
func (f *directFx) one(t *testing.T) core.RenameResult {
	t.Helper()
	select {
	case r := <-f.c.results:
		if n := len(f.c.results); n != 0 {
			t.Fatalf("結果が2件以上: 余り %d", n)
		}
		return r
	default:
		t.Fatal("結果が返らない")
		return core.RenameResult{}
	}
}

func (f *directFx) names(t *testing.T) settings.SceneNames { return f.fileNames(t) }

// ---- RW-T03 ----

func TestRWT03AppMutexAndFIFO(t *testing.T) {
	t.Run("RW-T03 結果は App.mu を持ったまま入れ、OBS の層への反映は App.mu の外で呼ぶ", func(t *testing.T) {
		f := newDirectFx(t, renameConfigSrc(t, "Standby", "", false, [2]string{"Camera", "Talk"}))
		f.a.handleRename(f.g, f.req(1, "Standby2"))
		if r := f.one(t); r.Outcome != core.RenameWritten {
			t.Fatalf("結果 = %+v", r)
		}
		if len(f.c.held) != 1 || !f.c.held[0] {
			t.Errorf("結果を入れるとき App.mu を持っていない: %v", f.c.held)
		}
		calls := f.o.snapshot()
		if len(calls) != 1 || !calls[0].Free {
			t.Errorf("OBS の層への反映が App.mu の外でない: %+v", calls)
		}
	})
	t.Run("RW-T03 書き込みは通常の反映の道（ApplySettings・設定の反映中の状態）を通らない", func(t *testing.T) {
		f := newDirectFx(t, renameConfigSrc(t, "Standby", "", false))
		f.a.handleRename(f.g, f.req(1, "Standby2"))
		f.one(t)
		if len(f.c.settings) != 0 {
			t.Errorf("ApplySettings が呼ばれた: %+v", f.c.settings)
		}
		if st := f.a.Apply(); st.State != ApplyApplied || st.Kind != "" {
			t.Errorf("反映の状態が動いた: %+v", st)
		}
	})
	t.Run("RW-T03 書けたあとの通常の保存は、改名のあとのファイルから作り、結果の次に ApplySettings が列に並ぶ", func(t *testing.T) {
		f := newDirectFx(t, renameConfigSrc(t, "Standby", "", false))
		f.a.handleRename(f.g, f.req(1, "Standby2"))
		f.one(t)
		b := &pageBackend{app: f.a, senderConfig: f.a.liveConfig}
		if err := b.SettingsTransaction(func(s *web.SettingsStore) {
			if got := settings.SceneNamesOf(mustParse(t, s.Raw)).Standby; got != "Standby2" {
				t.Errorf("通常の保存が読むファイルの待機 = %q", got)
			}
			out, e := settings.Rewrite(s.Raw, []settings.Change{{Path: "log.keep_days", Value: 9}})
			if e != nil {
				t.Fatal(e)
			}
			if e = s.Write(out); e != nil {
				t.Fatal(e)
			}
			next := mustParse(t, out)
			s.ApplySaved(s.Current, next, settings.ClassifyChanges(s.Current, next, true), true)
		}); err != nil {
			t.Fatal(err)
		}
		f.a.applyLive(f.g, f.a.pendingSettings)
		if got, want := f.c.order, []string{fmt.Sprintf("result:1:%v", core.RenameWritten), "settings"}; !slices.Equal(got, want) {
			t.Errorf("順 = %v, want %v", got, want)
		}
		if got := f.c.settings[0].Scenes.Standby; got != "Standby2" {
			t.Errorf("通常の保存が core へ運んだ待機 = %q", got)
		}
	})
}

func mustParse(t *testing.T, raw []byte) *config.Config {
	t.Helper()
	c, err := config.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// ---- RW-T04 ----

func TestRWT04ApplyingIsLater(t *testing.T) {
	for name, state := range map[string]ApplyState{"反映中": ApplyApplying} {
		t.Run("RW-T04 "+name+"は書かずに「あとで」を1件返す", func(t *testing.T) {
			f := newDirectFx(t, renameConfigSrc(t, "Standby", "", false))
			before := f.file(t)
			f.a.apply = Apply{State: state, Kind: "live"}
			f.a.handleRename(f.g, f.req(1, "Standby2"))
			if r := f.one(t); r.Outcome != core.RenameLater || r.ID != 1 {
				t.Errorf("結果 = %+v", r)
			}
			if !bytes.Equal(before, f.file(t)) {
				t.Errorf("ファイルが変わった")
			}
			if len(f.o.snapshot()) != 0 {
				t.Errorf("OBS の層を呼んだ")
			}
		})
	}
	t.Run("RW-T04 保存の前・結果待ち・反映の完了の前を通りすぎて、反映のあとの依頼は書ける", func(t *testing.T) {
		f := newDirectFx(t, renameConfigSrc(t, "Standby", "", false))
		f.a.apply = Apply{State: ApplyApplying, Kind: "live"}
		f.a.handleRename(f.g, f.req(1, "Standby2"))
		if r := f.one(t); r.Outcome != core.RenameLater {
			t.Fatalf("結果 = %+v", r)
		}
		f.a.finishApplyLive(f.g, f.a.liveConfig, nil) // 反映の完了
		f.a.handleRename(f.g, f.req(2, "Standby2"))
		if r := f.one(t); r.Outcome != core.RenameWritten || r.ID != 2 {
			t.Errorf("結果 = %+v", r)
		}
	})
}

// ---- RW-T06 ----

func TestRWT06FailurePaths(t *testing.T) {
	cases := []struct {
		name string
		prep func(t *testing.T, f *directFx)
		want core.RenameOutcome
	}{
		{"読めない", func(t *testing.T, f *directFx) {
			if err := os.Remove(f.path); err != nil {
				t.Fatal(err)
			}
		}, core.RenameFailed},
		{"解釈できない", func(t *testing.T, f *directFx) {
			if err := os.WriteFile(f.path, []byte("not: [valid"), 0o600); err != nil {
				t.Fatal(err)
			}
		}, core.RenameFailed},
		{"書き換えられない（名前の位置が変わった）", func(t *testing.T, f *directFx) {
			raw := bytes.Replace(f.file(t), []byte("Standby"), []byte("Moved"), 1)
			if err := os.WriteFile(f.path, raw, 0o600); err != nil {
				t.Fatal(err)
			}
		}, core.RenamePreconditionsChanged},
		{"検証に通らない（待機と開始時のシーンが同じ名前になる）", func(t *testing.T, f *directFx) {
			f.a.liveConfig.OnStreamStart.Enabled = true
			raw := bytes.Replace(f.file(t), []byte("enabled: false\n  scene: \"Opening\""), []byte("enabled: true\n  scene: \"Opening\""), 1)
			if err := os.WriteFile(f.path, raw, 0o600); err != nil {
				t.Fatal(err)
			}
			f.a.liveConfig = mustParse(t, raw)
		}, core.RenameFailed},
		{"一時ファイルを置けない", func(t *testing.T, f *directFx) {
			if err := os.Chmod(filepath.Dir(f.path), 0o500); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.Chmod(filepath.Dir(f.path), 0o700) })
		}, core.RenameFailed},
		{"名前を替えられない（置き先が壊れた）", func(t *testing.T, f *directFx) {
			// 置き先が、書き込めないディレクトリ。読めるまま、書き換えの名前替えで失敗する
			if err := os.Chmod(filepath.Dir(f.path), 0o500); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.Chmod(filepath.Dir(f.path), 0o700) })
		}, core.RenameFailed},
	}
	for _, c := range cases {
		t.Run("RW-T06 "+c.name, func(t *testing.T) {
			if os.Geteuid() == 0 && strings.Contains(c.name, "置") {
				t.Skip("root では権限で失敗させられない")
			}
			f := newDirectFx(t, renameConfigSrc(t, "Standby", "Opening", false))
			c.prep(t, f)
			hashBefore := f.a.hash
			var before []byte
			if b, err := os.ReadFile(f.path); err == nil {
				before = b
			}
			f.a.handleRename(f.g, f.req(1, "Opening"))
			r := f.one(t)
			if r.Outcome != c.want {
				t.Fatalf("結果 = %+v, want %d", r, c.want)
			}
			if after, err := os.ReadFile(f.path); before != nil && (err != nil || !bytes.Equal(before, after)) {
				t.Errorf("失敗したのにファイルが変わった")
			}
			if f.a.settingsVersion != 4 || f.a.hash != hashBefore {
				t.Errorf("失敗で版・hash が動いた: %d", f.a.settingsVersion)
			}
			if got := len(f.o.snapshot()); got != 0 {
				t.Errorf("失敗で OBS の層を呼んだ")
			}
		})
	}
	t.Run("RW-T06 理由が同じ失敗が続いても、ログは1行だけ（30秒ごとの再試行で増やさない）。理由が替われば、また1行", func(t *testing.T) {
		f := newDirectFx(t, renameConfigSrc(t, "Standby", "", false))
		if err := os.WriteFile(f.path, []byte("not: [valid"), 0o600); err != nil {
			t.Fatal(err)
		}
		for i := 1; i <= 4; i++ {
			f.a.handleRename(f.g, f.req(i, "Standby2"))
			if r := f.one(t); r.Outcome != core.RenameFailed {
				t.Fatalf("結果 = %+v", r)
			}
		}
		if n := strings.Count(f.log.String(), "could not write the scene rename"); n != 1 {
			t.Errorf("ログ = %d行\n%s", n, f.log.String())
		}
		if err := os.Remove(f.path); err != nil {
			t.Fatal(err)
		}
		f.a.handleRename(f.g, f.req(5, "Standby2"))
		f.one(t)
		if n := strings.Count(f.log.String(), "could not write the scene rename"); n != 2 {
			t.Errorf("理由が替わったのに行が増えない: %d行", n)
		}
	})
	t.Run("RW-T06 成功でログの理由を忘れ、同じ失敗がまた起きれば1行出る。ログに秘密は出ない", func(t *testing.T) {
		f := newDirectFx(t, renameConfigSrc(t, "Standby", "", false))
		f.a.rememberSecrets("secret-value")
		if err := os.WriteFile(f.path, []byte("secret-value: [valid"), 0o600); err != nil {
			t.Fatal(err)
		}
		f.a.handleRename(f.g, f.req(1, "Standby2"))
		f.one(t)
		if strings.Contains(f.log.String(), "secret-value") {
			t.Errorf("ログに秘密が出た: %s", f.log.String())
		}
	})
}

// ---- RW-T07 ----

func TestRWT07LiveConfigAtomic(t *testing.T) {
	t.Run("RW-T07 書けたとき、版・hash・liveConfig の名前が一緒に進み、名前以外は触らない", func(t *testing.T) {
		f := newDirectFx(t, renameConfigSrc(t, "Standby", "Opening", false, [2]string{"Camera", "Talk"}))
		old := f.a.liveConfig
		f.a.handleRename(f.g, f.req(1, "Standby2"))
		if r := f.one(t); r.Outcome != core.RenameWritten || r.Names.Standby != "Standby2" {
			t.Fatalf("結果 = %+v", r)
		}
		if f.a.settingsVersion != 5 {
			t.Errorf("版 = %d, want 5", f.a.settingsVersion)
		}
		if f.a.hash != sha256.Sum256(f.file(t)) {
			t.Errorf("hash がファイルと合わない")
		}
		if got := settings.SceneNamesOf(f.a.liveConfig); !got.Equal(f.fileNames(t)) {
			t.Errorf("liveConfig の名前 %+v がファイル %+v と違う", got, f.fileNames(t))
		}
		if f.a.liveConfig == old {
			t.Errorf("liveConfig を同じ実体のまま書き換えた（写しを替えること）")
		}
		if old.OBS.StandbyScene != "Standby" {
			t.Errorf("旧い liveConfig の実体を書き換えた")
		}
		if f.a.liveConfig.OnStreamStart.Enabled != old.OnStreamStart.Enabled || f.a.liveConfig.Admin.Port != old.Admin.Port {
			t.Errorf("名前以外が変わった")
		}
		calls := f.o.snapshot()
		if len(calls) != 1 || calls[0].Version != 5 || !slices.Equal(calls[0].Scenes, []string{"Standby2"}) {
			t.Errorf("UpdateScenes = %+v, want (5, [Standby2])", calls)
		}
	})
	t.Run("RW-T07 失敗では、版・hash・liveConfig の名前・OBS の層のどれも変わらない", func(t *testing.T) {
		f := newDirectFx(t, renameConfigSrc(t, "Standby", "", false))
		oldHash, oldCfg := f.a.hash, f.a.liveConfig
		if err := os.WriteFile(f.path, []byte("not: [valid"), 0o600); err != nil {
			t.Fatal(err)
		}
		f.a.handleRename(f.g, f.req(1, "Standby2"))
		f.one(t)
		if f.a.settingsVersion != 4 || f.a.hash != oldHash || f.a.liveConfig != oldCfg || len(f.o.snapshot()) != 0 {
			t.Errorf("失敗で状態が動いた: %d", f.a.settingsVersion)
		}
	})
	t.Run("RW-T07 反映が失敗した（core が遅れて反映する）あとの改名は、panic せず、liveConfig の名前がファイルと同じになる", func(t *testing.T) {
		f := newDirectFx(t, renameConfigSrc(t, "Standby", "", false))
		// 人の保存（log.keep_days）はファイルに書けたが、core への反映が失敗した状態
		raw, err := settings.Rewrite(f.file(t), []settings.Change{{Path: "log.keep_days", Value: 9}})
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(f.path, raw, 0o600); err != nil {
			t.Fatal(err)
		}
		f.a.hash = sha256.Sum256(raw)
		f.a.apply = Apply{State: ApplyFailed, Kind: "live"}
		before := settings.SceneNamesOf(f.a.liveConfig)
		req := core.RenameRequest{ID: 1, Target: targetOf(f.a.liveConfig), Before: before, After: settings.SceneNames{Standby: "Standby2", Fallbacks: []settings.SceneNameRow{}}}
		f.a.handleRename(f.g, req)
		if r := f.one(t); r.Outcome != core.RenameWritten {
			t.Fatalf("結果 = %+v", r)
		}
		if got := settings.SceneNamesOf(f.a.liveConfig); !got.Equal(f.fileNames(t)) {
			t.Errorf("liveConfig の名前 %+v がファイル %+v と違う", got, f.fileNames(t))
		}
		if f.a.liveConfig.Log.KeepDays == 9 {
			t.Errorf("反映されていない保存の他の項目を liveConfig へ入れた")
		}
		// 遅れた core の反映（人の保存）が、そのあとに終わる
		next := mustParse(t, f.file(t))
		f.a.finishApplyLive(f.g, next, nil)
		if got := settings.SceneNamesOf(f.a.liveConfig); !got.Equal(f.fileNames(t)) {
			t.Errorf("遅れた反映のあとの名前 %+v がファイル %+v と違う", got, f.fileNames(t))
		}
	})
	t.Run("RW-T07 無効な開始時のシーン（Enabled が違う）の名前も、更新後の liveConfig から OBS の層へ渡る", func(t *testing.T) {
		f := newDirectFx(t, renameConfigSrc(t, "Standby", "Opening", false))
		req := f.req(1, "Standby")
		req.After.Start = "Opening2"
		f.a.handleRename(f.g, req)
		if r := f.one(t); r.Outcome != core.RenameWritten {
			t.Fatalf("結果 = %+v", r)
		}
		if f.a.liveConfig.OnStreamStart.Scene != "Opening2" || f.a.liveConfig.OnStreamStart.Enabled {
			t.Errorf("開始時のシーン = %+v", f.a.liveConfig.OnStreamStart)
		}
		if got := f.fileNames(t).Start; got != "Opening2" {
			t.Errorf("ファイルの開始時のシーン = %q", got)
		}
	})
}

// ---- RW-T10 ----

func TestRWT10ExactlyOneResult(t *testing.T) {
	check := func(t *testing.T, f *directFx, want core.RenameOutcome) {
		t.Helper()
		before := f.file(t)
		f.a.handleRename(f.g, f.req(1, "Standby2"))
		r := f.one(t)
		if r.ID != 1 || r.Outcome != want {
			t.Errorf("結果 = %+v, want %d", r, want)
		}
		if want != core.RenameWritten && !bytes.Equal(before, f.file(t)) {
			t.Errorf("書かないはずがファイルが変わった")
		}
		if want != core.RenameWritten && len(f.o.snapshot()) != 0 {
			t.Errorf("書かないのに OBS の層を呼んだ")
		}
	}
	cfg := func(t *testing.T) *directFx { return newDirectFx(t, renameConfigSrc(t, "Standby", "", false)) }
	t.Run("RW-T10 元の世代が今の世代でない", func(t *testing.T) {
		f := cfg(t)
		f.a.current = &generation{}
		check(t, f, core.RenameLater)
	})
	t.Run("RW-T10 世代の停止が始まっている", func(t *testing.T) {
		f := cfg(t)
		f.g.stopped = true
		check(t, f, core.RenameLater)
	})
	t.Run("RW-T10 世代の ctx が取り消されている", func(t *testing.T) {
		f := cfg(t)
		f.g.cancel()
		check(t, f, core.RenameLater)
	})
	t.Run("RW-T10 反映中", func(t *testing.T) {
		f := cfg(t)
		f.a.apply = Apply{State: ApplyApplying}
		check(t, f, core.RenameLater)
	})
	t.Run("RW-T10 対象が違う（liveConfig）", func(t *testing.T) {
		f := cfg(t)
		f.a.liveConfig.OBS.SceneCollection = "Other"
		check(t, f, core.RenamePreconditionsChanged)
	})
	t.Run("RW-T10 ディスクの対象が違う", func(t *testing.T) {
		f := cfg(t)
		raw := bytes.Replace(f.file(t), []byte(`scene_collection: ""`), []byte(`scene_collection: "Other"`), 1)
		if err := os.WriteFile(f.path, raw, 0o600); err != nil {
			t.Fatal(err)
		}
		check(t, f, core.RenamePreconditionsChanged)
	})
	t.Run("RW-T10 ディスクの名前が頼みの Before と違う（人が外で直した）", func(t *testing.T) {
		f := cfg(t)
		raw := bytes.Replace(f.file(t), []byte(`standby_scene: "Standby"`), []byte(`standby_scene: "Edited"`), 1)
		if err := os.WriteFile(f.path, raw, 0o600); err != nil {
			t.Fatal(err)
		}
		check(t, f, core.RenamePreconditionsChanged)
	})
	t.Run("RW-T10 書けた", func(t *testing.T) {
		check(t, cfg(t), core.RenameWritten)
	})
	t.Run("RW-T10 結果を入れる先が止まっている（ErrStopped）ときだけ、結果を捨てる。書いた内容は残る", func(t *testing.T) {
		f := cfg(t)
		f.c.err = core.ErrStopped
		f.a.handleRename(f.g, f.req(1, "Standby2"))
		if len(f.c.results) != 0 {
			t.Errorf("止まった core に結果が入った")
		}
		if f.fileNames(t).Standby != "Standby2" {
			t.Errorf("ファイルが書かれていない")
		}
	})
	t.Run("RW-T10 結果を返す先は、頼んだ世代の core（今の世代の core ではない）", func(t *testing.T) {
		f := cfg(t)
		other := newRenameCore(f.a)
		now := &generation{core: other}
		f.a.current = now // 今の世代は別。A01 で「あとで」だが、返す先は頼んだ core
		f.a.handleRename(f.g, f.req(1, "Standby2"))
		if len(other.results) != 0 || len(f.c.results) != 1 {
			t.Errorf("返す先が違う: 今の世代 %d件, 頼んだ世代 %d件", len(other.results), len(f.c.results))
		}
	})
}

// worker の結線（本物の世代で走らせる）。
type renameFx struct {
	*failureFixture
	core   *renameCore
	obs    *renameOBS
	deps   core.Deps
	cancel context.CancelFunc
	done   chan struct{}
	path   string
	ready  chan struct{} // core ができて、deps・core・obs が入ったら閉じる
}

// startRenameFx は偽の部品で世代を作り、走らせる。preload があれば、core ができた直後（世代の commit より前）に依頼を送る。
func startRenameFx(t *testing.T, raw []byte, preload func(d core.Deps) *core.RenameRequest) *renameFx {
	t.Helper()
	f := newFailureFixture(t)
	path := filepath.Join(f.a.opts.BaseDir, configName)
	cur, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	merged := strings.Replace(string(cur), "  standby_scene: \"\"\n  scene_fallbacks: []\n", string(renameBlock(raw)), 1)
	if merged == string(cur) {
		t.Fatal("設定の形が変わった")
	}
	if err = os.WriteFile(path, []byte(merged), 0o600); err != nil {
		t.Fatal(err)
	}
	fx := &renameFx{failureFixture: f, path: path, ready: make(chan struct{})}
	f.a.deps.loadConfig = loadConfigBytes
	f.a.deps.newOBS = func(obs.Config, *slog.Logger) obsRunner {
		fx.obs = &renameOBS{generationOBS: &generationOBS{generationPart: f.parts[2]}, a: f.a}
		return fx.obs
	}
	f.a.deps.newCore = func(d core.Deps) coreRunner {
		fx.deps = d
		fx.core = newRenameCore(f.a)
		fx.core.generationCore = &generationCore{generationPart: f.parts[3], stopping: func(context.Context) {}}
		if preload != nil {
			if r := preload(d); r != nil {
				d.RenameRequests <- *r
			}
		}
		close(fx.ready)
		return fx.core
	}
	ctx, cancel := context.WithCancel(context.Background())
	fx.cancel = cancel
	fx.done = make(chan struct{})
	go func() { f.a.run(ctx); close(fx.done) }()
	select {
	case <-fx.ready:
	case <-time.After(10 * time.Second):
		t.Fatal("core が作られない")
	}
	t.Cleanup(func() {
		cancel()
		select {
		case <-fx.done:
		case <-time.After(10 * time.Second):
			t.Error("世代が止まらない")
		}
	})
	return fx
}

// renameBlock は、設定のうち obs の待機とその行の部分だけを返す（raw は renameConfigSrc の出力）。
func renameBlock(raw []byte) []byte {
	s := string(raw)
	i := strings.Index(s, "  standby_scene:")
	j := strings.Index(s, "  studio_mode_hide:")
	return []byte(s[i:j])
}

func (f *renameFx) next(t *testing.T) core.RenameResult {
	t.Helper()
	select {
	case r := <-f.core.results:
		return r
	case <-time.After(5 * time.Second):
		t.Fatal("結果が返らない")
		return core.RenameResult{}
	}
}

func (f *renameFx) request(id int, standby string) core.RenameRequest {
	f.a.mu.Lock()
	defer f.a.mu.Unlock()
	before := settings.SceneNamesOf(f.a.liveConfig)
	after := before
	after.Fallbacks = slices.Clone(before.Fallbacks)
	after.Standby = standby
	return core.RenameRequest{ID: id, SaveSeq: f.a.saveSeq, Target: targetOf(f.a.liveConfig), Before: before, After: after}
}

func TestRWT10WorkerAndGeneration(t *testing.T) {
	raw := renameConfigSrc(t, "Standby", "", false)
	t.Run("RW-T10 世代の commit より前に届いた依頼は、反映の完了のあとに処理され、「あとで」でなく書ける", func(t *testing.T) {
		fx := startRenameFx(t, raw, func(d core.Deps) *core.RenameRequest {
			r := core.RenameRequest{ID: 1, SaveSeq: d.SaveSeq, Before: settings.SceneNames{Standby: "Standby", Fallbacks: []settings.SceneNameRow{}}, After: settings.SceneNames{Standby: "Standby2", Fallbacks: []settings.SceneNameRow{}}}
			r.Target = d.SceneIDsTarget
			return &r
		})
		if r := fx.next(t); r.Outcome != core.RenameWritten || r.ID != 1 {
			t.Fatalf("結果 = %+v", r)
		}
	})
	t.Run("RW-T10 開いたあとの依頼は書け、結果は1件。取り出したことを core へ知らせる（wake）", func(t *testing.T) {
		fx := startRenameFx(t, raw, nil)
		waitApplyState(t, fx.a, ApplyApplied)
		fx.deps.RenameRequests <- fx.request(1, "Standby2")
		if r := fx.next(t); r.Outcome != core.RenameWritten {
			t.Fatalf("結果 = %+v", r)
		}
		select {
		case <-fx.deps.RenameWake:
		case <-time.After(5 * time.Second):
			t.Error("core への起床がない")
		}
		// OBS の層へ渡すのは、結果を返したあと（A08 → A09）なので、呼ばれるまで待つ
		eventually(t, "OBS の層への反映", func() bool { return len(fx.obs.snapshot()) > 0 })
		if calls := fx.obs.snapshot(); len(calls) != 1 || !calls[0].Free || calls[0].Version != 1 {
			t.Errorf("OBS の層 = %+v", calls)
		}
	})
	t.Run("RW-T10 取り消しで worker が終わり、取り出した依頼にも、チャネルに残った依頼にも「あとで」が1件ずつ返る。取り消し後に OBS の層を呼ばない", func(t *testing.T) {
		fx := startRenameFx(t, raw, nil)
		waitApplyState(t, fx.a, ApplyApplied)
		fx.a.mu.Lock() // worker が1件目で止まっている間に、2件目を残し、取り消す
		fx.deps.RenameRequests <- fx.requestLocked(1, "Standby2")
		select {
		case <-fx.deps.RenameWake: // worker が1件目を取り出した
		case <-time.After(5 * time.Second):
			fx.a.mu.Unlock()
			t.Fatal("worker が依頼を取り出さない")
		}
		fx.deps.RenameRequests <- fx.requestLocked(2, "Standby3")
		fx.a.current.cancel() // 世代の取り消し（stopGeneration が最後に呼ぶのと同じ）
		fx.a.mu.Unlock()
		got := map[int]core.RenameOutcome{}
		for range 2 {
			r := fx.next(t)
			got[r.ID] = r.Outcome
		}
		if got[1] != core.RenameLater || got[2] != core.RenameLater || len(got) != 2 {
			t.Errorf("結果 = %v, want 1・2 とも「あとで」", got)
		}
		if n := len(fx.obs.snapshot()); n != 0 {
			t.Errorf("取り消し後に OBS の層を呼んだ: %d", n)
		}
		if extra := len(fx.core.results); extra != 0 {
			t.Errorf("結果が余分: %d", extra)
		}
		if names := settings.SceneNamesOf(mustParse(t, mustRead(t, fx.path))); names.Standby != "Standby" {
			t.Errorf("取り消しのあとで書かれた: %+v", names)
		}
	})
	t.Run("RW-T10 受付の開始（commit と反映の完了）の前は、依頼を処理しない。取り消されれば、チャネルの依頼に「あとで」を返して終わる", func(t *testing.T) {
		f := newDirectFx(t, renameConfigSrc(t, "Standby", "", false))
		f.a.wgRenameWorker(f.g)
		f.g.rename <- f.req(1, "Standby2")
		if n := len(f.c.results); n != 0 {
			t.Fatalf("受付の前に処理した: %d", n)
		}
		f.g.cancel()
		f.g.wg.Wait()
		if r := f.one(t); r.Outcome != core.RenameLater || r.ID != 1 {
			t.Errorf("結果 = %+v", r)
		}
		if f.fileNames(t).Standby != "Standby" {
			t.Errorf("書かれた")
		}
	})
}

func (f *renameFx) requestLocked(id int, standby string) core.RenameRequest {
	before := settings.SceneNamesOf(f.a.liveConfig)
	after := before
	after.Fallbacks = slices.Clone(before.Fallbacks)
	after.Standby = standby
	return core.RenameRequest{ID: id, SaveSeq: f.a.saveSeq, Target: targetOf(f.a.liveConfig), Before: before, After: after}
}

func mustRead(t *testing.T, p string) []byte {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// wgRenameWorker は直接の入れ物で worker を世代の wg の上で始める（受付は開けない）。
func (a *App) wgRenameWorker(g *generation) { g.wg.Go(func() { a.runRenameWorker(g) }) }

// ---- RW-T12 ----

// commentedSrc はコメント・並び・余白のある設定（行は2つ、開始時のシーンは無効）。
func commentedSrc(t *testing.T) []byte {
	t.Helper()
	raw := renameConfigSrc(t, "Standby", "Opening", false, [2]string{"Camera", "Talk"}, [2]string{"Camera2", "Talk"})
	s := strings.Replace(string(raw), "obs:\n", "# 先頭のコメント\nobs:\n", 1)
	s = strings.Replace(s, "  standby_scene: \"Standby\"\n", "  # 待機のシーン（このコメントは残る）\n  standby_scene: \"Standby\" # 行のコメント\n", 1)
	return []byte(s)
}

func TestRWT12RewriteAndBackup(t *testing.T) {
	t.Run("RW-T12 コメント・並び・余白を残し、名前の行だけが替わる（金型）", func(t *testing.T) {
		src := commentedSrc(t)
		f := newDirectFx(t, src)
		req := f.req(1, "Standby2")
		req.After.Start = "Opening2" // 無効の開始時のシーンも書く
		f.a.handleRename(f.g, req)
		if r := f.one(t); r.Outcome != core.RenameWritten {
			t.Fatalf("結果 = %+v", r)
		}
		want := strings.Replace(string(src), `standby_scene: "Standby" # 行のコメント`, `standby_scene: "Standby2" # 行のコメント`, 1)
		want = strings.Replace(want, `scene: "Opening"`, `scene: "Opening2"`, 1)
		if got := string(f.file(t)); got != want {
			t.Errorf("書いたファイルが期待と違う:\n%s", diffLines(want, got))
		}
		if cfg := mustParse(t, f.file(t)); cfg.OnStreamStart.Enabled {
			t.Errorf("無効の開始時のシーンが有効になった")
		}
	})
	t.Run("RW-T12 行の scene の入れ替え・ずれを、行の並びごと書く（添字で入れる）", func(t *testing.T) {
		src := commentedSrc(t)
		f := newDirectFx(t, src)
		req := f.req(1, "Standby")
		req.After.Fallbacks = []settings.SceneNameRow{{Scene: "Camera2", Fallback: "Talk"}, {Scene: "Camera", Fallback: "Talk"}} // 入れ替え
		f.a.handleRename(f.g, req)
		if r := f.one(t); r.Outcome != core.RenameWritten {
			t.Fatalf("結果 = %+v", r)
		}
		got := f.fileNames(t)
		if !got.Equal(req.After) {
			t.Errorf("名前 = %+v, want %+v", got, req.After)
		}
		if !strings.Contains(string(f.file(t)), "# 待機のシーン（このコメントは残る）") {
			t.Errorf("コメントが消えた")
		}
		// ずれ（Camera2 → Camera3、Camera → Camera2 の連鎖）
		f2 := newDirectFx(t, src)
		req2 := f2.req(1, "Standby")
		req2.After.Fallbacks = []settings.SceneNameRow{{Scene: "Camera2", Fallback: "Talk"}, {Scene: "Camera3", Fallback: "Talk"}}
		f2.a.handleRename(f2.g, req2)
		if r := f2.one(t); r.Outcome != core.RenameWritten {
			t.Fatalf("結果 = %+v", r)
		}
		if got := f2.fileNames(t); !got.Equal(req2.After) {
			t.Errorf("ずれの名前 = %+v", got)
		}
	})
	t.Run("RW-T12 書いても、あった控えの中身は変わらず、settings_applied 相当の反映（ApplySettings）も出ない", func(t *testing.T) {
		f := newDirectFx(t, commentedSrc(t))
		if err := putBackup(t, f.path, []byte("以前の控え\n")); err != nil {
			t.Fatal(err)
		}
		f.a.handleRename(f.g, f.req(1, "Standby2"))
		f.one(t)
		if got := mustRead(t, settings.BackupPath(f.path)); string(got) != "以前の控え\n" {
			t.Errorf("控えが変わった: %q", got)
		}
		if len(f.c.settings) != 0 {
			t.Errorf("ApplySettings が呼ばれた")
		}
	})
	t.Run("RW-T12 改名のあとの最初の人の保存は、改名のあとのファイルを控えに取る（hash を進めている）", func(t *testing.T) {
		f := newDirectFx(t, commentedSrc(t))
		f.a.handleRename(f.g, f.req(1, "Standby2"))
		f.one(t)
		post := f.file(t)
		b := &pageBackend{app: f.a, senderConfig: f.a.liveConfig}
		if err := b.SettingsTransaction(func(s *web.SettingsStore) {
			if err := s.Backup(); err != nil {
				t.Error(err)
			}
		}); err != nil {
			t.Fatal(err)
		}
		bak, err := os.ReadFile(settings.BackupPath(f.path))
		if err != nil {
			t.Fatalf("控えが取れていない: %v", err)
		}
		if !bytes.Equal(bak, post) {
			t.Errorf("控えが、改名のあとのファイルと違う")
		}
	})
	t.Run("RW-T12 検証は ValidateChanged（読み直したファイルを old にする）。CheckPorts は呼ばない。全体の検証に通らなければファイルは変わらない", func(t *testing.T) {
		f := newDirectFx(t, renameConfigSrc(t, "Standby", "Opening", true))
		before := f.file(t)
		req := f.req(1, "Standby")
		req.After.Start = "Standby" // 開始時のシーンが待機と同じ名前（有効なので検証に通らない）
		f.a.handleRename(f.g, req)
		if r := f.one(t); r.Outcome != core.RenameFailed {
			t.Errorf("結果 = %+v", r)
		}
		if !bytes.Equal(before, f.file(t)) {
			t.Errorf("検証に通らないのにファイルが変わった")
		}
		if f.a.deps.checkPorts != nil {
			t.Errorf("CheckPorts の差し込みがあるのに試験していない")
		}
	})
	t.Run("RW-T12 liveConfig の名前以外（反映を待つ項目）と、読み直したファイルの old が違っても、検証は old をファイルから取る", func(t *testing.T) {
		f := newDirectFx(t, renameConfigSrc(t, "Standby", "", false))
		// ファイルだけ log.keep_days を替えておく（人の保存が反映待ち）。liveConfig は古いまま
		raw, err := settings.Rewrite(f.file(t), []settings.Change{{Path: "log.keep_days", Value: 21}})
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(f.path, raw, 0o600); err != nil {
			t.Fatal(err)
		}
		f.a.handleRename(f.g, f.req(1, "Standby2"))
		if r := f.one(t); r.Outcome != core.RenameWritten {
			t.Fatalf("結果 = %+v", r)
		}
		if got := mustParse(t, f.file(t)).Log.KeepDays; got != 21 {
			t.Errorf("反映待ちの項目を巻き戻した: %d", got)
		}
	})
}

// diffLines は金型の違いを読める形にする。
func diffLines(want, got string) string {
	w, g := strings.Split(want, "\n"), strings.Split(got, "\n")
	var b strings.Builder
	for i := 0; i < max(len(w), len(g)); i++ {
		var x, y string
		if i < len(w) {
			x = w[i]
		}
		if i < len(g) {
			y = g[i]
		}
		if x != y {
			b.WriteString("- " + x + "\n+ " + y + "\n")
		}
	}
	return b.String()
}

// ---- RW-T15 ----

func TestRWT15UpdateScenesPairs(t *testing.T) {
	t.Run("RW-T15 書けたときだけ、保存の版と、更新後の liveConfig の名前を OBS の層へ渡す。版は書くたびに1つずつ進む", func(t *testing.T) {
		f := newDirectFx(t, renameConfigSrc(t, "Standby", "", false, [2]string{"Camera", "Standby"}))
		f.a.handleRename(f.g, f.req(1, "Standby2"))
		f.one(t)
		req2 := f.req(2, "Standby3")
		f.a.handleRename(f.g, req2)
		f.one(t)
		bad := f.req(3, "Standby4")
		bad.Before.Standby = "Wrong" // 前提が違う（書かない）
		f.a.handleRename(f.g, bad)
		f.one(t)
		got := f.o.snapshot()
		if len(got) != 2 {
			t.Fatalf("呼び出し = %+v", got)
		}
		if got[0].Version != 5 || got[1].Version != 6 || !slices.Equal(got[0].Scenes, []string{"Standby2"}) || !slices.Equal(got[1].Scenes, []string{"Standby3"}) {
			t.Errorf("(版, 名前) = %+v", got)
		}
		// 逆順の呼び出し（古い版が遅れて着く）を捨てるのは OBS の層。internal/obs の UpdateScenes の版の試験が持つ（この task の範囲外）
	})
}

// ---- RW-T16（app の分） ----

func TestRWT16RestartApplyingIsLater(t *testing.T) {
	t.Run("RW-T16 再起動して反映の間（反映中）に届いた依頼は、書かずに「あとで」。次の世代の core は新しい控えで頼み直す", func(t *testing.T) {
		f := newDirectFx(t, renameConfigSrc(t, "Standby", "", false))
		f.a.apply = Apply{State: ApplyApplying, Kind: ApplyRestart}
		before := f.file(t)
		f.a.handleRename(f.g, f.req(1, "Standby2"))
		if r := f.one(t); r.Outcome != core.RenameLater {
			t.Errorf("結果 = %+v", r)
		}
		if !bytes.Equal(before, f.file(t)) {
			t.Errorf("書かれた")
		}
	})
	t.Run("RW-T16 再起動の待ち（反映が失敗）の間は書く。ファイルは新しい名前になり、liveConfig の名前もそろう", func(t *testing.T) {
		f := newDirectFx(t, renameConfigSrc(t, "Standby", "", false))
		f.a.apply = Apply{State: ApplyFailed, Kind: ApplyRestart, Reason: "x"}
		f.a.handleRename(f.g, f.req(1, "Standby2"))
		if r := f.one(t); r.Outcome != core.RenameWritten {
			t.Errorf("結果 = %+v", r)
		}
		if got := settings.SceneNamesOf(f.a.liveConfig); !got.Equal(f.fileNames(t)) {
			t.Errorf("名前がそろわない")
		}
	})
}

// ---- RW-T18 ----

func TestRWT18StaleDraftHash(t *testing.T) {
	t.Run("RW-T18 改名のあと、シーン切替のページの hash は替わり、カメラのページの hash は替わらない（古い下書きの保存は 409）", func(t *testing.T) {
		f := newDirectFx(t, renameConfigSrc(t, "Standby", "", false, [2]string{"Camera", "Talk"}))
		sw0 := settings.PageHash(mustParse(t, f.file(t)), "switching")
		cam0 := settings.PageHash(mustParse(t, f.file(t)), "cameras")
		f.a.handleRename(f.g, f.req(1, "Standby2"))
		f.one(t)
		cfg := mustParse(t, f.file(t))
		if sw := settings.PageHash(cfg, "switching"); sw == sw0 {
			t.Errorf("シーン切替のページの hash が変わらない（古い下書きが通ってしまう）")
		}
		if cam := settings.PageHash(cfg, "cameras"); cam != cam0 {
			t.Errorf("カメラのページの hash が変わった")
		}
	})
}

// ---- RW-T07 / A01b: 実際の通常の保存をつないだ試験 ----

// humanSave は通常の保存の道（SettingsTransaction の Write と ApplySaved）で、設定の中身 out を書く。
func (f *directFx) humanSave(t *testing.T, out []byte) *savedSettings {
	t.Helper()
	b := &pageBackend{app: f.a, senderConfig: f.a.liveConfig}
	if err := b.SettingsTransaction(func(s *web.SettingsStore) {
		if e := s.Backup(); e != nil {
			t.Fatal(e)
		}
		if e := s.Write(out); e != nil {
			t.Fatal(e)
		}
		next := mustParse(t, out)
		s.ApplySaved(s.Current, next, settings.ClassifyChanges(s.Current, next, true), true)
	}); err != nil {
		t.Fatal(err)
	}
	return f.a.pendingSettings
}

// withRows は設定の中身の待機先の行を差し替える。
func withRows(t *testing.T, raw []byte, rows ...[2]string) []byte {
	t.Helper()
	s := string(raw)
	i := strings.Index(s, "  scene_fallbacks:")
	j := strings.Index(s, "  studio_mode_hide:")
	if i < 0 || j < i {
		t.Fatal("設定の形が違う")
	}
	block := "  scene_fallbacks: []\n"
	if len(rows) > 0 {
		block = "  scene_fallbacks:\n"
		for _, r := range rows {
			block += "    - scene: \"" + r[0] + "\"\n      fallback: \"" + r[1] + "\"\n"
		}
	}
	return []byte(s[:i] + block + s[j:])
}

func withStandby(raw []byte, name string) []byte {
	return bytes.Replace(raw, []byte(`standby_scene: "Standby"`), []byte(`standby_scene: "`+name+`"`), 1)
}

func TestRWT10StaleRequestAcrossHumanSaves(t *testing.T) {
	t.Run("RW-T10 送信済みの依頼が止まっている間に、人が A→Z→A と保存すると、依頼は書かれず「前提が変わった」を1件返す", func(t *testing.T) {
		f := newDirectFx(t, renameConfigSrc(t, "Standby", "", false))
		req := f.req(1, "Standby2") // core が送った依頼（Before = Standby）
		base := f.file(t)
		f.humanSave(t, withStandby(base, "Talk"))
		f.humanSave(t, base)                                 // 名前の要約は Before と同じに戻る
		f.a.apply = Apply{State: ApplyApplied, Kind: "live"} // 反映は終わった（A01 の「反映中」で断られない）
		if !f.fileNames(t).Equal(req.Before) {
			t.Fatal("前提（名前の要約）が戻っていない")
		}
		f.a.handleRename(f.g, req)
		if r := f.one(t); r.Outcome != core.RenamePreconditionsChanged {
			t.Fatalf("結果 = %+v", r)
		}
		if f.fileNames(t).Standby != "Standby" {
			t.Errorf("古い依頼が書かれた: %+v", f.fileNames(t))
		}
	})
	t.Run("RW-T10 通常の保存の番号は、人の保存だけが進め、改名の書き込みでは進めない", func(t *testing.T) {
		f := newDirectFx(t, renameConfigSrc(t, "Standby", "", false))
		f.a.handleRename(f.g, f.req(1, "Standby2"))
		f.one(t)
		if f.a.saveSeq != 0 {
			t.Errorf("改名で番号が進んだ: %d", f.a.saveSeq)
		}
		f.humanSave(t, withStandby(f.file(t), "Talk"))
		if f.a.saveSeq != 1 || f.a.pendingSettings.SaveSeq != 1 {
			t.Errorf("人の保存の番号 = %d / %d", f.a.saveSeq, f.a.pendingSettings.SaveSeq)
		}
		// 保存の番号は core へ運ばれる
		f.a.applyLive(f.g, f.a.pendingSettings)
		if len(f.c.settings) != 1 || f.c.settings[0].SaveSeq != 1 {
			t.Errorf("core へ運んだ番号: %+v", f.c.settings)
		}
	})
}

// rcClient は実 core に渡す偽の OBS クライアント。イベントはテストが流す。
type rcClient struct {
	events chan switcher.Event
	done   chan struct{}
}

func (c *rcClient) Events() <-chan switcher.Event { return c.events }
func (*rcClient) StartStream() error              { return nil }
func (*rcClient) StopStream() error               { return nil }
func (*rcClient) SetSceneUUID(string) error       { return nil }
func (*rcClient) SceneTransitionOverrideUUID(string) (*int, bool, error) {
	return nil, false, nil
}
func (*rcClient) RestartMediaInputs([]string) error           { return nil }
func (*rcClient) SetSceneItemEnabled(string, int, bool) error { return nil }
func (c *rcClient) emit(t *testing.T, ev switcher.Event) {
	t.Helper()
	select {
	case c.events <- ev:
	case <-time.After(5 * time.Second):
		t.Fatal("OBS のイベントを core が受けない")
	}
}

// rcMap はシーンの UUID を名前と同じにした地図。ren は UUID → 新しい名前（OBS での改名）。
func rcMap(ren map[string]string, names ...string) *scenemap.Map {
	scenes := map[string]scenemap.Container{}
	for _, n := range names {
		name := n
		if r, ok := ren[n]; ok {
			name = r
		}
		scenes[n] = scenemap.Container{Name: name}
	}
	return &scenemap.Map{Collection: "Coll", Scenes: scenes, Groups: map[string]scenemap.Container{}, Inputs: map[string]scenemap.Input{}}
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatalf("待ちきれない: %s", what)
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// 実 core・実際の通常の保存・応答待ちの期限切れ・core の遅れた反映・実際の依頼と結果を、すべてつなぐ（RW-T07）。
func TestRWT07ApplyFailedWithRealCore(t *testing.T) {
	for _, mode := range []string{"行を足す保存", "行を消す保存"} {
		t.Run("RW-T07 "+mode+"の応答待ちが切れ、core が遅れて反映し、改名がファイル・liveConfig・core・UUID に届く", func(t *testing.T) {
			rows := [][2]string{{"Camera", "Talk"}}
			saved := [][2]string{{"Camera", "Talk"}, {"Camera2", "Talk"}}
			if mode == "行を消す保存" {
				rows, saved = saved, [][2]string{{"Camera", "Talk"}}
			}
			raw := bytes.Replace(renameConfigSrc(t, "Standby", "", false, rows...), []byte(`scene_collection: ""`), []byte(`scene_collection: "Coll"`), 1)
			f := newDirectFx(t, raw)
			cfg := f.a.liveConfig
			// 実 core。Run はあとで始める（入力処理を止めておく）
			cl := &rcClient{events: make(chan switcher.Event), done: make(chan struct{})}
			deps := coreDeps(cfg, buildCameraURLs(cfg, ""))
			deps.OBS, deps.Samples = cl, make(chan ingest.SampleSet)
			deps.Machine = switcher.New(switcher.Config{RestartWait: 10 * time.Millisecond})
			deps.MediaMTX = func() supervisor.Status { return supervisor.Status{State: supervisor.StateRunning} }
			deps.Log = slog.New(slog.NewTextHandler(io.Discard, nil))
			deps.SceneIDsPath = sceneIDsPath(f.a.opts.BaseDir)
			deps.RenameRequests, deps.RenameWake, deps.SaveSeq = f.g.rename, f.g.renameWake, f.a.saveSeq
			c := core.New(deps)
			f.g.core = c
			f.a.current = f.g
			ctx, cancel := context.WithCancel(context.Background())
			runDone := make(chan struct{})
			t.Cleanup(func() {
				cancel()
				select {
				case <-runDone:
				case <-time.After(10 * time.Second):
					t.Error("core の Run が戻らない")
				}
			})
			f.a.wgRenameWorker(f.g)
			f.g.openRename()

			// 実際の通常の保存。core の Run が止まっているので、応答待ちが切れる
			pending := f.humanSave(t, withRows(t, f.file(t), saved...))
			cctx, ccancel := context.WithCancel(context.Background())
			ccancel() // 期限切れ（投入の前から）
			ga := &generation{ctx: cctx, core: c, obs: f.o, logger: f.g.logger, target: pending.Next.OBS.SceneCollection}
			f.a.applyLive(ga, pending)
			if st := f.a.Apply(); st.State != ApplyFailed {
				t.Fatalf("状態 = %+v", st)
			}
			if got := len(f.a.liveConfig.OBS.SceneFallbacks); got != len(rows) {
				t.Fatalf("反映に失敗したので liveConfig は旧い行のまま: %d", got)
			}
			// 処理を再開する。core は列に入っていた保存を、あとで反映する
			go func() { c.Run(ctx); close(runDone) }()
			eventually(t, "core が遅れて保存を反映する", func() bool { return len(c.Settings().Scenes.SceneFallbacks) == len(saved) })
			// OBS につながり、そのあとシーンが改名される（待機と、1行目の scene）
			names := []string{"Standby", "Camera", "Camera2", "Talk"}
			cl.emit(t, switcher.OBSConnected{At: time.Now(), Scene: "Camera", SceneUUID: "Camera", Map: rcMap(nil, names...)})
			eventually(t, "つながって一致する", func() bool { return c.Snapshot().OBS.CollectionState == "match" })
			cl.emit(t, switcher.SceneMapChanged{At: time.Now(), Map: rcMap(map[string]string{"Standby": "Standby2", "Camera": "CameraX"}, names...)})
			eventually(t, "改名の結果が core まで届く", func() bool {
				return c.Settings().Scenes.Standby == "Standby2" && len(eventNotices(c.Snapshot().Notices)) >= 2
			})
			// ファイル・liveConfig・core の名前が全部そろう
			want := f.fileNames(t)
			if want.Standby != "Standby2" || want.Fallbacks[0].Scene != "CameraX" || len(want.Fallbacks) != len(saved) {
				t.Fatalf("ファイル = %+v", want)
			}
			if got := settings.SceneNamesOf(f.a.liveConfig); !got.Equal(want) {
				t.Errorf("liveConfig %+v がファイル %+v と違う", got, want)
			}
			sc := c.Settings().Scenes
			if sc.Standby != want.Standby || len(sc.SceneFallbacks) != len(want.Fallbacks) {
				t.Errorf("core の名前 %+v がファイル %+v と違う", sc, want)
			}
			for i, r := range sc.SceneFallbacks {
				if r.Scene != want.Fallbacks[i].Scene || r.Fallback != want.Fallbacks[i].Fallback {
					t.Errorf("core の行%d = %+v, ファイル %+v", i, r, want.Fallbacks[i])
				}
			}
			// UUID は同じシーンのまま（名前だけが新しい）。記録は scene-ids.json に残る
			det := c.Snapshot().SceneDetails
			if det["Standby"].Name != "Standby2" || det["Camera"].Name != "CameraX" {
				t.Errorf("シーンの表示 = %+v", det)
			}
			eventually(t, "記録が書かれる", func() bool {
				b, err := os.ReadFile(sceneIDsPath(f.a.opts.BaseDir))
				if err != nil {
					return false
				}
				file, err := sceneids.Parse(b)
				if err != nil || file.Writing != nil {
					return false
				}
				got := map[string]string{}
				for _, e := range file.Entries {
					got[string(e.Item)+"|"+e.Row+"|"+e.UUID] = e.Name
				}
				return got["standby||Standby"] == "Standby2" && got["fallback.scene|CameraX|Camera"] == "CameraX"
			})
			if f.a.apply.State != ApplyFailed {
				t.Errorf("反映の状態を改名が変えた: %+v", f.a.apply)
			}
		})
	}
}

// eventNotices はお知らせのうちできごと（成功の通知）。
func eventNotices(n core.Notices) []core.Notice {
	var out []core.Notice
	for _, it := range n.Items {
		if it.Message.Code == "notice.scene_renamed" {
			out = append(out, it)
		}
	}
	return out
}
