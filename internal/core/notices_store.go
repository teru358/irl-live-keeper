package core

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/teru358/irl-live-keeper/internal/i18n"
)

// notices.json の保存（SI-10。表 §1・§5）。
//   - NoticesStore は app が1つ持つ、世代（core）をまたぐ保存の入れ物。未保存の最新の全量、最後に受け付けた世代、
//     revision、commit の直列化を持つ。
//   - noticesPersister は Run が持つ、1世代ぶんの書き込みの管理（1本の worker に書かせる）。

const (
	// defaultNoticesInterval は通常の保存の間隔（最大1秒に1回）。
	defaultNoticesInterval = time.Second
	// defaultNoticesRetry は保存に失敗したときの再試行の間隔。
	defaultNoticesRetry = 5 * time.Second
	// defaultNoticesFinalLimit は止めるときの最後の保存の合計の上限（進行中の書き込みの待ちを含む）。
	defaultNoticesFinalLimit = 2 * time.Second
)

// errNoticesStale は、より新しい世代が受け付けられたあとの書き込み（遅れて着いた古い要求）。捨てる。
var errNoticesStale = errors.New("notices write is from an old generation")

// noticeTmpFile は書き込み用の一時ファイル（試験で差し替える）。
type noticeTmpFile interface {
	Name() string
	Write([]byte) (int, error)
	Sync() error
	Close() error
}

// noticesFS はファイル操作（試験で、途中で止める・失敗させるために差し替える）。
type noticesFS struct {
	ReadFile   func(string) ([]byte, error)
	Exists     func(string) (bool, error)
	MkdirAll   func(string, os.FileMode) error
	CreateTemp func(dir, pattern string) (noticeTmpFile, error)
	Rename     func(from, to string) error
	Remove     func(string) error
}

func osNoticesFS() noticesFS {
	return noticesFS{
		ReadFile: os.ReadFile,
		Exists: func(p string) (bool, error) {
			_, err := os.Stat(p)
			if errors.Is(err, os.ErrNotExist) {
				return false, nil
			}
			return err == nil, err
		},
		MkdirAll:   os.MkdirAll,
		CreateTemp: func(dir, pattern string) (noticeTmpFile, error) { return os.CreateTemp(dir, pattern) },
		Rename:     os.Rename,
		Remove:     os.Remove,
	}
}

// NoticesStore は世代をまたぐ notices.json の保存の入れ物。app が1つ作り、Deps.NoticesStore で全世代に渡す。
//   - 世代の登録・未保存の全量の引き渡しは、短い状態の mutex（mu）だけで行う。ディスクの書き込みを待たない。
//   - commit（名前の置き換え）は commitMu で直列にし、置き換える直前に世代と revision をもう一度確かめる。
//     古い世代の要求は捨て、新しい世代の保存を巻き戻さない。
type NoticesStore struct {
	fs noticesFS

	mu           sync.Mutex
	gen          uint64       // 最後に受け付けた世代
	latest       *noticesFile // 最新の全量（未保存を含む）
	latestRev    uint64       // latest の revision
	dirty        bool         // latest がまだファイルに入っていない
	committedRev uint64       // 今の世代で最後に置き換えた revision
	failing      atomic.Bool  // 最後の書き込みが失敗した（status の警告用）
	commitMu     sync.Mutex   // 置き換えの直列化
}

// NewNoticesStore は実際のファイルを使う保存の入れ物を作る。
func NewNoticesStore() *NoticesStore { return newNoticesStore(osNoticesFS()) }

func newNoticesStore(fs noticesFS) *NoticesStore { return &NoticesStore{fs: fs} }

// genRev は書き込み要求の世代と revision。
type genRev struct {
	gen, rev uint64
}

// take は New のための読み込み。未保存の最新の全量があれば、ファイルよりそれを優先して返す（dirty を引き継ぐ）。
func (s *NoticesStore) take() (f *noticesFile, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.dirty && s.latest != nil {
		return s.latest, true
	}
	return nil, false
}

// register は Run の開始で世代を受け付け、最新の全量を同期的に引き渡す（ディスクを待たない）。
func (s *NoticesStore) register(f *noticesFile, rev uint64, dirty bool) genRev {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.gen++
	s.committedRev = 0
	s.latest, s.latestRev, s.dirty = f, rev, dirty
	return genRev{gen: s.gen, rev: rev}
}

// submit は今の世代の最新の全量を渡す。古い世代の要求は無視する。
func (s *NoticesStore) submit(g genRev, f *noticesFile) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if g.gen != s.gen {
		return
	}
	s.latest, s.latestRev, s.dirty = f, g.rev, true
}

// current は、置き換えてよい要求か（今の世代で、すでに置き換えた revision より古くない）。
func (s *NoticesStore) current(g genRev) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return g.gen == s.gen && g.rev >= s.committedRev
}

// isDirty は、未保存の中身があるか。
func (s *NoticesStore) isDirty() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.dirty
}

// fileMissing は、ファイルが消えているか（存在確認は固まりうるので、鍵の外で呼ぶ）。
func (s *NoticesStore) fileMissing(path string) bool {
	ok, err := s.fs.Exists(path)
	return err == nil && !ok
}

// commit は全量 f を path に書く。一時ファイルへ全量を書き、Sync、Close のあと、commitMu の中で世代と revision を
// もう一度確かめて置き換える。一時ファイルの書き込みは commitMu の外（固まっても新しい世代の受け付けを止めない）。
func (s *NoticesStore) commit(path string, g genRev, f *noticesFile) error {
	data := encodeNotices(f)
	dir := filepath.Dir(path)
	if err := s.fs.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := s.fs.CreateTemp(dir, fmt.Sprintf(".notices-g%d-*.tmp", g.gen))
	if err != nil {
		return err
	}
	name := tmp.Name()
	_, werr := tmp.Write(data)
	if werr == nil {
		werr = tmp.Sync()
	}
	if cerr := tmp.Close(); werr == nil {
		werr = cerr
	}
	if werr != nil {
		_ = s.fs.Remove(name)
		return werr
	}
	s.commitMu.Lock()
	defer s.commitMu.Unlock()
	if !s.current(g) {
		_ = s.fs.Remove(name)
		return errNoticesStale
	}
	if err := s.fs.Rename(name, path); err != nil {
		_ = s.fs.Remove(name)
		return err
	}
	s.mu.Lock()
	if g.gen == s.gen {
		s.committedRev = g.rev
		if s.latestRev == g.rev {
			s.dirty = false
		}
	}
	s.mu.Unlock()
	return nil
}

// load は New のための読み込み。未保存の全量があればそれを使い（dirty を引き継ぐ）、なければファイルを読む。
// 消失（ENOENT）は警告なしの空。読めない・壊れ・知らない版は、元のファイルを .broken に退避して空から始める（NT-D10）。
func (s *NoticesStore) load(path string, log *slog.Logger) (st *noticeState, inheritedDirty bool, warning i18n.Msg) {
	if f, ok := s.take(); ok {
		if st, err := stateFromFile(f); err == nil {
			return st, true, i18n.Msg{}
		}
	}
	b, err := s.fs.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return &noticeState{}, false, i18n.Msg{}
	}
	if err == nil {
		var st *noticeState
		if st, err = parseNotices(b); err == nil {
			return st, false, i18n.Msg{}
		}
	}
	reason := i18n.Reason(err)
	// 退避は同じ名前の置き換え。失敗しても警告して起動は続ける
	if rerr := s.fs.Rename(path, path+".broken"); rerr != nil {
		m := i18n.New("notices.load_failed", "rename_error", rerr.Error())
		m.Values["error"] = reason
		log.Warn("cannot read notices.json and cannot keep it as notices.json.broken", "error", err, "rename_error", rerr)
		return &noticeState{}, false, m
	}
	m := i18n.New("notices.load")
	m.Values["error"] = reason
	log.Warn("cannot read notices.json; started with an empty record and kept the old file as notices.json.broken", "error", err)
	return &noticeState{}, false, m
}

// ---- persister ----

// noticesTiming は保存の間隔と時計（試験で差し替える。timer の戻りは、チャネルと止める関数）。
type noticesTiming struct {
	interval, retry, finalLimit time.Duration
	timer                       func(time.Duration) (<-chan time.Time, func())
}

func (t noticesTiming) withDefaults() noticesTiming {
	if t.interval <= 0 {
		t.interval = defaultNoticesInterval
	}
	if t.retry <= 0 {
		t.retry = defaultNoticesRetry
	}
	if t.finalLimit <= 0 {
		t.finalLimit = defaultNoticesFinalLimit
	}
	if t.timer == nil {
		t.timer = func(d time.Duration) (<-chan time.Time, func()) {
			tm := time.NewTimer(d)
			return tm.C, func() { tm.Stop() }
		}
	}
	return t
}

type pendingNotices struct {
	f   *noticesFile
	rev uint64
}

// finalReq は止めるときの最後の保存の依頼。done は容量1。
type finalReq struct {
	pending pendingNotices
	done    chan struct{}
}

// noticesPersister は1世代ぶんの書き込みの管理。管理の goroutine（run）が書き込みを1つずつ worker に頼み、
// run は最後の保存の完了か放棄で戻る。worker は戻らない書き込みに残りうる（既知の制約）。
type noticesPersister struct {
	// existsDone は試験用。最終保存の存在確認の worker が終わったときに呼ぶ。
	existsDone func()
	store      *NoticesStore
	path       string
	g          genRev
	log        *slog.Logger
	timing     noticesTiming

	mu      sync.Mutex
	pending *pendingNotices

	wake    chan struct{}
	finalCh chan finalReq
	abandon chan struct{}
	exited  chan struct{}
}

func newNoticesPersister(store *NoticesStore, path string, g genRev, log *slog.Logger, timing noticesTiming) *noticesPersister {
	return &noticesPersister{store: store, path: path, g: g, log: log, timing: timing.withDefaults(),
		wake: make(chan struct{}, 1), finalCh: make(chan finalReq, 1), abandon: make(chan struct{}), exited: make(chan struct{})}
}

// submit は最新の全量を渡す（止まらない）。store にも渡す（次の世代への引き継ぎ）。
func (p *noticesPersister) submit(f *noticesFile, rev uint64) {
	p.store.submit(genRev{gen: p.g.gen, rev: rev}, f)
	p.mu.Lock()
	p.pending = &pendingNotices{f: f, rev: rev}
	p.mu.Unlock()
	select {
	case p.wake <- struct{}{}:
	default:
	}
}

func (p *noticesPersister) peek() *pendingNotices {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.pending
}

// clearIf は、書けたものと同じ pending なら取り除く（書いている間に新しいものが来ていれば残す）。
func (p *noticesPersister) clearIf(req *pendingNotices) {
	p.mu.Lock()
	if p.pending == req {
		p.pending = nil
	}
	p.mu.Unlock()
}

// run は管理の goroutine。通常は最大 interval に1回、失敗したら retry 後に最新の全量を書く。最後の保存では間隔の制限を外す。
func (p *noticesPersister) run() {
	defer close(p.exited)
	var (
		inflight chan error
		started  *pendingNotices
		gateC    <-chan time.Time
		gateStop = func() {}
		failed   bool
		final    *finalReq
		// finalWait は、最後の保存で書き込みに失敗したあとの待ち（間隔の制限は外すが、失敗のあとは少し待つ）
		finalWait bool
	)
	defer func() { gateStop() }()
	closeGate := func(d time.Duration) {
		gateStop()
		gateC, gateStop = p.timing.timer(d)
	}
	for {
		select {
		case <-p.wake:
		case <-gateC:
			gateC, gateStop = nil, func() {}
			finalWait = false
		case err := <-inflight:
			inflight = nil
			if err != nil && !errors.Is(err, errNoticesStale) {
				if !failed {
					p.log.Warn("cannot write notices.json; will retry", "error", err)
				}
				failed = true
				p.store.failing.Store(true)
				if final != nil {
					finalWait = true
					closeGate(max(p.timing.finalLimit/8, time.Millisecond))
				} else {
					closeGate(p.timing.retry)
				}
			} else {
				failed = false
				p.store.failing.Store(false)
				p.clearIf(started)
			}
		case fr := <-p.finalCh:
			final = &fr
			gateStop() // 最後の保存は、間隔と再試行の待ちを待たない
			gateC, gateStop = nil, func() {}
			p.mu.Lock()
			p.pending = &fr.pending
			p.mu.Unlock()
		case <-p.abandon:
			return
		}
		if inflight != nil {
			continue
		}
		req := p.peek()
		if req == nil {
			if final != nil {
				close(final.done)
				return
			}
			continue
		}
		if gateC != nil && (final == nil || finalWait) {
			continue // 間隔か再試行の待ち（最後の保存は、最後の保存での失敗のあとの待ちだけ守る）
		}
		started = req
		inflight = make(chan error, 1)
		if final == nil {
			closeGate(p.timing.interval)
		}
		go func(ch chan error, r *pendingNotices) {
			ch <- p.store.commit(p.path, genRev{gen: p.g.gen, rev: r.rev}, r.f)
		}(inflight, req)
	}
}

// final は止めるときの最後の保存。間隔の制限を外し、進行中の書き込みの待ちを含め合計 finalLimit まで
// （失敗なら数回）書く。上限に着いたら諦めて、Error のログを1行出して戻る（false）。書けたか、書く必要がなければ true。
// 管理の goroutine は戻るが、固まった書き込みの worker は、ディスクが戻るまで残りうる。
func (p *noticesPersister) final(f *noticesFile, rev uint64) bool {
	// 上限は入口から数える。ファイルの存在確認（Stat）も固まりうるので、worker 側で行う。
	limitC, stopLimit := p.timing.timer(p.timing.finalLimit)
	defer stopLimit()
	giveUp := func() bool {
		p.stopAbandon()
		p.log.Error("could not save notices.json before shutdown; unread notices may be lost at the next start", "limit", p.timing.finalLimit.String())
		return false
	}
	if !p.store.isDirty() {
		need := make(chan bool, 1)
		go func() {
			need <- p.store.fileMissing(p.path)
			if p.existsDone != nil {
				p.existsDone() // 試験用: 存在確認の worker 全体が終わった
			}
		}()
		select {
		case missing := <-need:
			if !missing {
				p.stop()
				return true
			}
		case <-limitC:
			return giveUp()
		}
	}
	done := make(chan struct{})
	p.finalCh <- finalReq{pending: pendingNotices{f: f, rev: rev}, done: done}
	p.store.submit(genRev{gen: p.g.gen, rev: rev}, f)
	select {
	case <-done:
		return true
	case <-limitC:
		return giveUp()
	}
}

// stopAbandon は管理の goroutine を諦めさせて、終わるのを待つ（書き込みの worker は待たない）。
func (p *noticesPersister) stopAbandon() {
	select {
	case <-p.abandon:
	default:
		close(p.abandon)
	}
	<-p.exited
}

// stop は書き込みを頼まずに管理の goroutine を止める。
func (p *noticesPersister) stop() {
	select {
	case <-p.abandon:
	default:
		close(p.abandon)
	}
	<-p.exited
}
