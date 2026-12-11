package gui

import (
	"strings"
	"testing"

	"github.com/teru358/irl-live-keeper/internal/app"
	"github.com/teru358/irl-live-keeper/internal/core"
	"github.com/teru358/irl-live-keeper/internal/i18n"
)

// SI-11: 小さな窓は、新しいお知らせの数を1行で出す（spec v1.07 第6.4節）。0件のときは行を出さない。

func noticeSnapshot(unread int) *core.Snapshot {
	return &core.Snapshot{MediaMTX: "running", Notices: core.Notices{Latest: 20, Seen: 5, Unread: unread}}
}

func TestNoticeCountRow(t *testing.T) {
	want := map[i18n.Lang]map[int]string{
		i18n.JA: {1: "お知らせ 1件", 2: "お知らせ 2件", 12: "お知らせ 12件"},
		i18n.EN: {1: "Notices: 1", 2: "Notices: 2", 12: "Notices: 12"},
	}
	for lang, cases := range want {
		for _, dark := range []bool{false, true} {
			base := Build(app.WindowState{Language: lang, Snapshot: noticeSnapshot(0)}, dark)
			for unread, text := range cases {
				m := Build(app.WindowState{Language: lang, Snapshot: noticeSnapshot(unread)}, dark)
				if len(m.Rows) != len(base.Rows)+1 {
					t.Fatalf("%s %d: 行は1つだけ増える: %d / %d", lang, unread, len(m.Rows), len(base.Rows))
				}
				last := m.Rows[len(m.Rows)-1]
				if last.Text != text {
					t.Fatalf("%s %d: %q（期待 %q）", lang, unread, last.Text, text)
				}
				// 数は本当の数（吹き出しの「9+」は窓では使わない）。ほかの行は変わらない。
				for i := range base.Rows {
					if m.Rows[i] != base.Rows[i] {
						t.Fatalf("%s %d: 行 %d が変わった: %v", lang, unread, i, m.Rows[i])
					}
				}
				// 文として出すだけ。注意の欄にも入れず、リンクにもしない（管理ページを開くボタンが別にある）。
				if m.Notice != base.Notice || !m.CanOpen {
					t.Fatalf("%s %d: 注意の欄が変わった: %q", lang, unread, m.Notice)
				}
				if strings.Contains(last.Text, "http") || last.Color == "" {
					t.Fatalf("%s %d: %v", lang, unread, last)
				}
			}
		}
	}
}

func TestNoticeCountRowAbsentWhenNothingIsNew(t *testing.T) {
	for _, lang := range []i18n.Lang{i18n.JA, i18n.EN} {
		for _, snapshot := range []*core.Snapshot{nil, noticeSnapshot(0)} {
			m := Build(app.WindowState{Language: lang, Snapshot: snapshot}, false)
			prefix := strings.SplitN(Text(lang, "window_notices"), "{count}", 2)[0]
			for _, r := range m.Rows {
				if strings.HasPrefix(r.Text, prefix) {
					t.Fatalf("%s: 新しいものがないのに行が出た: %v", lang, r)
				}
			}
		}
	}
	// 窓の言語は表示の言語。どちらの表にも「{count}」の置き換えがある。
	for _, lang := range []i18n.Lang{i18n.JA, i18n.EN} {
		if !strings.Contains(Text(lang, "window_notices"), "{count}") {
			t.Fatal(lang)
		}
	}
}

func TestNoticeCountRowStaysAboveTheLongCollectionNotice(t *testing.T) {
	// コレクションの注意（長い名前の折り返し）は文の欄にあり、お知らせの行とは別。行の数が増えても文の欄の中身は変わらない。
	long := strings.Repeat("あ", 80)
	v := noticeSnapshot(3)
	v.OBS.Warnings = []i18n.Msg{i18n.New("obs.collection_mismatch", "current", long, "setting", long+"2")}
	with := Build(app.WindowState{Language: i18n.JA, Snapshot: v}, false)
	v0 := noticeSnapshot(0)
	v0.OBS.Warnings = v.OBS.Warnings
	without := Build(app.WindowState{Language: i18n.JA, Snapshot: v0}, false)
	if with.Notice != without.Notice || !strings.HasPrefix(with.Notice, "OBS のシーンコレクション") {
		t.Fatalf("%q / %q", with.Notice, without.Notice)
	}
}
