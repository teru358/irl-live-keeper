package sources

import (
	"crypto/rand"
	"io"
)

const (
	generatedPrefix = "src-"
	generatedChars  = "abcdefghijklmnopqrstuvwxyz0123456789"
	generatedLength = 6
)

// GenerateName は、新しいソースの name（`src-` と小文字の英数字6文字）を決める。taken が true を返す名前は引き直す。
func GenerateName(taken func(string) bool) (string, error) {
	return generateName(rand.Reader, taken)
}

func generateName(r io.Reader, taken func(string) bool) (string, error) {
	// 252 = 36 * 7。これ以上の値は捨てて、文字の出方を偏らせない。
	const limit = 256 - 256%len(generatedChars)
	one := make([]byte, 1)
	for {
		name := []byte(generatedPrefix)
		for len(name) < len(generatedPrefix)+generatedLength {
			if _, err := io.ReadFull(r, one); err != nil {
				return "", err
			}
			if int(one[0]) < limit {
				name = append(name, generatedChars[int(one[0])%len(generatedChars)])
			}
		}
		if s := string(name); !taken(s) {
			return s, nil
		}
	}
}
