package settings

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/teru358/irl-live-keeper/internal/config"
)

// sceneIDsSetup は、控えから戻せる設定（config.yaml と state/config.yaml.bak）を作る。
func sceneIDsSetup(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	old, err := config.Generate(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = putBackup(t, path, mustConfig(t, old)); err != nil {
		t.Fatal(err)
	}
	next := *old
	next.Admin.Port++
	if err = os.WriteFile(path, mustConfig(t, &next), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestSceneIDsPath(t *testing.T) {
	got := SceneIDsPath(filepath.Join("base", "config.yaml"))
	if want := filepath.Join("base", "state", "scene-ids.json"); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	// 控えと同じフォルダ
	p := filepath.Join("x", "config.yaml")
	if filepath.Dir(SceneIDsPath(p)) != filepath.Dir(BackupPath(p)) {
		t.Fatal("控えと違うフォルダ")
	}
}

func TestRestoreBackup_シーンの記録を捨てる(t *testing.T) {
	path := sceneIDsSetup(t)
	ids := SceneIDsPath(path)
	if err := os.WriteFile(ids, []byte(`{"version":1}`), 0o600); err != nil {
		t.Fatal(err)
	}
	_, _, warn, err := RestoreBackup(path)
	if err != nil || warn != nil {
		t.Fatalf("err=%v warn=%v", err, warn)
	}
	if _, err = os.Stat(ids); !os.IsNotExist(err) {
		t.Fatalf("scene-ids.json が残った: %v", err)
	}
}

func TestRestoreBackup_記録がなくても成功(t *testing.T) {
	path := sceneIDsSetup(t)
	if _, err := os.Stat(SceneIDsPath(path)); !os.IsNotExist(err) {
		t.Fatal("前提: 記録がない")
	}
	_, _, warn, err := RestoreBackup(path)
	if err != nil || warn != nil {
		t.Fatalf("err=%v warn=%v", err, warn)
	}
}

// 消せなくても、戻すこと自体は成功で、知らせが出る。
// 消せない形は、空でないフォルダが scene-ids.json の名前であること（権限に頼らない）。
func TestRestoreBackup_記録を消せなくても戻せて知らせが出る(t *testing.T) {
	path := sceneIDsSetup(t)
	ids := SceneIDsPath(path)
	if err := os.MkdirAll(filepath.Join(ids, "keep"), 0o755); err != nil {
		t.Fatal(err)
	}
	next, _, warn, err := RestoreBackup(path)
	if err != nil {
		t.Fatalf("戻せなかった: %v", err)
	}
	if next == nil || warn == nil {
		t.Fatalf("next=%v warn=%v", next, warn)
	}
	if _, err = config.Load(path); err != nil {
		t.Fatalf("戻した設定が読めない: %v", err)
	}
}

// 戻せなかったときは、記録を捨てない。
func TestRestoreBackup_戻せなければ記録を残す(t *testing.T) {
	path := sceneIDsSetup(t)
	ids := SceneIDsPath(path)
	if err := os.WriteFile(ids, []byte(`{"version":1}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(BackupPath(path)); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := RestoreBackup(path); err == nil {
		t.Fatal("控えがないのに成功した")
	}
	if _, err := os.Stat(ids); err != nil {
		t.Fatalf("記録が消えた: %v", err)
	}
}
