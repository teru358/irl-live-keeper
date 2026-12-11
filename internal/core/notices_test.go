package core

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/teru358/irl-live-keeper/internal/i18n"
	"github.com/teru358/irl-live-keeper/internal/sceneids"
	"github.com/teru358/irl-live-keeper/internal/supervisor"
	"github.com/teru358/irl-live-keeper/internal/switcher"
)

// SI-10: お知らせと既読（表 notices-table v0.2 の試験の列 NT-01〜22）。
// 行名の付いた subtest にする。Run しない harness では、試験の goroutine が中核ループの代わりに
// handle / publish を直接呼ぶ（ループと競わない）。

func withNoticesPath(path string) option {
	return func(_ *switcher.Config, d *Deps) { d.NoticesPath = path }
}

func withNoticesStore(s *NoticesStore) option {
	return func(_ *switcher.Config, d *Deps) { d.NoticesStore = s }
}

func withNoticesFS(fs noticesFS) option {
	return func(_ *switcher.Config, d *Deps) { d.noticesFS = &fs }
}

// withNoticesTiming は保存の間隔・再試行・最後の保存の上限と、時計を差し替える。
func withNoticesTiming(interval, retry, limit time.Duration, timer func(time.Duration) (<-chan time.Time, func())) option {
	return func(_ *switcher.Config, d *Deps) {
		d.NoticesInterval, d.NoticesRetry, d.NoticesFinalLimit, d.noticesTimer = interval, retry, limit, timer
	}
}

func noticesFileIn(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), "state", "notices.json")
}

func ids(n Notices) []uint64 {
	out := make([]uint64, 0, len(n.Items))
	for _, it := range n.Items {
		out = append(out, it.ID)
	}
	return out
}

func codesOf(n Notices) []string {
	out := make([]string, 0, len(n.Items))
	for _, it := range n.Items {
		out = append(out, it.Message.Code)
	}
	return out
}

func eventCount(n Notices) int {
	c := 0
	for _, it := range n.Items {
		if it.Kind == kindEvent {
			c++
		}
	}
	return c
}

// direct は Run しない core に、試験の goroutine が入力を直接渡して公開する（中核ループの代わり）。
func (h *harness) direct(evs ...switcher.Event) Snapshot {
	h.t.Helper()
	if h.started {
		h.t.Fatal("direct は Run 前の core だけに使う")
	}
	for _, ev := range evs {
		h.core.handle(ev)
	}
	h.core.publish()
	return h.core.Snapshot()
}

func (h *harness) directConnect(name string) switcher.Event {
	return switcher.OBSConnected{At: h.clk.Now(), Scene: camera, SceneUUID: camera, Map: mapIn(name)}
}

// scene はシーンの設定の注意の入口（評価したか、候補）を差し替えて公開する。公開のたびに setSceneNotes に届く。
func (h *harness) scene(evaluated bool, notes ...sceneNote) {
	h.t.Helper()
	h.core.sceneNotes = func(collectionView, []string) (bool, []sceneNote) { return evaluated, notes }
	h.core.publish()
}

func writeNotices(t *testing.T, path string, f *noticesFile) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, encodeNotices(f), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readNotices(t *testing.T, path string) *noticeState {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	st, err := parseNotices(b)
	if err != nil {
		t.Fatalf("notices.json を読めない: %v\n%s", err, b)
	}
	return st
}

var t0 = time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)

// seedFile は NT-01 などの元になるファイル: latest=9 seen=5。
func seedFile() *noticesFile {
	s := &noticeState{latest: 9, seen: 5}
	s.events = []noticeEvent{{id: 6, typ: evError, at: t0, msg: i18n.Text("boom"), page: ""}, {id: 8, typ: evRenamed, at: t0, msg: i18n.New("test.renamed", "name", "A"), page: pageSwitching}}
	mk := func(typ string, id uint64, vals map[string]any) *noticeCond {
		return &noticeCond{typ: typ, vals: vals, id: id, at: t0, msg: condMessage(typ, vals), page: condPage(typ)}
	}
	s.conds = []*noticeCond{
		mk(condCollectionUnset, 3, map[string]any{}),
		mk(condCollectionMismatch, 4, map[string]any{"current": "a", "setting": "b"}),
		mk(condSceneMissing, 7, map[string]any{"name": "Gone"}),
		mk(condSceneWriteFailed, 9, map[string]any{}),
	}
	return s.file()
}

func TestNT01NewRestores(t *testing.T) {
	t.Run("NT-01 有効なファイルから復元する", func(t *testing.T) {
		path := noticesFileIn(t)
		writeNotices(t, path, seedFile())
		// 対象は空（未指定）。非legacy・未接続なので未指定は分かり、元の番号3で並ぶ
		h := newHarness(t, withNoticesPath(path), withCollection(""))
		n := h.core.Snapshot().Notices
		if n.Latest != 9 || n.Seen != 5 {
			t.Errorf("latest/seen = %d/%d, want 9/5", n.Latest, n.Seen)
		}
		// 並ぶのは未指定(3)と、できごと(8, 6)。不一致・OBS にない・書込失敗は初回の評価までは分からない
		if got := ids(n); !slices.Equal(got, []uint64{3, 8, 6}) {
			t.Errorf("items = %v, want [3 8 6]", got)
		}
		if n.Unread != 2 { // 8 と 6 のうち seen=5 より新しいのは両方、3 は既読
			t.Errorf("unread = %d, want 2", n.Unread)
		}
		if h.core.notices.rev != 0 {
			t.Errorf("初回の publish で番号や中身を変えた（rev=%d）", h.core.notices.rev)
		}
		// 不一致・シーン・書込失敗の記録は保留のまま残る
		if len(h.core.notices.conds) != 4 {
			t.Errorf("記録 = %d件, want 4（保留を消さない）", len(h.core.notices.conds))
		}
	})
	t.Run("NT-01 書込失敗の記録は最初の評価まで並べず、評価で確定する", func(t *testing.T) {
		path := noticesFileIn(t)
		writeNotices(t, path, seedFile())
		h := newHarness(t, withNoticesPath(path), withStandbyRecord(), func(_ *switcher.Config, d *Deps) {
			d.sceneNotes = func(v collectionView, _ []string) (bool, []sceneNote) { return v.State == collMatch, nil }
		})
		n := h.core.Snapshot().Notices
		if slices.Contains(codesOf(n), "notice.scene_write_failed") {
			t.Fatalf("初回の評価の前に書込失敗が並んだ: %v", codesOf(n))
		}
		// 保存から戻した書込失敗は、最初の評価（一致・地図あり）で候補が残っていれば、元の番号9で並ぶ（SI-17 RW-D06）
		h.direct(switcher.OBSConnected{At: h.clk.Now(), Scene: camera, SceneUUID: camera, Map: renamedMap(standby, "Standby2")})
		n = h.core.Snapshot().Notices
		if !slices.Contains(ids(n), 9) {
			t.Errorf("評価のあと、書込失敗が元の番号9で並ばない: %v", ids(n))
		}
	})
	t.Run("NT-01 書込失敗の記録は、最初の評価で候補がなければ消える", func(t *testing.T) {
		path := noticesFileIn(t)
		writeNotices(t, path, seedFile())
		h := newHarness(t, withNoticesPath(path))
		h.direct(h.directConnect(testCollection)) // 改名の候補なし
		n := h.core.Snapshot().Notices
		if slices.Contains(codesOf(n), "notice.scene_write_failed") || slices.Contains(ids(n), 9) {
			t.Errorf("候補がないのに書込失敗が残った: %v", codesOf(n))
		}
	})
}

func TestNT02NewFileStates(t *testing.T) {
	cases := []struct {
		name  string
		write func(t *testing.T, path string)
		warn  string // 期待する警告の code（空は警告なし）
		broke bool   // .broken に退避される
	}{
		{"消失は警告なしの空", func(t *testing.T, p string) {}, "", false},
		{"壊れたJSONは警告と空、.broken へ退避", func(t *testing.T, p string) {
			os.MkdirAll(filepath.Dir(p), 0o755)
			os.WriteFile(p, []byte("{not json"), 0o644)
		}, "notices.load", true},
		{"未知の版は警告と空", func(t *testing.T, p string) {
			os.MkdirAll(filepath.Dir(p), 0o755)
			os.WriteFile(p, []byte(`{"version":2,"latest":1,"seen":0,"events":[],"conditions":[]}`), 0o644)
		}, "notices.load", true},
		{"seen が latest を超える構造の破れ", func(t *testing.T, p string) {
			os.MkdirAll(filepath.Dir(p), 0o755)
			os.WriteFile(p, []byte(`{"version":1,"latest":1,"seen":3,"events":[],"conditions":[]}`), 0o644)
		}, "notices.load", true},
	}
	for _, tc := range cases {
		t.Run("NT-02 "+tc.name, func(t *testing.T) {
			path := noticesFileIn(t)
			tc.write(t, path)
			h := newHarness(t, withNoticesPath(path), withCollection(""))
			s := h.core.Snapshot()
			// 空から始まる。新しい条件（未指定）は 1 から
			if got := ids(s.Notices); !slices.Equal(got, []uint64{1}) || s.Notices.Latest != 1 {
				t.Errorf("items = %v latest = %d, want [1] / 1", got, s.Notices.Latest)
			}
			var warn string
			for _, w := range s.OBS.Warnings {
				if w.Code == "notices.load" || w.Code == "notices.load_failed" {
					warn = w.Code
				}
			}
			if warn != tc.warn {
				t.Errorf("警告 = %q, want %q", warn, tc.warn)
			}
			if _, err := os.Stat(path + ".broken"); (err == nil) != tc.broke {
				t.Errorf(".broken の有無 = %v, want %v", err == nil, tc.broke)
			}
			// ベルには再帰して載せない
			for _, it := range s.Notices.Items {
				if it.Message.Code == "notices.load" {
					t.Errorf("読込の警告がベルに載った")
				}
			}
		})
	}
	t.Run("NT-02 退避に失敗しても警告して起動は続く", func(t *testing.T) {
		path := noticesFileIn(t)
		os.MkdirAll(filepath.Dir(path), 0o755)
		os.WriteFile(path, []byte("{bad"), 0o644)
		fs := osNoticesFS()
		fs.Rename = func(string, string) error { return errors.New("denied") }
		h := newHarness(t, withNoticesPath(path), withNoticesFS(fs), withCollection(""))
		s := h.core.Snapshot()
		if !hasCode(s, "notices.load_failed") {
			t.Errorf("退避失敗の警告がない: %v", codes(s))
		}
		if s.Notices.Latest != 1 {
			t.Errorf("latest = %d, want 1（空から始める）", s.Notices.Latest)
		}
	})
	t.Run("NT-02 新しい条件は保存して再読できる", func(t *testing.T) {
		path := noticesFileIn(t)
		h := newHarness(t, withNoticesPath(path), withCollection(""))
		h.start()
		h.settle()
		h.cancel()
		<-h.runDone // Run の最後の保存まで済ませて戻る
		st := readNotices(t, path)
		if st.latest != 1 || len(st.conds) != 1 || st.conds[0].typ != condCollectionUnset {
			t.Errorf("保存された中身 = %+v", st)
		}
	})
	t.Run("NT-02 古いブラウザの大きな upto は latest で頭打ち", func(t *testing.T) {
		path := noticesFileIn(t)
		writeNotices(t, path, seedFile())
		h := newHarness(t, withNoticesPath(path))
		h.start()
		if err := h.core.SeenNotices(context.Background(), 1<<62); err != nil {
			t.Fatal(err)
		}
		n := h.core.Snapshot().Notices
		if n.Seen != 9 || n.Latest != 9 {
			t.Errorf("seen/latest = %d/%d, want 9/9", n.Seen, n.Latest)
		}
	})
}

func TestNT03SameInputsKeepNumbers(t *testing.T) {
	t.Run("NT-03 同じ入力を何度読んでも番号は増えず、警告の出入りで変わらない", func(t *testing.T) {
		w := []i18n.Msg{}
		h := newHarness(t, withCollection(""), withWarnings(func() []i18n.Msg { return w }))
		first := h.core.Snapshot().Notices
		for i := range 5 {
			if i == 2 {
				w = []i18n.Msg{i18n.New("obs.media", "name", "x")}
			}
			if i == 4 {
				w = nil
			}
			h.direct(switcher.Tick{At: h.clk.Advance(time.Second)})
		}
		got := h.core.Snapshot().Notices
		if !reflect.DeepEqual(got, first) {
			t.Errorf("notices が変わった: %+v → %+v", first, got)
		}
		if got.Latest != 1 || len(got.Items) != 1 {
			t.Errorf("latest = %d, items = %d, want 1 / 1", got.Latest, len(got.Items))
		}
		// 初出の時刻も保つ
		if !got.Items[0].At.Equal(first.Items[0].At) {
			t.Errorf("at が動いた")
		}
	})
}

var mtxErrSeq atomic.Uint64

// mtx は MediaMTX の ERR の行を status に載せる。
// 呼ぶたびに新しい発生として、ErrorSeq を1つ進める。
func mtxErr(line string) supervisor.Status {
	return supervisor.Status{State: supervisor.StateRunning, LastError: line, LastMessage: i18n.Text(line), ErrorSeq: mtxErrSeq.Add(1)}
}

func TestNT04ErrorsMerge(t *testing.T) {
	t.Run("NT-04 同じ文のエラーは1件にまとめ、時刻と番号だけ進める（MediaMTX の ERR は日付を比べない）", func(t *testing.T) {
		h := newHarness(t)
		h.start()
		h.setMediaMTX(mtxErr("2026/11/20 17:05:10 ERR [RTMP] failed"))
		h.settle()
		s := h.waitSnap("1件", func(s Snapshot) bool { return s.Notices.Latest == 1 })
		if s.LastError == nil || s.LastError.NoticeID != 1 {
			t.Fatalf("last_error.notice_id = %+v, want 1", s.LastError)
		}
		firstAt := s.Notices.Items[0].At
		h.clk.Advance(5 * time.Second)
		h.setMediaMTX(mtxErr("2026/11/20 17:05:15 ERR [RTMP] failed")) // 時刻だけ違う
		h.settle()
		s = h.waitSnap("まとめ直し", func(s Snapshot) bool { return s.Notices.Latest == 2 })
		if eventCount(s.Notices) != 1 || !slices.Equal(ids(s.Notices), []uint64{2}) {
			t.Errorf("items = %v, want [2] の1件", ids(s.Notices))
		}
		if s.LastError.NoticeID != 2 {
			t.Errorf("last_error.notice_id = %d, want 2（新しい番号）", s.LastError.NoticeID)
		}
		if !s.Notices.Items[0].At.After(firstAt) {
			t.Errorf("at が進んでいない: %v → %v", firstAt, s.Notices.Items[0].At)
		}
		// 本文が違えば別件
		h.setMediaMTX(mtxErr("2026/11/20 17:05:20 ERR [SRT] boom"))
		h.settle()
		s = h.waitSnap("別件", func(s Snapshot) bool { return s.Notices.Latest == 3 })
		if eventCount(s.Notices) != 2 {
			t.Errorf("本文が違うのに1件のまま: %v", ids(s.Notices))
		}
	})
	t.Run("NT-04 既読のあとの再発は未読が1増える", func(t *testing.T) {
		h := newHarness(t)
		h.start()
		h.setMediaMTX(mtxErr("2026/11/20 17:05:10 ERR [RTMP] failed"))
		h.settle()
		h.waitSnap("1件", func(s Snapshot) bool { return s.Notices.Latest == 1 })
		if err := h.core.SeenNotices(context.Background(), 1); err != nil {
			t.Fatal(err)
		}
		if n := h.core.Snapshot().Notices; n.Unread != 0 || n.Seen != 1 {
			t.Fatalf("既読のあと = %+v", n)
		}
		h.setMediaMTX(mtxErr("2026/11/20 17:05:11 ERR [RTMP] failed"))
		h.settle()
		n := h.waitSnap("再発", func(s Snapshot) bool { return s.Notices.Latest == 2 }).Notices
		if n.Unread != 1 || n.Seen != 1 {
			t.Errorf("再発のあと = %+v, want unread 1 / seen 1", n)
		}
	})
	t.Run("NT-04 Code と Values が同じなら、値の map の順や Source が違っても同じ文", func(t *testing.T) {
		a := i18n.Msg{Code: "x", Values: map[string]any{"a": "1", "b": i18n.CameraMsg("cam1", "メイン"), "n": 3}}
		b := i18n.Msg{Code: "x", Values: map[string]any{"n": int64(3), "b": i18n.CameraMsg("cam1", "メイン"), "a": "1"}}
		if canonMsg(a) != canonMsg(b) {
			t.Errorf("正規形が違う:\n%s\n%s", canonMsg(a), canonMsg(b))
		}
		// 文字列の3と数の3、別のカメラは別の文
		if canonMsg(a) == canonMsg(i18n.Msg{Code: "x", Values: map[string]any{"a": "1", "b": i18n.CameraMsg("cam2", "メイン"), "n": 3}}) {
			t.Errorf("別のカメラが同じ文になった")
		}
		if canonValue("n", "3") == canonValue("n", 3) {
			t.Errorf("文字列の3と数の3が同じ正規形")
		}
		// Source の違い: 同じ文なら、mediamtx と switcher の発生もまとめる
		s := &noticeState{}
		h := newHarness(t)
		h.core.notices = s
		h.core.offerError(LastError{At: t0, Source: SourceSwitcher, Message: a})
		h.core.offerError(LastError{At: t0.Add(time.Second), Source: SourceMediaMTX, Message: b})
		if len(s.events) != 1 || s.events[0].id != 2 {
			t.Errorf("events = %+v, want 1件で id 2", s.events)
		}
	})
	t.Run("NT-04 external.detail と switch の error は先頭の日付・時刻を比べない（本文は保つ）", func(t *testing.T) {
		a := i18n.Text("2026/11/20 17:05:10 ERR [RTMP] failed")
		b := i18n.Text("2026-11-20T17:05:11Z ERR [RTMP] failed")
		if canonMsg(a) != canonMsg(b) {
			t.Errorf("日付の違いで別の文になった")
		}
		if canonMsg(a) == canonMsg(i18n.Text("2026/11/20 17:05:10 ERR [RTMP] other")) {
			t.Errorf("本文の違いが同じ文になった")
		}
		p1 := i18n.New("switch.partial", "purpose", "x", "error", "2026/11/20 17:05:10 timeout")
		p2 := i18n.New("switch.partial", "purpose", "x", "error", "2026/11/20 17:06:10 timeout")
		if canonMsg(p1) != canonMsg(p2) {
			t.Errorf("switch.partial の error の日付で別の文になった")
		}
		// 他の値の先頭の日付は外さない
		if canonMsg(i18n.New("x", "name", "2026/11/20 17:05:10 a")) == canonMsg(i18n.New("x", "name", "2026/11/20 17:05:11 a")) {
			t.Errorf("name の日付まで外した")
		}
	})
}

func TestNT05ErrorSequence(t *testing.T) {
	err := func(code string) LastError {
		return LastError{At: t0, Source: SourceSwitcher, Message: i18n.New(code)}
	}
	t.Run("NT-05 A→B→A は3件、途中に別のできごと（改名）があれば A→A も別件", func(t *testing.T) {
		h := newHarness(t)
		c := h.core
		c.offerError(err("a"))
		c.offerError(err("b"))
		c.offerError(err("a"))
		if len(c.notices.events) != 3 {
			t.Fatalf("A→B→A = %d件, want 3", len(c.notices.events))
		}
		c2 := newHarness(t).core
		c2.offerError(err("a"))
		c2.addEvent(evRenamed, i18n.New("test.renamed", "name", "S"), pageSwitching)
		c2.offerError(err("a"))
		if len(c2.notices.events) != 3 {
			t.Errorf("A→改名→A = %d件, want 3", len(c2.notices.events))
		}
	})
	t.Run("NT-05 条件の更新・既読・publish は連続を切らない", func(t *testing.T) {
		h := newHarness(t)
		c := h.core
		c.offerError(err("a"))
		h.scene(true, sceneNote{Name: "X", Kind: noteMissing}) // 条件を足す
		c.notices.markSeen(1)
		c.publish()
		c.offerError(err("a"))
		if n := len(c.notices.events); n != 1 {
			t.Errorf("条件・既読をはさんだ A→A = %d件, want 1", n)
		}
	})
	t.Run("NT-05 同時刻の発生は検出順に採番し、古い時刻の発生も履歴に残って last_error は現行どおり", func(t *testing.T) {
		h := newHarness(t)
		c := h.core
		newer := LastError{At: t0.Add(10 * time.Second), Source: SourceSwitcher, Message: i18n.New("a")}
		older := LastError{At: t0, Source: SourceMediaMTX, Message: i18n.New("b")}
		c.offerError(newer)
		c.offerError(older)
		if got := []uint64{c.notices.events[0].id, c.notices.events[1].id}; !slices.Equal(got, []uint64{1, 2}) {
			t.Errorf("採番 = %v", got)
		}
		if c.lastErr.Message.Code != "a" || c.lastErr.NoticeID != 1 {
			t.Errorf("last_error は新しい時刻の a（id 1）のまま = %+v", c.lastErr)
		}
		// last_error が指す行を、時刻の古い同じ文の発生がまとめて置き換えたら（last_error は上書きされない）、notice_id も新しい番号になる
		c2 := newHarness(t).core
		c2.offerError(newer)
		c2.offerError(LastError{At: t0, Source: SourceMediaMTX, Message: newer.Message})
		if c2.lastErr.At != newer.At || c2.lastErr.NoticeID != 2 || len(c2.notices.events) != 1 || c2.notices.events[0].id != 2 {
			t.Errorf("上書きされない last_error = %+v, events = %+v, want notice_id 2", c2.lastErr, c2.notices.events)
		}
	})
}

func TestNT06EventLimit(t *testing.T) {
	t.Run("NT-06 21件目で最小のできごとを追い出し、条件は残し、番号は下げない", func(t *testing.T) {
		h := newHarness(t, withCollection(""))
		c := h.core
		h.scene(true, sceneNote{Name: "S1", Kind: noteMissing}, sceneNote{Name: "S2", Kind: noteUnresolvable})
		condIDs := ids(c.Snapshot().Notices)
		for i := range 21 {
			c.addEvent(evRenamed, i18n.New("test.renamed", "name", string(rune('A'+i))), pageSwitching)
		}
		c.notices.markSeen(c.notices.latest)
		c.publish()
		n := c.Snapshot().Notices
		if eventCount(n) != 20 {
			t.Fatalf("できごと = %d, want 20", eventCount(n))
		}
		if len(n.Items) != 20+3 { // 未指定・S1・S2
			t.Errorf("items = %d, want 23（条件3＋できごと20）", len(n.Items))
		}
		for _, id := range condIDs {
			if !slices.Contains(ids(n), id) {
				t.Errorf("条件 %d が追い出された", id)
			}
		}
		oldest := slices.Min(ids(Notices{Items: filterEvents(n)}))
		if oldest != 5 { // 条件3件(1..3)のあと、できごとの1件目(4)が追い出された
			t.Errorf("残った最古のできごと = %d, want 5", oldest)
		}
		before := n
		// 全条件が解消しても latest / seen は下がらない
		h.scene(true)
		c.notices.reconcile(condCollectionUnset, true, nil, c.now())
		after := c.notices.project()
		if len(c.notices.conds) != 0 {
			t.Errorf("条件が残った: %d", len(c.notices.conds))
		}
		if after.Latest != before.Latest || after.Seen != before.Seen {
			t.Errorf("latest/seen が変わった: %d/%d → %d/%d", before.Latest, before.Seen, after.Latest, after.Seen)
		}
	})
}

func filterEvents(n Notices) []Notice {
	var out []Notice
	for _, it := range n.Items {
		if it.Kind == kindEvent {
			out = append(out, it)
		}
	}
	return out
}

// sceneSetup は一致で接続し、最初の評価が済んだ core。
// goneWhenMatch は、一致のとき「Gone」が OBS にない、と評価する試験用の入口（SI-16 の評価の代わり）。
func goneWhenMatch(view collectionView, _ []string) (bool, []sceneNote) {
	if view.State != collMatch {
		return false, nil
	}
	return true, []sceneNote{{Name: "Gone", Kind: noteMissing}}
}

func matchedCore(t *testing.T, opts ...option) *harness {
	t.Helper()
	h := newHarness(t, opts...)
	h.direct(h.directConnect(testCollection))
	return h
}

func TestNT07SceneNotes(t *testing.T) {
	t.Run("NT-07 同じ名前は、待機・開始・複数行にあっても1件で、強い注意を優先する", func(t *testing.T) {
		h := matchedCore(t)
		c := h.core
		h.scene(true,
			sceneNote{Name: "A", Kind: noteMissing}, sceneNote{Name: "A", Kind: noteMissing},
			sceneNote{Name: "A", Kind: noteUnresolvable, Values: map[string]any{"reason": "taken"}},
			sceneNote{Name: "B", Kind: noteMissing},
			sceneNote{Name: "B", Kind: noteRenameBlocked, Values: map[string]any{"to": "B2"}},
			sceneNote{Name: "B", Kind: noteUnresolvable, Values: map[string]any{"reason": "x"}},
			sceneNote{Name: "C", Kind: noteMissing},
			sceneNote{Name: "", Kind: noteMissing}, // 空の待機名は対象外
		)
		n := c.Snapshot().Notices
		got := map[string]string{}
		for _, it := range n.Items {
			got[it.Message.Values["name"].(string)] = it.Message.Code
		}
		want := map[string]string{"A": "notice.scene_unresolvable", "B": "notice.scene_rename_blocked", "C": "obs.scene_missing"}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("名前ごとの注意 = %v, want %v", got, want)
		}
		if len(n.Items) != 3 {
			t.Errorf("items = %d, want 3", len(n.Items))
		}
	})
	t.Run("NT-07 同順位は正規形の辞書順で1件に決まり、候補の並びに依らない", func(t *testing.T) {
		a := sceneNote{Name: "A", Kind: noteUnresolvable, Values: map[string]any{"reason": "b"}}
		b := sceneNote{Name: "A", Kind: noteUnresolvable, Values: map[string]any{"reason": "a"}}
		p1 := pickSceneNotes([]sceneNote{a, b})
		p2 := pickSceneNotes([]sceneNote{b, a})
		if len(p1) != 1 || !reflect.DeepEqual(p1, p2) || p1[0].Values["reason"] != "a" {
			t.Errorf("p1 = %v, p2 = %v", p1, p2)
		}
	})
	t.Run("NT-07 未評価（Skipped・非一致）では消さず並べず、評価済みの空は消す", func(t *testing.T) {
		h := matchedCore(t)
		c := h.core
		h.scene(true, sceneNote{Name: "A", Kind: noteMissing})
		id := c.Snapshot().Notices.Items[0].ID
		h.scene(false) // Skipped（空の地図）や非一致
		if n := c.Snapshot().Notices; len(n.Items) != 0 || n.Latest != id {
			t.Fatalf("未評価で並んだ/番号が動いた: %+v", n)
		}
		if len(c.notices.conds) != 1 {
			t.Fatalf("未評価で記録を消した")
		}
		h.scene(true, sceneNote{Name: "A", Kind: noteMissing})
		if n := c.Snapshot().Notices; len(n.Items) != 1 || n.Items[0].ID != id {
			t.Fatalf("同じ問題が元の番号で戻らない: %+v", n)
		}
		h.scene(true)
		if len(c.notices.conds) != 0 {
			t.Errorf("評価済みの空で記録が残った")
		}
	})
	t.Run("NT-07 既定の入力は結び付きの評価（SI-17）: 一致で接続すると、欠落の注意が評価済みでベルに並ぶ", func(t *testing.T) {
		start := "Opening2"
		h := newHarness(t, func(_ *switcher.Config, d *Deps) {
			d.StandbyScene = "NoStandby"
			d.StartScene = &start
		})
		s := h.direct(h.directConnect(testCollection))
		if len(s.Notices.Items) != 2 || !h.core.notices.evalDone {
			t.Errorf("評価済みの欠落の注意が2件並ぶはず: %+v", s.Notices)
		}
	})
}

func TestNT08OBSRestart(t *testing.T) {
	t.Run("NT-08 OBS を起動し直しても、不一致とシーンの注意は元の番号で戻り、保留の間は数えない", func(t *testing.T) {
		h := newHarness(t, func(_ *switcher.Config, d *Deps) { d.sceneNotes = goneWhenMatch })
		// 不一致の接続: 不一致が出る。シーンは保留
		s := h.direct(h.directConnect(otherCollection))
		if got := codesOf(s.Notices); !slices.Equal(got, []string{"obs.collection_mismatch"}) {
			t.Fatalf("不一致 = %v", got)
		}
		mismatchID := s.Notices.Items[0].ID
		// 一致に戻す: 不一致は消え、シーン（Gone）が出る
		s = h.direct(switcher.SceneMapChanged{At: h.clk.Now(), Map: mapIn(testCollection)})
		if got := codesOf(s.Notices); !slices.Equal(got, []string{"obs.scene_missing"}) {
			t.Fatalf("一致 = %v", got)
		}
		sceneID, latest := s.Notices.Items[0].ID, s.Notices.Latest
		// 切断: 条件は保留（並べず数えず、番号を保つ）
		s = h.direct(switcher.OBSDisconnected{At: h.clk.Now()})
		if len(s.Notices.Items) != 0 || s.Notices.Unread != 0 || s.Notices.Latest != latest {
			t.Fatalf("切断中 = %+v", s.Notices)
		}
		// 再接続（同じ問題）: 元の番号で戻る
		s = h.direct(h.directConnect(testCollection))
		if got := ids(s.Notices); !slices.Equal(got, []uint64{sceneID}) || s.Notices.Latest != latest {
			t.Errorf("再接続 = %v latest=%d, want [%d] latest=%d", got, s.Notices.Latest, sceneID, latest)
		}
		_ = mismatchID
	})
	t.Run("NT-08 できごとは接続の保留の間も残る", func(t *testing.T) {
		h := newHarness(t)
		h.core.addEvent(evRenamed, i18n.New("test.renamed", "name", "A"), pageSwitching)
		s := h.direct(h.directConnect(otherCollection))
		if eventCount(s.Notices) != 1 {
			t.Errorf("できごとが消えた: %v", codesOf(s.Notices))
		}
		s = h.direct(switcher.OBSDisconnected{At: h.clk.Now()})
		if eventCount(s.Notices) != 1 {
			t.Errorf("切断でできごとが消えた")
		}
	})
}

func TestNT09ChangesAndReturns(t *testing.T) {
	t.Run("NT-09 match→mismatch→元の match: シーンは保留から元の番号、コレクションの不一致は新規と解消", func(t *testing.T) {
		h := newHarness(t, func(_ *switcher.Config, d *Deps) { d.sceneNotes = goneWhenMatch })
		s := h.direct(h.directConnect(testCollection))
		sceneID := s.Notices.Items[0].ID
		s = h.direct(switcher.SceneMapChanged{At: h.clk.Now(), Map: mapIn(otherCollection)})
		if got := codesOf(s.Notices); !slices.Equal(got, []string{"obs.collection_mismatch"}) {
			t.Fatalf("不一致 = %v", got)
		}
		mismatchID := s.Notices.Items[0].ID
		if mismatchID <= sceneID {
			t.Errorf("不一致は新しい番号のはず: %d <= %d", mismatchID, sceneID)
		}
		s = h.direct(switcher.SceneMapChanged{At: h.clk.Now(), Map: mapIn(testCollection)})
		if got := ids(s.Notices); !slices.Equal(got, []uint64{sceneID}) {
			t.Errorf("戻したあと = %v, want [%d]（不一致は解消、シーンは元の番号）", got, sceneID)
		}
		// 解消したあとの再発は新しい番号
		s = h.direct(switcher.SceneMapChanged{At: h.clk.Now(), Map: mapIn(otherCollection)})
		if s.Notices.Items[0].ID <= mismatchID {
			t.Errorf("再発の番号 = %d, want > %d", s.Notices.Items[0].ID, mismatchID)
		}
	})
	t.Run("NT-09 同じ名前でも注意の種類・値が変われば新しい番号で、確定して解消したあとの再発も新しい番号", func(t *testing.T) {
		h := matchedCore(t)
		c := h.core
		h.scene(true, sceneNote{Name: "A", Kind: noteMissing})
		id1 := c.notices.findCond(condKey(condSceneMissing, map[string]any{"name": "A"})).id
		h.scene(true, sceneNote{Name: "A", Kind: noteUnresolvable, Values: map[string]any{"reason": "x"}})
		if len(c.notices.conds) != 1 || c.notices.conds[0].id <= id1 {
			t.Fatalf("種類が変わったのに番号が新しくならない: %+v", c.notices.conds)
		}
		id2 := c.notices.conds[0].id
		h.scene(true, sceneNote{Name: "A", Kind: noteUnresolvable, Values: map[string]any{"reason": "y"}})
		if c.notices.conds[0].id <= id2 {
			t.Errorf("値が変わったのに番号が新しくならない")
		}
		id3 := c.notices.conds[0].id
		h.scene(true)
		h.scene(true, sceneNote{Name: "A", Kind: noteUnresolvable, Values: map[string]any{"reason": "y"}})
		if c.notices.conds[0].id <= id3 {
			t.Errorf("解消のあとの再発が新しい番号にならない")
		}
	})
}

func TestNT10ApplySettings(t *testing.T) {
	t.Run("NT-10 未接続で未指定→対象を入れる: 未指定は即削除、不一致・シーンは保留。空に戻すと新しい番号", func(t *testing.T) {
		h := newHarness(t, withCollection(""))
		h.start()
		h.settle()
		before := h.core.Snapshot().Notices
		if !slices.Equal(codesOf(before), []string{"obs.collection_unset"}) {
			t.Fatalf("起動 = %v", codesOf(before))
		}
		h.saveTarget(testCollection)
		after := h.waitSnap("対象あり", func(s Snapshot) bool { return s.OBS.CollectionSetting == testCollection }).Notices
		if len(after.Items) != 0 || after.Unread != 0 {
			t.Errorf("未接続で対象を入れたら未指定は消える: %+v", after)
		}
		h.saveTarget("")
		again := h.waitSnap("空", func(s Snapshot) bool { return s.OBS.CollectionSetting == "" }).Notices
		if len(again.Items) != 1 || again.Items[0].ID <= before.Items[0].ID {
			t.Errorf("再び空にしたら新しい番号: %v → %v", ids(before), ids(again))
		}
	})
}

func TestNT11LegacyAndUnknownName(t *testing.T) {
	t.Run("NT-11 legacy の間は未指定も分からず、旧不一致を消さずに保留。通常に戻れば元の番号", func(t *testing.T) {
		h := newHarness(t, withCollection(""))
		s := h.core.Snapshot()
		unsetID := s.Notices.Items[0].ID
		// legacy の接続: 対象が空でも未指定は分からない（番号を保って並べない）
		s = h.direct(switcher.OBSConnected{At: h.clk.Now(), Scene: camera, SceneUUID: camera, Map: mapIn(""), Legacy: true})
		if len(s.Notices.Items) != 0 || s.Notices.Latest != unsetID {
			t.Errorf("legacy = %+v", s.Notices)
		}
		if hasCode(s, "obs.collection_unset") {
			t.Errorf("legacy で未指定の注意が出た")
		}
		s = h.direct(switcher.OBSDisconnected{At: h.clk.Now()})
		if got := ids(s.Notices); !slices.Equal(got, []uint64{unsetID}) {
			t.Errorf("通常（未接続）に戻ったら元の番号: %v", got)
		}
	})
	t.Run("NT-11 現在名が空の接続は不一致を保留し、obs.collection_unknown は status だけでベルに加えない", func(t *testing.T) {
		h := newHarness(t)
		h.direct(h.directConnect(otherCollection)) // 不一致が出る
		unknown := mapIn("")
		s := h.direct(switcher.SceneMapChanged{At: h.clk.Now(), Map: unknown})
		if !hasCode(s, "obs.collection_unknown") {
			t.Fatalf("status の注意に unknown がない: %v", codes(s))
		}
		if len(s.Notices.Items) != 0 {
			t.Errorf("名前が読めない間にベルに並んだ: %v", codesOf(s.Notices))
		}
		if n := len(h.core.notices.conds); n != 1 {
			t.Errorf("旧不一致の記録 = %d件, want 1（消さない）", n)
		}
		for _, c := range h.core.notices.conds {
			if c.msg.Code == "obs.collection_unknown" {
				t.Errorf("collection_unknown を記録した")
			}
		}
		s = h.direct(switcher.SceneMapChanged{At: h.clk.Now(), Map: mapIn(otherCollection)})
		if len(s.Notices.Items) != 1 || s.Notices.Latest != 1 {
			t.Errorf("同じ不一致が元の番号で戻らない: %+v", s.Notices)
		}
	})
}

// withStandbyRecord は、待機の記録が Standby で残っている起動にする（OBS で改名されれば、改名の候補になる）。
func withStandbyRecord() option {
	return func(_ *switcher.Config, d *Deps) {
		d.SceneIDsTarget = idsTarget
		d.SceneIDsRestored = sceneids.File{Target: idsTarget, Entries: []sceneids.Entry{{Item: sceneids.ItemStandby, Name: standby, UUID: standby}}}
	}
}

func TestNT12WriteFailed(t *testing.T) {
	t.Run("NT-12 書込失敗は値のない1件で、同名の別注意を隠さず、初回評価までは保留、以後は接続に依らず並ぶ", func(t *testing.T) {
		h := newHarness(t, withStandbyRecord())
		c := h.core
		c.setWriteFailed(true) // 初回評価の前
		c.publish()
		if len(c.Snapshot().Notices.Items) != 0 {
			t.Fatalf("初回評価の前に並んだ")
		}
		id := c.notices.conds[0].id
		// 最初の評価（一致・改名の候補が残っている）で確定
		h.direct(switcher.OBSConnected{At: h.clk.Now(), Scene: camera, SceneUUID: camera, Map: renamedMap(standby, "Standby2")})
		h.scene(true, sceneNote{Name: "A", Kind: noteRenameBlocked, Values: map[string]any{"to": "B"}}, sceneNote{Name: "A", Kind: noteMissing})
		n := c.Snapshot().Notices
		if !slices.Contains(codesOf(n), "notice.scene_write_failed") || !slices.Contains(codesOf(n), "notice.scene_rename_blocked") || len(n.Items) != 2 {
			t.Fatalf("items = %v, want 書込失敗＋A の注意", codesOf(n))
		}
		if !slices.Contains(ids(n), id) {
			t.Errorf("書込失敗の番号が変わった")
		}
		// 30秒ごとの再試行で増えない（同じ状態を渡し直しても同じ番号）
		for range 3 {
			c.setWriteFailed(true)
		}
		latest := c.notices.latest
		// 切断しても書込失敗は並ぶ（シーンの注意は保留）。切断中は評価しない
		c.sceneNotes = func(collectionView, []string) (bool, []sceneNote) { return false, nil }
		s := h.direct(switcher.OBSDisconnected{At: h.clk.Now()})
		if got := codesOf(s.Notices); !slices.Equal(got, []string{"notice.scene_write_failed"}) || s.Notices.Latest != latest {
			t.Errorf("切断中 = %v latest=%d", got, s.Notices.Latest)
		}
		// 成功・対象変更で消える
		c.setWriteFailed(false)
		c.publish()
		if len(c.Snapshot().Notices.Items) != 0 {
			t.Errorf("書込成功で消えない")
		}
	})
	t.Run("NT-12 成功のできごとは項目ごとに別の番号", func(t *testing.T) {
		h := newHarness(t)
		a := h.core.addEvent(evRenamed, i18n.New("test.renamed", "name", "A"), pageSwitching)
		b := h.core.addEvent(evRenamed, i18n.New("test.renamed", "name", "B"), pageSwitching)
		if a == b || b != a+1 {
			t.Errorf("番号 = %d, %d", a, b)
		}
	})
}

func TestNT13SeenNotices(t *testing.T) {
	t.Run("NT-13 seen = max(seen, min(upto, latest))。latest と項目の id は変えない", func(t *testing.T) {
		h := newHarness(t)
		h.start()
		for range 5 {
			h.core.addEventViaLoop(t, h)
		}
		h.settle()
		h.waitSnap("5件", func(s Snapshot) bool { return s.Notices.Latest == 5 })
		call := func(upto uint64) Notices {
			if err := h.core.SeenNotices(context.Background(), upto); err != nil {
				t.Fatal(err)
			}
			return h.core.Snapshot().Notices
		}
		for _, tc := range []struct{ upto, wantSeen uint64 }{
			{0, 0}, {3, 3}, {2, 3}, {3, 3}, {99, 5}, {4, 5}, {0, 5},
		} {
			n := call(tc.upto)
			if n.Seen != tc.wantSeen || n.Latest != 5 {
				t.Errorf("upto=%d: seen/latest = %d/%d, want %d/5", tc.upto, n.Seen, n.Latest, tc.wantSeen)
			}
		}
		if n := h.core.Snapshot().Notices; len(n.Items) != 5 || n.Unread != 0 {
			t.Errorf("items = %d unread = %d", len(n.Items), n.Unread)
		}
	})
	t.Run("NT-13 保留中の古い条件も、カーソル以下なら再表示でも未読にならない", func(t *testing.T) {
		h := newHarness(t, func(_ *switcher.Config, d *Deps) { d.sceneNotes = goneWhenMatch })
		s := h.direct(h.directConnect(testCollection))
		id := s.Notices.Items[0].ID
		h.direct(switcher.OBSDisconnected{At: h.clk.Now()})
		h.core.notices.markSeen(id + 100) // 保留の間に、それより新しい番号まで既読にする
		s = h.direct(h.directConnect(testCollection))
		if len(s.Notices.Items) != 1 || s.Notices.Unread != 0 {
			t.Errorf("再表示 = %+v, want 並ぶが未読なし", s.Notices)
		}
	})
}

// addEventViaLoop は Run 中の core に、できごとを1件足す（エラーを MediaMTX 経由で起こす）。
func (c *Core) addEventViaLoop(t *testing.T, h *harness) {
	t.Helper()
	n := h.core.Snapshot().Notices.Latest
	h.setMediaMTX(mtxErr("ERR boom " + string(rune('a'+int(n)))))
	h.settle()
	h.waitSnap("次の番号", func(s Snapshot) bool { return s.Notices.Latest == n+1 })
}

func TestNT14OpenCloseFlow(t *testing.T) {
	t.Run("NT-14 開いて表示した番号と、閉じるときの送り直しで seen が進み、同じ POST の再送は安全", func(t *testing.T) {
		h := newHarness(t)
		h.start()
		call := func(upto uint64) Notices {
			if err := h.core.SeenNotices(context.Background(), upto); err != nil {
				t.Fatal(err)
			}
			return h.core.Snapshot().Notices
		}
		for range 3 {
			h.core.addEventViaLoop(t, h)
		}
		call(3) // 前から見ている seen=3
		h.core.addEventViaLoop(t, h)
		opened := h.core.Snapshot().Notices // ●用に固定した開いた時点の seen = 3
		if opened.Seen != 3 {
			t.Fatalf("前提 seen = %d", opened.Seen)
		}
		if n := call(4); n.Seen != 4 { // 開いた時に表示した最大 id を送る
			t.Fatalf("開いたとき: seen = %d", n.Seen)
		}
		h.core.addEventViaLoop(t, h) // 開いている間の新着
		if n := call(5); n.Seen != 5 {
			t.Errorf("閉じるときの送り直し: seen = %d, want 5", n.Seen)
		}
		if n := call(5); n.Seen != 5 || n.Unread != 0 { // 再送
			t.Errorf("再送: %+v", n)
		}
		// 返却 Snapshot が、開いた時点の seen=3 を壊さない（保存した写しは別物）
		if opened.Seen != 3 {
			t.Errorf("旧 Snapshot が書き換わった: %+v", opened)
		}
	})
}

func TestNT18Render(t *testing.T) {
	t.Run("NT-18 日英で文を直し、id/seen/unread は言語で変わらず、共有 Snapshot と Msg を変えない", func(t *testing.T) {
		h := newHarness(t, withCollection(""))
		h.core.offerError(LastError{At: t0, Source: SourceSwitcher, Message: i18n.Msg{Code: "switch.failed", Values: map[string]any{"purpose": i18n.New("purpose.stop_stream")}}})
		h.core.publish()
		s := h.core.Snapshot()
		before, _ := json.Marshal(s.Notices)
		rawBefore := cloneMsg(s.Notices.Items[0].Message)
		ja, _ := json.Marshal(s.Render(i18n.JA))
		en, _ := json.Marshal(s.Render(i18n.EN))
		var jm, em struct {
			Notices struct {
				Latest, Seen uint64
				Unread       int
				Items        []struct {
					ID      uint64
					Message string
				}
			}
		}
		if err := json.Unmarshal(ja, &jm); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(en, &em); err != nil {
			t.Fatal(err)
		}
		if jm.Notices.Latest != em.Notices.Latest || jm.Notices.Unread != em.Notices.Unread || jm.Notices.Items[0].ID != em.Notices.Items[0].ID {
			t.Errorf("言語で番号や未読が変わった: %+v / %+v", jm, em)
		}
		if jm.Notices.Items[0].Message == em.Notices.Items[0].Message || jm.Notices.Items[0].Message == "" || em.Notices.Items[1].Message == "" {
			t.Errorf("日英の文が同じ/空: %q / %q", jm.Notices.Items[0].Message, em.Notices.Items[0].Message)
		}
		after, _ := json.Marshal(h.core.Snapshot().Notices)
		if string(before) != string(after) || !reflect.DeepEqual(rawBefore, h.core.Snapshot().Notices.Items[0].Message) {
			t.Errorf("Render が共有の Snapshot を変えた")
		}
		// 入れ子の CameraMsg も直る
		cam := i18n.Msg{Code: "switch.item_failed", Values: map[string]any{"camera": i18n.CameraMsg("cam1", "メイン")}}
		if got := i18n.Render(i18n.JA, cam); got == "" {
			t.Errorf("入れ子の文が直らない")
		}
	})
	t.Run("NT-18 窓向けの生 Snapshot の Unread は HTTP の status と同じ", func(t *testing.T) {
		h := newHarness(t, withCollection(""))
		h.core.offerError(LastError{At: t0, Source: SourceSwitcher, Message: i18n.New("a")})
		h.core.publish()
		s := h.core.Snapshot()
		var m struct{ Notices struct{ Unread int } }
		b, _ := json.Marshal(s.Render(i18n.JA))
		_ = json.Unmarshal(b, &m)
		if m.Notices.Unread != s.Notices.Unread || s.Notices.Unread != 2 {
			t.Errorf("生 %d / HTTP %d, want 2", s.Notices.Unread, m.Notices.Unread)
		}
	})
}

func TestNT19LastErrorContract(t *testing.T) {
	t.Run("NT-19 既読の POST のあとも last_error を残し、notice_id は seen 以下", func(t *testing.T) {
		h := newHarness(t)
		h.start()
		h.core.addEventViaLoop(t, h)
		s := h.core.Snapshot()
		if s.LastError == nil || s.LastError.NoticeID == 0 || s.Notices.Unread != 1 {
			t.Fatalf("前提 = %+v", s)
		}
		if err := h.core.SeenNotices(context.Background(), s.Notices.Latest); err != nil {
			t.Fatal(err)
		}
		s = h.core.Snapshot()
		if s.LastError == nil {
			t.Fatalf("既読で last_error を消した")
		}
		if s.LastError.NoticeID > s.Notices.Seen || s.Notices.Unread != 0 {
			t.Errorf("notice_id = %d, seen = %d, unread = %d", s.LastError.NoticeID, s.Notices.Seen, s.Notices.Unread)
		}
	})
	t.Run("NT-19 追い出されても notice_id は発行済みの番号のまま", func(t *testing.T) {
		h := newHarness(t)
		c := h.core
		c.offerError(LastError{At: t0.Add(time.Hour), Source: SourceSwitcher, Message: i18n.New("first")})
		for i := range 25 {
			c.addEvent(evRenamed, i18n.New("test.renamed", "name", string(rune('A'+i))), pageSwitching)
		}
		c.publish()
		s := c.Snapshot()
		if s.LastError.NoticeID != 1 || s.Notices.Latest != 26 {
			t.Errorf("last_error.notice_id = %d latest = %d", s.LastError.NoticeID, s.Notices.Latest)
		}
		if slices.Contains(ids(s.Notices), 1) {
			t.Errorf("追い出されたはずの 1 が残っている")
		}
	})
}

func TestNT20RestartSameIDs(t *testing.T) {
	t.Run("NT-20 本体を起動し直しても、条件と既読を元の番号で戻し、書込失敗も初回評価まで並べない", func(t *testing.T) {
		path := noticesFileIn(t)
		store := NewNoticesStore()
		opt := func(_ *switcher.Config, d *Deps) { d.sceneNotes = goneWhenMatch }
		h1 := newHarness(t, withNoticesPath(path), withNoticesStore(store), opt)
		h1.start()
		h1.connectIn(testCollection)
		h1.settle()
		s := h1.waitSnap("シーン", func(s Snapshot) bool { return len(s.Notices.Items) == 1 })
		id, at := s.Notices.Items[0].ID, s.Notices.Items[0].At
		if err := h1.core.SeenNotices(context.Background(), id); err != nil {
			t.Fatal(err)
		}
		h1.cancel()
		<-h1.runDone
		// 新しい core（別の store: プロセスの起動し直し）はファイルから読む
		h2 := newHarness(t, withNoticesPath(path), withNoticesStore(NewNoticesStore()), opt)
		n := h2.core.Snapshot().Notices
		if len(n.Items) != 0 || n.Latest != id || n.Seen != id {
			t.Fatalf("起動直後 = %+v, want 保留で並ばず latest/seen を保つ", n)
		}
		s = h2.direct(h2.directConnect(testCollection))
		if len(s.Notices.Items) != 1 || s.Notices.Items[0].ID != id || !s.Notices.Items[0].At.Equal(at) {
			t.Errorf("接続後 = %+v, want 元の id/at", s.Notices.Items)
		}
		if s.Notices.Unread != 0 || s.Notices.Latest != id {
			t.Errorf("未読が増えた/番号が進んだ: %+v", s.Notices)
		}
	})
}

func TestNT22Compat(t *testing.T) {
	t.Run("NT-22 版1の未知の type だけ捨て、latest/seen は保つ。そのほかの構造の破れは全体を壊れとする", func(t *testing.T) {
		good := `{"version":1,"latest":12,"seen":10,"events":[` +
			`{"id":11,"kind":"event","type":"future_kind","at":"2026-12-10T00:00:00Z","message":{"nonsense":true},"page":""},` +
			`{"id":5,"kind":"event","type":"error","at":"2026-12-10T00:00:00Z","message":{"code":"x","values":{}},"page":""}],` +
			`"conditions":[{"key":{"type":"future_cond","values":{}},"id":12,"kind":"condition","at":"2026-12-10T00:00:00Z","message":{"code":"y","values":{}},"page":""}]}`
		st, err := parseNotices([]byte(good))
		if err != nil {
			t.Fatal(err)
		}
		if st.latest != 12 || st.seen != 10 || len(st.events) != 1 || len(st.conds) != 0 {
			t.Errorf("state = %+v", st)
		}
		bad := map[string]string{
			"重複した id":        `{"version":1,"latest":3,"seen":0,"events":[{"id":1,"kind":"event","type":"error","at":"2026-12-10T00:00:00Z","message":{"code":"x","values":{}},"page":""},{"id":1,"kind":"event","type":"error","at":"2026-12-10T00:00:00Z","message":{"code":"x","values":{}},"page":""}],"conditions":[]}`,
			"latest を超える id": `{"version":1,"latest":1,"seen":0,"events":[{"id":2,"kind":"event","type":"error","at":"2026-12-10T00:00:00Z","message":{"code":"x","values":{}},"page":""}],"conditions":[]}`,
			"id 0":           `{"version":1,"latest":1,"seen":0,"events":[{"id":0,"kind":"event","type":"error","at":"2026-12-10T00:00:00Z","message":{"code":"x","values":{}},"page":""}],"conditions":[]}`,
			"kind が違う":       `{"version":1,"latest":1,"seen":0,"events":[{"id":1,"kind":"condition","type":"error","at":"2026-12-10T00:00:00Z","message":{"code":"x","values":{}},"page":""}],"conditions":[]}`,
			"時刻が空":           `{"version":1,"latest":1,"seen":0,"events":[{"id":1,"kind":"event","type":"error","message":{"code":"x","values":{}},"page":""}],"conditions":[]}`,
			"文の code が空":     `{"version":1,"latest":1,"seen":0,"events":[{"id":1,"kind":"event","type":"error","at":"2026-12-10T00:00:00Z","message":{"code":"","values":{}},"page":""}],"conditions":[]}`,
			"値の型が未知":         `{"version":1,"latest":1,"seen":0,"events":[{"id":1,"kind":"event","type":"error","at":"2026-12-10T00:00:00Z","message":{"code":"x","values":{"a":{"type":"set","value":1}}},"page":""}],"conditions":[]}`,
			"できごとが null":     `{"version":1,"latest":1,"seen":0,"events":[null],"conditions":[]}`,
			"できごとが {}":       `{"version":1,"latest":1,"seen":0,"events":[{}],"conditions":[]}`,
			"できごとの type が空":  `{"version":1,"latest":1,"seen":0,"events":[{"id":1,"kind":"event","type":"","at":"2026-12-10T00:00:00Z","message":{"code":"x","values":{}},"page":""}],"conditions":[]}`,
			"できごとの type が数":  `{"version":1,"latest":1,"seen":0,"events":[{"id":1,"kind":"event","type":5,"at":"2026-12-10T00:00:00Z","message":{"code":"x","values":{}},"page":""}],"conditions":[]}`,
			"できごとが配列でない":     `{"version":1,"latest":1,"seen":0,"events":["x"],"conditions":[]}`,
			"条件が null":       `{"version":1,"latest":1,"seen":0,"events":[],"conditions":[null]}`,
			"条件が {}":         `{"version":1,"latest":1,"seen":0,"events":[],"conditions":[{}]}`,
			"条件の key が null": `{"version":1,"latest":1,"seen":0,"events":[],"conditions":[{"key":null,"id":1,"kind":"condition","at":"2026-12-10T00:00:00Z","message":{"code":"x","values":{}},"page":""}]}`,
			"条件の key が {}":   `{"version":1,"latest":1,"seen":0,"events":[],"conditions":[{"key":{},"id":1,"kind":"condition","at":"2026-12-10T00:00:00Z","message":{"code":"x","values":{}},"page":""}]}`,
			"条件の type が空":    `{"version":1,"latest":1,"seen":0,"events":[],"conditions":[{"key":{"type":"","values":{}},"id":1,"kind":"condition","at":"2026-12-10T00:00:00Z","message":{"code":"x","values":{}},"page":""}]}`,
			"条件キーの重複":        `{"version":1,"latest":2,"seen":0,"events":[],"conditions":[{"key":{"type":"collection_unset","values":{}},"id":1,"kind":"condition","at":"2026-12-10T00:00:00Z","message":{"code":"x","values":{}},"page":""},{"key":{"type":"collection_unset","values":{}},"id":2,"kind":"condition","at":"2026-12-10T00:00:00Z","message":{"code":"x","values":{}},"page":""}]}`,
		}
		for name, in := range bad {
			if _, err := parseNotices([]byte(in)); err == nil {
				t.Errorf("%s: 壊れとして扱われない", name)
			}
		}
		// 21件のできごと
		var ev []fileEvent
		for i := 1; i <= 21; i++ {
			ev = append(ev, fileEvent{ID: uint64(i), Kind: kindEvent, Type: evError, At: t0, Message: encodeMsg(i18n.New("x"))})
		}
		b, _ := json.Marshal(noticesFile{Version: 1, Latest: 21, Events: ev})
		if _, err := parseNotices(b); err == nil {
			t.Errorf("21件のできごとが通った")
		}
	})
	t.Run("NT-22 NoticesPath が空ならメモリだけで動き、保存の goroutine も入れ物も作らない", func(t *testing.T) {
		h := newHarness(t, withCollection(""))
		if h.core.noticesStore != nil {
			t.Fatalf("空の path で入れ物を作った")
		}
		h.start()
		h.settle()
		if h.core.noticePers != nil {
			t.Errorf("空の path で persister を作った")
		}
		if n := h.core.Snapshot().Notices; len(n.Items) != 1 {
			t.Errorf("メモリだけでも動く: %+v", n)
		}
	})
	t.Run("NT-22 値の型（入れ子の CameraMsg・文の配列・数・真偽・null）を保存して再読できる", func(t *testing.T) {
		msg := i18n.Msg{Code: "m", Values: map[string]any{
			"s": "str", "n": 3, "f": 1.5, "b": true, "z": nil,
			"cam":  i18n.CameraMsg("cam1", "メイン"),
			"list": []i18n.Msg{i18n.New("a", "x", "1"), i18n.New("b")},
		}}
		s := &noticeState{}
		s.addEvent(evError, msg, "", t0)
		st, err := parseNotices(encodeNotices(s.file()))
		if err != nil {
			t.Fatal(err)
		}
		if canonMsg(st.events[0].msg) != canonMsg(msg) {
			t.Errorf("正規形が保存の前後で違う:\n%s\n%s", canonMsg(msg), canonMsg(st.events[0].msg))
		}
		for _, lang := range []i18n.Lang{i18n.JA, i18n.EN} {
			if i18n.Render(lang, st.events[0].msg) != i18n.Render(lang, msg) {
				t.Errorf("%s の表示が保存の前後で違う", lang)
			}
		}
		// 再読した文でのまとめ（直前の判定を保存したできごとから復元できる）
		st.addEvent(evError, msg, "", t0.Add(time.Second))
		if len(st.events) != 1 {
			t.Errorf("再読したあとの同じエラーをまとめない: %d件", len(st.events))
		}
	})
}

func TestNT23StoppedAccepts(t *testing.T) {
	t.Run("NT-23 止め始めたあとの設定・既読・Command・SelectScene は、お知らせの番号も条件も設定も変えない", func(t *testing.T) {
		h := newHarness(t, withCollection(""))
		h.start()
		h.connect(false, standby)
		h.waitSnap("接続", func(s Snapshot) bool { return s.OBS.Connected })
		h.core.Stopping(h.ctx)
		h.settle()
		before := h.core.Snapshot().Notices
		setting := h.core.Settings().SceneCollection
		if len(before.Items) == 0 {
			t.Fatalf("前提: 未指定の注意がある: %+v", before)
		}
		name := testCollection
		if err := h.core.ApplySettings(h.ctx, SettingsChange{SceneCollection: &name}); !errors.Is(err, ErrStopped) {
			t.Errorf("設定 = %v, want ErrStopped", err)
		}
		if err := h.core.SeenNotices(h.ctx, before.Latest); !errors.Is(err, ErrStopped) {
			t.Errorf("既読 = %v, want ErrStopped", err)
		}
		var inv switcher.ErrInvalidState
		if err := h.core.Command(h.ctx, switcher.CmdStandbyOn); !errors.As(err, &inv) || inv.Reason != switcher.ReasonStopping {
			t.Errorf("Command = %v, want ErrInvalidState{ReasonStopping}", err)
		}
		if err := h.core.SelectScene(h.ctx, talk); !errors.As(err, &inv) || inv.Reason != switcher.ReasonStopping {
			t.Errorf("SelectScene = %v, want ErrInvalidState{ReasonStopping}", err)
		}
		h.settle()
		after := h.core.Snapshot().Notices
		if !reflect.DeepEqual(before, after) {
			t.Errorf("状態が変わった:\n前 %+v\n後 %+v", before, after)
		}
		if got := h.core.Settings().SceneCollection; got != setting {
			t.Errorf("設定が適用された: %q → %q", setting, got)
		}
	})
}

func TestNT24SceneConditionsRestored(t *testing.T) {
	t.Run("NT-24 保存から戻したシーンの条件は、一致するまで保留・同じ番号で残り、一致で評価されて消える（SI-17）", func(t *testing.T) {
		path := noticesFileIn(t)
		s := &noticeState{latest: 12, seen: 3}
		mk := func(typ string, id uint64, vals map[string]any) *noticeCond {
			return &noticeCond{typ: typ, vals: vals, id: id, at: t0, msg: condMessage(typ, vals), page: condPage(typ)}
		}
		s.conds = []*noticeCond{
			mk(condSceneUnresolvable, 10, map[string]any{"name": "U", "reason": "taken"}),
			mk(condSceneRenameBlocked, 11, map[string]any{"name": "R", "to": "R2"}),
			mk(condSceneWriteFailed, 12, map[string]any{}),
			mk(condSceneMissing, 9, map[string]any{"name": "M"}),
		}
		writeNotices(t, path, s.file())
		h := newHarness(t, withNoticesPath(path))
		// 不一致・切断の間は評価しない。条件は保留のまま、同じ番号で残る
		sn := h.direct(h.directConnect(otherCollection))
		sn = h.direct(switcher.OBSDisconnected{At: h.clk.Now()})
		if len(sn.Notices.Items) != 0 || sn.Notices.Seen != 3 {
			t.Errorf("保留のはずが並んだ: %+v", sn.Notices)
		}
		if got := len(h.core.notices.conds); got != 5 { // 保存した4件と、不一致の1件（保留の4件は消さない）
			t.Errorf("条件 = %d件, want 5", got)
		}
		// 一致で評価される。欠落もなく候補もないので、4件とも消える
		sn = h.direct(h.directConnect(testCollection))
		if len(sn.Notices.Items) != 0 || len(h.core.notices.conds) != 0 {
			t.Errorf("評価のあと、条件が残った: %+v conds=%d", sn.Notices, len(h.core.notices.conds))
		}
	})
}

// MediaMTX が同じ理由で続けて終わったときは、番号で新しい発生を見分ける（SI-12 の直し）。
func TestMediaMTXSameExitTwice(t *testing.T) {
	exit := func(seq uint64) supervisor.Status {
		return supervisor.Status{State: supervisor.StateDown, LastError: "MediaMTX が終了しました", LastMessage: i18n.New("mediamtx.exit"), ErrorSeq: seq}
	}
	t.Run("同じ文の終了が2回続くと1件のまま時刻と番号が進む", func(t *testing.T) {
		h := newHarness(t)
		h.start()
		h.setMediaMTX(exit(1))
		h.settle()
		s := h.waitSnap("1件", func(s Snapshot) bool { return s.Notices.Latest == 1 })
		firstAt := s.Notices.Items[0].At
		h.clk.Advance(5 * time.Second)
		h.setMediaMTX(exit(2))
		h.settle()
		s = h.waitSnap("まとめ", func(s Snapshot) bool { return s.Notices.Latest == 2 })
		if eventCount(s.Notices) != 1 || !slices.Equal(ids(s.Notices), []uint64{2}) {
			t.Errorf("items = %v, want [2] の1件", ids(s.Notices))
		}
		if !s.Notices.Items[0].At.After(firstAt) {
			t.Errorf("at が進んでいない")
		}
	})
	t.Run("間に別のできごとがあれば別の項目", func(t *testing.T) {
		h := newHarness(t)
		h.start()
		h.setMediaMTX(exit(1))
		h.settle()
		h.waitSnap("1件", func(s Snapshot) bool { return s.Notices.Latest == 1 })
		h.setMediaMTX(mtxErr("ERR other"))
		h.settle()
		h.waitSnap("別件", func(s Snapshot) bool { return s.Notices.Latest == 2 })
		h.setMediaMTX(exit(mtxErrSeq.Add(1)))
		h.settle()
		s := h.waitSnap("再発", func(s Snapshot) bool { return s.Notices.Latest == 3 })
		if eventCount(s.Notices) != 3 {
			t.Errorf("items = %v, want 3件（間に別があるので前の終了とはまとめない）", ids(s.Notices))
		}
	})
	t.Run("番号が同じなら（ただの再取得）何もしない", func(t *testing.T) {
		h := newHarness(t)
		h.start()
		h.setMediaMTX(exit(1))
		h.settle()
		h.waitSnap("1件", func(s Snapshot) bool { return s.Notices.Latest == 1 })
		h.clk.Advance(5 * time.Second)
		h.setMediaMTX(exit(1))
		h.settle()
		h.setMediaMTX(exit(1))
		h.settle()
		if n := h.core.Snapshot().Notices; n.Latest != 1 {
			t.Errorf("latest = %d, want 1", n.Latest)
		}
	})
}
