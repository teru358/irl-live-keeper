package sources

import (
	"regexp"
	"strconv"
)

var generatedPattern = regexp.MustCompile(`^source([0-9]{1,9})$`)

// GenerateName は、新しいソースの name（`source<N>`）を決める。N は、今ある `source<N>` のうちいちばん大きい番号の次（なければ 1）。
// 消したり名前を変えたりして空いた番号は使い回さない（使い回すと、古い URL の OBS のページや開いたままの編集が、新しいソースに付いてしまうため）。
func GenerateName(names []string) string {
	max := 0
	for _, name := range names {
		if m := generatedPattern.FindStringSubmatch(name); m != nil {
			if n, err := strconv.Atoi(m[1]); err == nil && n > max {
				max = n
			}
		}
	}
	return "source" + strconv.Itoa(max+1)
}
