package gui

import (
	"fmt"
	"github.com/teru358/irl-live-keeper/internal/app"
	"github.com/teru358/irl-live-keeper/internal/i18n"
	"regexp"
	"strconv"
	"strings"
)

func noticeAreaHeight(textHeight, minimum, padding int) int {
	if textHeight <= 0 {
		return 0
	}
	return max(minimum, textHeight+padding)
}

func windowHeight(top, noticeHeight, padding, frame, minimum int) int {
	return max(minimum, top+noticeHeight+padding+frame)
}

type windowLayout struct {
	Width, Left, RowHeight, RowStep                                   int
	ButtonTop, ButtonStep, ButtonHeight                               int
	NoticeTop, NoticeWidth, NoticeTextWidth, NoticeMinHeight, Padding int
	MinimumHeight                                                     int
}

// layoutForDPI contains only logical geometry, so the layout can be checked
// without creating Windows controls.
func layoutForDPI(dpi, rows, visibleButtons int) (l windowLayout) {
	s := func(v int) int { return scaleDPI(v, dpi) }
	l = windowLayout{
		Width: s(540), Left: s(12), RowHeight: s(36), RowStep: s(40),
		ButtonTop: s(16 + rows*40), ButtonStep: s(43), ButtonHeight: s(38),
		NoticeWidth: s(480), NoticeTextWidth: s(456),
		NoticeMinHeight: s(100), Padding: s(12), MinimumHeight: s(431),
	}
	// Buttons occupy consecutive rows; hidden actions must not reserve space.
	l.NoticeTop = l.ButtonTop + max(0, visibleButtons-1)*l.ButtonStep + l.ButtonHeight + s(8)
	return
}

func layoutWindowHeight(l windowLayout, rows, visibleButtons, noticeHeight, frame int) int {
	rowsBottom := l.Left + max(0, rows-1)*l.RowStep + l.RowHeight
	buttonsBottom := l.ButtonTop + max(0, visibleButtons-1)*l.ButtonStep + l.ButtonHeight
	noticeBottom := 0
	if noticeHeight > 0 {
		noticeBottom = l.NoticeTop + noticeHeight
	}
	contentBottom := max(rowsBottom, max(buttonsBottom, noticeBottom))
	return contentBottom + l.Padding + frame
}

func scaleDPI(value, dpi int) int {
	if dpi <= 0 {
		dpi = 96
	}
	return (value*dpi + 48) / 96
}

type Row struct{ Text, Color string }
type Model struct {
	Rows                    []Row
	Notice                  string
	CanOpen, Retry, Restore bool
}

func Text(lang i18n.Lang, key string) string { return i18n.UI(lang)[key] }

var urls = regexp.MustCompile(`(?i)\b[a-z][a-z0-9+.-]*://[^\s]+`)

func safe(s string) string { return urls.ReplaceAllString(s, "***") }
func Build(s app.WindowState, dark bool) Model {
	t := func(k string) string { return Text(s.Language, k) }
	colors := []string{"#0F7F62", "#A86A00", "#C2352C", "#5B6773"}
	if dark {
		colors = []string{"#45C99C", "#F2B544", "#FF6F61", "#93A1B0"}
	}
	restoreFailure := s.Apply.Kind == "" || s.Apply.Kind == app.ApplyRestart
	m := Model{CanOpen: s.Snapshot != nil, Retry: s.Apply.State == app.ApplyFailed, Restore: s.Apply.State == app.ApplyFailed && restoreFailure && s.Restore}
	add := func(text string, c int) { m.Rows = append(m.Rows, Row{safe(text), colors[c]}) }
	if s.Snapshot == nil {
		for _, k := range []string{"links", "obs", "standby", "mediamtx"} {
			add(t(k)+"  —", 3)
		}
	} else {
		v := s.Snapshot
		for _, cam := range v.Cameras {
			c := 2
			if cam.State == "OK" {
				c = 0
			} else if cam.State == "LOW" {
				c = 1
			}
			protocol := ""
			if cam.Protocol != "" {
				protocol = "（" + strings.ToUpper(cam.Protocol) + "）"
				if s.Language != i18n.JA {
					protocol = " (" + strings.ToUpper(cam.Protocol) + ")"
				}
			}
			add(fmt.Sprintf("%s %s  ● %s  %s kbps%s", t("links"), i18n.CameraName(s.Language, cam.ID, cam.Name), cam.State, groupedKbps(cam.Kbps), protocol), c)
		}
		c := 2
		// The same words as the status page of the admin page (spec v0.60: 接続中 / 未接続).
		state := t("state_not_connected")
		if v.OBS.Connected {
			c = 0
			state = t("state_connected")
		}
		stream := t("not_streaming")
		if v.OBS.Streaming {
			stream = t("streaming")
		}
		add(t("obs")+"  ● "+state+"  "+stream+"  "+v.OBS.Scene, c)
		// The standby row reads like the status page: "自動（戻り先: <シーン>）".
		kind := t("standby_inactive")
		if owner := v.OBS.Standby.Owner; owner == "auto" || owner == "manual" {
			kind = t("standby_kind_" + owner)
			if v.OBS.Standby.ReturnScene != nil {
				kind += strings.ReplaceAll(t("standby_return_paren"), "{scene}", *v.OBS.Standby.ReturnScene)
			}
		}
		line := t("standby") + "  " + kind
		add(line, 3)
		c = 2
		if v.MediaMTX == "running" {
			c = 0
		} else if v.MediaMTX == "starting" || v.MediaMTX == "restarting" {
			c = 1
		}
		mediamtx := t("state_not_connected")
		if v.MediaMTX == "running" {
			mediamtx = t("state_connected")
		}
		add(t("mediamtx")+"  ● "+mediamtx, c)
		// 新しいお知らせの数を1行で（第6.4節）。0件のときは出さない。リンクにはしない（「管理ページを開く」のボタンがあるため）。
		// 数は本当の数（吹き出しの「9+」は窓では使わない）。
		if n := v.Notices.Unread; n > 0 {
			add(strings.ReplaceAll(t("window_notices"), "{count}", strconv.Itoa(n)), 1)
		}
		if v.LastError != nil {
			m.Notice = safe(i18n.Render(s.Language, v.LastError.Message))
		}
	}
	if s.Snapshot != nil {
		for _, warning := range s.Snapshot.OBS.Warnings {
			if warning.Code == "mediamtx.missing" {
				if m.Notice != "" {
					m.Notice += "\n"
				}
				m.Notice += safe(i18n.Render(s.Language, warning))
			}
		}
	}
	if s.PasswordUnset {
		m.Notice = t("window_password_unset") + "\n" + m.Notice
	}
	if s.Generated && m.Notice == "" {
		m.Notice = t("window_generated")
	}
	if s.Apply.State == app.ApplyApplying {
		m.Notice = t("window_applying")
	} else if m.Retry {
		key := "window_start_failed"
		if s.Apply.Kind == app.ApplyRestart {
			key = "window_restart_failed"
		}
		m.Notice = t(key) + "\n" + safe(s.Apply.Reason)
	}
	if m.Notice != "" {
		seen := make(map[string]bool)
		lines := strings.Split(m.Notice, "\n")
		unique := lines[:0]
		for _, line := range lines {
			if !seen[line] {
				seen[line] = true
				unique = append(unique, line)
			}
		}
		m.Notice = strings.Join(unique, "\n")
	}
	// コレクションの文（未指定・不一致・名前不明）は、反映中・失敗の上書きと重なりの除去のあとで、いちばん上に1回だけ置く。
	// 管理ページの「状態」の文と同じ Msg を窓の言語で直す（スキームつきの名前は safe で伏せる）。
	if s.Snapshot != nil {
		for _, warning := range s.Snapshot.OBS.Warnings {
			if warning.Code != "obs.collection_unset" && warning.Code != "obs.collection_mismatch" && warning.Code != "obs.collection_unknown" {
				continue
			}
			line := safe(i18n.Render(s.Language, warning))
			if m.Notice == "" {
				m.Notice = line
			} else {
				m.Notice = line + "\n" + m.Notice
			}
			break // core は先頭に1件だけ置く
		}
	}
	if s.CredentialReset {
		m.Notice += "\n" + t("credentials_reset")
	}
	return m
}

// NoticeForWindow converts model line breaks to the CRLF form required by Win32 controls.
func NoticeForWindow(m Model) string { return strings.ReplaceAll(m.Notice, "\n", "\r\n") }

func CloseDecision(action string, streaming bool) (minimize, confirm bool) {
	return action == "minimize", action != "minimize" && action != "quit"
}
func ExitPrompt(lang i18n.Lang, streaming bool) string {
	v := Text(lang, "window_exit_confirm")
	if streaming {
		v += "\n" + Text(lang, "window_stream_warning")
	}
	return v
}

// groupedKbps は表示言語によらず3桁ごとに区切る。
func groupedKbps(v float64) string {
	s := fmt.Sprintf("%.0f", v)
	for i := len(s) - 3; i > 0 && s[i-1] != '-'; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

// ExitConfirmation は「×」の設定と独立して、終了ボタンで必ず確認する。
func ExitConfirmation() bool { return true }
