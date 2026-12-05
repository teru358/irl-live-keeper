package sources

import "testing"

func TestGenerateNameTakesTheSmallestUnusedNumber(t *testing.T) {
	taken := map[string]bool{}
	name := func() string { return GenerateName(func(n string) bool { return taken[n] }) }
	if got := name(); got != "source1" {
		t.Fatal(got)
	}
	for _, n := range []string{"source1", "source2", "source4", "src-abcdef", "mine"} {
		taken[n] = true
	}
	if got := name(); got != "source3" {
		t.Fatal(got)
	}
	taken["source3"] = true
	if got := name(); got != "source5" {
		t.Fatal(got)
	}
	if n := name(); !NamePattern.MatchString(n) || ReservedNames[n] {
		t.Fatal(n)
	}
}
