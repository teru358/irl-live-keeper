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

	"github.com/teru358/irl-live-keeper/internal/sceneids"
	"github.com/teru358/irl-live-keeper/internal/settings"
)

// state/scene-ids.json の保存（SI-16。表 §2「記録ファイルの寿命」BW-P01〜P05）。
//   - SceneIDsStore は app が1つ持つ、世代（core）をまたぐ保存の入れ物（NoticesStore と同じ形）。未保存の最新の全量、
//     最後に受け付けた世代、revision、commit の直列化を持つ。
//   - sceneIDsPersister は Run が持つ、1世代ぶんの書き込みの管理。Run の context には依存しない
//     （Stopping の待ち切れで ctx.Done に進む道でも、最後の revision を上限つきで保存する）。

const (
	// defaultSceneIDsRetry は保存に失敗したときの再試行の間隔。
	defaultSceneIDsRetry = 5 * time.Second
	// defaultSceneIDsFinalLimit は止めるときの最後の保存の合計の上限（進行中の書き込みの待ちを含む）。
	defaultSceneIDsFinalLimit = 2 * time.Second
)

// SceneIDsStore は世代をまたぐ scene-ids.json の保存の入れ物。app が1つ作り、Deps.SceneIDsStore で全世代に渡す。
//   - 世代の登録・未保存の全量の引き渡しは、短い状態の mutex（mu）だけで行う。ディスクの書き込みを待たない。
//   - commit（名前の置き換え）は commitMu で直列にし、置き換える直前に世代と revision をもう一度確かめる。
//     古い世代の要求は捨て、新しい世代の保存を巻き戻さない。
type SceneIDsStore struct {
	fs noticesFS

	mu           sync.Mutex
	gen          uint64        // 最後に受け付けた世代
	latest       sceneids.File // 最新の全量（未保存を含む）
	hasLatest    bool
	latestRev    uint64      // latest の revision
	dirty        bool        // latest がまだファイルに入っていない
	committedRev uint64      // 今の世代で最後に置き換えた revision
	failing      atomic.Bool // 最後の書き込みが失敗した
	// discarded は、Discard のあと、現世代の保存が成功するまで立つ。立っている間は、ディスクにある旧記録
	// （Discard のあとに、止まっていた旧い Rename が終わって戻ったファイル）を採用しない（spec 第5.2節）。
	discarded bool
	commitMu  sync.Mutex // 置き換えの直列化
}

// NewSceneIDsStore は実際のファイルを使う保存の入れ物を作る。
func NewSceneIDsStore() *SceneIDsStore { return newSceneIDsStore(osNoticesFS()) }

func newSceneIDsStore(fs noticesFS) *SceneIDsStore { return &SceneIDsStore{fs: fs} }

// SceneIDsLoad は起動のときに読んだ記録。InheritedDirty は、前の世代から引き継いだ、まだファイルに入っていない全量。
type SceneIDsLoad struct {
	File           sceneids.File
	InheritedDirty bool
}

// LoadSceneIDs は core を作る前（起動と「再起動して反映」のたび）に記録を読む。保存の入れ物に未保存の全量があれば、
// ファイルよりそれを優先する。ファイルがなければ空。壊れている・版が違うときは空として扱い、ログに1行
// （元のファイルは、次の保存で置き換わる）。store が nil か path が空なら空。
func LoadSceneIDs(store *SceneIDsStore, path string, log *slog.Logger) SceneIDsLoad {
	if path == "" {
		return SceneIDsLoad{}
	}
	if log == nil {
		log = slog.Default()
	}
	fs := osNoticesFS()
	if store != nil {
		if f, ok := store.take(); ok {
			return SceneIDsLoad{File: f, InheritedDirty: true}
		}
		if store.isDiscarded() {
			return SceneIDsLoad{} // 捨てたあと。ディスクに戻った旧記録は採用しない（現世代が書き直すまで）
		}
		fs = store.fs
	}
	b, err := fs.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return SceneIDsLoad{}
	}
	if err == nil {
		var f sceneids.File
		if f, err = sceneids.Parse(b); err == nil {
			return SceneIDsLoad{File: f}
		}
	}
	log.Warn("cannot read scene-ids.json; started with empty scene records", "error", err)
	return SceneIDsLoad{}
}

// take は New のための読み込み。未保存の最新の全量があれば返す（dirty を引き継ぐ）。
func (s *SceneIDsStore) take() (sceneids.File, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.dirty && s.hasLatest {
		return cloneFile(s.latest), true
	}
	return sceneids.File{}, false
}

// isDiscarded は、Discard のあと、まだ現世代の保存が成功していないか。
func (s *SceneIDsStore) isDiscarded() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.discarded
}

// register は Run の開始で世代を受け付け、最新の全量を同期的に引き渡す（ディスクを待たない）。
func (s *SceneIDsStore) register(f sceneids.File, rev uint64, dirty bool) genRev {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.gen++
	s.committedRev = 0
	// 捨てたあとの最初の世代は、空でも書く（ディスクに戻った旧記録を、新しい記録で置き換える）
	s.latest, s.hasLatest, s.latestRev, s.dirty = cloneFile(f), true, rev, dirty || s.discarded
	return genRev{gen: s.gen, rev: rev}
}

// Discard は控えから戻したとき（spec 第5.2節）に、記録を全部捨てる。未保存の全量を捨て、世代を進めて、
// 旧世代の遅れた保存の権限を無効にする（旧世代の commit は、置き換える直前の確かめで捨てられる）。
// ファイルを消すのは呼び出し側（settings.RestoreBackup）。nil なら何もしない。
// 注意: すでに置き換えの中（Rename の中）で止まっている旧保存は、戻ったあとに置き換えを終えうる。
func (s *SceneIDsStore) Discard() {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.gen++
	s.committedRev, s.latestRev = 0, 0
	s.latest, s.hasLatest, s.dirty = sceneids.File{}, false, false
	s.discarded = true
	s.mu.Unlock()
	s.failing.Store(false)
}

// Generation は最後に受け付けた世代の番号（Discard でも進む）。app の試験が、記録を捨てたことを確かめるために読む。
func (s *SceneIDsStore) Generation() uint64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.gen
}

// submit は今の世代の最新の全量を渡す。古い世代の要求は無視する。
func (s *SceneIDsStore) submit(g genRev, f sceneids.File) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if g.gen != s.gen {
		return
	}
	s.latest, s.hasLatest, s.latestRev, s.dirty = cloneFile(f), true, g.rev, true
}

// current は、置き換えてよい要求か（今の世代で、すでに置き換えた revision より古くない）。
func (s *SceneIDsStore) current(g genRev) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return g.gen == s.gen && g.rev >= s.committedRev
}

// commit は全量 f を path に書く。一時ファイルへ全量を書き、Sync、Close のあと、commitMu の中で世代と revision を
// もう一度確かめて置き換える。一時ファイルの書き込みは commitMu の外（固まっても新しい世代の受け付けを止めない）。
func (s *SceneIDsStore) commit(path string, g genRev, f sceneids.File) error {
	data, err := sceneids.Marshal(f)
	if err != nil {
		return err
	}
	data = append(data, '\n')
	dir := filepath.Dir(path)
	if err := s.fs.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := s.fs.CreateTemp(dir, fmt.Sprintf(".scene-ids-g%d-*.tmp", g.gen))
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
		s.discarded = false // 現世代の保存が成功した。ディスクは現世代の記録
		if s.latestRev == g.rev {
			s.dirty = false
		}
	}
	s.mu.Unlock()
	return nil
}

// ---- persister ----

type sceneIDsPending struct {
	f   sceneids.File
	rev uint64
}

// sceneIDsPersister は1世代ぶんの書き込みの管理。管理の goroutine（run）が書き込みを1つずつ worker に頼む。
// 通常の更新は、書き込み中に来たものを最新の全量へまとめてよい（単一 worker なので、古い revision を新しい
// ファイルの後ろに書かない）。失敗は再試行する。最後の保存（startFinal）は、再試行の待ちを短くして繰り返し、
// waitFinal が合計の上限まで待つ。worker は戻らない書き込みに残りうる（既知の制約）。
type sceneIDsPersister struct {
	store *SceneIDsStore
	path  string
	g     genRev
	log   *slog.Logger
	// retry と finalLimit と timer は noticesTiming の既定の値（試験で差し替える）
	timing noticesTiming
	// saved は書けた revision を知らせる（run の goroutine から呼ぶ。止まらないこと）
	saved func(rev uint64)

	mu      sync.Mutex
	pending *sceneIDsPending

	wake    chan struct{}
	finalCh chan struct{}
	abandon chan struct{}
	exited  chan struct{}
	drained chan struct{} // 最後の保存で、未保存がなくなった

	finalOnce sync.Once
	limitDone chan struct{} // 最後の保存の合計の上限に着いた
	giveUp    sync.Once
}

func newSceneIDsPersister(store *SceneIDsStore, path string, g genRev, log *slog.Logger, timing noticesTiming, saved func(uint64)) *sceneIDsPersister {
	timing = timing.withDefaults()
	if timing.retry == defaultNoticesRetry {
		timing.retry = defaultSceneIDsRetry
	}
	return &sceneIDsPersister{store: store, path: path, g: g, log: log, timing: timing, saved: saved,
		wake: make(chan struct{}, 1), finalCh: make(chan struct{}, 1), abandon: make(chan struct{}),
		exited: make(chan struct{}), drained: make(chan struct{}), limitDone: make(chan struct{})}
}

// submit は最新の全量を渡す（止まらない）。store にも渡す（次の世代への引き継ぎ）。
func (p *sceneIDsPersister) submit(f sceneids.File, rev uint64) {
	f = cloneFile(f)
	p.store.submit(genRev{gen: p.g.gen, rev: rev}, f)
	p.mu.Lock()
	p.pending = &sceneIDsPending{f: f, rev: rev}
	p.mu.Unlock()
	select {
	case p.wake <- struct{}{}:
	default:
	}
}

func (p *sceneIDsPersister) peek() *sceneIDsPending {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.pending
}

// clearIf は、書けたものと同じ pending なら取り除く（書いている間に新しいものが来ていれば残す）。
func (p *sceneIDsPersister) clearIf(req *sceneIDsPending) {
	p.mu.Lock()
	if p.pending == req {
		p.pending = nil
	}
	p.mu.Unlock()
}

// run は管理の goroutine。pending があれば書き、失敗したら retry 後に最新の全量をもう一度書く。
// 最後の保存が始まると、再試行の待ちを短く（上限の 1/8）して、未保存がなくなるか、abandon まで続ける。
func (p *sceneIDsPersister) run() {
	defer close(p.exited)
	var (
		inflight  chan error
		started   *sceneIDsPending
		retryC    <-chan time.Time
		retryStop = func() {}
		failed    bool
		final     bool
	)
	defer func() { retryStop() }()
	for {
		select {
		case <-p.wake:
		case <-retryC:
			retryC, retryStop = nil, func() {}
		case err := <-inflight:
			inflight = nil
			switch {
			case err == nil:
				failed = false
				p.store.failing.Store(false)
				p.clearIf(started)
				if p.saved != nil {
					p.saved(started.rev)
				}
			case errors.Is(err, errNoticesStale):
				p.clearIf(started) // 新しい世代が受け付けられた。この世代の古い要求は捨てる
			default:
				if !failed {
					p.log.Warn("cannot write scene-ids.json; will retry", "error", err)
				}
				failed = true
				p.store.failing.Store(true)
				d := p.timing.retry
				if final {
					d = max(p.timing.finalLimit/8, time.Millisecond)
				}
				retryStop()
				retryC, retryStop = p.timing.timer(d)
			}
		case <-p.finalCh:
			final = true
			retryStop() // 最後の保存は、通常の再試行の待ちを待たない
			retryC, retryStop = nil, func() {}
		case <-p.abandon:
			return
		}
		if inflight != nil || retryC != nil {
			continue
		}
		req := p.peek()
		if req == nil {
			if final {
				close(p.drained)
				return
			}
			continue
		}
		started = req
		inflight = make(chan error, 1)
		go func(ch chan error, r *sceneIDsPending) {
			ch <- p.store.commit(p.path, genRev{gen: p.g.gen, rev: r.rev}, r.f)
		}(inflight, req)
	}
}

// startFinal は最後の保存を始める（止まらない。何度呼んでもよい）。合計の上限の時計は、最初に呼んだときに始まる。
func (p *sceneIDsPersister) startFinal() {
	p.finalOnce.Do(func() {
		limitC, stop := p.timing.timer(p.timing.finalLimit)
		go func() {
			defer stop()
			select {
			case <-limitC:
				close(p.limitDone)
			case <-p.exited:
			}
		}()
		p.finalCh <- struct{}{}
	})
}

// waitFinal は最後の保存が終わるか、合計の上限に着くまで待つ。書けたか書くものがなければ true。
// 上限に着いたら Error のログを1行だけ出して false を返す（管理の goroutine は諦めさせる。固まった worker は残りうる。
// 未保存の全量は store に残り、次の世代が引き継ぐ）。startFinal をまだ呼んでいなければ呼ぶ。何度呼んでもよい。
func (p *sceneIDsPersister) waitFinal() bool {
	p.startFinal()
	select {
	case <-p.drained:
		return true
	case <-p.limitDone:
	}
	// 上限と完了が同時なら、完了を優先する
	select {
	case <-p.drained:
		return true
	default:
	}
	p.giveUp.Do(func() {
		close(p.abandon)
		<-p.exited
		p.log.Error("could not save scene-ids.json before shutdown; the rename records may be lost at the next start", "limit", p.timing.finalLimit.String())
	})
	return false
}

// cloneFile は記録の独立した写し（Entries と Writing を深く写す）。
func cloneFile(f sceneids.File) sceneids.File {
	out := sceneids.File{Target: f.Target}
	if f.Entries != nil {
		out.Entries = append([]sceneids.Entry{}, f.Entries...)
	}
	if w := f.Writing; w != nil {
		c := *w
		c.Before.Fallbacks = append([]settings.SceneNameRow(nil), w.Before.Fallbacks...)
		c.After.Fallbacks = append([]settings.SceneNameRow(nil), w.After.Fallbacks...)
		c.Changes = append([]sceneids.Change(nil), w.Changes...)
		out.Writing = &c
	}
	return out
}
