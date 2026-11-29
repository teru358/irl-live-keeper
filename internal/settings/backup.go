package settings

import (
	"errors"
	"os"
	"path/filepath"
)

// StateDirName は config.yaml の控えや hidden.json を置く状態のフォルダ（config.yaml のあるフォルダの下）。
const StateDirName = "state"

// BackupPath は configPath の設定の控え（state/config.yaml.bak）のパス。
func BackupPath(configPath string) string {
	return filepath.Join(filepath.Dir(configPath), StateDirName, filepath.Base(configPath)+".bak")
}

// WriteBackup は設定の控えを state/ に書く。state/ がなければ作る（権限は hidden.json の作り方に合わせて 0755）。
func WriteBackup(configPath string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(BackupPath(configPath)), 0o755); err != nil {
		return errors.New("設定の控えのフォルダを作成できません")
	}
	return WriteFile(BackupPath(configPath), data)
}

// MigrateBackup は、前の版が config.yaml の隣に作った config.yaml.bak を state/ へ移す。
// state/config.yaml.bak がすでにあるときは何もせず、隣のものはそのまま残す（kept が true）。
func MigrateBackup(configPath string) (moved, kept bool, err error) {
	old := configPath + ".bak"
	if _, err = os.Stat(old); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, false, nil
		}
		return false, false, err
	}
	dst := BackupPath(configPath)
	if _, err = os.Stat(dst); err == nil {
		return false, true, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return false, false, err
	}
	if err = os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return false, false, err
	}
	if err = os.Rename(old, dst); err != nil {
		return false, false, err
	}
	return true, false, nil
}
