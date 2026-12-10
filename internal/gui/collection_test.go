package gui

import (
	"reflect"
	"strings"
	"testing"

	"github.com/teru358/irl-live-keeper/internal/app"
	"github.com/teru358/irl-live-keeper/internal/core"
	"github.com/teru358/irl-live-keeper/internal/i18n"
)

// SI-5 / CC-SQ15 WindowRender: コレクションの文は、最後まで窓の注意のいちばん上に1回だけ出る。

func collectionSnapshot(warnings ...i18n.Msg) *core.Snapshot {
	return &core.Snapshot{MediaMTX: "running", OBS: core.OBSStatus{Warnings: warnings}}
}

func TestCCSQ15WindowRender(t *testing.T) {
	long := strings.Repeat("あ", 250) + "\"'\nx" // 256 rune。引用符と改行を含む
	msgs := map[string]i18n.Msg{
		"unset":            i18n.New("obs.collection_unset"),
		"mismatch":         i18n.New("obs.collection_mismatch", "current", "外配信", "setting", "本番"),
		"mismatch 長い名前":    i18n.New("obs.collection_mismatch", "current", long, "setting", long+"2"),
		"mismatch スキーム":    i18n.New("obs.collection_mismatch", "current", "https://example.test/a b", "setting", "本番"),
		"unknown":          i18n.New("obs.collection_unknown"),
		"mismatch 引用符と英数字": i18n.New("obs.collection_mismatch", "current", `"Quote' & <b>`, "setting", "A B"),
	}
	type extra struct {
		name  string
		apply func(*app.WindowState)
	}
	extras := []extra{
		{"なし", func(*app.WindowState) {}},
		{"パスワード未設定", func(s *app.WindowState) { s.PasswordUnset = true }},
		{"反映中", func(s *app.WindowState) { s.Apply = app.Apply{State: app.ApplyApplying} }},
		{"失敗", func(s *app.WindowState) {
			s.Apply = app.Apply{State: app.ApplyFailed, Reason: "bad http://user:pass@host/path"}
		}},
		{"MediaMTX の注意", func(s *app.WindowState) {
			s.Snapshot.OBS.Warnings = append(s.Snapshot.OBS.Warnings, i18n.New("mediamtx.missing"))
		}},
		{"資格情報の作り直し", func(s *app.WindowState) { s.CredentialReset = true }},
		{"最後のエラー", func(s *app.WindowState) {
			s.Snapshot.LastError = &core.LastError{Message: i18n.New("console.logger_open", "error", "disk")}
		}},
	}
	for name, msg := range msgs {
		for _, lang := range []i18n.Lang{i18n.JA, i18n.EN} {
			for _, e := range extras {
				t.Run(name+"/"+string(lang)+"/"+e.name, func(t *testing.T) {
					before := i18n.New(msg.Code)
					before.Values = map[string]any{}
					for k, v := range msg.Values {
						before.Values[k] = v
					}
					s := app.WindowState{Language: lang, Snapshot: collectionSnapshot(msg)}
					e.apply(&s)
					m := Build(s, false)
					want := safe(i18n.Render(lang, msg))
					// 先頭に1回。管理ページの文と同じ Msg を窓の言語で直し、safe を通した値と同じ
					if !strings.HasPrefix(m.Notice, want) {
						t.Fatalf("先頭が違う: %q, want prefix %q", m.Notice, want)
					}
					if n := strings.Count(m.Notice, want); n != 1 {
						t.Errorf("コレクションの文が %d 回: %q", n, m.Notice)
					}
					if strings.Contains(m.Notice, "user:pass") || strings.Contains(m.Notice, "://") {
						t.Errorf("伏せていない値がある: %q", m.Notice)
					}
					if s.CredentialReset && !strings.HasSuffix(m.Notice, Text(lang, "credentials_reset")) {
						t.Errorf("資格情報の文が最後でない: %q", m.Notice)
					}
					if e.name == "反映中" && !strings.Contains(m.Notice, Text(lang, "window_applying")) {
						t.Errorf("反映中の文が消えた: %q", m.Notice)
					}
					if e.name == "MediaMTX の注意" && !strings.Contains(m.Notice, i18n.Render(lang, i18n.New("mediamtx.missing"))) {
						t.Errorf("MediaMTX の注意が消えた: %q", m.Notice)
					}
					// Win32 の窓は CRLF。名前の中の改行も含めて、改行だけの行が残らない
					w := NoticeForWindow(m)
					if strings.Contains(strings.ReplaceAll(w, "\r\n", ""), "\n") {
						t.Errorf("CRLF でない改行が残った: %q", w)
					}
					// 共有の Msg は変えない
					got := s.Snapshot.OBS.Warnings[0]
					if got.Code != msg.Code || !reflect.DeepEqual(got.Values, before.Values) {
						t.Errorf("共有の Msg が変わった: %#v", got)
					}
				})
			}
		}
	}
}

// コレクションの注意がなければ、窓の注意は今までどおり（先頭に何も足さない）。未接続の窓の Snapshot なしでも足さない。
func TestCollectionNoticeAbsent(t *testing.T) {
	s := app.WindowState{Language: i18n.JA, Snapshot: collectionSnapshot(i18n.New("obs.scene_missing", "name", "X"))}
	if m := Build(s, false); m.Notice != "" {
		t.Errorf("Notice = %q", m.Notice)
	}
	s.Snapshot = nil
	if m := Build(s, false); m.Notice != "" {
		t.Errorf("Notice = %q", m.Notice)
	}
}
