package app

import (
	"context"
	"testing"

	"github.com/teru358/irl-live-keeper/internal/core"
	"github.com/teru358/irl-live-keeper/internal/switcher"
	"github.com/teru358/irl-live-keeper/internal/web"
)

// SI-5 / CC-SQ18 AppWiring: 対象のシーンコレクションは coreDeps と applyLive で core に届く。

func TestCCSQ18CoreDepsCarriesCollection(t *testing.T) {
	for _, name := range []string{"", "本番", "  Col with spaces  ", "COL"} {
		cfg := testConfig(t)
		cfg.OBS.SceneCollection = name
		d := coreDeps(cfg, buildCameraURLs(cfg, ""))
		if d.SceneCollection != name {
			t.Errorf("Deps.SceneCollection = %q, want %q", d.SceneCollection, name)
		}
		// core の Snapshot に反映済みの対象と状態が出る（SI-7 が現在名を読む元）
		d.Machine = switcher.New(switcher.Config{})
		s := core.New(d).Snapshot()
		wantState := "offline"
		if name == "" {
			wantState = "unset"
		}
		if s.OBS.CollectionSetting != name || s.OBS.CollectionState != wantState || s.OBS.Collection != "" {
			t.Errorf("Snapshot の collection = (%q, %q, %q), want (%q, %q, %q)", s.OBS.CollectionState, s.OBS.Collection, s.OBS.CollectionSetting, wantState, "", name)
		}
	}
}

func TestCCSQ18ApplyLivePassesCollection(t *testing.T) {
	apply := func(t *testing.T, old, next string) core.SettingsChange {
		t.Helper()
		oldCfg, nextCfg := testConfig(t), testConfig(t)
		oldCfg.OBS.SceneCollection, nextCfg.OBS.SceneCollection = old, next
		c := &settingsCore{}
		a := &App{auth: web.NewAuth(nil), apply: Apply{State: ApplyApplying}, opts: Options{BaseDir: t.TempDir()}}
		g := &generation{ctx: context.Background(), core: c, obs: &settingsOBS{}, logger: &settingsLog{}}
		a.applyLive(g, &savedSettings{Old: oldCfg, Next: nextCfg})
		if a.Apply().State != ApplyApplied {
			t.Fatal(a.Apply())
		}
		return c.change
	}
	// 対象だけが変わる保存: Cameras は差分省略のまま、Scenes は同じでもいつも全部届く（SI-16。spec 第5.5節）
	got := apply(t, "A", "B")
	if got.SceneCollection == nil || *got.SceneCollection != "B" {
		t.Fatalf("対象が届かない: %v", got.SceneCollection)
	}
	if got.Scenes == nil {
		t.Errorf("シーン設定が同じでも全部運ぶはずが、送っていない")
	}
	// 空への変更は、nil（変更なし）ではなく空文字を指すポインタ
	got = apply(t, "A", "")
	if got.SceneCollection == nil || *got.SceneCollection != "" {
		t.Fatalf("空への変更が区別できない: %v", got.SceneCollection)
	}
	// 前の設定がなくても届く（Old が nil の保存）
	cfg := testConfig(t)
	cfg.OBS.SceneCollection = "新しい"
	c := &settingsCore{}
	a := &App{auth: web.NewAuth(nil), apply: Apply{State: ApplyApplying}, opts: Options{BaseDir: t.TempDir()}}
	g := &generation{ctx: context.Background(), core: c, obs: &settingsOBS{}, logger: &settingsLog{}}
	a.applyLive(g, &savedSettings{Next: cfg})
	if c.change.SceneCollection == nil || *c.change.SceneCollection != "新しい" || c.change.Scenes == nil {
		t.Fatalf("Old なしの保存: %+v", c.change)
	}
}
