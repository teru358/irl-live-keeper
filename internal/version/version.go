// Package version は本体の版の文字列を1か所に持つ。
// 配布物は、ビルドのときに -ldflags "-X github.com/teru358/irl-live-keeper/internal/version.Version=v0.1.0-alpha.1" で埋める。
// 埋めないビルド（go build、go test）は "dev"。
package version

// Version は版の文字列（例: v0.1.0-alpha.1）。
var Version = "dev"

// Line は --version が出す1行（irl-live-keeper v0.1.0-alpha.1）。
func Line() string { return "irl-live-keeper " + Version }
