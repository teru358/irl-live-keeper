// Command mediamtx-licenses は、同梱する MediaMTX の実行ファイルに組み込まれる依存のライセンスを集める（S2-96）。
//
// MediaMTX のソースのモジュールを `go mod download` で取り、main パッケージを windows/amd64 と linux/amd64 で
// 組むときに入る依存を `go list -deps` で調べ、各モジュールの LICENSE と NOTICE などを
// licenses/mediamtx-deps/<モジュールのパス>/ に写して、一覧の表（README.md）を書く。
// 取ってきたソースの中のコードは動かさない（go mod download と go list だけ）。何度走らせても同じ結果になる。
//
// 使い方（リポジトリの一番上で）: go run ./tools/mediamtx-licenses [-version v1.21.4] [-out licenses/mediamtx-deps]
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

const mediamtxModule = "github.com/bluenviron/mediamtx"

var platforms = []struct{ goos, goarch string }{{"windows", "amd64"}, {"linux", "amd64"}}

type module struct {
	Path, Version, Dir string
	OS                 map[string]bool
	Files              []string // 写したファイル名（ソート済み）
	SPDX               []string // 許諾の本文ごとの見込み（重複なし、ソート済み）
}

func main() {
	version := flag.String("version", "v1.21.4", "MediaMTX version")
	out := flag.String("out", "", "output directory (default licenses/mediamtx-deps, or licenses/go-deps with -self)")
	self := flag.Bool("self", false, "collect the licenses of irl-live-keeper's own Go dependencies (run at the repository root) instead of MediaMTX's")
	flag.Parse()
	if *out == "" {
		*out = "licenses/mediamtx-deps"
		if *self {
			*out = "licenses/go-deps"
		}
	}
	if err := run(*version, *out, *self); err != nil {
		fmt.Fprintln(os.Stderr, "mediamtx-licenses:", err)
		os.Exit(1)
	}
}

func run(version, out string, self bool) error {
	work, err := os.MkdirTemp("", "mediamtx-licenses-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)

	src, pkg, flags := ".", "./cmd/irl-live-keeper", []string{"GOFLAGS="}
	if !self {
		// 1. ソースのモジュールを取る（モジュールのキャッシュへ。go.mod のない場所で走らせる）
		empty := filepath.Join(work, "empty")
		if err := os.MkdirAll(empty, 0o755); err != nil {
			return err
		}
		raw, err := goCmd(empty, nil, "mod", "download", "-json", mediamtxModule+"@"+version)
		if err != nil {
			return err
		}
		var dl struct{ Dir string }
		if err := json.Unmarshal(raw, &dl); err != nil || dl.Dir == "" {
			return fmt.Errorf("go mod download の結果を読めない: %v", err)
		}
		// 2. キャッシュは読み取り専用なので、作業用に写してから go list を走らせる（-mod=mod が go.sum を直せるように）
		src = filepath.Join(work, "src")
		if err := copyTree(dl.Dir, src); err != nil {
			return err
		}

		pkg, flags = ".", []string{"GOFLAGS=-mod=mod"}
	}

	// 3. windows/amd64 と linux/amd64 の依存を調べる（標準ライブラリと MediaMTX 自身は除く）
	mods := map[string]*module{}
	for _, p := range platforms {
		env := append([]string{"GOOS=" + p.goos, "GOARCH=" + p.goarch, "CGO_ENABLED=0"}, flags...)
		list, err := goCmd(src, env, "list", "-e", "-deps", "-f", "{{with .Module}}{{.Path}}\t{{.Version}}\t{{.Dir}}\t{{.Main}}{{end}}{{with .Error}}\x1e{{.Err}}{{end}}", pkg)
		if err != nil {
			return err
		}
		for _, line := range strings.Split(string(list), "\n") {
			// ソースのモジュールの配布物には、ビルドのときに作る埋め込みのファイル（VERSION、hls.min.js）がない。
			// それはパッケージの読み込みの誤りとして出るが、依存の一覧には関係ないので許す。ほかの誤りは止める。
			if i := strings.Index(line, "\x1e"); i >= 0 {
				if !strings.Contains(line[i:], "no matching files found") {
					return fmt.Errorf("%s/%s: go list の誤り: %s", p.goos, p.goarch, line[i+1:])
				}
				line = line[:i]
			}
			f := strings.Split(strings.TrimSpace(line), "\t")
			if len(f) != 4 || f[3] == "true" {
				continue
			}
			m := mods[f[0]]
			if m == nil {
				m = &module{Path: f[0], Version: f[1], Dir: f[2], OS: map[string]bool{}}
				mods[f[0]] = m
			}
			if m.Version != f[1] {
				return fmt.Errorf("%s の版が OS で違う: %s と %s", f[0], m.Version, f[1])
			}
			m.OS[p.goos] = true
		}
	}
	paths := make([]string, 0, len(mods))
	for p := range mods {
		paths = append(paths, p)
	}
	sort.Strings(paths)

	// 4. 前回の結果を消して、ライセンスのファイルを写す
	if err := os.RemoveAll(out); err != nil {
		return err
	}
	var missing []string
	var copyleftFound []string
	for _, p := range paths {
		m := mods[p]
		entries, err := os.ReadDir(m.Dir)
		if err != nil {
			return err
		}
		seen := map[string]bool{}
		for _, e := range entries {
			if e.IsDir() || !licenseFileName(e.Name()) {
				continue
			}
			body, err := os.ReadFile(filepath.Join(m.Dir, e.Name()))
			if err != nil {
				return err
			}
			dest := filepath.Join(out, filepath.FromSlash(p))
			if err := os.MkdirAll(dest, 0o755); err != nil {
				return err
			}
			if err := os.WriteFile(filepath.Join(dest, e.Name()), body, 0o644); err != nil {
				return err
			}
			m.Files = append(m.Files, e.Name())
			if licenseText(e.Name()) {
				s := classify(string(body))
				if !seen[s] {
					seen[s] = true
					m.SPDX = append(m.SPDX, s)
				}
				if copyleft(s) {
					copyleftFound = append(copyleftFound, p+" ("+e.Name()+": "+s+")")
				}
			}
		}
		sort.Strings(m.SPDX)
		hasText := false
		for _, f := range m.Files {
			if licenseText(f) {
				hasText = true
			}
		}
		if !hasText {
			missing = append(missing, p+"@"+m.Version)
		}
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}
	if self {
		// Go の標準ライブラリ（BSD-3-Clause）。組み込んだ Go の版のもの
		root, err := goCmd(".", nil, "env", "GOROOT")
		if err != nil {
			return err
		}
		body, err := os.ReadFile(filepath.Join(strings.TrimSpace(string(root)), "LICENSE"))
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Join(out, "go-standard-library"), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(out, "go-standard-library", "LICENSE"), body, 0o644); err != nil {
			return err
		}
	}
	if err := os.WriteFile(filepath.Join(out, "README.md"), []byte(readme(version, self, paths, mods, missing, copyleftFound)), 0o644); err != nil {
		return err
	}
	fmt.Printf("%d modules, %d without a license file, %d copyleft\n", len(paths), len(missing), len(copyleftFound))
	for _, m := range missing {
		fmt.Println("no license file:", m)
	}
	for _, c := range copyleftFound {
		fmt.Println("copyleft:", c)
	}
	if len(copyleftFound) > 0 {
		return fmt.Errorf("GPL・LGPL・AGPL の見込みの依存がある。人が確かめること")
	}
	return nil
}

func readme(version string, self bool, paths []string, mods map[string]*module, missing, copyleftFound []string) string {
	var b strings.Builder
	if self {
		b.WriteString("# irl-live-keeper の Go の依存のライセンス\n\n")
		b.WriteString("irl-live-keeper の実行ファイルに組み込まれる Go のライブラリのライセンスです。一覧の表は `../../THIRD_PARTY_NOTICES.md` にもあります。Go の標準ライブラリのライセンスは `go-standard-library/LICENSE` です。\n\n")
		b.WriteString("このフォルダは `go run ./tools/mediamtx-licenses -self` で作りました（手で直さない）。main パッケージを windows/amd64 と linux/amd64（`CGO_ENABLED=0`）で組むときに入るモジュールを `go list -deps` で調べ、各モジュールの一番上にある LICENSE・NOTICE などのファイルを `<モジュールのパス>/` に写しています。\n\n")
	} else {
		fmt.Fprintf(&b, "# MediaMTX %s の依存のライセンス\n\n", version)
		b.WriteString("同梱する MediaMTX の実行ファイルに組み込まれるライブラリのライセンスです。MediaMTX 自身のライセンスは `../MediaMTX-LICENSE.txt` にあります。\n\n")
		b.WriteString("このフォルダは `go run ./tools/mediamtx-licenses` で作りました（手で直さない）。MediaMTX のソースを `go mod download` で取り、main パッケージを windows/amd64 と linux/amd64（`CGO_ENABLED=0`）で組むときに入るモジュールを `go list -deps` で調べ、各モジュールの一番上にある LICENSE・NOTICE・PATENTS などのファイルを `<モジュールのパス>/` に写しています。\n\n")
	}
	b.WriteString("「SPDX の見込み」は、ライセンスの本文の言い回しから機械で決めた見込みです。法的な判断ではありません。\n\n")
	counts := map[string]int{}
	for _, p := range paths {
		counts[strings.Join(mods[p].SPDX, " + ")]++
	}
	keys := make([]string, 0, len(counts))
	for k := range counts {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	fmt.Fprintf(&b, "## まとめ\n\n- モジュールの数: %d\n", len(paths))
	for _, k := range keys {
		name := k
		if name == "" {
			name = "（ライセンスの本文なし）"
		}
		fmt.Fprintf(&b, "- %s: %d\n", name, counts[k])
	}
	if len(copyleftFound) == 0 {
		b.WriteString("- GPL・LGPL・AGPL の見込みのモジュール: なし\n")
	} else {
		b.WriteString("- GPL・LGPL・AGPL の見込みのモジュール（要確認）:\n")
		for _, c := range copyleftFound {
			fmt.Fprintf(&b, "  - %s\n", c)
		}
	}
	if len(missing) == 0 {
		b.WriteString("- ライセンスのファイルが見つからないモジュール: なし\n")
	} else {
		b.WriteString("- ライセンスのファイルが見つからないモジュール（作っていません）:\n")
		for _, m := range missing {
			fmt.Fprintf(&b, "  - %s\n", m)
		}
	}
	b.WriteString("\n## 一覧\n\n| モジュール | 版 | 組み込まれる OS | SPDX の見込み | 写したファイル |\n|---|---|---|---|---|\n")
	for _, p := range paths {
		m := mods[p]
		var oses []string
		for _, p := range platforms {
			if m.OS[p.goos] {
				oses = append(oses, p.goos)
			}
		}
		spdx := strings.Join(m.SPDX, " + ")
		if spdx == "" {
			spdx = "-"
		}
		files := "（なし）"
		if len(m.Files) > 0 {
			files = "`" + strings.Join(m.Files, "`, `") + "`"
		}
		fmt.Fprintf(&b, "| %s | %s | %s | %s | %s |\n", p, m.Version, strings.Join(oses, ", "), spdx, files)
	}
	return b.String()
}

func goCmd(dir string, env []string, args ...string) ([]byte, error) {
	cmd := exec.Command("go", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("go %s: %v\n%s", strings.Join(args, " "), err, stderr.String())
	}
	return out, nil
}

func copyTree(from, to string) error {
	return filepath.WalkDir(from, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(from, path)
		dest := filepath.Join(to, rel)
		if d.IsDir() {
			return os.MkdirAll(dest, 0o755)
		}
		if !d.Type().IsRegular() {
			return nil
		}
		body, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(dest, body, 0o644)
	})
}
