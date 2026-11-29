package switcher

import (
	"github.com/teru358/irl-live-keeper/internal/i18n"
	"strings"
	"testing"
	"time"
	"unicode"
)

func TestPurposeMessages(t *testing.T) {
	for p := PurposeAutoFail; p <= PurposeRestoreAll; p++ {
		m := purposeMessage(i18n.New("switch.unconfirmed", "scene", "camera"), p)
		machine := &Machine{}
		machine.recordError(time.Time{}, m)
		en := i18n.Render(i18n.EN, machine.st.LastError.Localized)
		if strings.Contains(en, p.String()) || strings.ContainsFunc(en, func(r rune) bool { return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana) }) {
			t.Errorf("目的の英語: %s", en)
		}
	}
}

// S2-101a: 手動の待機の新しい知らせと理由の文は、英語に日本語が混ざらず、鍵ごとに ja・en の両方で引ける。
func TestStandbyRHMessages(t *testing.T) {
	cjk := func(s string) bool {
		return strings.ContainsFunc(s, func(r rune) bool { return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana) })
	}
	for _, key := range []string{"switch.stale_escape", "switch.off_standby_bad", "switch.off_standby_wait", "switch.off_moved_bad",
		"switch.off_moved_bad_end", "switch.off_moved_wait", "switch.off_moved_wait_end"} {
		m := i18n.New(key, "scene", "A", "to", "B")
		if en, ja := i18n.Render(i18n.EN, m), i18n.Render(i18n.JA, m); cjk(en) || en == "" || ja == "" || strings.Contains(en, "{") || strings.Contains(ja, "{") {
			t.Errorf("%s: en=%q ja=%q", key, en, ja)
		}
	}
	for _, reason := range []string{ReasonOnUnmonitored, ReasonOnNoReturnTarget} {
		m := ErrInvalidState{Reason: reason}.Message()
		if en := i18n.Render(i18n.EN, m); cjk(en) || strings.Contains(en, reason) {
			t.Errorf("理由 %q の英語: %q", reason, en)
		}
	}
}
