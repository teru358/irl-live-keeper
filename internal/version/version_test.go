package version

import "testing"

func TestDefaultIsDev(t *testing.T) {
	if Version != "dev" {
		t.Fatalf("埋めないビルドの版は dev: %q", Version)
	}
}

func TestLine(t *testing.T) {
	old := Version
	defer func() { Version = old }()
	Version = "v0.1.0-alpha.1"
	if got := Line(); got != "irl-live-keeper v0.1.0-alpha.1" {
		t.Fatalf("%q", got)
	}
}
