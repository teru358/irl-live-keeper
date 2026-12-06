package sources

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/teru358/irl-live-keeper/internal/core"
)

// htmlBlocks は、Markdown の ```html の枠の中身を、出てくる順に返す。
func htmlBlocks(t *testing.T, path string) []string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var blocks []string
	for _, m := range regexp.MustCompile("(?s)\n```html\n(.*?)\n```\n").FindAllStringSubmatch("\n"+string(raw), -1) {
		blocks = append(blocks, m[1])
	}
	return blocks
}

// samples/README.md と README.en.md（配るサンプル）の本文は、5つで、2つの版が同じで、
// 本体の保存と同じ検査（cam1・cam2 のある設定）を通らなければならない。
func TestSampleReadmeBlocksValidate(t *testing.T) {
	ja := htmlBlocks(t, "../../samples/README.md")
	en := htmlBlocks(t, "../../samples/README.en.md")
	if len(ja) != 5 || len(en) != 5 {
		t.Fatalf("コードの枠の数: ja=%d en=%d（5つのはず）", len(ja), len(en))
	}
	snapshot := core.Snapshot{Cameras: []core.CameraStatus{{ID: "cam1", Name: "カメラ1"}, {ID: "cam2", Name: "カメラ2"}}}
	for i := range ja {
		if ja[i] != en[i] {
			t.Errorf("%d 番目の本文が ja と en で違う", i+1)
		}
		s := Default()
		s.Name = "sample"
		s.Title = "サンプル"
		s.Body = ja[i]
		if err := s.Validate(snapshot); err != nil {
			t.Errorf("%d 番目の本文が検査に通らない: %v", i+1, err)
		}
		if strings.TrimSpace(ja[i]) == "" {
			t.Errorf("%d 番目の本文が空", i+1)
		}
	}
	// 5つ目（カメラのビットレート）の本文は、決めのとおり。
	want := "<style>\n.bitrate { display: inline-block; padding: 6px 16px; border-radius: 8px; background: rgba(0, 0, 0, 0.6); font-family: \"BIZ UDPGothic\", \"Yu Gothic UI\", \"Meiryo\", sans-serif; font-size: 40px; font-weight: bold; color: white; }\n.bitrate.OK { color: white; }\n.bitrate.LOW { color: yellow; }\n.bitrate.DOWN { color: red; }\n</style>\n<div class=\"bitrate {cam1.state}\">{if cam1.protocol}{cam1.kbps:0} kbps{else}受信なし{end}</div>"
	if ja[4] != want {
		t.Errorf("ビットレートの本文が決めと違う:\n%s", ja[4])
	}
	// cam1 だけの設定では、cam2 を使うサンプルは通らない（検査が効いている）。
	one := core.Snapshot{Cameras: []core.CameraStatus{{ID: "cam1", Name: "カメラ1"}}}
	s := Default()
	s.Name = "sample"
	s.Body = ja[0]
	if err := s.Validate(one); err == nil {
		t.Error("cam2 のない設定で、cam2 を使う本文が通った")
	}
}
