package main

import "testing"

// 引数が足りない命令は、OBS に接続する前（c を使う前）に断る。c は nil で渡す。
func TestRunRejectsMissingArgs(t *testing.T) {
	cases := []struct {
		name string
		args []string
	}{
		{"collection に名前がない", []string{"collection"}},
		{"rename-scene に名前がない", []string{"rename-scene"}},
		{"rename-scene に新しい名前がない", []string{"rename-scene", "今の名前"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := run(nil, tc.args); err == nil {
				t.Fatalf("%v: 引数が足りないのに通った", tc.args)
			}
		})
	}
}
