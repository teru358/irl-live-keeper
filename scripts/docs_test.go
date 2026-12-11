package scripts

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"unicode"
)

// 利用者向けの文書（S2-132）。日本語と英語の組で、配布物に入る。
var docPairs = [][2]string{
	{"../README.md", "../README.en.md"},
	{"../DETAILS.md", "../DETAILS.en.md"},
	{"../samples/README.md", "../samples/README.en.md"},
}

// githubSlug は GitHub が見出しに付ける id（アンカー）を作る: 小文字にし、文字・数字・_・- 以外を落とし、空白を - にする。
func githubSlug(heading string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(heading) {
		switch {
		case r == ' ':
			b.WriteRune('-')
		case r == '-' || r == '_' || unicode.IsLetter(r) || unicode.IsNumber(r):
			b.WriteRune(r)
		}
	}
	return b.String()
}

var (
	headingRe   = regexp.MustCompile(`^(#{1,6}) +(.+?) *$`)
	mdLinkRe    = regexp.MustCompile(`\]\(([^)\s]+)\)`)
	inlineCode  = regexp.MustCompile("`[^`]*`")
	fenceMarker = "```"
)

// headings は、コードの枠の外の見出しを、深さと文の組で返す。
func headings(text string) (levels []int, titles []string) {
	inFence := false
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(line, fenceMarker) {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		if m := headingRe.FindStringSubmatch(line); m != nil {
			levels = append(levels, len(m[1]))
			titles = append(titles, m[2])
		}
	}
	return levels, titles
}

// anchors は文書の見出しのアンカーの集まり（同じ名前の2つめからは -1、-2 を付ける GitHub の決まりに合わせる）。
func anchors(text string) map[string]bool {
	_, titles := headings(text)
	out := map[string]bool{}
	seen := map[string]int{}
	for _, title := range titles {
		plain := strings.ReplaceAll(title, "`", "")
		s := githubSlug(plain)
		if n := seen[s]; n > 0 {
			out[fmt.Sprintf("%s-%d", s, n)] = true
		} else {
			out[s] = true
		}
		seen[s]++
	}
	return out
}

// 文書の中の相対リンクは、ファイルがあり、# の先がそのファイルの見出しに当たる。
func TestDocLinksResolve(t *testing.T) {
	for _, pair := range docPairs {
		for _, doc := range pair {
			text := readFile(t, doc)
			inFence := false
			for i, line := range strings.Split(text, "\n") {
				if strings.HasPrefix(line, fenceMarker) {
					inFence = !inFence
					continue
				}
				if inFence {
					continue
				}
				for _, m := range mdLinkRe.FindAllStringSubmatch(inlineCode.ReplaceAllString(line, ""), -1) {
					target := m[1]
					if strings.HasPrefix(target, "http://") || strings.HasPrefix(target, "https://") {
						continue
					}
					file, frag, _ := strings.Cut(target, "#")
					path := doc
					if file != "" {
						path = filepath.Join(filepath.Dir(doc), file)
					}
					b, err := os.ReadFile(path)
					if err != nil {
						t.Errorf("%s:%d: リンク先 %q がない", doc, i+1, target)
						continue
					}
					if frag != "" && !anchors(string(b))[frag] {
						t.Errorf("%s:%d: リンク先 %q の見出しがない", doc, i+1, target)
					}
				}
			}
		}
	}
}

// 日本語と英語の組は、同じ並びの見出しを持つ（片方だけに節を足したり消したりしない）。
func TestDocPairsHaveSameHeadings(t *testing.T) {
	for _, pair := range docPairs {
		ja, _ := headings(readFile(t, pair[0]))
		en, _ := headings(readFile(t, pair[1]))
		if fmt.Sprint(ja) != fmt.Sprint(en) {
			t.Errorf("%s と %s の見出しの並びが違う:\n%v\n%v", pair[0], pair[1], ja, en)
		}
	}
}

// 新しい試験の確かめ: アンカーの作り方が GitHub と同じ形になる。
func TestGithubSlug(t *testing.T) {
	for in, want := range map[string]string{
		"LAN の中継 PC に置く場合":      "lan-の中継-pc-に置く場合",
		"Linux で常に動かす（systemd）": "linux-で常に動かすsystemd",
		"5. OBS にメディアソースを作る":    "5-obs-にメディアソースを作る",
		"config.yaml":            "configyaml",
		"Small window (Windows)": "small-window-windows",
	} {
		if got := githubSlug(in); got != want {
			t.Errorf("githubSlug(%q) = %q, want %q", in, got, want)
		}
	}
}

// シーンコレクションの手順（SI-18）に書いた画面の表示名は、i18n の表（日本語と英語）にある。ないボタンを書かない。
// 日本語の README・DETAILS に日本語の名前が、英語の README・DETAILS に英語の名前が出てくること。
func TestDocsCollectionLabelsExist(t *testing.T) {
	keys := []string{
		"collection_pick_label", "collection_pick_button", "setting_scene_collection", "settings_collection_unset",
		"display_title", "display_color", "bell_empty", "bell_open_switching", "bell_open_settings",
	}
	table := func(path string) map[string]string {
		var out struct {
			UI map[string]string `json:"ui"`
		}
		if err := json.Unmarshal([]byte(readFile(t, path)), &out); err != nil {
			t.Fatalf("%s を読めない: %v", path, err)
		}
		return out.UI
	}
	ja := table("../internal/i18n/locales/ja.json")
	en := table("../internal/i18n/locales/en.json")
	jaDocs := readFile(t, "../README.md") + readFile(t, "../DETAILS.md")
	enDocs := readFile(t, "../README.en.md") + readFile(t, "../DETAILS.en.md")
	for _, key := range keys {
		if ja[key] == "" || en[key] == "" {
			t.Errorf("i18n の表に %q がない", key)
			continue
		}
		if !strings.Contains(jaDocs, ja[key]) {
			t.Errorf("日本語の文書に %q（%s）がない", ja[key], key)
		}
		if !strings.Contains(enDocs, en[key]) {
			t.Errorf("英語の文書に %q（%s）がない", en[key], key)
		}
	}
}
