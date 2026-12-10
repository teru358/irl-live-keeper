package app

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/teru358/irl-live-keeper/internal/config"
	"github.com/teru358/irl-live-keeper/internal/core"
	"github.com/teru358/irl-live-keeper/internal/obs"
	"github.com/teru358/irl-live-keeper/internal/switcher"
	"github.com/teru358/irl-live-keeper/internal/web"
)

// SI-7: SettingsTransaction は core の Snapshot の今の状態・名前・known を SettingsStore に載せる
// （SI-5 の表 §4）。known は「接続中で、古い OBS でなく、名前が空でない」。unset でも名前があれば known。

type snapBackend struct{ snap core.Snapshot }

func (b *snapBackend) Snapshot() core.Snapshot { return b.snap }
func (b *snapBackend) Command(context.Context, switcher.CommandKind) error {
	return nil
}

func TestSettingsTransactionCarriesOBSCollection(t *testing.T) {
	for _, tc := range []struct {
		name      string
		connected bool
		state     string
		current   string
		wantName  string
		wantKnown bool
	}{
		{"一致", true, "match", "本番", "本番", true},
		{"接続中 unset でも名前があれば known", true, "unset", "本番", "本番", true},
		{"不一致", true, "mismatch", "外配信", "外配信", true},
		{"未接続", false, "offline", "", "", false},
		{"未接続の unset", false, "unset", "", "", false},
		{"古い OBS", true, "legacy", "", "", false},
		{"接続中だが名前が分からない", true, "mismatch", "", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			cfg, err := config.Generate(filepath.Join(dir, configName))
			if err != nil {
				t.Fatal(err)
			}
			var snap core.Snapshot
			snap.OBS.Connected = tc.connected
			snap.OBS.CollectionState, snap.OBS.Collection = tc.state, tc.current
			b := &pageBackend{Backend: &snapBackend{snap}, app: &App{opts: Options{BaseDir: dir}}, senderConfig: cfg}
			var got web.SettingsStore
			if err := b.SettingsTransaction(func(s *web.SettingsStore) { got = *s }); err != nil {
				t.Fatal(err)
			}
			if got.OBSCollectionState != tc.state || got.OBSCollection != tc.wantName || got.OBSCollectionKnown != tc.wantKnown {
				t.Fatalf("(%q, %q, %v), want (%q, %q, %v)", got.OBSCollectionState, got.OBSCollection, got.OBSCollectionKnown, tc.state, tc.wantName, tc.wantKnown)
			}
		})
	}
}

// 世代がまだない（Backend がない）ときは、状態は空、known は false。
func TestSettingsTransactionWithoutCoreHasUnknownCollection(t *testing.T) {
	dir := t.TempDir()
	cfg, err := config.Generate(filepath.Join(dir, configName))
	if err != nil {
		t.Fatal(err)
	}
	b := &pageBackend{app: &App{opts: Options{BaseDir: dir}}, senderConfig: cfg}
	var got web.SettingsStore
	if err := b.SettingsTransaction(func(s *web.SettingsStore) { got = *s }); err != nil {
		t.Fatal(err)
	}
	if got.OBSCollectionState != "" || got.OBSCollection != "" || got.OBSCollectionKnown {
		t.Fatalf("%+v", got)
	}
	if _, err := os.Stat(filepath.Join(dir, configName)); err != nil {
		t.Fatal(err)
	}
}

// 管理ページの「コレクションの一覧」と「OBS を戻す」は、core を通って OBS の層に届く。
type collectionBackendCore struct {
	snapBackend
	list     obs.CollectionList
	switched []string
}

func (b *collectionBackendCore) CollectionList() (obs.CollectionList, error) { return b.list, nil }
func (b *collectionBackendCore) SwitchCollection(name string) (obs.CollectionSwitchResult, error) {
	b.switched = append(b.switched, name)
	return obs.CollectionSwitchAccepted, nil
}

func TestPageBackendPassesCollectionAPIs(t *testing.T) {
	inner := &collectionBackendCore{list: obs.CollectionList{Current: "A", Names: []string{"A", "B"}}}
	b := &pageBackend{Backend: inner}
	list, err := b.CollectionList()
	if err != nil || list.Current != "A" || len(list.Names) != 2 {
		t.Fatalf("%+v %v", list, err)
	}
	if res, err := b.SwitchCollection("B"); res != obs.CollectionSwitchAccepted || err != nil || len(inner.switched) != 1 || inner.switched[0] != "B" {
		t.Fatalf("%v %v %v", res, err, inner.switched)
	}
	// core でない Backend（一覧を持たない）は「補助の接続がない」。
	plain := &pageBackend{Backend: &snapBackend{}}
	if _, err := plain.CollectionList(); err == nil {
		t.Fatal("一覧を持たない Backend が成功した")
	}
	if res, err := plain.SwitchCollection("B"); res != obs.CollectionSwitchNotSent || err == nil {
		t.Fatalf("%v %v", res, err)
	}
}
