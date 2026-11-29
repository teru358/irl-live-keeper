package app

import (
	"fmt"
	"strings"
	"testing"

	"github.com/teru358/irl-live-keeper/internal/config"
)

// S2-110: /api/status の obs.password_set は、OBS のパスワードが入っているかだけを示す（値は出さない）。
func TestStatusOBSPasswordSet(t *testing.T) {
	a := newApp(Options{}, appDeps{initJob: func() error { return nil }})
	empty := &config.Config{}
	filled := &config.Config{}
	filled.OBS.Password = "secret-value"
	for _, c := range []struct {
		name string
		live *config.Config
		gen  *config.Config
		want bool
	}{
		{"世代の設定: 空", nil, empty, false},
		{"世代の設定: あり", nil, filled, true},
		{"反映後の設定が優先: 空", empty, filled, false},
		{"反映後の設定が優先: あり", filled, empty, true},
	} {
		a.liveConfig = c.live
		got := (&pageBackend{app: a, id: 1, senderConfig: c.gen}).DisplayStatus()
		obs, ok := got["obs"].(map[string]any)
		if !ok || obs["password_set"] != c.want {
			t.Fatalf("%s: %v", c.name, got["obs"])
		}
		if strings.Contains(fmt.Sprint(got), "secret-value") {
			t.Fatalf("%s: パスワードの値が出ている", c.name)
		}
	}
}
