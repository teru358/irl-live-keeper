package settings

import (
	"errors"
	"fmt"
	"github.com/teru358/irl-live-keeper/internal/config"
	"os"
	"path/filepath"
)

// SceneIDsName は、シーンの UUID の記録と書き込みの控えのファイル名（state/ の中）。
const SceneIDsName = "scene-ids.json"

// SceneIDsPath は configPath の設定に対する、シーンの UUID の記録のパス（state/scene-ids.json）。
func SceneIDsPath(configPath string) string {
	return filepath.Join(filepath.Dir(configPath), StateDirName, SceneIDsName)
}

// RestoreBackup is shared by the recovery window and CLI. The backup's
// credentials are never restored, even when the current config is unreadable.
// 戻せたら、シーンの UUID の記録（state/scene-ids.json）を捨てる（戻した版の名前で引き直すため）。
// 記録を消せなかったときも、戻すこと自体は成功で、消せなかった誤りを scenesWarn で返す（ファイルがないのは誤りではない）。
func RestoreBackup(path string) (cfg *config.Config, regenerated bool, scenesWarn, err error) {
	return restoreBackup(path, os.Rename)
}

// restoreBackup writes config.yaml first and only then swaps the old content
// into state/config.yaml.bak. Both writes go through a temporary file and a rename, so a failure
// or a crash at any point leaves at least one startable version behind: before
// the first rename .bak is untouched, after it config.yaml holds the restored
// version.
func restoreBackup(path string, rename func(string, string) error) (*config.Config, bool, error, error) {
	// 前の版の控え（config.yaml の隣）が残っていれば、先に state/ へ移す。
	_, _, _ = MigrateBackup(path)
	bak, err := os.ReadFile(BackupPath(path))
	if err != nil {
		return nil, false, nil, err
	}
	next, err := config.Parse(bak)
	if err != nil {
		return nil, false, nil, err
	}
	raw, readErr := os.ReadFile(path)
	var current *config.Config
	if readErr == nil {
		current, _ = config.Parse(raw)
	}
	regenerated := current == nil
	if err = next.PreserveCredentials(current, true, true); err != nil {
		return nil, false, nil, err
	}
	changes := []Change{{Path: "admin.password", Value: next.Admin.Password}, {Path: "stream.read_user", Value: next.Stream.ReadUser}, {Path: "stream.read_pass", Value: next.Stream.ReadPass}, {Path: "cameras", Value: next.Cameras}}
	out := bak
	for _, change := range changes {
		out, err = Rewrite(out, []Change{change})
		if err != nil {
			return nil, false, nil, fmt.Errorf("restore %s: %w", change.Path, err)
		}
	}
	if err = writeFile(path, out, rename); err != nil {
		return nil, false, nil, err
	}
	// 戻した版の名前で引き直すので、シーンの UUID の記録は捨てる。ファイルがなくてもよい。
	var scenesWarn error
	if rmErr := os.Remove(SceneIDsPath(path)); rmErr != nil && !errors.Is(rmErr, os.ErrNotExist) {
		scenesWarn = rmErr
	}
	if readErr == nil && current != nil {
		// The restore is done; keeping the replaced version is best effort. If it
		// fails, .bak still holds the version that was just restored.
		_ = writeFile(BackupPath(path), raw, rename)
	}
	return next, regenerated, scenesWarn, nil
}
