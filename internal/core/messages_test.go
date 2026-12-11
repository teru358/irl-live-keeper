package core

import (
	"github.com/teru358/irl-live-keeper/internal/i18n"
	"github.com/teru358/irl-live-keeper/internal/supervisor"
	"github.com/teru358/irl-live-keeper/internal/switcher"
	"strings"
	"testing"
	"time"
	"unicode"
)

func TestStatusMessageSourcesEnglish(t *testing.T) {
	hidden := i18n.New("hidden.load", "error", "read failed")
	h := newHarness(t, func(_ *switcher.Config, d *Deps) { d.HiddenLoadMessage = hidden })
	messages := append([]i18n.Msg{}, h.core.Snapshot().OBS.Warnings...)
	sw := i18n.New("switch.start_missing", "scene", "camera")
	h.core.noteSwitcherError(&switcher.ErrorInfo{At: time.Now(), Localized: sw})
	messages = append(messages, h.core.lastErr.Message)
	st := supervisor.Status{LastError: "MediaMTX が終了しました", LastMessage: i18n.New("mediamtx.exit"), ErrorSeq: 1}
	h.core.noteMediaMTXError(st.ErrorSeq, st.LastError, st.LastMessage)
	messages = append(messages, h.core.lastErr.Message)
	if len(messages) != 3 {
		t.Fatalf("文の数: %d", len(messages))
	}
	for _, m := range messages {
		en := i18n.Render(i18n.EN, m)
		if en == "" || strings.ContainsFunc(en, func(r rune) bool { return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana) }) {
			t.Errorf("英語に日本語: %s", en)
		}
	}
}

// The camera of last_error is named "name (id)" like every screen (spec v0.43); the switcher only knows the id.
func TestLastErrorNamesTheCamera(t *testing.T) {
	h := newHarness(t, func(_ *switcher.Config, d *Deps) {
		d.Cameras = []Camera{{ID: "cam1", Name: "Front"}, {ID: "cam2"}}
	})
	for _, tc := range []struct{ id, ja, en string }{
		{"cam1", "Front（cam1）の項目を非表示・表示に戻す操作が、続けて3回失敗しました。", "Hiding or restoring items for Front (cam1) failed three times in a row."},
		{"cam2", "カメラ2（cam2）の項目を非表示・表示に戻す操作が、続けて3回失敗しました。", "Hiding or restoring items for Camera2 (cam2) failed three times in a row."},
	} {
		h.core.prevSwErr = nil
		h.core.noteSwitcherError(&switcher.ErrorInfo{At: time.Now(), Localized: i18n.New("switch.item_failed", "camera", tc.id)})
		if got := i18n.Render(i18n.JA, h.core.lastErr.Message); got != tc.ja {
			t.Errorf("ja: %q", got)
		}
		if got := i18n.Render(i18n.EN, h.core.lastErr.Message); got != tc.en {
			t.Errorf("en: %q", got)
		}
	}
}
