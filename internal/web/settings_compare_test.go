package web

import (
	"encoding/json"
	"github.com/teru358/irl-live-keeper/internal/config"
	"github.com/teru358/irl-live-keeper/internal/settings"
	"testing"
)

// S2-103b: 個別の low_sec だけを変えて食い違うと、誤り（422 の fields）は変えた low_sec の欄に出る（触っていない down_sec ではない）。
func TestPreviewCompareErrorOnChangedField(t *testing.T) {
	b := settingsFixture(t)
	cfg, _ := config.Parse(b.store.Raw)
	cam := cfg.Cameras[0]
	values := map[string]any{"cameras": []any{map[string]any{"id": cam.ID, "name": cam.Name, "on_bad": cam.OnBad, "switch": map[string]any{"low_sec": -5}}}}
	body, _ := json.Marshal(map[string]any{"page": "cameras", "hash": settings.PageHash(cfg, "cameras"), "values": values})
	w := settingsCall(b, "POST", "/api/settings/preview", string(body), "127.0.0.1:4", true)
	if w.Code != 422 {
		t.Fatalf("%d: %s", w.Code, w.Body.String())
	}
	var res struct {
		Fields map[string]string `json:"fields"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	low, down := "cameras["+cam.ID+"].switch.low_sec", "cameras["+cam.ID+"].switch.down_sec"
	if res.Fields[low] == "" || res.Fields[down] != "" {
		t.Fatalf("low_sec にあり down_sec にない、のはず: %v", res.Fields)
	}
}
