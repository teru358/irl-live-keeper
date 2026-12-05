package sources

import "strconv"

// GenerateName は、新しいソースの name（`source<N>`。N は1から、使われていないいちばん小さい番号）を決める。
// taken は、その名前がもう使われているかを返す。
func GenerateName(taken func(string) bool) string {
	for n := 1; ; n++ {
		if name := "source" + strconv.Itoa(n); !taken(name) {
			return name
		}
	}
}
