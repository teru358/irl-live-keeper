package sources

import "testing"

func TestGenerateNameTakesTheNumberAfterTheLargest(t *testing.T) {
	for _, tc := range []struct {
		names []string
		want  string
	}{
		{nil, "source1"},
		{[]string{"mine", "src-abcdef", "source", "source-1", "sourceX"}, "source1"},
		{[]string{"source1", "source2"}, "source3"},
		// 空いた番号（source1、source3）は使い回さない。
		{[]string{"source2", "source4"}, "source5"},
		{[]string{"source10", "source9", "mine"}, "source11"},
		{[]string{"source007"}, "source8"},
		{[]string{"source99999999999"}, "source1"},
	} {
		got := GenerateName(tc.names)
		if got != tc.want || !NamePattern.MatchString(got) || ReservedNames[got] {
			t.Errorf("%v: %q want %q", tc.names, got, tc.want)
		}
	}
}
