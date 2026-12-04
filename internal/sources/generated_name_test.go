package sources

import (
	"bytes"
	"strings"
	"testing"
)

func TestGenerateNameShape(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 200; i++ {
		name, err := GenerateName(func(string) bool { return false })
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(name, "src-") || len(name) != 10 || !NamePattern.MatchString(name) || name != strings.ToLower(name) || ReservedNames[name] {
			t.Fatalf("bad name %q", name)
		}
		seen[name] = true
	}
	if len(seen) < 190 {
		t.Fatalf("names repeat too much: %d", len(seen))
	}
}

func TestGenerateNameRedrawsOnCollision(t *testing.T) {
	// 最初の6バイトは a-f、次の6バイトは g-l。252 以上のバイトは捨てる。
	r := bytes.NewReader([]byte{0, 1, 2, 3, 255, 4, 5, 6, 7, 8, 9, 10, 11})
	name, err := generateName(r, func(n string) bool { return n == "src-abcdef" })
	if err != nil || name != "src-ghijkl" {
		t.Fatal(name, err)
	}
}
