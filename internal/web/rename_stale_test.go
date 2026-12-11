package web

import (
	"encoding/json"
	"testing"

	"github.com/teru358/irl-live-keeper/internal/config"
	"github.com/teru358/irl-live-keeper/internal/settings"
)

// SI-17 RW-T18: 改名の書き込みでファイルの名前が替わったあとに、前の名前で作った下書きを保存すると、
// 409 settings.hash_conflict で止まり、何も書かない（spec 第5.6節）。
func TestRWT18StaleDraftAfterRenameIsHashConflict(t *testing.T) {
	for _, method := range []string{"PUT", "POST"} {
		t.Run("RW-T18 シーン切替の古い下書き "+method, func(t *testing.T) {
			b := collectionFixture(t, "match")
			b.store.Current.OBS.StandbyScene = "Standby"
			b.store.Raw = configBytes(t, b.store.Current)
			old := settings.PageHash(b.store.Current, "switching") // 下書きを作ったときの hash
			cfg := mustParseConfig(t, b.store.Raw)
			before := settings.SceneNamesOf(cfg)
			after := before
			after.Standby = "Standby2"
			out, err := settings.ApplySceneNames(b.store.Raw, before, after) // 改名の書き込みが替えたファイル
			if err != nil {
				t.Fatal(err)
			}
			b.store.Raw = out
			path := "/api/settings"
			if method == "POST" {
				path = "/api/settings/preview"
			}
			body, _ := json.Marshal(map[string]any{"page": "switching", "hash": old, "values": map[string]any{"obs": map[string]any{"standby_scene": "Standby"}}})
			w := callAPI(b, method, path, string(body))
			if w.Code != 409 || errorCode(t, w) != "settings.hash_conflict" {
				t.Fatalf("%d %s", w.Code, w.Body.String())
			}
			if b.settingsTestBackend.writes != 0 {
				t.Fatal("wrote on conflict")
			}
		})
	}
}

func mustParseConfig(t *testing.T, raw []byte) *config.Config {
	t.Helper()
	c, err := config.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return c
}
