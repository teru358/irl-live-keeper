package config

import (
	"errors"
	"github.com/teru358/irl-live-keeper/internal/i18n"
	"strings"
	"testing"
)

func TestValidationMessages(t *testing.T) {
	c := &Config{}
	e := c.Validate().(*ValidationError)
	for _, f := range e.Fields {
		if got := i18n.Render(i18n.JA, f.Message); got != f.Reason {
			t.Errorf("日本語が不一致: %s", f.Field)
		}
		en := i18n.Render(i18n.EN, f.Message)
		if en == "" || en == f.Reason || strings.Contains(en, "{") {
			t.Errorf("英語が不正: %s: %s", f.Field, en)
		}
	}
	if len(e.RenderFields(i18n.EN)) == 0 {
		t.Fatal("fields が空")
	}
	c.Admin.LAN = true
	if i18n.Render(i18n.JA, c.WarningMessages()[0]) != c.Warnings()[0] {
		t.Fatal("警告が不一致")
	}
}

func TestCameraValueIDMessage(t *testing.T) {
	c := valid()
	c.Cameras[0].ID = "kbps"
	err := c.Validate()
	e, ok := err.(*ValidationError)
	if !ok {
		t.Fatalf("want validation error, got %v", err)
	}
	for _, field := range e.Fields {
		if field.Field != "cameras[kbps].id" {
			continue
		}
		ja, en := i18n.Render(i18n.JA, field.Message), i18n.Render(i18n.EN, field.Message)
		if !strings.Contains(ja, "kbps") || !strings.Contains(en, "kbps") || !strings.Contains(ja, "cam1") || !strings.Contains(en, "cam1") || ja == en || strings.Contains(en, "{a}") {
			t.Fatalf("invalid localized reason: ja=%q en=%q", ja, en)
		}
		return
	}
	t.Fatal("missing camera ID reason")
}

// down_sec の誤りは欄のすぐ下に出るので、文に中の名前（cameras[cam1].switch や low_sec）を入れない（S2-100 の写しで見つかった）。
func TestDownSecMessageNamesNoPath(t *testing.T) {
	c := valid()
	c.Cameras[0].Switch = &SwitchOverride{DownSec: ip(c.Switch.LowSec + 1)}
	var ve *ValidationError
	if !errors.As(c.Validate(), &ve) {
		t.Fatal("ValidationError でない")
	}
	for _, f := range ve.Fields {
		if f.Field != "cameras[cam1].switch.down_sec" {
			continue
		}
		for _, lang := range []i18n.Lang{i18n.JA, i18n.EN} {
			got := i18n.Render(lang, f.Message)
			if strings.Contains(got, "cameras") || strings.Contains(got, "low_sec") || strings.Contains(got, "{") {
				t.Errorf("中の名前が出ている: %s", got)
			}
		}
		return
	}
	t.Fatal("down_sec の誤りがない")
}
