package config

import (
	"errors"
	"strings"
	"testing"

	"github.com/teru358/irl-live-keeper/internal/i18n"
)

// S2-103b: 比べる誤り（down_sec と low_sec、recover_kbps と fail_kbps）は、利用者が変えた欄の側に出す。
func fieldsOf(t *testing.T, err error) map[string]string {
	t.Helper()
	var ve *ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("ValidationError でない: %v", err)
	}
	return ve.ByField()
}

func clone(c *Config) *Config {
	n := *c
	n.Cameras = append([]Camera(nil), c.Cameras...)
	return &n
}

func TestCompareErrorGoesToChangedField(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(c *Config)
		want   string // 誤りが出る欄
		absent string // 誤りが出ない欄
	}{
		{"個別の low_sec だけ変えた（共通の down_sec は触らない）→ low_sec", func(c *Config) {
			c.Cameras[0].Switch = &SwitchOverride{LowSec: ip(1)}
		}, "cameras[cam1].switch.low_sec", "cameras[cam1].switch.down_sec"},
		{"個別の down_sec だけ変えた → down_sec", func(c *Config) {
			c.Cameras[0].Switch = &SwitchOverride{DownSec: ip(c.Switch.LowSec + 1)}
		}, "cameras[cam1].switch.down_sec", "cameras[cam1].switch.low_sec"},
		{"個別の fail_kbps だけ変えた → fail_kbps", func(c *Config) {
			c.Cameras[0].Switch = &SwitchOverride{FailKbps: ip(2000)}
		}, "cameras[cam1].switch.fail_kbps", "cameras[cam1].switch.recover_kbps"},
		{"個別の recover_kbps だけ変えた → recover_kbps", func(c *Config) {
			c.Cameras[0].Switch = &SwitchOverride{RecoverKbps: ip(c.Switch.FailKbps)}
		}, "cameras[cam1].switch.recover_kbps", "cameras[cam1].switch.fail_kbps"},
		{"両方を個別に変えた → 初めの側（down_sec）", func(c *Config) {
			c.Cameras[0].Switch = &SwitchOverride{LowSec: ip(1), DownSec: ip(3)}
		}, "cameras[cam1].switch.down_sec", "cameras[cam1].switch.low_sec"},
		{"共通の low_sec だけ変えた → switch.low_sec", func(c *Config) {
			c.Switch.LowSec = 1
		}, "switch.low_sec", "switch.down_sec"},
		{"共通の down_sec だけ変えた → switch.down_sec", func(c *Config) {
			c.Switch.DownSec = c.Switch.LowSec + 1
		}, "switch.down_sec", "switch.low_sec"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			old := valid()
			old.Cameras[0].Switch = nil
			next := clone(old)
			tt.mutate(next)
			f := fieldsOf(t, next.ValidateChanged(old))
			if _, ok := f[tt.want]; !ok {
				t.Fatalf("%s に誤りがない: %v", tt.want, f)
			}
			if _, ok := f[tt.absent]; ok {
				t.Fatalf("%s にも誤りが出ている: %v", tt.absent, f)
			}
		})
	}
}

// 共通の値を上げて、個別の上書きと食い違ったときは、変えた共通の欄に出す（個別の空の欄ではない）。
func TestCompareErrorFromCommonChange(t *testing.T) {
	old := valid()
	old.Cameras[0].Switch = &SwitchOverride{LowSec: ip(3)}
	next := clone(old)
	next.Switch.DownSec = 4
	f := fieldsOf(t, next.ValidateChanged(old))
	if _, ok := f["switch.down_sec"]; !ok {
		t.Fatalf("共通の down_sec に誤りがない: %v", f)
	}
	if _, ok := f["cameras[cam1].switch.down_sec"]; ok {
		t.Fatalf("個別の空の欄に誤りが出ている: %v", f)
	}
}

// どちらも変えていない（読み込んだ値がもう合わない）ときは、今までどおり down_sec。
func TestCompareErrorUnchangedKeepsDefault(t *testing.T) {
	cur := valid()
	cur.Cameras[0].Switch = &SwitchOverride{LowSec: ip(1)}
	f := fieldsOf(t, cur.ValidateChanged(clone(cur)))
	if _, ok := f["cameras[cam1].switch.down_sec"]; !ok {
		t.Fatalf("down_sec に誤りがない: %v", f)
	}
	if _, ok := f["cameras[cam1].switch.low_sec"]; ok {
		t.Fatalf("low_sec に出ている: %v", f)
	}
}

// 足したカードは、今の共通の値と比べて「変えた」を決める。
func TestCompareErrorNewCamera(t *testing.T) {
	old := valid()
	next := clone(old)
	next.Cameras = append(next.Cameras, Camera{ID: "cam2", PublishPass: "publishpass", Name: "x", OnBad: "standby", Switch: &SwitchOverride{LowSec: ip(1)}})
	f := fieldsOf(t, next.ValidateChanged(old))
	if _, ok := f["cameras[cam2].switch.low_sec"]; !ok {
		t.Fatalf("足したカードの low_sec に誤りがない: %v", f)
	}
}

// S2-107: 1つの欄に自分の誤り（1 以上）と比べる誤りが両方あるときは、自分の誤りだけを出す。直したあとの保存で比べる誤りが残れば出す。
func TestCompareErrorHiddenBehindOwnError(t *testing.T) {
	old := valid()
	next := clone(old)
	next.Cameras[0].Switch = &SwitchOverride{LowSec: ip(-5)}
	got := fieldsOf(t, next.ValidateChanged(old))["cameras[cam1].switch.low_sec"]
	if got != "1 以上にしてください（現在 -5）。" {
		t.Fatalf("自分の誤りだけでない: %q", got)
	}
	// 直したあと（1 以上だが、まだ比べる誤りが残る）は、比べる誤りが出る。
	next.Cameras[0].Switch = &SwitchOverride{LowSec: ip(1)}
	got = fieldsOf(t, next.ValidateChanged(old))["cameras[cam1].switch.low_sec"]
	if !strings.Contains(got, "受信が途切れて DOWN にするまでの秒数") || strings.Contains(got, "1 以上") {
		t.Fatalf("直したあとに比べる誤りが出ない: %q", got)
	}
	// 共通の欄も同じ。
	next = clone(old)
	next.Switch.DownSec = 0
	next.Switch.LowSec = -3
	f := fieldsOf(t, next.ValidateChanged(old))
	if f["switch.low_sec"] != "1 以上にしてください（現在 -3）。" {
		t.Fatalf("共通の low_sec: %q", f["switch.low_sec"])
	}
}

// S2-107: 共通の値を引き継ぐカメラ（空の上書き）があっても、共通の欄の比べる誤りは1回だけ出る。
func TestCompareErrorOnceWithInheritingCamera(t *testing.T) {
	old := valid()
	old.Cameras[0].Switch = &SwitchOverride{}
	next := clone(old)
	next.Switch.LowSec = 1
	got := fieldsOf(t, next.ValidateChanged(old))["switch.low_sec"]
	if strings.Count(got, "受信が途切れて DOWN にするまでの秒数") != 1 {
		t.Fatalf("同じ文が重なる: %q", got)
	}
}

// 移した側の文は、中の名前を出さず、ja と en の両方がそろう。
func TestCompareMovedMessagesHaveNoInternalNames(t *testing.T) {
	old := valid()
	next := clone(old)
	next.Cameras[0].Switch = &SwitchOverride{LowSec: ip(1), FailKbps: ip(2000)}
	var ve *ValidationError
	if !errors.As(next.ValidateChanged(old), &ve) {
		t.Fatal("ValidationError でない")
	}
	if len(ve.Fields) == 0 {
		t.Fatal("誤りがない")
	}
	for _, f := range ve.Fields {
		for _, lang := range []i18n.Lang{i18n.JA, i18n.EN} {
			got := i18n.Render(lang, f.Message)
			if strings.Contains(got, "cameras") || strings.Contains(got, "_sec") || strings.Contains(got, "_kbps") || strings.Contains(got, "{") {
				t.Errorf("中の名前が出ている %s: %s", f.Field, got)
			}
		}
	}
}

// Validate()（変えた欄を知らない起動のとき）は、今までどおりの欄に出す。
func TestValidateKeepsDefaultSide(t *testing.T) {
	c := valid()
	c.Cameras[0].Switch = &SwitchOverride{LowSec: ip(c.Switch.DownSec - 1)}
	if _, ok := fieldsOf(t, c.Validate())["cameras[cam1].switch.down_sec"]; !ok {
		t.Fatal("down_sec に出ない")
	}
}

// 自分の誤りと比べる誤りをつなぐとき、句点が重ならない。
func TestRenderFieldsJoinsWithoutDoubleStop(t *testing.T) {
	old := valid()
	next := clone(old)
	next.Cameras[0].Switch = &SwitchOverride{LowSec: ip(-5)}
	var ve *ValidationError
	if !errors.As(next.ValidateChanged(old), &ve) {
		t.Fatal("ValidationError でない")
	}
	for _, lang := range []i18n.Lang{i18n.JA, i18n.EN} {
		got := ve.RenderFields(lang)["cameras[cam1].switch.low_sec"]
		if strings.Contains(got, "。。") || strings.Contains(got, "..") {
			t.Errorf("句点が重なる: %s", got)
		}
	}
}
