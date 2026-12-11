package core

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/teru358/irl-live-keeper/internal/switcher"
)

// SI-10: お知らせの保存（NT-02・16・17・21）。時計は fakeTimers、ディスクは fsProbe で差し替え、sleep に頼らない。

// ---- 偽の時計 ----

type fakeTimer struct {
	d       time.Duration
	c       chan time.Time
	stopped atomic.Bool
}

func (f *fakeTimer) fire() { f.c <- time.Time{} }

// fakeTimers は作られたタイマーを、作られた順にチャネルで知らせる。
type fakeTimers struct{ ch chan *fakeTimer }

func newFakeTimers() *fakeTimers { return &fakeTimers{ch: make(chan *fakeTimer, 1000)} }

func (f *fakeTimers) timer(d time.Duration) (<-chan time.Time, func()) {
	ft := &fakeTimer{d: d, c: make(chan time.Time, 1)}
	f.ch <- ft
	return ft.c, func() { ft.stopped.Store(true) }
}

// next は次に作られたタイマー。
func (f *fakeTimers) next(t *testing.T) *fakeTimer {
	t.Helper()
	select {
	case ft := <-f.ch:
		return ft
	case <-time.After(wait):
		t.Fatalf("タイマーが作られない")
		return nil
	}
}

// nextOf は duration が d のタイマーまで読み進める（途中のタイマーは skip に渡す）。
func (f *fakeTimers) nextOf(t *testing.T, d time.Duration, skip func(*fakeTimer)) *fakeTimer {
	t.Helper()
	for {
		ft := f.next(t)
		if ft.d == d {
			return ft
		}
		if skip != nil {
			skip(ft)
		}
	}
}

// ---- 偽のファイル操作 ----

// fsProbe は実際のファイル操作を包み、書き込みと置き換えを知らせ、失敗や停止を差し込む。
type fsProbe struct {
	noticesFS
	failWrite  atomic.Bool
	failRename atomic.Bool
	mu         sync.Mutex
	renamed    []string // 置き換えた中身（版の印）
	attempts   atomic.Int64
	// beforeTemp は CreateTemp の前、beforeRename は Rename の前に呼ぶ（nil なら何もしない）。名前に世代 -gN- が入る
	beforeTemp   func(dir, pattern string)
	beforeRename func(from, to string)
	renameSig    chan struct{}
}

func newFSProbe() *fsProbe {
	p := &fsProbe{noticesFS: osNoticesFS(), renameSig: make(chan struct{}, 1000)}
	base := osNoticesFS()
	p.noticesFS.CreateTemp = func(dir, pattern string) (noticeTmpFile, error) {
		p.attempts.Add(1)
		if p.beforeTemp != nil {
			p.beforeTemp(dir, pattern)
		}
		f, err := base.CreateTemp(dir, pattern)
		if err != nil {
			return nil, err
		}
		return &probeFile{noticeTmpFile: f, p: p}, nil
	}
	p.noticesFS.Rename = func(from, to string) error {
		if p.beforeRename != nil {
			p.beforeRename(from, to)
		}
		if p.failRename.Load() {
			return errors.New("rename denied")
		}
		if !strings.HasSuffix(to, ".broken") {
			b, _ := os.ReadFile(from)
			p.mu.Lock()
			p.renamed = append(p.renamed, string(b))
			p.mu.Unlock()
		}
		err := base.Rename(from, to)
		if err == nil && !strings.HasSuffix(to, ".broken") {
			p.renameSig <- struct{}{}
		}
		return err
	}
	return p
}

type probeFile struct {
	noticeTmpFile
	p *fsProbe
}

func (f *probeFile) Write(b []byte) (int, error) {
	if f.p.failWrite.Load() {
		return 0, errors.New("disk full")
	}
	return f.noticeTmpFile.Write(b)
}

func (p *fsProbe) renames() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Clone(p.renamed)
}

func (p *fsProbe) waitRename(t *testing.T) {
	t.Helper()
	select {
	case <-p.renameSig:
	case <-time.After(wait):
		t.Fatalf("置き換えが起きない")
	}
}

// markFile は、latest だけに印を持つ最小の全量。
func markFile(rev uint64) *noticesFile {
	return &noticesFile{Version: noticesFileVersion, Latest: rev, Events: []fileEvent{}, Conditions: []fileCond{}}
}

func latestOf(t *testing.T, content string) uint64 {
	t.Helper()
	st, err := parseNotices([]byte(content))
	if err != nil {
		t.Fatalf("読めない: %v\n%s", err, content)
	}
	return st.latest
}

type logBuf struct {
	mu sync.Mutex
	b  strings.Builder
}

func (l *logBuf) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}
func (l *logBuf) String() string { l.mu.Lock(); defer l.mu.Unlock(); return l.b.String() }

func testLog(w io.Writer) *slog.Logger {
	return slog.New(slog.NewTextHandler(w, &slog.HandlerOptions{Level: slog.LevelDebug}))
}

// persisterFor は世代を1つ登録した store と persister（run は始めない）。
func persisterFor(t *testing.T, fs *fsProbe, ft *fakeTimers, w io.Writer) (*NoticesStore, *noticesPersister, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "state", "notices.json")
	store := newNoticesStore(fs.noticesFS)
	g := store.register(markFile(0), 0, false)
	timing := noticesTiming{interval: time.Second, retry: 5 * time.Second, finalLimit: 2 * time.Second, timer: ft.timer}
	return store, newNoticesPersister(store, path, g, testLog(w), timing), path
}

func TestNT02AtomicWrite(t *testing.T) {
	t.Run("NT-02 書き込みの途中で失敗しても旧内容を失わず、一時ファイルを残さない", func(t *testing.T) {
		for _, mode := range []string{"write", "rename"} {
			fs := newFSProbe()
			store, _, path := persisterFor(t, fs, newFakeTimers(), io.Discard)
			if err := store.commit(path, genRev{gen: 1, rev: 1}, markFile(1)); err != nil {
				t.Fatal(err)
			}
			fs.failWrite.Store(mode == "write")
			fs.failRename.Store(mode == "rename")
			if err := store.commit(path, genRev{gen: 1, rev: 2}, markFile(2)); err == nil {
				t.Fatalf("%s: 失敗のはずが成功した", mode)
			}
			b, _ := os.ReadFile(path)
			if latestOf(t, string(b)) != 1 {
				t.Errorf("%s: 旧内容を失った: %s", mode, b)
			}
			entries, _ := os.ReadDir(filepath.Dir(path))
			if len(entries) != 1 {
				t.Errorf("%s: 一時ファイルが残った: %v", mode, entries)
			}
		}
	})
}

func TestNT17Persister(t *testing.T) {
	t.Run("NT-17 通常は1秒に1回以下で、最新の版へ収束する", func(t *testing.T) {
		fs, ft := newFSProbe(), newFakeTimers()
		store, p, _ := persisterFor(t, fs, ft, io.Discard)
		go p.run()
		t.Cleanup(p.stop)
		p.submit(markFile(1), 1)
		fs.waitRename(t)
		gate := ft.nextOf(t, time.Second, nil) // 書き始めに、次まで1秒の間隔の待ちが作られる
		p.submit(markFile(2), 2)
		p.submit(markFile(3), 3)
		gate.fire()
		fs.waitRename(t)
		// 間の版 2 は書かれず、1 と 3 だけ
		got := fs.renames()
		if len(got) != 2 || latestOf(t, got[0]) != 1 || latestOf(t, got[1]) != 3 {
			t.Errorf("置き換えた版 = %d件 %v, want 1 のあと 3", len(got), got)
		}
		eventually(t, "最新まで書いて dirty が下りる", func() bool {
			store.mu.Lock()
			defer store.mu.Unlock()
			return !store.dirty
		})
	})
	t.Run("NT-17 失敗は5秒後に再試行し、回復すると警告を消す。再試行の間に来た版は待つ", func(t *testing.T) {
		fs, ft := newFSProbe(), newFakeTimers()
		store, p, _ := persisterFor(t, fs, ft, io.Discard)
		fs.failWrite.Store(true)
		go p.run()
		t.Cleanup(p.stop)
		p.submit(markFile(1), 1)
		// 失敗の待ちは retry（5秒）
		retry := ft.nextOf(t, 5*time.Second, nil)
		if !store.failing.Load() {
			t.Errorf("失敗の警告が立たない")
		}
		fs.failWrite.Store(false)
		p.submit(markFile(2), 2)
		retry.fire()
		fs.waitRename(t)
		got := fs.renames()
		if len(got) != 1 || latestOf(t, got[0]) != 2 {
			t.Errorf("回復後は最新の版 2 を書く: %v", got)
		}
		eventually(t, "回復して警告が消える", func() bool { return !store.failing.Load() })
	})
	t.Run("NT-17 最終保存: 失敗が続いても合計の上限で戻り、Error のログは1行", func(t *testing.T) {
		fs, ft, lb := newFSProbe(), newFakeTimers(), &logBuf{}
		_, p, _ := persisterFor(t, fs, ft, lb)
		fs.failWrite.Store(true)
		go p.run()
		done := make(chan bool, 1)
		go func() { done <- p.final(markFile(7), 7) }()
		// 失敗のあとの短い待ち（上限/8）を2回流すと再試行が起き、3回目の失敗でまた待ちが作られる
		var limit *fakeTimer
		backoffs := 0
		for limit == nil || backoffs < 3 {
			ft := ft.next(t)
			switch ft.d {
			case 2 * time.Second:
				limit = ft
			case 250 * time.Millisecond:
				if backoffs++; backoffs <= 2 {
					ft.fire()
				}
			}
		}
		if n := fs.attempts.Load(); n != 3 {
			t.Errorf("書き込みの試行 = %d回, want 3（数回の再試行）", n)
		}
		limit.fire()
		select {
		case ok := <-done:
			if ok {
				t.Errorf("書けないのに成功を返した")
			}
		case <-time.After(wait):
			t.Fatalf("上限で戻らない")
		}
		if n := strings.Count(lb.String(), "level=ERROR"); n != 1 {
			t.Errorf("Error ログ = %d行, want 1:\n%s", n, lb.String())
		}
	})
	t.Run("NT-17 最終保存: 書き込みが固まっても上限で戻る。固まった旧書き込みが戻っても新世代を巻き戻さない", func(t *testing.T) {
		fs, ft := newFSProbe(), newFakeTimers()
		store, p, path := persisterFor(t, fs, ft, io.Discard)
		stuck, release := make(chan struct{}), make(chan struct{})
		var once sync.Once
		fs.beforeRename = func(from, to string) {
			if strings.HasSuffix(to, ".broken") || !strings.Contains(from, "-g1-") {
				return
			}
			once.Do(func() { close(stuck) })
			<-release // 古い世代の置き換えが固まる
		}
		go p.run()
		done := make(chan bool, 1)
		go func() { done <- p.final(markFile(5), 5) }()
		<-stuck
		ft.nextOf(t, 2*time.Second, nil).fire()
		select {
		case ok := <-done:
			if ok {
				t.Errorf("固まったのに成功を返した")
			}
		case <-time.After(wait):
			t.Fatalf("固まった書き込みに引きずられて戻らない")
		}
		// 新しい世代が受け付けられ、先に保存を終える（直列化のため、旧の置き換えが終わるのを待ってから）
		g2 := store.register(markFile(10), 10, true)
		newDone := make(chan error, 1)
		go func() { newDone <- store.commit(path, g2, markFile(10)) }()
		close(release) // 旧が戻る
		if err := <-newDone; err != nil {
			t.Fatal(err)
		}
		b, _ := os.ReadFile(path)
		if latestOf(t, string(b)) != 10 {
			t.Errorf("旧世代の遅れた書き込みが新世代を巻き戻した: %s", b)
		}
	})
	t.Run("NT-17 最終保存: 保存済み（dirty なし）でも、存在確認が固まれば上限で戻る（固まりが解けるより前に）", func(t *testing.T) {
		fs, ft, lb := newFSProbe(), newFakeTimers(), &logBuf{}
		inStat, release := make(chan struct{}), make(chan struct{})
		var once sync.Once
		fs.noticesFS.Exists = func(string) (bool, error) {
			once.Do(func() { close(inStat) })
			<-release
			return true, nil
		}
		_, p, _ := persisterFor(t, fs, ft, lb)
		t.Cleanup(func() { close(release) })
		go p.run()
		done := make(chan bool, 1)
		go func() { done <- p.final(markFile(0), 0) }()
		<-inStat
		ft.nextOf(t, 2*time.Second, nil).fire()
		select {
		case ok := <-done:
			if ok {
				t.Errorf("確認できないのに成功を返した")
			}
		case <-time.After(wait):
			t.Fatalf("存在確認に引きずられて、上限で戻らない")
		}
		if n := strings.Count(lb.String(), "level=ERROR"); n != 1 {
			t.Errorf("Error ログ = %d行, want 1:\n%s", n, lb.String())
		}
	})
}

// SI-10 の残り（SI-16 で足した）: 最終保存の存在確認が、上限のあとに戻っても、次の世代の保存を変えない。
func TestNT17StaleExistenceCheck(t *testing.T) {
	for _, tc := range []struct {
		name   string
		exists bool
	}{{"存在する", true}, {"消えている", false}} {
		t.Run("NT-17 上限のあとに存在確認が戻っても次の世代の保存を変えない（"+tc.name+"）", func(t *testing.T) {
			fs, ft, lb := newFSProbe(), newFakeTimers(), &logBuf{}
			inStat, release := make(chan struct{}), make(chan struct{})
			var once sync.Once
			workerDone := make(chan struct{})
			fs.noticesFS.Exists = func(string) (bool, error) {
				once.Do(func() { close(inStat) })
				<-release
				return tc.exists, nil
			}
			store, p, path := persisterFor(t, fs, ft, lb)
			p.existsDone = func() { close(workerDone) }
			go p.run()
			done := make(chan bool, 1)
			go func() { done <- p.final(markFile(0), 0) }()
			<-inStat
			// 先に上限を鳴らして、旧世代の最終保存を諦めさせる。そのあとで存在確認を戻す
			ft.nextOf(t, 2*time.Second, nil).fire()
			if ok := <-done; ok {
				t.Fatalf("確認できないのに成功を返した")
			}
			g2 := store.register(markFile(10), 10, true)
			close(release)
			<-workerDone // 旧世代の存在確認の worker が全部終わってから確かめる
			// 次の世代の全量・dirty・ファイルは、旧世代の処理で変わらない
			store.mu.Lock()
			latest, rev, dirty := store.latest, store.latestRev, store.dirty
			store.mu.Unlock()
			if latest == nil || latest.Latest != 10 || rev != 10 || !dirty {
				t.Errorf("次の世代の全量が変わった: latest=%+v rev=%d dirty=%v", latest, rev, dirty)
			}
			if _, err := os.Stat(path); err == nil {
				t.Errorf("旧世代の処理がファイルを作った")
			}
			// 次の世代は、自分の全量を最後まで保存できる
			p2 := newNoticesPersister(store, path, g2, testLog(io.Discard), noticesTiming{interval: time.Second, retry: 5 * time.Second, finalLimit: 2 * time.Second, timer: ft.timer})
			go p2.run()
			if !p2.final(markFile(10), 10) {
				t.Fatalf("次の世代の最終保存が失敗した")
			}
			b, err := os.ReadFile(path)
			if err != nil || latestOf(t, string(b)) != 10 {
				t.Errorf("次の世代の保存の中身: %s (%v)", b, err)
			}
			if n := strings.Count(lb.String(), "level=ERROR"); n != 1 {
				t.Errorf("旧世代の Error ログ = %d行, want 1", n)
			}
		})
	}
}

func TestNT16Generations(t *testing.T) {
	t.Run("NT-16 受付のあとに着いた旧世代の要求は捨てる（置き換えず、一時ファイルも残さない）", func(t *testing.T) {
		fs := newFSProbe()
		store, _, path := persisterFor(t, fs, newFakeTimers(), io.Discard)
		parked, release := make(chan struct{}), make(chan struct{})
		fs.beforeTemp = func(dir, pattern string) {
			if strings.Contains(pattern, "-g1-") {
				close(parked)
				<-release // 旧世代の書き込みが、一時ファイルを作る前で遅れる
			}
		}
		oldDone := make(chan error, 1)
		go func() { oldDone <- store.commit(path, genRev{gen: 1, rev: 3}, markFile(3)) }()
		<-parked
		g2 := store.register(markFile(10), 10, true)
		if err := store.commit(path, g2, markFile(10)); err != nil {
			t.Fatal(err)
		}
		close(release)
		if err := <-oldDone; !errors.Is(err, errNoticesStale) {
			t.Errorf("旧世代の戻り = %v, want errNoticesStale", err)
		}
		b, _ := os.ReadFile(path)
		if latestOf(t, string(b)) != 10 {
			t.Errorf("新世代の保存を巻き戻した: %s", b)
		}
		if entries, _ := os.ReadDir(filepath.Dir(path)); len(entries) != 1 {
			t.Errorf("一時ファイルが残った: %v", entries)
		}
	})
	t.Run("NT-16 受付より前に置き換えを始めた旧世代が遅れて終わっても、新世代の置き換えはその後になる", func(t *testing.T) {
		fs := newFSProbe()
		store, _, path := persisterFor(t, fs, newFakeTimers(), io.Discard)
		inRename, release := make(chan struct{}), make(chan struct{})
		g2started := make(chan struct{})
		var once, once2 sync.Once
		var oldDone, overtook atomic.Bool
		fs.beforeTemp = func(dir, pattern string) {
			if strings.Contains(pattern, "-g2-") {
				once2.Do(func() { close(g2started) })
			}
		}
		fs.beforeRename = func(from, to string) {
			switch {
			case strings.Contains(from, "-g1-"):
				once.Do(func() { close(inRename) })
				<-release
				oldDone.Store(true)
			case strings.Contains(from, "-g2-"):
				if !oldDone.Load() {
					overtook.Store(true) // 旧の置き換えが終わる前に、新が置き換えに入った
				}
			}
		}
		oldErr := make(chan error, 1)
		go func() { oldErr <- store.commit(path, genRev{gen: 1, rev: 3}, markFile(3)) }()
		<-inRename // 旧は commit の区間の中（世代・revision の確認は済んでいる）
		registered := make(chan genRev, 1)
		go func() { registered <- store.register(markFile(10), 10, true) }()
		var g2 genRev
		select {
		case g2 = <-registered: // 世代の受付は commit に待たされない
		case <-time.After(wait):
			t.Fatalf("世代の受付が、固まった旧の置き換えに待たされた")
		}
		newErr := make(chan error, 1)
		go func() { newErr <- store.commit(path, g2, markFile(10)) }()
		<-g2started
		// 新は一時ファイルを書き終えて commit の直列化を待つはず。置き換えに入ってしまうなら、短い間に入る
		for i := 0; i < 5000 && !overtook.Load(); i++ {
			runtime.Gosched()
		}
		if overtook.Load() {
			t.Fatalf("旧の置き換えが終わる前に、新世代が置き換えに入った（直列化されていない）")
		}
		close(release)
		if err := <-oldErr; err != nil {
			t.Fatal(err)
		}
		if err := <-newErr; err != nil {
			t.Fatal(err)
		}
		got := fs.renames()
		if len(got) != 2 || latestOf(t, got[0]) != 3 || latestOf(t, got[1]) != 10 {
			t.Errorf("置き換えの順 = %v, want 旧(3)のあとに新(10)", got)
		}
		b, _ := os.ReadFile(path)
		if latestOf(t, string(b)) != 10 {
			t.Errorf("最終 = %s", b)
		}
	})
	t.Run("NT-16 保存に失敗しても、メモリの全量（番号・既読・保留の条件）が次の core に続く。復旧後の Run で書ける", func(t *testing.T) {
		fs, ft, lb := newFSProbe(), newFakeTimers(), &logBuf{}
		path := noticesFileIn(t)
		store := newNoticesStore(fs.noticesFS)
		fs.failWrite.Store(true)
		timing := withNoticesTiming(time.Second, 5*time.Second, 2*time.Second, ft.timer)
		h1 := newHarness(t, withNoticesPath(path), withNoticesStore(store), timing, withLogWriter(lb), func(_ *switcher.Config, d *Deps) { d.sceneNotes = goneWhenMatch })
		h1.start()
		h1.connectIn(testCollection)
		h1.settle()
		s := h1.waitSnap("シーン", func(s Snapshot) bool { return len(s.Notices.Items) == 1 })
		id := s.Notices.Items[0].ID
		h1.core.addEventViaLoop(t, h1) // 書けない間にもできごとが増える
		if err := h1.core.SeenNotices(context.Background(), 2); err != nil {
			t.Fatal(err)
		}
		before := h1.core.Snapshot().Notices
		h1.cancel() // 通常の終了。最後の保存が上限まで失敗する
		go func() {
			limit := ft.nextOf(t, 2*time.Second, nil)
			limit.fire()
		}()
		select {
		case <-h1.runDone:
		case <-time.After(wait):
			t.Fatalf("上限で Run が戻らない")
		}
		if n := strings.Count(lb.String(), "level=ERROR"); n != 1 {
			t.Errorf("Error ログ = %d行, want 1", n)
		}
		if _, err := os.Stat(path); err == nil {
			t.Fatalf("書けないはずなのにファイルがある")
		}
		// ディスクが戻る。次の core はメモリの全量から始まり、番号と既読が戻らない
		fs.failWrite.Store(false)
		h2 := newHarness(t, withNoticesPath(path), withNoticesStore(store), timing, func(_ *switcher.Config, d *Deps) { d.sceneNotes = goneWhenMatch })
		n := h2.core.Snapshot().Notices
		if n.Latest != before.Latest || n.Seen != before.Seen {
			t.Errorf("引き継ぎ = latest %d seen %d, want %d / %d", n.Latest, n.Seen, before.Latest, before.Seen)
		}
		h2.start()
		h2.connectIn(testCollection)
		h2.settle()
		s = h2.waitSnap("シーン", func(s Snapshot) bool { return len(s.Notices.Items) == 2 })
		found := false
		for _, it := range s.Notices.Items {
			found = found || it.ID == id
		}
		if !found {
			t.Errorf("保留の条件が元の番号 %d で戻らない: %v", id, ids(s.Notices))
		}
		// 引き継いだ未保存の全量が、新しい世代で書ける（旧世代の遅れた書き込みが先に着いても、新世代が後で置き換える）
		eventually(t, "引き継いだ全量が書ける", func() bool {
			b, err := os.ReadFile(path)
			if err != nil {
				return false
			}
			st, err := parseNotices(b)
			return err == nil && st.latest == before.Latest && st.seen == before.Seen
		})
	})
	t.Run("NT-16 通常の終了で最終の revision を書き、起動し直した core が同じ番号と既読を読む", func(t *testing.T) {
		path := noticesFileIn(t)
		h1 := newHarness(t, withNoticesPath(path), withCollection(""))
		h1.start()
		h1.core.addEventViaLoop(t, h1)
		if err := h1.core.SeenNotices(context.Background(), 1); err != nil {
			t.Fatal(err)
		}
		h1.core.addEventViaLoop(t, h1) // 既読の直後、保存の直前のできごと
		want := h1.core.Snapshot().Notices
		h1.cancel()
		<-h1.runDone
		h2 := newHarness(t, withNoticesPath(path), withCollection(""))
		got := h2.core.Snapshot().Notices
		if got.Latest != want.Latest || got.Seen != want.Seen || !slices.Equal(ids(got), ids(want)) {
			t.Errorf("再起動後 = %+v, want %+v", got, want)
		}
	})
}

func TestNT21FileLoss(t *testing.T) {
	t.Run("NT-21 稼働中にファイルを消されても、次の保存で全量を復元する", func(t *testing.T) {
		fs := newFSProbe()
		path := noticesFileIn(t)
		h := newHarness(t, withNoticesPath(path), withNoticesFS(fs.noticesFS), withNoticesTiming(time.Millisecond, time.Millisecond, 0, nil))
		h.start()
		h.core.addEventViaLoop(t, h)
		fs.waitRename(t)
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
		h.core.addEventViaLoop(t, h)
		fs.waitRename(t)
		if st := readNotices(t, path); st.latest != 2 || len(st.events) != 2 {
			t.Errorf("全量を復元できない: %+v", st)
		}
	})
	t.Run("NT-21 変化がなくても、最後の保存でファイルの欠落を見て再作成する", func(t *testing.T) {
		fs := newFSProbe()
		path := noticesFileIn(t)
		h := newHarness(t, withNoticesPath(path), withNoticesFS(fs.noticesFS), withNoticesTiming(time.Millisecond, time.Millisecond, 0, nil))
		h.start()
		h.core.addEventViaLoop(t, h)
		fs.waitRename(t)
		os.Remove(path)
		h.cancel()
		<-h.runDone
		if st := readNotices(t, path); st.latest != 1 {
			t.Errorf("最後の保存で再作成できない: %+v", st)
		}
	})
	t.Run("NT-21 Run していない core（New だけ）は、worker も保存も世代の登録もしない", func(t *testing.T) {
		fs := newFSProbe()
		path := noticesFileIn(t)
		store := newNoticesStore(fs.noticesFS)
		h := newHarness(t, withNoticesPath(path), withNoticesStore(store), withCollection(""))
		h.direct()
		if store.gen != 0 || h.core.noticePers != nil || fs.attempts.Load() != 0 {
			t.Errorf("New だけなのに世代 %d / persister %v / 書き込み %d", store.gen, h.core.noticePers, fs.attempts.Load())
		}
		if _, err := os.Stat(path); err == nil {
			t.Errorf("New だけでファイルを書いた")
		}
	})
}

// eventually は cond が真になるまで、譲りながら待つ（固定の sleep を使わない。上限つき）。
func eventually(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(wait)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("%s にならない", what)
		}
		runtime.Gosched()
	}
}

func withLogWriter(w io.Writer) option {
	return func(_ *switcher.Config, d *Deps) { d.Log = testLog(w) }
}
