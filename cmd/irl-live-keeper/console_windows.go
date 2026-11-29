//go:build windows

package main

import (
	"errors"
	"io"
	"os"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var procGetConsoleProcessList = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetConsoleProcessList")

// consoleProcessCount は、今のコンソールにつながっているプロセスの数を返す。
func consoleProcessCount() (int, error) {
	var list [8]uint32
	r, _, err := procGetConsoleProcessList.Call(uintptr(unsafe.Pointer(&list[0])), uintptr(len(list)))
	if r == 0 {
		if err == nil || errors.Is(err, windows.ERROR_SUCCESS) {
			err = errors.New("GetConsoleProcessList が 0 を返した")
		}
		return 0, err
	}
	return int(r), nil
}

// installConsoleStop は AllocConsole 後にハンドラを登録する。
// CLOSE のハンドラをすぐ返すと Windows が終了処理中の本体を強制終了する。
func installConsoleStop(gui bool, stop func()) (func(), error) {
	if gui {
		return func() {}, nil
	}
	done := make(chan struct{})
	callback := syscall.NewCallback(func(ctrl uintptr) uintptr {
		switch ctrl {
		case 0, 1, 2:
			// Ctrl+C・Ctrl+Break・コンソールの「×」を、ここで受けて止める手順を通す。
			// AllocConsole した GUI のプロセスでは、Go の os/signal だけに任せると、止める手順を通らずに
			// 窓ごと閉じた（S2-19 の K-11）。ここで受ける形は S2-19b の R-5 で確かめた。
			stop()
			select {
			case <-done:
			case <-time.After(4 * time.Second):
			}
			return 1
		}
		return 0
	})
	proc := windows.NewLazySystemDLL("kernel32.dll").NewProc("SetConsoleCtrlHandler")
	r, _, err := proc.Call(callback, 1)
	if r == 0 {
		return nil, err
	}
	return func() { close(done); proc.Call(callback, 0) }, nil
}

// versionOutput は --version の出力先。GUI の exe はコンソールにつながっていないので、
// 呼び出したコンソール（cmd や PowerShell）につなぎ直して書く。リダイレクトされているときは標準出力のまま。
func versionOutput() io.Writer {
	if st, err := os.Stdout.Stat(); err == nil && st != nil {
		return os.Stdout
	}
	const attachParentProcess = ^uintptr(0)
	if r, _, _ := windows.NewLazySystemDLL("kernel32.dll").NewProc("AttachConsole").Call(attachParentProcess); r == 0 {
		return os.Stdout
	}
	if f, err := os.OpenFile("CONOUT$", os.O_WRONLY, 0); err == nil {
		return f
	}
	return os.Stdout
}
