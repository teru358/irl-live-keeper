package app

import (
	"context"
	"errors"
	"net/http"
	"path/filepath"
	"testing"

	"github.com/teru358/irl-live-keeper/internal/core"
	"github.com/teru358/irl-live-keeper/internal/i18n"
	"github.com/teru358/irl-live-keeper/internal/web"
)

// SI-10: お知らせの app への配線（保存の入れ物を App が1つ持って全世代へ渡す。既読の API を世代の backend が転送する）。

type seenSpy struct {
	web.Backend
	upto []uint64
	err  error
}

func (s *seenSpy) SeenNotices(_ context.Context, upto uint64) error {
	s.upto = append(s.upto, upto)
	return s.err
}

func TestNT15pageBackendは既読をcoreへ転送する(t *testing.T) {
	spy := &seenSpy{}
	b := &pageBackend{Backend: spy}
	if err := b.SeenNotices(context.Background(), 7); err != nil || len(spy.upto) != 1 || spy.upto[0] != 7 {
		t.Fatalf("転送: err=%v upto=%v", err, spy.upto)
	}
	spy.err = errors.New("boom")
	if err := b.SeenNotices(context.Background(), 8); !errors.Is(err, spy.err) {
		t.Errorf("core の失敗をそのまま返す: %v", err)
	}
	// SeenNotices を持たない Backend は、停止中と同じ（web が 503 にする）
	plain := &pageBackend{Backend: struct{ web.Backend }{}}
	if err := plain.SeenNotices(context.Background(), 1); !errors.Is(err, core.ErrStopped) {
		t.Errorf("未対応の Backend = %v, want ErrStopped", err)
	}
	// web が見つけられる口（optional interface）として公開されている
	var _ interface {
		SeenNotices(context.Context, uint64) error
	} = b
}

func TestNT16App保存の入れ物を全世代へ渡す(t *testing.T) {
	f := newFailureFixture(t)
	var deps []core.Deps
	orig := f.a.deps.newCore
	f.a.deps.newCore = func(d core.Deps) coreRunner { deps = append(deps, d); return orig(d) }
	second := &failureHTTP{generationHTTP: generationHTTP{make(chan struct{}), make(chan struct{}), f.r}, serveError: http.ErrServerClosed}
	n := 0
	f.a.deps.newHTTP = func(coreRunner, string, i18n.Lang) servingHTTP {
		n++
		if n == 1 {
			return f.h
		}
		return second
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan int, 1)
	go func() { done <- f.a.run(ctx) }()
	<-f.h.started
	for _, p := range f.parts {
		<-p.started
	}
	waitApplyState(t, f.a, ApplyApplied)
	if err := f.a.Restart(); err != nil {
		t.Fatal(err)
	}
	<-second.started
	cancel()
	if code := <-done; code != 0 {
		t.Fatal(code)
	}
	if len(deps) != 2 {
		t.Fatalf("世代 = %d, want 2", len(deps))
	}
	want := filepath.Join(f.a.opts.BaseDir, "state", "notices.json")
	for i, d := range deps {
		if d.NoticesPath != want {
			t.Errorf("世代%d の NoticesPath = %q, want %q", i, d.NoticesPath, want)
		}
		if d.NoticesStore == nil || d.NoticesStore != f.a.noticesStore || d.NoticesStore != deps[0].NoticesStore {
			t.Errorf("世代%d の保存の入れ物が、App が持つ1つではない", i)
		}
	}
}

// BW-T14（app 側）: 再起動して反映をまたいで、記録の保存の入れ物と置き場所は同じ（記録が続く）。
func TestBWT14App記録の入れ物を全世代へ渡す(t *testing.T) {
	f := newFailureFixture(t)
	var deps []core.Deps
	orig := f.a.deps.newCore
	f.a.deps.newCore = func(d core.Deps) coreRunner { deps = append(deps, d); return orig(d) }
	second := &failureHTTP{generationHTTP: generationHTTP{make(chan struct{}), make(chan struct{}), f.r}, serveError: http.ErrServerClosed}
	n := 0
	f.a.deps.newHTTP = func(coreRunner, string, i18n.Lang) servingHTTP {
		n++
		if n == 1 {
			return f.h
		}
		return second
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan int, 1)
	go func() { done <- f.a.run(ctx) }()
	<-f.h.started
	for _, p := range f.parts {
		<-p.started
	}
	waitApplyState(t, f.a, ApplyApplied)
	if err := f.a.Restart(); err != nil {
		t.Fatal(err)
	}
	<-second.started
	cancel()
	if code := <-done; code != 0 {
		t.Fatal(code)
	}
	if len(deps) != 2 {
		t.Fatalf("世代 = %d, want 2", len(deps))
	}
	want := filepath.Join(f.a.opts.BaseDir, "state", "scene-ids.json")
	for i, d := range deps {
		if d.SceneIDsPath != want {
			t.Errorf("世代%d の SceneIDsPath = %q, want %q", i, d.SceneIDsPath, want)
		}
		if d.SceneIDsStore == nil || d.SceneIDsStore != f.a.sceneIDsStore || d.SceneIDsStore != deps[0].SceneIDsStore {
			t.Errorf("世代%d の記録の入れ物が、App が持つ1つではない", i)
		}
	}
}
