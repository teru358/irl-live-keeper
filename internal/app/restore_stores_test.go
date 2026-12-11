package app

import (
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/teru358/irl-live-keeper/internal/config"
	"github.com/teru358/irl-live-keeper/internal/core"
	"github.com/teru358/irl-live-keeper/internal/i18n"
	"github.com/teru358/irl-live-keeper/internal/sceneids"
	"github.com/teru358/irl-live-keeper/internal/settings"
	"github.com/teru358/irl-live-keeper/internal/supervisor"
	"github.com/teru358/irl-live-keeper/internal/switcher"
)

// idleOBS は何も流さない OBS。core を実際に動かして、入れ物に未保存の全量を作るための最小の偽物。
type idleOBS struct{ ev chan switcher.Event }

func (o idleOBS) Events() <-chan switcher.Event                        { return o.ev }
func (idleOBS) StartStream() error                                     { return nil }
func (idleOBS) StopStream() error                                      { return nil }
func (idleOBS) SetSceneUUID(string) error                              { return nil }
func (idleOBS) SceneTransitionOverrideUUID(string) (*int, bool, error) { return nil, false, nil }
func (idleOBS) RestartMediaInputs([]string) error                      { return nil }
func (idleOBS) SetSceneItemEnabled(string, int, bool) error            { return nil }

const oldUUID = "OLD-UUID-before-restore"

// dirtyStores は、書けない場所を指す core を1世代ぶん実際に動かし、2つの入れ物に未保存の全量（旧い UUID の記録と、
// お知らせ1件）を残す。戻り値は、次の世代の core を同じ入れ物で作るための Deps。
func dirtyStores(t *testing.T, scenes *core.SceneIDsStore, notices *core.NoticesStore) core.Deps {
	t.Helper()
	cfg := testConfig(t)
	base := t.TempDir()
	blocker := filepath.Join(base, "file")
	if err := os.WriteFile(blocker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	// 親がファイルなので、一時ファイルが作れない（保存はいつも失敗して、未保存のまま残る）
	idsPath, noticesPath := filepath.Join(blocker, "x", "scene-ids.json"), filepath.Join(blocker, "x", "notices.json")
	deps := coreDeps(cfg, buildCameraURLs(cfg, ""))
	deps.Machine, deps.Log = switcher.New(switcher.Config{}), quietLog()
	deps.OBS = idleOBS{ev: make(chan switcher.Event)}
	deps.MediaMTX = func() supervisor.Status {
		return supervisor.Status{State: supervisor.StateRunning, LastError: "boom", LastMessage: i18n.Text("boom")}
	}
	deps.NoticesPath, deps.NoticesStore = noticesPath, notices
	deps.SceneIDsPath, deps.SceneIDsStore = idsPath, scenes
	deps.SceneIDsRestored = sceneids.File{Target: deps.SceneIDsTarget, Entries: []sceneids.Entry{{Item: sceneids.ItemStandby, Name: cfg.OBS.StandbyScene, UUID: oldUUID}}}
	deps.SceneIDsInheritedDirty = true
	c := core.New(deps)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	// 前提の待ちが失敗しても core と保存の処理を残さない（取消しと、上限つきの終了待ち）
	var stopOnce sync.Once
	stop := func() {
		stopOnce.Do(func() {
			cancel()
			select {
			case <-done:
			case <-time.After(10 * time.Second):
				t.Error("core の Run が終わらない")
			}
		})
	}
	t.Cleanup(stop)
	go func() { defer close(done); c.Run(ctx) }()
	deadline := time.Now().Add(10 * time.Second)
	for len(c.Snapshot().Notices.Items) == 0 || scenes.Generation() == 0 {
		if time.Now().After(deadline) {
			t.Fatalf("前提: 入れ物に未保存の全量ができない: %+v", c.Snapshot().Notices)
		}
		time.Sleep(time.Millisecond)
	}
	stop()
	return deps
}

func quietLog() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

// 控えから戻すと、記録の入れ物の未保存の旧い UUID は捨て、お知らせの内容は残す。
func TestRestoreBackupDropsUnsavedSceneIDsKeepsNotices(t *testing.T) {
	scenes, notices := core.NewSceneIDsStore(), core.NewNoticesStore()
	deps := dirtyStores(t, scenes, notices)
	if ld := core.LoadSceneIDs(scenes, deps.SceneIDsPath, quietLog()); !ld.InheritedDirty || len(ld.File.Entries) != 1 || ld.File.Entries[0].UUID != oldUUID {
		t.Fatalf("前提: 未保存の旧い記録がない: %+v", ld)
	}
	before := core.New(deps).Snapshot().Notices
	if len(before.Items) == 0 {
		t.Fatalf("前提: お知らせの未保存の内容がない")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, configName)
	old, err := config.Generate(path)
	if err != nil {
		t.Fatal(err)
	}
	oldRaw, _ := os.ReadFile(path)
	next := *old
	next.Log.KeepDays++
	nextRaw, err := settings.Rewrite(oldRaw, []settings.Change{{Path: "log.keep_days", Value: next.Log.KeepDays}})
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, nextRaw, 0o600); err != nil {
		t.Fatal(err)
	}
	if err = putBackup(t, path, oldRaw); err != nil {
		t.Fatal(err)
	}
	a := &App{opts: Options{BaseDir: dir}, apply: Apply{State: ApplyFailed, Kind: ApplyRestart}, restarts: make(chan struct{}, 1), sceneIDsStore: scenes, noticesStore: notices}
	if err = a.RestoreBackup(); err != nil {
		t.Fatal(err)
	}
	// 次の世代は旧い UUID を引き継がない
	if ld := core.LoadSceneIDs(scenes, deps.SceneIDsPath, quietLog()); ld.InheritedDirty || len(ld.File.Entries) != 0 {
		t.Errorf("控えから戻したあとも旧い UUID を引き継ぐ: %+v", ld)
	}
	// お知らせは同じ入れ物のまま、内容が残る
	if a.noticesStore != notices {
		t.Error("お知らせの入れ物は捨てない")
	}
	if got := core.New(deps).Snapshot().Notices; len(got.Items) != len(before.Items) || got.Latest != before.Latest {
		t.Errorf("お知らせの内容が変わった: before=%+v after=%+v", before, got)
	}
}

// 控えから戻すのに失敗しても、記録の入れ物は捨て済み（要求を契機にした、安全側の破棄）。
func TestRestoreBackupFailureStillDiscardsSceneIDs(t *testing.T) {
	scenes, notices := core.NewSceneIDsStore(), core.NewNoticesStore()
	deps := dirtyStores(t, scenes, notices)
	gen := scenes.Generation()
	a := &App{opts: Options{BaseDir: t.TempDir()}, apply: Apply{State: ApplyFailed, Kind: ApplyRestart}, restarts: make(chan struct{}, 1), sceneIDsStore: scenes, noticesStore: notices}
	if err := a.RestoreBackup(); err == nil { // 控えがない
		t.Fatal("前提: 控えがないのに戻せた")
	}
	if scenes.Generation() == gen {
		t.Error("戻すのに失敗したとき、記録の入れ物を捨てていない")
	}
	if ld := core.LoadSceneIDs(scenes, deps.SceneIDsPath, quietLog()); ld.InheritedDirty || len(ld.File.Entries) != 0 {
		t.Errorf("戻すのに失敗したあとも旧い UUID を引き継ぐ: %+v", ld)
	}
	if len(core.New(deps).Snapshot().Notices.Items) == 0 {
		t.Error("お知らせの内容を捨てた")
	}
}
