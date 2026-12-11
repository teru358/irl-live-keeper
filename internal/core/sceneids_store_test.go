package core

import (
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/teru358/irl-live-keeper/internal/sceneids"
	"github.com/teru358/irl-live-keeper/internal/settings"
	"github.com/teru358/irl-live-keeper/internal/switcher"
)

// SI-16: 記録ファイル scene-ids.json の寿命（表 BW-T14 RecordLifecycle）。時計は fakeTimers、ディスクは fsProbe。

var idsTarget = sceneids.Target{Host: "obs.test", Port: 4455, Collection: testCollection}

// idsEnv は世代をまたぐ保存の入れ物と、差し替えたディスク・時計。
type idsEnv struct {
	path  string
	fs    *fsProbe
	ft    *fakeTimers // nil なら実時間
	store *SceneIDsStore
}

func newIdsEnv(t *testing.T, fake bool) *idsEnv {
	t.Helper()
	e := &idsEnv{path: filepath.Join(t.TempDir(), "state", "scene-ids.json"), fs: newFSProbe()}
	if fake {
		e.ft = newFakeTimers()
	}
	e.store = newSceneIDsStore(e.fs.noticesFS)
	return e
}

// opt は Deps に記録の保存の設定を入れる。restored は LoadSceneIDs で読んだものを渡す。
func (e *idsEnv) opt(t *testing.T, names ...string) option {
	ld := LoadSceneIDs(e.store, e.path, slog.New(slog.NewTextHandler(io.Discard, nil)))
	return func(_ *switcher.Config, d *Deps) {
		d.SceneIDsTarget, d.SceneIDsPath, d.SceneIDsStore = idsTarget, e.path, e.store
		d.SceneIDsRestored, d.SceneIDsInheritedDirty = ld.File, ld.InheritedDirty
		fs := e.fs.noticesFS
		d.sceneIDsFS = &fs
		if e.ft != nil {
			d.sceneIDsTiming = noticesTiming{retry: 5 * time.Second, finalLimit: 2 * time.Second, timer: e.ft.timer}
		}
	}
}

func readIDs(t *testing.T, path string) sceneids.File {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("scene-ids.json が読めない: %v", err)
	}
	f, err := sceneids.Parse(b)
	if err != nil {
		t.Fatalf("scene-ids.json が壊れている: %v\n%s", err, b)
	}
	return f
}

func entryOf(f sceneids.File, item sceneids.Item) (sceneids.Entry, bool) {
	for _, e := range f.Entries {
		if e.Item == item {
			return e, true
		}
	}
	return sceneids.Entry{}, false
}

func testQuietLog() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func TestBWT14RecordLifecycle(t *testing.T) {
	t.Run("ファイルがない・壊れている・版が違うときは空で始める（壊れたときだけログ1行）", func(t *testing.T) {
		dir := t.TempDir()
		lb := &logBuf{}
		if ld := LoadSceneIDs(newSceneIDsStore(osNoticesFS()), filepath.Join(dir, "none.json"), testLog(lb)); !zeroFile(ld.File) || ld.InheritedDirty || lb.String() != "" {
			t.Errorf("ファイルがない: %+v log=%q", ld, lb.String())
		}
		for name, body := range map[string]string{"壊れ": "{not json", "版違い": `{"version":99,"target":{},"entries":[]}`} {
			p := filepath.Join(dir, name+".json")
			if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
				t.Fatal(err)
			}
			lb := &logBuf{}
			ld := LoadSceneIDs(newSceneIDsStore(osNoticesFS()), p, testLog(lb))
			if !zeroFile(ld.File) || strings.Count(lb.String(), "level=WARN") != 1 {
				t.Errorf("%s: %+v log=%q", name, ld, lb.String())
			}
			if b, _ := os.ReadFile(p); string(b) != body {
				t.Errorf("%s: 読むだけで元のファイルを変えた", name)
			}
		}
	})
	t.Run("起動の決め: 対象が違えば捨て、控えは書けた・書けていない・食い違いで分かれる", func(t *testing.T) {
		names := func(standbyName string) settings.SceneNames { return settings.SceneNames{Standby: standbyName} }
		w := &sceneids.Writing{ID: 1, Before: names("Old"), After: names("New"),
			Changes: []sceneids.Change{{Item: sceneids.ItemStandby, From: "Old", To: "New", UUID: "u1"}}}
		rec := func(target sceneids.Target) sceneids.File {
			return sceneids.File{Target: target, Entries: []sceneids.Entry{{Item: sceneids.ItemStandby, Name: "Old", UUID: "u1"}}, Writing: w}
		}
		cases := []struct {
			name      string
			file      sceneids.File
			standby   string
			wantEntry string // 起動後の待機の記録の名前（空なら記録なし）
		}{
			{"対象が違う", rec(sceneids.Target{Host: "x", Port: 1, Collection: "c"}), "Old", ""},
			{"書けていた", rec(idsTarget), "New", "New"},
			{"書けていない", rec(idsTarget), "Old", "Old"},
			{"食い違い", rec(idsTarget), "Else", ""},
		}
		for _, c := range cases {
			h := newHarness(t, withStandby(c.standby), func(_ *switcher.Config, d *Deps) { d.SceneIDsTarget, d.SceneIDsRestored = idsTarget, c.file })
			h.core.Snapshot()
			e, ok := entryOf(h.core.ids.file, sceneids.ItemStandby)
			if (c.wantEntry == "") == ok || (ok && e.Name != c.wantEntry) {
				t.Errorf("%s: 記録 = %v ok=%v, want %q", c.name, e, ok, c.wantEntry)
			}
			if h.core.ids.file.Writing != nil {
				t.Errorf("%s: 控えが残った", c.name)
			}
		}
	})
	t.Run("初記録と作り直しが保存され、次の世代が同じ UUID を引き続ける。書けた revision の知らせも来る", func(t *testing.T) {
		env := newIdsEnv(t, false)
		h := newHarness(t, env.opt(t))
		h.start()
		h.settle()
		h.connectIn(testCollection)
		env.fs.waitRename(t)
		h.waitSeen("書けた revision の知らせ", func(v any) bool { s, ok := v.(sceneIDsSaved); return ok && s.Rev >= 1 })
		f := readIDs(t, env.path)
		if e, ok := entryOf(f, sceneids.ItemStandby); !ok || e.UUID != standby || f.Target != idsTarget {
			t.Fatalf("初記録: %+v", f)
		}
		h.cancel()
		<-h.runDone
		// 次の世代（再起動して反映）。待機のシーンが作り直されて UUID が替わっている
		h2 := newHarness(t, env.opt(t))
		h2.start()
		h2.settle()
		m := mapIn(testCollection)
		c := m.Scenes[standby]
		delete(m.Scenes, standby)
		m.Scenes["standby-new"] = c
		h2.connectWith(m)
		env.fs.waitRename(t)
		f = readIDs(t, env.path)
		if e, _ := entryOf(f, sceneids.ItemStandby); e.UUID != "standby-new" {
			t.Errorf("作り直しの保存: %+v", f)
		}
		// 作り直しのつなぎ直しは、できごととして1回だけ出る（次の地図の読み直しでは増えない）
		rebuilt := func() int {
			n := 0
			for _, it := range h2.core.Snapshot().Notices.Items {
				if it.Message.Code == "notice.scene_rebuilt" {
					n++
				}
			}
			return n
		}
		h2.waitSnap("作り直しのできごと", func(s Snapshot) bool { return rebuilt() == 1 })
		h2.sendMap(m)
		h2.settle()
		if n := rebuilt(); n != 1 {
			t.Errorf("作り直しのできごとが繰り返された: %d件", n)
		}
		h2.cancel()
		<-h2.runDone
		// 作り直されたシーンがまた作り直されても、記録の UUID が次の世代に残る
		h3 := newHarness(t, env.opt(t))
		if e, _ := entryOf(h3.core.ids.file, sceneids.ItemStandby); e.UUID != "standby-new" {
			t.Errorf("次の世代が記録を引き継がない: %+v", h3.core.ids.file)
		}
	})
	t.Run("遅い保存・失敗・再試行の間も中核ループは進む", func(t *testing.T) {
		env := newIdsEnv(t, true)
		gate, entered := make(chan struct{}), make(chan struct{}, 1)
		env.fs.beforeRename = func(from, to string) {
			select {
			case entered <- struct{}{}:
			default:
			}
			<-gate
		}
		h := newHarness(t, env.opt(t))
		h.start()
		h.settle()
		h.connectIn(testCollection)
		<-entered
		for range 3 { // 書き込みが固まっている間も、入力を処理し続ける
			h.settle()
			h.core.Snapshot()
		}
		env.fs.beforeRename = nil
		close(gate)
		env.fs.waitRename(t)
		// 失敗: 再試行の待ち（5秒）の間も進み、回復すると書ける
		env.fs.failWrite.Store(true)
		sc := h.core.Settings().Scenes
		sc.Standby = camera // 記録が変わる保存
		h.save(SettingsChange{Scenes: &sc})
		retry := env.ft.nextOf(t, 5*time.Second, nil)
		h.settle()
		if !env.store.failing.Load() {
			t.Errorf("失敗の印が立たない")
		}
		env.fs.failWrite.Store(false)
		retry.fire()
		env.fs.waitRename(t)
		if e, _ := entryOf(readIDs(t, env.path), sceneids.ItemStandby); e.Name != camera {
			t.Errorf("再試行で最新の全量が書かれない: %+v", e)
		}
	})
	t.Run("古い revision は新しい保存を上書きしない", func(t *testing.T) {
		env := newIdsEnv(t, false)
		g := env.store.register(sceneids.File{Target: idsTarget}, 0, false)
		f2 := sceneids.File{Target: idsTarget, Entries: []sceneids.Entry{{Item: sceneids.ItemStandby, Name: "B", UUID: "u2"}}}
		f1 := sceneids.File{Target: idsTarget, Entries: []sceneids.Entry{{Item: sceneids.ItemStandby, Name: "A", UUID: "u1"}}}
		if err := env.store.commit(env.path, genRev{gen: g.gen, rev: 2}, f2); err != nil {
			t.Fatal(err)
		}
		if err := env.store.commit(env.path, genRev{gen: g.gen, rev: 1}, f1); err == nil {
			t.Errorf("古い revision が通った")
		}
		if e, _ := entryOf(readIDs(t, env.path), sceneids.ItemStandby); e.Name != "B" {
			t.Errorf("古い revision が上書きした: %+v", e)
		}
		if matches, _ := filepath.Glob(filepath.Join(filepath.Dir(env.path), ".scene-ids-*")); len(matches) != 0 {
			t.Errorf("一時ファイルが残った: %v", matches)
		}
	})
	t.Run("止めるとき、保存できていない最後の revision を書いてから戻る", func(t *testing.T) {
		env := newIdsEnv(t, true)
		env.fs.failWrite.Store(true)
		h := newHarness(t, env.opt(t))
		h.start()
		h.settle()
		h.connectIn(testCollection)
		env.ft.nextOf(t, 5*time.Second, nil) // 失敗の再試行の待ち（鳴らさない）
		env.fs.failWrite.Store(false)
		h.core.Stopping(context.Background())
		if e, ok := entryOf(readIDs(t, env.path), sceneids.ItemStandby); !ok || e.UUID != standby {
			t.Errorf("止めるときの最後の保存: %+v", e)
		}
	})
	t.Run("停止の待ちが終わらず ctx.Done へ進む道でも、最後の revision がファイルにある", func(t *testing.T) {
		env := newIdsEnv(t, false)
		h, _ := hideHarness(t, env.opt(t), withStopTimeout(100*time.Millisecond))
		gate, entered := make(chan struct{}), make(chan struct{}, 1)
		env.fs.beforeRename = func(from, to string) {
			select {
			case entered <- struct{}{}:
			default:
			}
			<-gate
		}
		h.obs.onItem = func(scene string, id int, en bool) error {
			if en {
				h.obs.gate(nil) // 戻す要求（RestoreAll）に応えない
				return nil
			}
			h.obs.emit(switcher.ItemEnabledChanged{At: h.clk.Now(), SceneUUID: scene, ItemID: id, Enabled: en})
			return nil
		}
		h.start()
		h.mainOKSubDown()
		h.connectMap(true, camera, hideMap())
		h.waitCall("item:Camera:2:false")
		<-entered                             // 記録の保存は固まっている
		h.core.Stopping(context.Background()) // RestoreAll が終わらないので、StopTimeout で戻る
		env.fs.beforeRename = nil
		h.cancel()                                  // 待ちを諦めて Run が終わる道。ここでも最後の保存を待つ
		go func() { <-h.ctx.Done(); close(gate) }() // ctx の取り消しのあとに、固まっていた保存を解く（待ちの順を決める）
		<-h.runDone
		if e, ok := entryOf(readIDs(t, env.path), sceneids.ItemStandby); !ok || e.UUID != standby {
			t.Errorf("Run の終わりで最後の revision を待たなかった: %+v", e)
		}
	})
	t.Run("失敗や固まる I/O は合計2秒で戻り、Error は1行、未保存の全量は次の世代へ渡る", func(t *testing.T) {
		for _, mode := range []string{"失敗", "固まる"} {
			t.Run(mode, func(t *testing.T) {
				env := newIdsEnv(t, true)
				release, entered := make(chan struct{}), make(chan struct{}, 1)
				t.Cleanup(func() {
					close(release)
					if mode == "固まる" {
						env.fs.waitRename(t) // 固まっていた書き込みが終わるのを待ってから、一時フォルダを消す
					}
				})
				if mode == "失敗" {
					env.fs.failWrite.Store(true)
				} else {
					env.fs.beforeRename = func(string, string) {
						select {
						case entered <- struct{}{}:
						default:
						}
						<-release
					}
				}
				lb := &logBuf{}
				h := newHarness(t, env.opt(t), withLogWriter(lb), withStopTimeout(time.Minute))
				h.start()
				h.settle()
				h.connectIn(testCollection)
				if mode == "失敗" {
					env.ft.nextOf(t, 5*time.Second, nil)
				} else {
					<-entered
				}
				stopped := make(chan struct{})
				go func() { h.core.Stopping(context.Background()); close(stopped) }()
				limit := env.ft.nextOf(t, 2*time.Second, nil) // 合計の上限は、停止の開始で数え始める
				select {
				case <-stopped:
					t.Fatalf("上限の前に戻った")
				default:
				}
				limit.fire()
				select {
				case <-stopped:
				case <-time.After(wait):
					t.Fatalf("上限で戻らない")
				}
				h.cancel() // Run の終わりでも待つが、同じ上限なので、さらに待たず Error も増えない
				<-h.runDone
				n := 0
				for _, line := range strings.Split(lb.String(), "\n") {
					if strings.Contains(line, "level=ERROR") && strings.Contains(line, "scene-ids.json") {
						n++
					}
				}
				if n != 1 {
					t.Errorf("Error ログ = %d行, want 1:\n%s", n, lb.String())
				}
				ld := LoadSceneIDs(env.store, env.path, testQuietLog())
				if e, ok := entryOf(ld.File, sceneids.ItemStandby); !ld.InheritedDirty || !ok || e.UUID != standby {
					t.Errorf("未保存の全量が次の世代へ渡らない: %+v", ld)
				}
			})
		}
	})
}

// 旧世代の遅い保存が、再起動して反映した次の世代を巻き戻さない。
func TestBWT14RestartKeepsRecords(t *testing.T) {
	env := newIdsEnv(t, false)
	gate, entered := make(chan struct{}), make(chan struct{}, 1)
	var once sync.Once
	env.fs.beforeRename = func(from, to string) {
		if strings.Contains(from, "-g1-") {
			once.Do(func() { close(entered) })
			<-gate // 旧世代の置き換えが固まる
		}
	}
	h := newHarness(t, env.opt(t))
	h.start()
	h.settle()
	h.connectIn(testCollection)
	<-entered
	// 再起動して反映: 旧世代の未保存の全量を、入れ物から次の世代が引き継ぐ
	h2 := newHarness(t, env.opt(t))
	if e, ok := entryOf(h2.core.ids.file, sceneids.ItemStandby); !ok || e.UUID != standby || !h2.core.ids.inherited {
		t.Fatalf("次の世代が未保存の全量を引き継がない: %+v inherited=%v", h2.core.ids.file, h2.core.ids.inherited)
	}
	h2.start()
	h2.settle()
	sc := h2.core.Settings().Scenes
	sc.Standby = camera
	h2.connectIn(testCollection)
	h2.save(SettingsChange{Scenes: &sc})
	h2.settle()
	close(gate) // 旧世代が戻る（置き換えは直列なので、旧が先に終わり、新が最後に置き換わる）
	eventually(t, "新世代の保存が最後に置き換わる", func() bool {
		b, err := os.ReadFile(env.path)
		if err != nil {
			return false
		}
		f, err := sceneids.Parse(b)
		e, _ := entryOf(f, sceneids.ItemStandby)
		return err == nil && e.Name == camera
	})
	h.cancel()
	<-h.runDone
	h2.cancel()
	<-h2.runDone
	if e, _ := entryOf(readIDs(t, env.path), sceneids.ItemStandby); e.Name != camera {
		t.Errorf("遅い旧世代の保存が新世代を巻き戻した: %+v", e)
	}
}
