package i18n

import (
	"encoding/json"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// S2-112a: the writing rules decided in spec v0.60 (the wording audit of 2026-11-29) hold for the whole sentence table.

type table struct {
	Messages map[string]string `json:"messages"`
	UI       map[string]string `json:"ui"`
}

func loadTable(t *testing.T, lang Lang) table {
	t.Helper()
	b, err := files.ReadFile("locales/" + string(lang) + ".json")
	if err != nil {
		t.Fatal(err)
	}
	var tb table
	if err := json.Unmarshal(b, &tb); err != nil {
		t.Fatal(err)
	}
	return tb
}

// eachValue calls fn for every value of one language: name is "messages:key" or "ui:key".
func eachValue(tb table, fn func(name, key, value string)) {
	for k, v := range tb.Messages {
		fn("messages:"+k, k, v)
	}
	for k, v := range tb.UI {
		fn("ui:"+k, k, v)
	}
}

func names(tb map[string]string) []string {
	out := make([]string, 0, len(tb))
	for k := range tb {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func TestWordingBothLanguagesHaveTheSameKeysAndPlaceholders(t *testing.T) {
	ja, en := loadTable(t, JA), loadTable(t, EN)
	if !reflect.DeepEqual(names(ja.Messages), names(en.Messages)) || !reflect.DeepEqual(names(ja.UI), names(en.UI)) {
		t.Fatal("ja and en have different keys")
	}
	for k, j := range ja.UI {
		var a, b []string
		for _, m := range placeholder.FindAllStringSubmatch(j, -1) {
			a = append(a, m[1])
		}
		for _, m := range placeholder.FindAllStringSubmatch(en.UI[k], -1) {
			b = append(b, m[1])
		}
		sort.Strings(a)
		sort.Strings(b)
		if !reflect.DeepEqual(a, b) {
			t.Errorf("ui:%s placeholders differ: %v / %v", k, a, b)
		}
	}
}

var (
	// 「アプリ」 means the app only as 「本体」; 「配信アプリ」 (the sender's app) and 「アプリ名」 (stream.app) are the other two uses.
	appWord      = regexp.MustCompile(`アプリ`)
	appAllowed   = regexp.MustCompile(`配信アプリ|アプリ名`)
	notStreaming = regexp.MustCompile(`配信停止([^中]|$)`)
	// A number (or a placeholder that stands for one) is written against its counter: 「8文字」「3回」「{line}行」.
	numberGap = regexp.MustCompile(`[0-9}]\s+(文字|回|秒|台|行|件|段|日|バイト)`)
	// A half-width bracket after a Japanese character.
	halfBracket = regexp.MustCompile(`[ぁ-んァ-ヶ一-龠ー]\s?[()]`)
)

// words that are not used on a Japanese screen any more (spec v0.37-v0.60); sender_hide (the eye button of a password) is the one 「隠す」 that stays.
var bannedJA = []string{"送信用", "逃が", "フォルダー", "管理 API", "読み直", "監視シーン", "監視対象", "待機 ON", "待機 OFF", "ON を押", "シーン別の待機先", "管理パスワード", "持ち主", "窓を閉じる"}

func TestWordingJapaneseRules(t *testing.T) {
	ja := loadTable(t, JA)
	eachValue(ja, func(name, key, v string) {
		for _, w := range bannedJA {
			if w == "窓を閉じる" {
				continue // the close action of the small window is a real field name
			}
			if strings.Contains(v, w) {
				t.Errorf("%s: %q is not used (%s)", name, w, v)
			}
		}
		if strings.Contains(v, "隠") && key != "sender_hide" {
			t.Errorf("%s: use 非表示, not 隠す (%s)", name, v)
		}
		if appWord.MatchString(appAllowed.ReplaceAllString(v, "")) {
			t.Errorf("%s: アプリ means 本体 here (%s)", name, v)
		}
		if notStreaming.MatchString(v) {
			t.Errorf("%s: 配信停止 is 配信終了 (%s)", name, v)
		}
		if numberGap.MatchString(v) {
			t.Errorf("%s: no space between a number and its counter (%s)", name, v)
		}
		if halfBracket.MatchString(v) {
			t.Errorf("%s: use full-width brackets (%s)", name, v)
		}
		if strings.Contains(v, "。。") || strings.HasSuffix(v, " ") && !strings.HasPrefix(name, "ui:") {
			t.Errorf("%s: stray punctuation or space (%s)", name, v)
		}
	})
}

func TestWordingEnglishRules(t *testing.T) {
	en := loadTable(t, EN)
	eachValue(en, func(name, key, v string) {
		if strings.ContainsAny(v, "‘’“”") {
			t.Errorf("%s: use straight quotes (%s)", name, v)
		}
		for _, w := range []string{"Publish", "publishing", "management page", "Standby target", "Admin API", "admin password"} {
			if strings.Contains(v, w) {
				t.Errorf("%s: %q is not used (%s)", name, w, v)
			}
		}
	})
}

// A wrong field of config.yaml is read in the language of the app: the lines are messages, not English text (audit 2-19).
func TestConfigInvalidListsLinesInTheLanguage(t *testing.T) {
	line := func(field string) Msg {
		return Msg{Code: "console.config_line", Values: map[string]any{"field": field, "message": New("config.validation_06")}}
	}
	m := Msg{Code: "console.config_invalid", Values: map[string]any{"details": []Msg{line("obs.port"), line("admin.port")}}}
	if got, want := Render(JA, m), "config.yaml に誤りがあります:\n  - obs.port: 空にできません。\n  - admin.port: 空にできません。"; got != want {
		t.Errorf("ja: %q", got)
	}
	if got, want := Render(EN, m), "Invalid configuration:\n  - obs.port: Cannot be empty.\n  - admin.port: Cannot be empty."; got != want {
		t.Errorf("en: %q", got)
	}
}

// A sentence of the start-up output and the commands ends with 。 (spec v0.60 C); notes beside a field and the reasons in a list do not.
func TestWordingStartupSentencesEndWithAPeriod(t *testing.T) {
	ja := loadTable(t, JA)
	for k, v := range ja.Messages {
		if !strings.HasPrefix(k, "service.") && !strings.HasPrefix(k, "banner.") && !strings.HasPrefix(k, "console.") {
			continue
		}
		switch k {
		case "service.url", "service.unknown_arg", "banner.title", "banner.publish", "banner.obs", "banner.admin", "banner.admin_user", "banner.password",
			"banner.lan_missing", "console.config_line", "console.logger_open", "console.listen", "console.serve", "console.executable", "console.config_invalid":
			continue // a heading, a label or a message that ends with a value
		}
		if !strings.HasSuffix(v, "。") {
			t.Errorf("messages:%s should end with 。 (%s)", k, v)
		}
	}
}
