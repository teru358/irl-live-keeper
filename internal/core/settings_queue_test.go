package core

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/teru358/irl-live-keeper/internal/settings"
	"github.com/teru358/irl-live-keeper/internal/switcher"
)

// SI-16: core へ渡す設定の列（表 §3、試験 BW-T02〜T04）。同期はチャネルで取り、sleep に頼らない。

func standbyChange(name string) SettingsChange {
	return SettingsChange{Scenes: &SceneSettings{Standby: name, AutoEnabled: true}}
}

// configuredStandbys は、中核ループが Machine へ渡した ScenesConfigured の待機の名前を、渡した順に集める。
// gate が非 nil なら、最初の ScenesConfigured の観測で release まで止まる（ループを止めたまま入れる側を試す）。
func configuredStandbys(h *harness, entered chan<- struct{}, release <-chan struct{}) <-chan string {
	out := make(chan string, 100)
	first := true
	prev := h.core.observe
	h.core.observe = func(v any) {
		if ev, ok := v.(switcher.ScenesConfigured); ok {
			out <- ev.Standby
			if first && entered != nil {
				first = false
				entered <- struct{}{}
				<-release
			}
		}
		prev(v)
	}
	return out
}

func recvStr(t *testing.T, ch <-chan string) string {
	t.Helper()
	select {
	case s := <-ch:
		return s
	case <-time.After(wait):
		t.Fatalf("値が届かない")
		return ""
	}
}

func recvErr(t *testing.T, ch <-chan error) error {
	t.Helper()
	select {
	case err := <-ch:
		return err
	case <-time.After(wait):
		t.Fatalf("返信が届かない")
		return nil
	}
}

func TestBWT02QueueConsecutive(t *testing.T) {
	h := newHarness(t)
	seen := configuredStandbys(h, nil, nil)
	// ループを始める前に、通常の要求 1・2・3 を続けて入れる。どれも返信より前に戻る（入れる側は止まらない）
	var replies []<-chan error
	for _, n := range []string{"S1", "S2", "S3"} {
		r, err := h.core.EnqueueSettings(standbyChange(n))
		if err != nil {
			t.Fatalf("EnqueueSettings(%s) = %v", n, err)
		}
		replies = append(replies, r)
	}
	h.start()
	// 全部が、入れた順に1件ずつ適用される（最新だけ残す実装なら S1・S2 が落ちる）
	for _, want := range []string{"S1", "S2", "S3"} {
		if got := recvStr(t, seen); got != want {
			t.Fatalf("適用の順: got %s, want %s", got, want)
		}
	}
	for i, r := range replies {
		if err := recvErr(t, r); err != nil {
			t.Errorf("返信 %d = %v, want nil", i+1, err)
		}
	}
	if got := h.core.Settings().Scenes.Standby; got != "S3" {
		t.Errorf("最終の待機 = %q, want S3", got)
	}
}

func TestBWT03QueueWhileWaiting(t *testing.T) {
	h := newHarness(t)
	entered, release := make(chan struct{}), make(chan struct{})
	seen := configuredStandbys(h, entered, release)
	h.start()
	// 要求1の処理の途中（応答待ち）にループが止まる
	done1 := make(chan error, 1)
	go func() { done1 <- h.core.ApplySettings(context.Background(), standbyChange("S1")) }()
	<-entered
	// 低レベルの API から別の要求2を入れても止まらず、直ちに戻る
	r2, err := h.core.EnqueueSettings(standbyChange("S2"))
	if err != nil {
		t.Fatalf("EnqueueSettings = %v", err)
	}
	select {
	case err := <-done1:
		t.Fatalf("要求1は止めている間に戻った: %v", err)
	default:
	}
	close(release)
	if err := recvErr(t, done1); err != nil {
		t.Errorf("要求1 = %v", err)
	}
	if err := recvErr(t, r2); err != nil {
		t.Errorf("要求2 = %v", err)
	}
	if a, b := recvStr(t, seen), recvStr(t, seen); a != "S1" || b != "S2" {
		t.Errorf("順 = %s, %s; want S1, S2", a, b)
	}
}

func TestBWT04QueueCancelStop(t *testing.T) {
	t.Run("受理のあとの ctx 取消しでも、要求は取り消さず、あとで反映する", func(t *testing.T) {
		h := newHarness(t)
		entered, release := make(chan struct{}), make(chan struct{})
		configuredStandbys(h, entered, release)
		h.start()
		go h.core.EnqueueSettings(standbyChange("S1")) //nolint:errcheck
		<-entered
		ctx, cancel := context.WithCancel(context.Background())
		res := make(chan error, 1)
		go func() { res <- h.core.ApplySettings(ctx, standbyChange("S2")) }()
		// 受理されたことは、列に入ったことで分かる（ループは止まっている）
		eventually(t, "要求2が列に入る", func() bool {
			h.core.settingsMu.Lock()
			defer h.core.settingsMu.Unlock()
			return len(h.core.settingsQ) == 1
		})
		cancel()
		if err := recvErr(t, res); !errors.Is(err, context.Canceled) {
			t.Fatalf("ApplySettings = %v, want context.Canceled", err)
		}
		close(release)
		eventually(t, "取り消されなかった要求2があとで反映される", func() bool {
			return h.core.Settings().Scenes.Standby == "S2"
		})
	})
	t.Run("受理前に取消し済みでも列へ入れて core が反映する（応答待ちだけ期限を見る）。停止後の投入は ErrStopped", func(t *testing.T) {
		h := newHarness(t)
		h.start()
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if err := h.core.ApplySettings(ctx, standbyChange("X")); err != nil && !errors.Is(err, context.Canceled) {
			t.Errorf("取消し済みの ctx = %v", err)
		}
		// Tick と設定の入力は別の口なので、settle（Tick の処理）は設定の反映を待つことにならない
		eventually(t, "取消し済みでも入れた入力が反映される", func() bool {
			return h.core.Settings().Scenes.Standby == "X"
		})
		sctx, scancel := context.WithTimeout(context.Background(), wait)
		defer scancel()
		h.core.Stopping(sctx)
		if _, err := h.core.EnqueueSettings(standbyChange("Y")); !errors.Is(err, ErrStopped) {
			t.Errorf("停止後の投入 = %v, want ErrStopped", err)
		}
		if err := h.core.EnqueueRenameResult(RenameResult{ID: 1, Outcome: RenameWritten}); !errors.Is(err, ErrStopped) {
			t.Errorf("停止後の改名結果の投入 = %v, want ErrStopped", err)
		}
		if got := h.core.Settings().Scenes.Standby; got != "X" {
			t.Errorf("止め始めたあとの要求が状態を変えた: %q", got)
		}
	})
	t.Run("受理を閉じると、残りの通常入力は ErrStopped、改名の結果は捨てる。処理中の1件は完了する", func(t *testing.T) {
		h := newHarness(t)
		entered, release := make(chan struct{}), make(chan struct{})
		seen := configuredStandbys(h, entered, release)
		h.start()
		r1 := make(chan error, 1)
		go func() { r1 <- h.core.ApplySettings(context.Background(), standbyChange("S1")) }()
		<-entered
		r2, _ := h.core.EnqueueSettings(standbyChange("S2"))
		if err := h.core.EnqueueRenameResult(RenameResult{ID: 7, Outcome: RenameFailed}); err != nil {
			t.Fatal(err)
		}
		h.core.closeInputs()
		if err := recvErr(t, r2); !errors.Is(err, ErrStopped) {
			t.Errorf("残りの通常入力 = %v, want ErrStopped", err)
		}
		close(release)
		if err := recvErr(t, r1); err != nil {
			t.Errorf("処理中の1件は完了する: %v", err)
		}
		if got := recvStr(t, seen); got != "S1" {
			t.Errorf("適用 = %s", got)
		}
		// 改名の結果は捨てられ、観測にも現れない
		for len(h.seen) > 0 {
			if _, ok := (<-h.seen).(RenameResult); ok {
				t.Errorf("閉じたあとの改名の結果が処理された")
			}
		}
		if got := h.core.Settings().Scenes.Standby; got != "S1" {
			t.Errorf("待機 = %q, want S1（S2 は適用されない）", got)
		}
	})
	t.Run("Run の終わりで、列に残った通常入力は ErrStopped で放される", func(t *testing.T) {
		h := newHarness(t)
		// Run を始める前に入れてから、取り消し済みの ctx で Run を回す
		r, err := h.core.EnqueueSettings(standbyChange("S1"))
		if err != nil {
			t.Fatal(err)
		}
		h.cancel()
		h.start()
		got := recvErr(t, r)
		if got != nil && !errors.Is(got, ErrStopped) {
			t.Errorf("返信 = %v, want nil か ErrStopped（ハングしない）", got)
		}
		select {
		case <-h.runDone:
		case <-time.After(wait):
			t.Fatalf("Run が戻らない")
		}
		if _, err := h.core.EnqueueSettings(standbyChange("S2")); !errors.Is(err, ErrStopped) {
			t.Errorf("Run のあとの投入 = %v, want ErrStopped", err)
		}
	})
	t.Run("改名の結果は同じ列に入り、通常保存との順を保つ（受信枠の契約）", func(t *testing.T) {
		h := newHarness(t)
		h.core.EnqueueSettings(standbyChange("S1"))                                                                        //nolint:errcheck
		h.core.EnqueueRenameResult(RenameResult{ID: 1, Outcome: RenameWritten, Names: settings.SceneNames{Standby: "S1"}}) //nolint:errcheck
		h.core.EnqueueSettings(standbyChange("S2"))                                                                        //nolint:errcheck
		h.core.EnqueueRenameResult(RenameResult{ID: 2, Outcome: RenameLater})                                              //nolint:errcheck
		h.start()
		var order []string
		deadline := time.After(wait)
		for len(order) < 5 {
			select {
			case v := <-h.seen:
				switch e := v.(type) {
				case switcher.ScenesConfigured:
					order = append(order, "S:"+e.Standby)
				case RenameResult:
					order = append(order, "R"+string(rune('0'+e.ID)))
				}
			case <-deadline:
				t.Fatalf("入力が届かない: %v", order)
			}
		}
		// 書けた結果は名前を取り入れて ScenesConfigured も出す（SI-17）。id の合わない結果（R2）は何も出さない
		if want := []string{"S:S1", "R1", "S:S1", "S:S2", "R2"}; !slices.Equal(order, want) {
			t.Errorf("順 = %v, want %v", order, want)
		}
	})
}
