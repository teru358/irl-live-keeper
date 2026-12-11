package obs

import (
	"log/slog"
	"slices"
	"strings"
	"testing"

	"github.com/teru358/irl-live-keeper/internal/i18n"
	"github.com/teru358/irl-live-keeper/internal/scenemap"
)

// SI-16: UpdateScenes の設定の版（表 §4、試験 BW-T06）。待ちはチャネルで取り、sleep に頼らない。

func sceneNamesOf(w *WS) []string {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return slices.Clone(w.cfg.Scenes)
}

func missingNames(w *WS) []string {
	var out []string
	for _, m := range w.WarningMessages() {
		if m.Code == "obs.scene_missing" {
			out = append(out, m.Values["name"].(string))
		}
	}
	slices.Sort(out)
	return out
}

func TestBWT06VersionReverse(t *testing.T) {
	t.Run("版2のあとに版1が呼ばれても、名前も警告も2のまま", func(t *testing.T) {
		h := newMapHarness(t, nil)
		h.awaitConnected(1)
		h.w.UpdateScenes(2, []string{"Gone2"})
		h.w.UpdateScenes(1, []string{"Gone1"})
		if got := sceneNamesOf(h.w); !slices.Equal(got, []string{"Gone2"}) {
			t.Errorf("cfg.Scenes = %v, want [Gone2]", got)
		}
		if got := missingNames(h.w); !slices.Equal(got, []string{"Gone2"}) {
			t.Errorf("警告 = %v, want [Gone2]", got)
		}
	})
	t.Run("同じ版の再送は何も変えない（問い合わせも送らない）", func(t *testing.T) {
		h := newMapHarness(t, nil)
		h.awaitConnected(1)
		h.w.UpdateScenes(3, []string{"Gone3"})
		before := requestsOnConn(h.s, 2, "GetSceneList")
		h.w.UpdateScenes(3, []string{"Other"})
		if got := sceneNamesOf(h.w); !slices.Equal(got, []string{"Gone3"}) {
			t.Errorf("同じ版で名前が替わった: %v", got)
		}
		if n := requestsOnConn(h.s, 2, "GetSceneList"); n != before {
			t.Errorf("同じ版で問い合わせを送った: %d → %d", before, n)
		}
	})
	t.Run("版1を問い合わせている間に版2が完了し、そのあと版1が完了しても戻らない", func(t *testing.T) {
		h := newMapHarness(t, nil)
		h.awaitConnected(1)
		entered, release := make(chan struct{}), make(chan struct{})
		h.w.afterSceneQuery = func(v uint64) {
			if v == 1 {
				close(entered)
				<-release
			}
		}
		done1 := make(chan struct{})
		go func() { h.w.UpdateScenes(1, []string{"Gone1"}); close(done1) }()
		<-entered
		h.w.UpdateScenes(2, []string{"Gone2"}) // 版1の問い合わせが戻る前に、版2が完了する
		close(release)
		<-done1
		if got := missingNames(h.w); !slices.Equal(got, []string{"Gone2"}) {
			t.Errorf("版1の完了が警告を戻した: %v", got)
		}
		if got := sceneNamesOf(h.w); !slices.Equal(got, []string{"Gone2"}) {
			t.Errorf("cfg.Scenes = %v", got)
		}
	})
	t.Run("切断中の更新は名前だけ保存し、再接続の照合が今の名前を使う。古い版の更新は取り込まない", func(t *testing.T) {
		h := newMapHarness(t, nil)
		h.awaitConnected(1)
		h.s.kill(1)
		h.awaitDisconnected(1)
		h.w.UpdateScenes(5, []string{"After5"})
		h.w.UpdateScenes(4, []string{"After4"})
		h.awaitConnected(2)
		if got := missingNames(h.w); !slices.Equal(got, []string{"After5"}) {
			t.Errorf("再接続後の警告 = %v, want [After5]", got)
		}
	})
	t.Run("接続時の照合の問い合わせ中に版が進んでも、公開時の今の名前で注意が出る", func(t *testing.T) {
		var h *wsHarness
		first := make(chan struct{}, 1)
		first <- struct{}{}
		h = newMapHarness(t, func(w *WS) {
			w.cfg.Scenes = []string{"Gone0"}
			w.afterNamesQuery = func() {
				select {
				case <-first:
					// 接続途中（まだ門が開く前）に、設定の版が進む。名前は保存だけされる
					w.UpdateScenes(1, []string{"Gone1"})
				default:
				}
			}
		})
		h.awaitConnected(1)
		if got := missingNames(h.w); !slices.Equal(got, []string{"Gone1"}) {
			t.Errorf("接続時の照合の警告 = %v, want [Gone1]（版が進んだことを捨てずに、今の名前で評価する）", got)
		}
	})
	t.Run("UpdateScenes の問い合わせ中に地図を読み直しても、完了後も lastMap とソースの注意は新しいまま", func(t *testing.T) {
		h := newMapHarness(t, nil)
		h.awaitConnected(1)
		entered, release := make(chan struct{}), make(chan struct{})
		var newMap *scenemap.Map
		h.w.afterSceneQuery = func(uint64) {
			close(entered)
			<-release
		}
		done := make(chan struct{})
		go func() { h.w.UpdateScenes(1, []string{"Live"}); close(done) }()
		<-entered
		// 問い合わせの間に、地図の再読の結果が入る（カメラのメディアソースがない地図）
		newMap = &scenemap.Map{Collection: "ライブ", Scenes: map[string]scenemap.Container{"uuid-new": {Name: "NewScene"}},
			Groups: map[string]scenemap.Container{}, Inputs: map[string]scenemap.Input{}}
		h.w.setMapWarnings(newMap, "")
		close(release)
		<-done
		m, ok := h.w.ConnectedMap()
		if !ok || m != newMap {
			t.Errorf("lastMap が古い地図に戻った: %v", m)
		}
		warns := strings.Join(h.w.Warnings(), "\n")
		if !strings.Contains(warns, "見つかりません") {
			t.Errorf("ソースの注意が新しい地図のものでない: %q", warns)
		}
	})
}

func TestBWT06NameWarningLogLegacyOnly(t *testing.T) {
	// 名前の注意のログは、通常の OBS では obs の層から出さない（core の結果から出す）。一覧を読めない失敗は出す
	var buf strings.Builder
	w := New(Config{}, newTestLogger(&buf))
	missing := missingMsgs("A")
	w.logNameWarnings(missing, false)
	if buf.Len() != 0 {
		t.Errorf("通常の OBS で名前の注意をログに出した: %q", buf.String())
	}
	w.logNameWarnings(missing, true)
	// 文は The scene "A" is missing in OBS.（引用符は文の中の1組だけ。名前に %q の引用符を重ねない）
	if !strings.Contains(buf.String(), `The scene \"A\" is missing in OBS.`) {
		t.Errorf("古い OBS の名前の注意のログ: %q", buf.String())
	}
}

func newTestLogger(w *strings.Builder) *slog.Logger {
	return slog.New(slog.NewTextHandler(w, nil))
}

func missingMsgs(names ...string) []i18n.Msg {
	var out []i18n.Msg
	for _, n := range names {
		out = append(out, i18n.New("obs.scene_missing", "name", n))
	}
	return out
}

// BW-V02: 新しい層は、作る時点の設定の版を初期値にする。これ以下の版の古い更新は無視し、新しい版は受ける。
func TestBWV02InitialVersion(t *testing.T) {
	var buf strings.Builder
	w := New(Config{Scenes: []string{"New"}, SceneVersion: 5}, newTestLogger(&buf))
	w.UpdateScenes(5, []string{"Old"})
	w.UpdateScenes(3, []string{"Older"})
	if got := w.cfg.Scenes; len(got) != 1 || got[0] != "New" {
		t.Errorf("古い・同じ版の更新が通った: %v", got)
	}
	w.UpdateScenes(6, []string{"Newer"})
	if got := w.cfg.Scenes; len(got) != 1 || got[0] != "Newer" {
		t.Errorf("新しい版の更新が通らない: %v", got)
	}
}
