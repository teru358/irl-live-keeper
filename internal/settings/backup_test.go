package settings

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/teru358/irl-live-keeper/internal/config"
)

// putBackup は試験用に、state/ を作って控えを置く。
func putBackup(t *testing.T, configPath string, data []byte) error {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(BackupPath(configPath)), 0o755); err != nil {
		return err
	}
	return os.WriteFile(BackupPath(configPath), data, 0o600)
}

func TestBackupPathIsUnderStateFolder(t *testing.T) {
	dir := t.TempDir()
	if got, want := BackupPath(filepath.Join(dir, "config.yaml")), filepath.Join(dir, "state", "config.yaml.bak"); got != want {
		t.Fatalf("BackupPath = %q, want %q", got, want)
	}
}

func TestWriteBackupCreatesStateFolderNotNextToConfig(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	cfg, err := config.Generate(path)
	if err != nil {
		t.Fatal(err)
	}
	raw := mustConfig(t, cfg)
	if err = WriteBackup(path, raw); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(dir, "state", "config.yaml.bak"))
	if err != nil || string(got) != string(raw) {
		t.Fatalf("state/config.yaml.bak not written: %v", err)
	}
	if _, err = os.Stat(path + ".bak"); !os.IsNotExist(err) {
		t.Fatalf("config.yaml.bak must not be created next to config.yaml: %v", err)
	}
}

func TestMigrateBackupMovesOldBackup(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(path+".bak", []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	moved, kept, err := MigrateBackup(path)
	if err != nil || !moved || kept {
		t.Fatalf("moved=%v kept=%v err=%v", moved, kept, err)
	}
	if got, _ := os.ReadFile(BackupPath(path)); string(got) != "old" {
		t.Fatalf("state backup = %q", got)
	}
	if _, err = os.Stat(path + ".bak"); !os.IsNotExist(err) {
		t.Fatal("old backup was not moved")
	}
	// Nothing to do the second time.
	if moved, kept, err = MigrateBackup(path); err != nil || moved || kept {
		t.Fatalf("second run: moved=%v kept=%v err=%v", moved, kept, err)
	}
}

func TestMigrateBackupKeepsOldBackupWhenStateHasOne(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(path+".bak", []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := putBackup(t, path, []byte("new")); err != nil {
		t.Fatal(err)
	}
	moved, kept, err := MigrateBackup(path)
	if err != nil || moved || !kept {
		t.Fatalf("moved=%v kept=%v err=%v", moved, kept, err)
	}
	if got, _ := os.ReadFile(BackupPath(path)); string(got) != "new" {
		t.Fatalf("state backup was replaced: %q", got)
	}
	if got, _ := os.ReadFile(path + ".bak"); string(got) != "old" {
		t.Fatalf("old backup was touched: %q", got)
	}
}

func TestRestoreBackupReadsStateBackupAndMigratesOldOne(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	cfg, err := config.Generate(path)
	if err != nil {
		t.Fatal(err)
	}
	bak := mustConfig(t, cfg)
	if err = os.WriteFile(path+".bak", bak, 0o600); err != nil { // 前の版の置き場
		t.Fatal(err)
	}
	if err = os.WriteFile(path, []byte("invalid: ["), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err = RestoreBackup(path); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(path + ".bak"); !os.IsNotExist(err) {
		t.Fatal("restore left config.yaml.bak next to config.yaml")
	}
	if _, err = config.Load(path); err != nil {
		t.Fatalf("restored config unreadable: %v", err)
	}
}
