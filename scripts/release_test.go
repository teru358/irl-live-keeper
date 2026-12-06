package scripts

import (
	"os"
	"os/exec"
	"regexp"
	"strings"
	"testing"
)

func readFile(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// release.sh の中の MediaMTX の版・配布物の名前・SHA-256 は、THIRD_PARTY_NOTICES.md の表と同じでなければならない（S2-96）。
func TestReleaseScriptMatchesThirdPartyNotices(t *testing.T) {
	script := readFile(t, "release.sh")
	notices := readFile(t, "../THIRD_PARTY_NOTICES.md")
	value := func(name string) string {
		m := regexp.MustCompile(`(?m)^` + name + `=("?)([^"\n]+)("?)$`).FindStringSubmatch(script)
		if m == nil {
			t.Fatalf("release.sh に %s がない", name)
		}
		return m[2]
	}
	version := value("MEDIAMTX_VERSION")
	if !strings.Contains(notices, "| 版 | "+version) {
		t.Errorf("release.sh の MediaMTX の版 %s が THIRD_PARTY_NOTICES.md の表にない", version)
	}
	for _, c := range []struct{ file, sha string }{
		{"mediamtx_" + version + "_windows_amd64.zip", value("MEDIAMTX_WINDOWS_SHA256")},
		{"mediamtx_" + version + "_linux_amd64.tar.gz", value("MEDIAMTX_LINUX_SHA256")},
	} {
		if !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(c.sha) {
			t.Errorf("%s: SHA-256 の形が違う: %q", c.file, c.sha)
		}
		row := "| `" + c.file + "` | `" + c.sha + "` |"
		if !strings.Contains(notices, row) {
			t.Errorf("THIRD_PARTY_NOTICES.md に次の行がない（release.sh と値が違う）: %s", row)
		}
	}
	if !strings.Contains(script, `"$MEDIAMTX_WINDOWS_FILE" "$MEDIAMTX_WINDOWS_SHA256"`) || !strings.Contains(script, `"$MEDIAMTX_LINUX_FILE" "$MEDIAMTX_LINUX_SHA256"`) {
		t.Error("release.sh が SHA-256 を照らさずに取っている")
	}
}

// 配布物には、本体、MediaMTX、文書、ライセンスを入れ、公式の mediamtx.yml は入れない。取り出すのは mediamtx(.exe) だけ。
// タグ・Release・push はスクリプトに書かない。
func TestReleaseScriptContents(t *testing.T) {
	script := readFile(t, "release.sh")
	for _, want := range []string{
		"README.md README.en.md DETAILS.md DETAILS.en.md LICENSE THIRD_PARTY_NOTICES.md", "COMMON_ENTRIES=(README.md README.en.md DETAILS.md DETAILS.en.md ", "bundle_licenses \"$stage/THIRD_PARTY_LICENSES.txt\"", "find licenses -type f | sort", "cp samples/README.md samples/README.en.md", "irl-live-keeper.service",
		"-H=windowsgui", "-trimpath", "internal/version.Version", "unzip -p", "tar -xzOf", "mediamtx.exe", "SHA256SUMS",
	} {
		if !strings.Contains(script, want) {
			t.Errorf("release.sh に %q がない", want)
		}
	}
	// 注意: 説明の文（コメント）にも書かない。コマンドとして書かれていないことだけを見る。
	var code []string
	for _, line := range strings.Split(script, "\n") {
		if !strings.HasPrefix(strings.TrimSpace(line), "#") {
			code = append(code, line)
		}
	}
	body := strings.Join(code, "\n")
	for _, bad := range []string{"cp -R licenses", "unzip -o", "tar -xzf", "tar -xf", "gh release", "git tag", "git push"} {
		if strings.Contains(body, bad) {
			t.Errorf("release.sh に %q がある", bad)
		}
	}
	for _, f := range []string{"../licenses/MediaMTX-LICENSE.txt", "../licenses/mediamtx-deps/README.md", "../licenses/go-deps/README.md", "../licenses/go-deps/go-standard-library/LICENSE", "../samples/README.md", "../samples/README.en.md", "../irl-live-keeper.service", "../LICENSE", "../README.en.md", "../README.md", "../DETAILS.md", "../DETAILS.en.md"} {
		if _, err := os.Stat(f); err != nil {
			t.Errorf("配布物に入れるファイルがない: %s", f)
		}
	}
	if !strings.Contains(readFile(t, "../.gitignore"), "/dist/") {
		t.Error(".gitignore に /dist/ がない")
	}
}

// 版の形が違えば、ネットワークに出る前に止まる。
func TestReleaseScriptRejectsBadVersion(t *testing.T) {
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash がない")
	}
	for _, v := range []string{"", "0.1.0", "v1", "v0.1.0 x", "v0.1.0/../x"} {
		out, err := exec.Command("bash", "release.sh", v).CombinedOutput()
		ee, ok := err.(*exec.ExitError)
		if !ok || ee.ExitCode() != 2 {
			t.Errorf("%q: %v %s", v, err, out)
		}
	}
	if out, err := exec.Command("bash", "-n", "release.sh").CombinedOutput(); err != nil {
		t.Errorf("構文: %v %s", err, out)
	}
}
