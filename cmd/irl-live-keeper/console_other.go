//go:build !windows

package main

import (
	"errors"
	"io"
	"os"
)

// consoleProcessCount は Windows 以外では使わない。常に待たないよう、エラーを返す。
func consoleProcessCount() (int, error) {
	return 0, errors.New("Windows 以外ではコンソールのプロセスを数えない")
}

func installConsoleStop(_ bool, _ func()) (func(), error) { return func() {}, nil }

// versionOutput は --version の出力先。Windows 以外は標準出力。
func versionOutput() io.Writer { return os.Stdout }
