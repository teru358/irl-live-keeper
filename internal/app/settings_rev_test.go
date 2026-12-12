package app

import (
	"encoding/json"
	"errors"
	"os"
	"regexp"
	"testing"

	"github.com/teru358/irl-live-keeper/internal/config"
	"github.com/teru358/irl-live-keeper/internal/core"
	"github.com/teru358/irl-live-keeper/internal/settings"
	"github.com/teru358/irl-live-keeper/internal/web"
)

// SI-19: 設定の版 settings_rev {boot, n} は /api/status（DisplayStatus）と GET /api/settings（SettingsTransaction の SettingsStore）で
// 同じ値で、通常の保存と改名が書けたときだけ n が進む。boot は App ごとに違う。

// revOfStatus は DisplayStatus の settings_rev を JSON を通した形で返す（画面が受ける形）。
func revOfStatus(t *testing.T, b *pageBackend) web.SettingsRev {
	t.Helper()
	v, ok := b.DisplayStatus()["settings_rev"]
	if !ok {
		t.Fatal("DisplayStatus に settings_rev がない")
	}
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var out web.SettingsRev
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// revOfGet は GET /api/settings が使う SettingsStore の Rev。
func revOfGet(t *testing.T, b *pageBackend) web.SettingsRev {
	t.Helper()
	var got *web.SettingsRev
	if err := b.SettingsTransaction(func(s *web.SettingsStore) { got = s.Rev }); err != nil {
		t.Fatal(err)
	}
	if got == nil {
		t.Fatal("SettingsStore に Rev がない")
	}
	return *got
}

func TestSettingsRevBootDiffersPerApp(t *testing.T) {
	re := regexp.MustCompile(`^[0-9a-f]{8,32}$`)
	seen := map[string]bool{}
	for i := 0; i < 20; i++ {
		a := newApp(Options{}, appDeps{initJob: func() error { return nil }})
		b := &pageBackend{app: a, id: 1, senderConfig: &config.Config{}}
		boot := revOfStatus(t, b).Boot
		if !re.MatchString(boot) {
			t.Fatalf("boot の形 = %q", boot)
		}
		if seen[boot] {
			t.Fatalf("boot が App ごとに違わない: %q", boot)
		}
		seen[boot] = true
		if got := revOfStatus(t, b); got.N != 0 {
			t.Fatalf("n の初期値 = %d", got.N)
		}
	}
}

func TestSettingsRevStatusAndGetAreTheSame(t *testing.T) {
	f := newDirectFx(t, renameConfigSrc(t, "Standby", "", false))
	f.a.boot = "bootaaaa"
	b := &pageBackend{app: f.a, id: 1}
	s, g := revOfStatus(t, b), revOfGet(t, b)
	if s != g || s.Boot != "bootaaaa" || s.N != 4 {
		t.Fatalf("状態 %+v と GET %+v が同じでない / 初期 (bootaaaa, 4)", s, g)
	}
	// 設定の中身・パスワード・時刻から作った値でない（秘密の値が JSON に出ない）
	raw, _ := json.Marshal(b.DisplayStatus()["settings_rev"])
	if string(raw) != `{"boot":"bootaaaa","n":4}` {
		t.Fatalf("settings_rev の JSON = %s", raw)
	}
}

func TestSettingsRevAdvancesOnlyOnWrites(t *testing.T) {
	t.Run("通常の保存が書けたときだけ進む。失敗では進まない", func(t *testing.T) {
		f := newDirectFx(t, renameConfigSrc(t, "Standby", "", false))
		b := &pageBackend{app: f.a, id: 1}
		before := revOfStatus(t, b)
		if err := b.SettingsTransaction(func(s *web.SettingsStore) {
			out, err := settings.Rewrite(s.Raw, []settings.Change{{Path: "log.keep_days", Value: 3}})
			if err != nil {
				t.Fatal(err)
			}
			if err = s.Write(out); err != nil {
				t.Fatal(err)
			}
		}); err != nil {
			t.Fatal(err)
		}
		after := revOfStatus(t, b)
		if after.N != before.N+1 || after.Boot != before.Boot || revOfGet(t, b) != after {
			t.Fatalf("保存で %+v -> %+v（GET %+v）", before, after, revOfGet(t, b))
		}
		// 書けなかった保存（置き先を壊す）
		if err := os.Chmod(f.path[:len(f.path)-len(configName)-1], 0o500); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(f.path[:len(f.path)-len(configName)-1], 0o700) })
		if os.Geteuid() != 0 {
			var werr error
			_ = b.SettingsTransaction(func(s *web.SettingsStore) { werr = s.Write(append(s.Raw, '\n')) })
			if werr == nil {
				t.Fatal("書けないはずが書けた")
			}
			if got := revOfStatus(t, b); got != after {
				t.Fatalf("失敗で n が動いた: %+v -> %+v", after, got)
			}
		}
		// 書かない（控え・UUID の記録・読むだけ）では進まない
		_ = b.SettingsTransaction(func(s *web.SettingsStore) { _ = errors.New("読むだけ") })
		if got := revOfGet(t, b); got != after {
			t.Fatalf("読むだけで n が動いた: %+v -> %+v", after, got)
		}
	})
	t.Run("改名が書けたときだけ進む。失敗・前提の変化・あとで では進まない", func(t *testing.T) {
		f := newDirectFx(t, renameConfigSrc(t, "Standby", "Opening", false))
		b := &pageBackend{app: f.a, id: 1}
		start := revOfStatus(t, b)
		// あとで（反映中）
		f.a.apply = Apply{State: ApplyApplying, Kind: "live"}
		f.a.handleRename(f.g, f.req(1, "Standby2"))
		if r := f.one(t); r.Outcome != core.RenameLater {
			t.Fatalf("結果 = %+v", r)
		}
		if got := revOfStatus(t, b); got != start {
			t.Fatalf("Later で n が動いた: %+v", got)
		}
		f.a.apply = Apply{State: ApplyApplied}
		// 前提の変化（人の保存の番号が違う）
		req := f.req(2, "Standby2")
		req.SaveSeq++
		f.a.handleRename(f.g, req)
		if r := f.one(t); r.Outcome != core.RenamePreconditionsChanged {
			t.Fatalf("結果 = %+v", r)
		}
		if got := revOfStatus(t, b); got != start {
			t.Fatalf("PreconditionsChanged で n が動いた: %+v", got)
		}
		// 失敗（ファイルが壊れている）
		good := f.file(t)
		if err := os.WriteFile(f.path, []byte("not: [valid"), 0o600); err != nil {
			t.Fatal(err)
		}
		f.a.handleRename(f.g, f.req(3, "Standby2"))
		if r := f.one(t); r.Outcome != core.RenameFailed {
			t.Fatalf("結果 = %+v", r)
		}
		if got := revOfStatus(t, b); got != start {
			t.Fatalf("Failed で n が動いた: %+v", got)
		}
		if err := os.WriteFile(f.path, good, 0o600); err != nil {
			t.Fatal(err)
		}
		// 書けた
		f.a.handleRename(f.g, f.req(4, "Standby2"))
		if r := f.one(t); r.Outcome != core.RenameWritten {
			t.Fatalf("結果 = %+v", r)
		}
		got := revOfStatus(t, b)
		if got.N != start.N+1 || got.Boot != start.Boot || revOfGet(t, b) != got {
			t.Fatalf("改名で %+v -> %+v（GET %+v）", start, got, revOfGet(t, b))
		}
	})
}
