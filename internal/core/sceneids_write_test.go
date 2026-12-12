package core

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/teru358/irl-live-keeper/internal/i18n"
	"github.com/teru358/irl-live-keeper/internal/sceneids"
	"github.com/teru358/irl-live-keeper/internal/scenemap"
	"github.com/teru358/irl-live-keeper/internal/settings"
	"github.com/teru358/irl-live-keeper/internal/switcher"
)

// SI-17: 改名の設定ファイルへの書き込み（表 rename-write-table v0.2 §7 の RW-T01〜T18 のうち core の分）。
// 行名の付いた subtest にする。同期は偽のディスク（fsProbe）と偽の時計（fakeTimers）とチャネルで取り、sleep に頼らない。

// ---- 道具 ----

// renameEnv は世代をまたぐ保存の入れ物と、app の代わりの依頼の送り先（app と同じ容量1）。
type renameEnv struct {
	*idsEnv
	reqs chan RenameRequest
	wake chan struct{}

	mu       sync.Mutex
	sent     []sendObs     // 依頼を送る瞬間の、ファイルの控えの有無（sendProbe の記録）
	savedMax uint64        // 書けたと知らせのあった最大の revision
	savedSig chan struct{} // 書けた知らせのたびに入れる
}

// sendObs は依頼を送る直前に、scene-ids.json に同じ id の控えがあったか。
type sendObs struct {
	ID      int
	Durable bool
}

func newRenameEnv(t *testing.T, fake bool) *renameEnv {
	return &renameEnv{idsEnv: newIdsEnv(t, fake), reqs: make(chan RenameRequest, 1), wake: make(chan struct{}, 1), savedSig: make(chan struct{}, 1000)}
}

// optRename は、記録の保存の設定と、依頼の送り先を Deps に入れる。
func (e *renameEnv) optRename(t *testing.T) option {
	base := e.idsEnv.opt(t)
	return func(c *switcher.Config, d *Deps) {
		base(c, d)
		d.RenameRequests, d.RenameWake = e.reqs, e.wake
	}
}

// newHarness は記録の保存と依頼の送り先がある core を作り、保存の知らせを記録する。
func (e *renameEnv) newHarness(t *testing.T, opts ...option) *harness {
	t.Helper()
	h := newHarness(t, append([]option{e.optRename(t)}, opts...)...)
	e.watch(h)
	return h
}

func (e *renameEnv) watch(h *harness) {
	if e.path != "" {
		h.core.rn.sendProbe = func(r RenameRequest) {
			ok := false
			if b, err := os.ReadFile(e.path); err == nil {
				if f, err := sceneids.Parse(b); err == nil {
					ok = f.Writing != nil && f.Writing.ID == r.ID
				}
			}
			e.mu.Lock()
			e.sent = append(e.sent, sendObs{r.ID, ok})
			e.mu.Unlock()
		}
	}
	prev := h.core.observe
	h.core.observe = func(v any) {
		if s, ok := v.(sceneIDsSaved); ok {
			e.mu.Lock()
			e.savedMax = max(e.savedMax, s.Rev)
			e.mu.Unlock()
			e.savedSig <- struct{}{}
		}
		prev(v)
	}
}

// durable は、中核ループが静かな今の revision が書けるまで待ち、保存の知らせを処理させる。
func (e *renameEnv) durable(h *harness) {
	h.t.Helper()
	h.settle()
	rev := h.core.ids.rev
	deadline := time.After(wait)
	for {
		e.mu.Lock()
		got := e.savedMax
		e.mu.Unlock()
		if got >= rev {
			break
		}
		select {
		case <-e.savedSig:
		case <-deadline:
			h.t.Fatalf("revision %d が書けない（書けたのは %d まで）", rev, got)
		}
	}
	h.settle() // 知らせを処理したあとの Tick（観測は処理の前に出るため）
}

// take は app の worker の代わりに依頼を1件取り出し、core を起こす。
func (e *renameEnv) take(t *testing.T) RenameRequest {
	t.Helper()
	select {
	case r := <-e.reqs:
		select {
		case e.wake <- struct{}{}:
		default:
		}
		if e.path != "" {
			e.mu.Lock()
			var seen, durable bool
			for _, o := range e.sent {
				if o.ID == r.ID {
					seen, durable = true, o.Durable
				}
			}
			e.mu.Unlock()
			if !seen || !durable {
				t.Fatalf("依頼 id %d を送る瞬間に、控えがファイルになかった（観測 %v, 永続 %v）", r.ID, seen, durable)
			}
		}
		return r
	case <-time.After(wait):
		t.Fatalf("改名の依頼が来ない")
		return RenameRequest{}
	}
}

// none は依頼がないこと（待たない。呼ぶ前に、保存の完了と処理を同期させておく）。
func (e *renameEnv) none(t *testing.T) {
	t.Helper()
	select {
	case r := <-e.reqs:
		t.Fatalf("依頼が来てはいけない: %+v", r)
	default:
	}
}

// memHarness は記録の保存のない（メモリだけの）core。依頼の送り先は reqs。
func memHarness(t *testing.T, reqs chan RenameRequest, wake chan struct{}, opts ...option) *harness {
	t.Helper()
	return newHarness(t, append([]option{func(_ *switcher.Config, d *Deps) {
		d.SceneIDsTarget = idsTarget
		d.RenameRequests, d.RenameWake = reqs, wake
	}}, opts...)...)
}

// 例の改名: 待機シーン Standby を Standby2 に改名した地図。
func standbyRenamed(name string) *scenemap.Map { return renamedMap(standby, name) }

// current は中核ループが静かなときの、控えと revision。
func (h *harness) writing() *sceneids.Writing { return h.core.ids.file.Writing }

func names(standbyName string, rows ...settings.SceneNameRow) settings.SceneNames {
	return settings.SceneNames{Standby: standbyName, Fallbacks: rows}
}

// result は app の代わりに改名の結果を列へ入れ、処理させる。
func (h *harness) result(r RenameResult) {
	h.t.Helper()
	if err := h.core.EnqueueRenameResult(r); err != nil {
		h.t.Fatal(err)
	}
	// 観測は処理の前に出る。その結果が観測されたあとの Tick は、処理が終わってから処理される
	h.waitSeen("改名の結果", func(v any) bool { got, ok := v.(RenameResult); return ok && got.ID == r.ID && got.Outcome == r.Outcome })
	h.settle()
}

// writeFailedShown は status とベルのどちらにも「書けませんでした」が出ているか（2つが食い違えば fatal）。
func writeFailedShown(t *testing.T, h *harness) bool {
	t.Helper()
	s := h.core.Snapshot()
	st := hasCode(s, "notice.scene_write_failed")
	bell := slices.Contains(codesOf(s.Notices), "notice.scene_write_failed")
	if st != bell {
		t.Fatalf("status(%v) とベル(%v) の書込失敗が食い違う: %v / %v", st, bell, codes(s), codesOf(s.Notices))
	}
	return st
}

func eventCodes(n Notices) []string {
	var out []string
	for _, it := range n.Items {
		if it.Kind == kindEvent {
			out = append(out, it.Message.Code)
		}
	}
	return out
}

// ---- RW-T01 ----

func TestRWT01DurableWritingBarrier(t *testing.T) {
	t.Run("RW-T01 控えの保存を止めている間は頼まず、ループと通常入力は動く。通すと1回だけ、保存済みの控えで頼む", func(t *testing.T) {
		e := newRenameEnv(t, false)
		h := e.newHarness(t)
		h.start()
		h.settle()
		h.connectIn(testCollection)
		e.durable(h)
		gate, entered := make(chan struct{}), make(chan struct{}, 1)
		e.fs.beforeRename = func(from, to string) {
			select {
			case entered <- struct{}{}:
			default:
			}
			<-gate
		}
		h.sendMap(standbyRenamed("Standby2"))
		select {
		case <-entered:
		case <-time.After(wait):
			t.Fatal("控えの保存が始まらない")
		}
		// 保存が固まっていても、通常入力は処理され、依頼は出ない
		sc := h.core.Settings().Scenes
		h.save(SettingsChange{Scenes: &sc})
		h.settle()
		e.none(t)
		if h.writing() == nil || h.writing().ID != 1 {
			t.Fatalf("通常入力（名前が同じ）で控えが消えた: %+v", h.writing())
		}
		close(gate)
		req := e.take(t)
		if req.ID != 1 || req.Before.Standby != standby || req.After.Standby != "Standby2" || req.Target != idsTarget {
			t.Errorf("依頼 = %+v", req)
		}
		// 依頼の時点で、同じ控えが scene-ids.json にある（書く前の保存）
		if w := readIDs(t, e.path).Writing; w == nil || w.ID != 1 || w.After.Standby != "Standby2" {
			t.Errorf("依頼より前に保存されていない: %+v", w)
		}
		e.durable(h)
		e.none(t)
	})
	t.Run("RW-T01 保存に失敗している間は頼まず、再試行が成功してから1回だけ頼む", func(t *testing.T) {
		e := newRenameEnv(t, true)
		h := e.newHarness(t)
		h.start()
		h.settle()
		h.connectIn(testCollection)
		e.durable(h)
		e.fs.failWrite.Store(true)
		h.sendMap(standbyRenamed("Standby2"))
		retry := e.ft.nextOf(t, 5*time.Second, nil)
		h.settle()
		e.none(t)
		e.fs.failWrite.Store(false)
		retry.fire()
		if req := e.take(t); req.ID != 1 {
			t.Errorf("依頼 = %+v", req)
		}
		e.durable(h)
		e.none(t)
	})
	t.Run("RW-T01 古い・重複・破棄後の完了では頼まず、控えの revision 以上で1回だけ頼む（メモリ）", func(t *testing.T) {
		reqs, wake := make(chan RenameRequest, 1), make(chan struct{}, 1)
		h := memHarness(t, reqs, wake)
		h.start()
		h.settle()
		h.connectIn(testCollection)
		h.sendMap(standbyRenamed("Standby2"))
		h.settle()
		w := h.core.ids.rev // 控えを作った revision（このあと進まない）
		if h.writing() == nil || h.core.rn.writingRev != w {
			t.Fatalf("控えがない: %+v rev=%d/%d", h.writing(), h.core.rn.writingRev, w)
		}
		none := func(what string) {
			t.Helper()
			h.settle()
			select {
			case r := <-reqs:
				t.Fatalf("%s: 依頼が来た %+v", what, r)
			default:
			}
		}
		h.core.onSceneIDsWritten(w - 1)
		none("古い revision の完了")
		h.core.onSceneIDsWritten(w)
		h.settle()
		select {
		case r := <-reqs:
			if r.ID != 1 {
				t.Errorf("依頼 = %+v", r)
			}
		case <-time.After(wait):
			t.Fatal("控えの revision の完了で頼まない")
		}
		h.core.onSceneIDsWritten(w + 3)
		none("重複した完了")
	})
	t.Run("RW-T01 控えを捨てたあとに古い完了が届いても頼まない。作り直した控えは自分の revision まで待つ（メモリ）", func(t *testing.T) {
		reqs, wake := make(chan RenameRequest, 1), make(chan struct{}, 1)
		h := memHarness(t, reqs, wake)
		h.start()
		h.settle()
		h.connectIn(testCollection)
		h.sendMap(standbyRenamed("Standby2"))
		h.settle()
		w1 := h.core.rn.writingRev
		h.sendMap(standbyRenamed("Standby3")) // 候補が変わった。旧い控えを捨て、新しい控え（id 2）を作る
		h.settle()
		if w := h.writing(); w == nil || w.ID != 2 || w.After.Standby != "Standby3" {
			t.Fatalf("作り直し: %+v", w)
		}
		w2 := h.core.rn.writingRev
		if w2 <= w1 {
			t.Fatalf("revision が進んでいない: %d → %d", w1, w2)
		}
		h.core.onSceneIDsWritten(w1) // 古い控えの完了
		h.settle()
		select {
		case r := <-reqs:
			t.Fatalf("古い控えの完了で頼んだ: %+v", r)
		default:
		}
		h.core.onSceneIDsWritten(w2)
		h.settle()
		select {
		case r := <-reqs:
			if r.ID != 2 || r.After.Standby != "Standby3" {
				t.Errorf("依頼 = %+v", r)
			}
		case <-time.After(wait):
			t.Fatal("新しい控えの完了で頼まない")
		}
		// 頼んだ控えが、OBS が元の名前に戻ったことで捨てられたあとの完了は、頼まない
		h.core.onSceneIDsWritten(w2 + 100)
		h.settle()
		select {
		case r := <-reqs:
			t.Fatalf("重複: %+v", r)
		default:
		}
	})
	t.Run("RW-T01 停止の開始のあとは頼まない（メモリ）", func(t *testing.T) {
		reqs, wake := make(chan RenameRequest, 1), make(chan struct{}, 1)
		h := memHarness(t, reqs, wake)
		h.start()
		h.settle()
		h.connectIn(testCollection)
		h.sendMap(standbyRenamed("Standby2"))
		h.settle()
		w := h.core.rn.writingRev
		h.core.Stopping(context.Background())
		h.core.onSceneIDsWritten(w)
		h.settle()
		select {
		case r := <-reqs:
			t.Fatalf("停止のあとに頼んだ: %+v", r)
		default:
		}
	})
	t.Run("RW-T01 保存を止めたまま、別のシーンを選んだ保存が続くと、旧い控えは頼まず、新しい記録の UUID を保つ", func(t *testing.T) {
		e := newRenameEnv(t, false)
		h := e.newHarness(t)
		h.start()
		h.settle()
		h.connectIn(testCollection)
		e.durable(h)
		gate, entered := make(chan struct{}), make(chan struct{}, 1)
		e.fs.beforeRename = func(from, to string) {
			select {
			case entered <- struct{}{}:
			default:
			}
			<-gate
		}
		h.sendMap(standbyRenamed("Standby2"))
		select {
		case <-entered:
		case <-time.After(wait):
			t.Fatal("控えの保存が始まらない")
		}
		// 人が待機を Talk に選び（Z）、続けて別の UUID のシーン Camera2（A）を選び直す
		for _, name := range []string{talk, camera2} {
			sc := h.core.Settings().Scenes
			sc.Standby = name
			h.save(SettingsChange{Scenes: &sc})
		}
		h.settle()
		close(gate)
		e.durable(h)
		e.none(t)
		got, ok := entryOf(h.core.ids.file, sceneids.ItemStandby)
		if !ok || got.UUID != camera2 || got.Name != camera2 {
			t.Errorf("記録 = %+v, want (%s, %s)", got, camera2, camera2)
		}
		if f := readIDs(t, e.path); f.Writing != nil {
			t.Errorf("控えが残った: %+v", f.Writing)
		}
		if n := eventCount(h.core.Snapshot().Notices); n != 0 {
			t.Errorf("改名のお知らせが出た: %v", codesOf(h.core.Snapshot().Notices))
		}
	})
	t.Run("RW-T01 保存を止めたまま OBS が元の名前へ戻ると、保存が通っても書き込みもお知らせもない", func(t *testing.T) {
		e := newRenameEnv(t, false)
		h := e.newHarness(t)
		h.start()
		h.settle()
		h.connectIn(testCollection)
		e.durable(h)
		gate, entered := make(chan struct{}), make(chan struct{}, 1)
		e.fs.beforeRename = func(from, to string) {
			select {
			case entered <- struct{}{}:
			default:
			}
			<-gate
		}
		h.sendMap(standbyRenamed("Standby2"))
		select {
		case <-entered:
		case <-time.After(wait):
			t.Fatal("控えの保存が始まらない")
		}
		h.sendMap(testMap()) // 元の名前に戻った
		h.settle()
		close(gate)
		e.durable(h)
		e.none(t)
		if h.writing() != nil || len(h.core.Snapshot().Notices.Items) != 0 {
			t.Errorf("控え %+v / お知らせ %v", h.writing(), codesOf(h.core.Snapshot().Notices))
		}
	})
}

// ---- RW-T02 ----

func TestRWT02SaveBeforeRename(t *testing.T) {
	t.Run("RW-T02 保存待ちの After が変わると旧い控えを捨て、新しい id で保存し直し、新しい控えだけ頼む", func(t *testing.T) {
		e := newRenameEnv(t, false)
		h := e.newHarness(t)
		h.start()
		h.settle()
		h.connectIn(testCollection)
		e.durable(h)
		gate, entered := make(chan struct{}), make(chan struct{}, 1)
		e.fs.beforeRename = func(from, to string) {
			select {
			case entered <- struct{}{}:
			default:
			}
			<-gate
		}
		h.sendMap(standbyRenamed("Standby2"))
		<-entered
		h.sendMap(standbyRenamed("Standby3"))
		h.settle()
		close(gate)
		req := e.take(t)
		if req.ID != 2 || req.After.Standby != "Standby3" {
			t.Errorf("依頼 = %+v, want 新しい控え（id 2, Standby3）", req)
		}
		e.durable(h)
		e.none(t)
	})
	t.Run("RW-T02 空の地図・不一致・切断では、保存待ちの控えを捨てず、保存が済んだら頼む", func(t *testing.T) {
		for name, act := range map[string]func(h *harness){
			"空の地図": func(h *harness) {
				h.sendMap(&scenemap.Map{Collection: testCollection, Scenes: map[string]scenemap.Container{}, Groups: map[string]scenemap.Container{}})
			},
			"不一致": func(h *harness) { h.mapIn(otherCollection) },
			"切断":  func(h *harness) { h.disconnect() },
		} {
			t.Run(name, func(t *testing.T) {
				e := newRenameEnv(t, false)
				h := e.newHarness(t)
				h.start()
				h.settle()
				h.connectIn(testCollection)
				e.durable(h)
				gate, entered := make(chan struct{}), make(chan struct{}, 1)
				e.fs.beforeRename = func(from, to string) {
					select {
					case entered <- struct{}{}:
					default:
					}
					<-gate
				}
				h.sendMap(standbyRenamed("Standby2"))
				<-entered
				act(h)
				h.settle()
				if w := h.writing(); w == nil || w.ID != 1 {
					t.Fatalf("控えが消えた: %+v", w)
				}
				close(gate)
				if req := e.take(t); req.ID != 1 {
					t.Errorf("依頼 = %+v", req)
				}
			})
		}
	})
	t.Run("RW-T02 人が別の名前を保存すると、保存待ち・結果待ちのどちらでも控えを即捨てる。古い Written は名前だけ取り入れる", func(t *testing.T) {
		for _, phase := range []string{"保存待ち", "結果待ち"} {
			t.Run(phase, func(t *testing.T) {
				e := newRenameEnv(t, false)
				h := e.newHarness(t)
				h.start()
				h.settle()
				h.connectIn(testCollection)
				e.durable(h)
				var gate chan struct{}
				entered := make(chan struct{}, 1)
				if phase == "保存待ち" {
					gate = make(chan struct{})
					e.fs.beforeRename = func(from, to string) {
						select {
						case entered <- struct{}{}:
						default:
						}
						<-gate
					}
				}
				h.sendMap(standbyRenamed("Standby2"))
				var req RenameRequest
				if phase == "保存待ち" {
					<-entered
				} else {
					req = e.take(t) // 頼んだ。結果はまだ
				}
				sc := h.core.Settings().Scenes
				sc.Standby = talk // 人が別の待機を保存した
				h.save(SettingsChange{Scenes: &sc})
				h.settle()
				if h.writing() != nil {
					t.Fatalf("Before が違うのに控えが残った: %+v", h.writing())
				}
				if gate != nil {
					close(gate)
					e.durable(h)
					e.none(t)
					return
				}
				// 結果待ちだった控えの Written が届く。id が合わないので、記録は移さず、お知らせも出さず、名前だけ取り入れる
				h.result(RenameResult{ID: req.ID, Outcome: RenameWritten, Names: names("Standby2")})
				if got := h.core.Settings().Scenes.Standby; got != "Standby2" {
					t.Errorf("名前を取り入れていない: %q", got)
				}
				if got := eventCodes(h.core.Snapshot().Notices); len(got) != 0 {
					t.Errorf("古い結果でお知らせが出た: %v", got)
				}
			})
		}
	})
	t.Run("RW-T02 人が古い名前のまま保存しても、結果待ちの控えは捨てない（Before が同じ）", func(t *testing.T) {
		e := newRenameEnv(t, false)
		h := e.newHarness(t)
		h.start()
		h.settle()
		h.connectIn(testCollection)
		e.durable(h)
		h.sendMap(standbyRenamed("Standby2"))
		req := e.take(t)
		sc := h.core.Settings().Scenes
		h.save(SettingsChange{Scenes: &sc})
		if h.writing() == nil || h.writing().ID != req.ID {
			t.Fatalf("控えが消えた: %+v", h.writing())
		}
		h.result(RenameResult{ID: req.ID, Outcome: RenameWritten, Names: names("Standby2")})
		if e, _ := entryOf(h.core.ids.file, sceneids.ItemStandby); e.Name != "Standby2" || e.UUID != standby {
			t.Errorf("記録 = %+v", e)
		}
	})
	t.Run("RW-T02 行の順・開始時のシーン（無効）の名前を人が保存しても、Before が違えば控えを捨て、設定の入力のあとの引き直しで新しい控えを作る", func(t *testing.T) {
		e := newRenameEnv(t, false)
		h := e.newHarness(t, withRows(switcher.FallbackRow{Scene: camera, Fallback: talk}, switcher.FallbackRow{Scene: camera2, Fallback: talk}),
			func(_ *switcher.Config, d *Deps) { d.StartSceneName = opening })
		h.start()
		h.settle()
		h.connectIn(testCollection)
		e.durable(h)
		h.sendMap(standbyRenamed("Standby2"))
		if req := e.take(t); req.ID != 1 {
			t.Fatalf("依頼 = %+v", req)
		}
		sc := h.core.Settings().Scenes
		sc.SceneFallbacks = []switcher.FallbackRow{sc.SceneFallbacks[1], sc.SceneFallbacks[0]} // 行の順を入れ替えた
		h.save(SettingsChange{Scenes: &sc})
		w := h.writing()
		if w == nil || w.ID != 2 || w.Before.Fallbacks[0].Scene != camera2 {
			t.Fatalf("行の順が違うのに旧い控えが残った（新しい Before の控え id 2 のはず）: %+v", w)
		}
		e.durable(h)
		if req := e.take(t); req.ID != 2 || req.Before.Fallbacks[0].Scene != camera2 {
			t.Fatalf("依頼 = %+v", req)
		}
		sc = h.core.Settings().Scenes
		sc.StartSceneName = "Opening2" // 無効の開始時のシーンの名前を替えた保存
		h.save(SettingsChange{Scenes: &sc})
		if w := h.writing(); w == nil || w.ID != 3 || w.Before.Start != "Opening2" {
			t.Errorf("開始時のシーン（無効）の名前が違うのに旧い控えが残った: %+v", w)
		}
	})
}

// ---- RW-T05 ----

func TestRWT05OfflineResult(t *testing.T) {
	t.Run("RW-T05 切断中の Written は記録を移し、全量を投影して、持ち主・戻り先を保つ。再接続で正しい UUID を引く", func(t *testing.T) {
		e := newRenameEnv(t, false)
		h := e.newHarness(t)
		h.start()
		h.settle()
		h.autoStandby(camera) // 自動の待機（戻り先 Camera）
		e.durable(h)
		h.sendMap(standbyRenamed("Standby2"))
		req := e.take(t)
		h.disconnect()
		h.settle()
		calls := len(h.obs.Calls())
		h.result(RenameResult{ID: req.ID, Outcome: RenameWritten, Names: names("Standby2")})
		if e, _ := entryOf(h.core.ids.file, sceneids.ItemStandby); e.Name != "Standby2" || e.UUID != standby {
			t.Errorf("記録 = %+v", e)
		}
		if h.writing() != nil {
			t.Errorf("控えが残った: %+v", h.writing())
		}
		if s := h.core.Snapshot(); !standbyIs("auto", camera)(s) {
			t.Errorf("改名だけで持ち主・戻り先が変わった: %+v", s.OBS.Standby)
		}
		if tb := h.core.ids.tbl; tb.Bindings["Standby2"] != standby {
			t.Errorf("切断中の投影 = %+v", tb)
		}
		h.connectWith(standbyRenamed("Standby2"))
		h.settle()
		if tb := h.core.ids.tbl; tb.Bindings["Standby2"] != standby || len(tb.Unresolvable) != 0 {
			t.Errorf("再接続後の結び付き = %+v", tb)
		}
		if got := h.core.Snapshot().SceneDetails[standby].Name; got != "Standby2" {
			t.Errorf("待機のシーン = %q", got)
		}
		if n := len(h.obs.Calls()); n != calls {
			t.Errorf("改名の取り込みで OBS の操作が出た: %v", h.obs.Calls()[calls:])
		}
	})
	t.Run("RW-T05 依頼のあとにコレクションが不一致になっても、Written は取り入れ、閉門は保ち、OBS を操作しない。一致へ戻ると引ける", func(t *testing.T) {
		e := newRenameEnv(t, false)
		h := e.newHarness(t)
		h.start()
		h.settle()
		h.connectIn(testCollection)
		e.durable(h)
		h.sendMap(standbyRenamed("Standby2"))
		req := e.take(t)
		h.mapIn(otherCollection)
		h.settle()
		calls := len(h.obs.Calls())
		h.result(RenameResult{ID: req.ID, Outcome: RenameWritten, Names: names("Standby2")})
		if g := h.core.gateSent; g != switcher.GateClosed {
			t.Errorf("閉門を保っていない: %v", g)
		}
		if n := len(h.obs.Calls()); n != calls {
			t.Errorf("OBS の操作が出た: %v", h.obs.Calls()[calls:])
		}
		if e, _ := entryOf(h.core.ids.file, sceneids.ItemStandby); e.Name != "Standby2" || e.UUID != standby {
			t.Errorf("記録 = %+v", e)
		}
		h.sendMap(standbyRenamed("Standby2")) // 一致へ戻る
		h.settle()
		if tb := h.core.ids.tbl; tb.Bindings["Standby2"] != standby {
			t.Errorf("一致へ戻ったあとの結び付き = %+v", tb)
		}
	})
	t.Run("RW-T05 非一致・空の地図でも、設定の入力で記録を整えて保存し、未知への移行で条件の番号を保つ", func(t *testing.T) {
		e := newRenameEnv(t, false)
		h := e.newHarness(t)
		h.start()
		h.settle()
		h.connectIn(testCollection)
		e.durable(h)
		h.sendMap(standbyRenamed("Standby2"))
		req := e.take(t)
		h.result(RenameResult{ID: req.ID, Outcome: RenameFailed})
		if !writeFailedShown(t, h) {
			t.Fatal("書込失敗が出ない")
		}
		id := noticeIDOf(h, "notice.scene_write_failed")
		h.mapIn(otherCollection) // 不一致（未知）
		h.settle()
		if !writeFailedShown(t, h) {
			t.Errorf("不一致で書込失敗が消えた")
		}
		sc := h.core.Settings().Scenes
		sc.Standby = talk
		h.save(SettingsChange{Scenes: &sc}) // 記録を整える（値違いの記録を捨てる）
		e.durable(h)
		if _, ok := entryOf(readIDs(t, e.path), sceneids.ItemStandby); ok {
			t.Errorf("値違いの記録を整えて保存していない")
		}
		if got := noticeIDOf(h, "notice.scene_write_failed"); got != id {
			t.Errorf("条件の番号が変わった: %d → %d", id, got)
		}
	})
}

// ---- RW-T06 ----

func TestRWT06FailedAndRecovery(t *testing.T) {
	t.Run("RW-T06 Failed は古い名前・正しい UUID のまま、status とベルに同じ1件。結果処理では再依頼せず、次の一致の引き直しで新しい id で再試行し、成功で消える", func(t *testing.T) {
		e := newRenameEnv(t, false)
		h := e.newHarness(t)
		h.start()
		h.settle()
		h.connectIn(testCollection)
		e.durable(h)
		h.sendMap(standbyRenamed("Standby2"))
		req := e.take(t)
		h.result(RenameResult{ID: req.ID, Outcome: RenameFailed})
		if !writeFailedShown(t, h) {
			t.Fatal("書込失敗が出ない")
		}
		if got := h.core.Settings().Scenes.Standby; got != standby {
			t.Errorf("名前が替わった: %q", got)
		}
		if e, _ := entryOf(h.core.ids.file, sceneids.ItemStandby); e.Name != standby || e.UUID != standby {
			t.Errorf("記録 = %+v", e)
		}
		if tb := h.core.ids.tbl; tb.Bindings[standby] != standby {
			t.Errorf("結び付き = %+v", tb)
		}
		if h.writing() != nil {
			t.Errorf("控えが残った: %+v", h.writing())
		}
		e.durable(h)
		e.none(t) // 結果の処理だけでは再依頼しない
		before := h.core.Snapshot().Notices.Latest
		// 30秒ごとの同値の読み直しで、新しい id の控え・依頼。注意の番号は増えない
		h.sendMap(standbyRenamed("Standby2"))
		req2 := e.take(t)
		if req2.ID != 2 {
			t.Errorf("再試行の id = %d, want 2", req2.ID)
		}
		h.settle()
		if got := h.core.Snapshot().Notices.Latest; got != before {
			t.Errorf("再試行で番号が進んだ: %d → %d", before, got)
		}
		if n := countItems(h.core.Snapshot().Notices, "notice.scene_write_failed"); n != 1 {
			t.Errorf("書込失敗の条件 = %d件", n)
		}
		h.result(RenameResult{ID: req2.ID, Outcome: RenameWritten, Names: names("Standby2")})
		if writeFailedShown(t, h) {
			t.Errorf("成功しても書込失敗が消えない")
		}
		if got := eventCodes(h.core.Snapshot().Notices); !slices.Equal(got, []string{"notice.scene_renamed"}) {
			t.Errorf("できごと = %v", got)
		}
	})
	t.Run("RW-T06 理由の文は日英とも出る（status とベルで同じ文）", func(t *testing.T) {
		m := condMessage(condSceneWriteFailed, nil)
		for _, lang := range []i18n.Lang{i18n.JA, i18n.EN} {
			if s := i18n.Render(lang, m); s == "" || s == m.Code {
				t.Errorf("%s の文がない: %q", lang, s)
			}
		}
	})
}

func countItems(n Notices, code string) int {
	c := 0
	for _, it := range n.Items {
		if it.Message.Code == code {
			c++
		}
	}
	return c
}

// noticeIDOf はベルに並んでいる、その文の番号（なければ 0）。
func noticeIDOf(h *harness, code string) uint64 {
	for _, it := range h.core.Snapshot().Notices.Items {
		if it.Message.Code == code {
			return it.ID
		}
	}
	return 0
}

// ---- RW-T08 ----

func TestRWT08CandidateGone(t *testing.T) {
	failed := func(t *testing.T) (*harness, *renameEnv) {
		e := newRenameEnv(t, false)
		h := e.newHarness(t)
		h.start()
		h.settle()
		h.connectIn(testCollection)
		e.durable(h)
		h.sendMap(standbyRenamed("Standby2"))
		req := e.take(t)
		h.result(RenameResult{ID: req.ID, Outcome: RenameFailed})
		if !writeFailedShown(t, h) {
			t.Fatal("書込失敗が出ない")
		}
		return h, e
	}
	t.Run("RW-T08 OBS が元の名前へ戻ると、注意と回数が消える", func(t *testing.T) {
		h, _ := failed(t)
		h.sendMap(testMap())
		h.settle()
		if writeFailedShown(t, h) || h.core.rn.latch || h.core.rn.deferred != 0 {
			t.Errorf("消えない: %v %+v", codes(h.core.Snapshot()), h.core.rn)
		}
	})
	t.Run("RW-T08 人が別の名前を選び直すと、注意が消える", func(t *testing.T) {
		h, _ := failed(t)
		sc := h.core.Settings().Scenes
		sc.Standby = talk
		h.save(SettingsChange{Scenes: &sc})
		if writeFailedShown(t, h) {
			t.Errorf("消えない: %v", codes(h.core.Snapshot()))
		}
	})
	t.Run("RW-T08 対象を変えると、注意と回数が消える", func(t *testing.T) {
		h, _ := failed(t)
		h.saveTarget(otherCollection)
		if writeFailedShown(t, h) || h.core.rn.latch {
			t.Errorf("消えない: %v", codes(h.core.Snapshot()))
		}
	})
	t.Run("RW-T08 空の地図・切断（未評価）では消えず、候補があって当てられない（blocked）ときも消えない", func(t *testing.T) {
		h, _ := failed(t)
		h.sendMap(&scenemap.Map{Collection: testCollection, Scenes: map[string]scenemap.Container{}, Groups: map[string]scenemap.Container{}})
		h.settle()
		if !writeFailedShown(t, h) {
			t.Errorf("空の地図で消えた")
		}
		h.disconnect()
		h.settle()
		if !writeFailedShown(t, h) {
			t.Errorf("切断で消えた")
		}
	})
	t.Run("RW-T08 候補があって当てられない（blocked）ときも、書込失敗は消えない", func(t *testing.T) {
		e := newRenameEnv(t, false)
		h := e.newHarness(t, withRows(switcher.FallbackRow{Scene: camera, Fallback: talk}))
		h.start()
		h.settle()
		h.connectIn(testCollection)
		e.durable(h)
		h.sendMap(standbyRenamed("Standby2"))
		req := e.take(t)
		h.result(RenameResult{ID: req.ID, Outcome: RenameFailed})
		// 待機と待機先が同じ新しい名前になる。候補は残っている（当てられない）ので、消さない
		h.sendMap(sameNamed("Merged", standby, talk))
		h.settle()
		if !writeFailedShown(t, h) || h.writing() != nil {
			t.Errorf("blocked で書込失敗が消えたか、控えを作った: %v %+v", codes(h.core.Snapshot()), h.writing())
		}
	})
}

// ---- RW-T09 ----

func TestRWT09DeferredFive(t *testing.T) {
	// 結果を1件ずつ返し、外部入力（同値の地図の読み直し）で候補を作り直す。返した回数が n 回のときの書込失敗の出方を見る。
	run := func(t *testing.T, outcomes ...RenameOutcome) (*harness, *renameEnv) {
		e := newRenameEnv(t, false)
		h := e.newHarness(t)
		h.start()
		h.settle()
		h.connectIn(testCollection)
		e.durable(h)
		for i, o := range outcomes {
			h.sendMap(standbyRenamed("Standby2"))
			req := e.take(t)
			if req.ID != i+1 {
				t.Fatalf("%d 回目の id = %d", i+1, req.ID)
			}
			h.result(RenameResult{ID: req.ID, Outcome: o})
			want := i+1 >= 5
			if got := writeFailedShown(t, h); got != want {
				t.Fatalf("%d 回目: 書込失敗 = %v, want %v", i+1, got, want)
			}
			e.durable(h)
			e.none(t) // 結果の処理だけでは、増えも再依頼もしない
		}
		return h, e
	}
	t.Run("RW-T09 Later だけ5回で出る（4回では出ない）", func(t *testing.T) {
		run(t, RenameLater, RenameLater, RenameLater, RenameLater, RenameLater)
	})
	t.Run("RW-T09 前提が変わっただけ5回で出る", func(t *testing.T) {
		run(t, RenamePreconditionsChanged, RenamePreconditionsChanged, RenamePreconditionsChanged, RenamePreconditionsChanged, RenamePreconditionsChanged)
	})
	t.Run("RW-T09 交互の合計5回で出る。上限5に飽和し、6回目でも番号は増えない", func(t *testing.T) {
		h, e := run(t, RenameLater, RenamePreconditionsChanged, RenameLater, RenamePreconditionsChanged, RenameLater)
		latest := h.core.Snapshot().Notices.Latest
		h.sendMap(standbyRenamed("Standby2"))
		req := e.take(t)
		h.result(RenameResult{ID: req.ID, Outcome: RenameLater})
		if got := h.core.Snapshot().Notices.Latest; !writeFailedShown(t, h) || h.core.rn.deferred != deferredLimit || got != latest {
			t.Errorf("飽和: deferred=%d latest=%d→%d", h.core.rn.deferred, latest, got)
		}
	})
	t.Run("RW-T09 成功と、候補がなくなる有効な評価で回数が戻る。古い id・重複した結果は数えない", func(t *testing.T) {
		h, e := run(t, RenameLater, RenameLater, RenameLater, RenameLater)
		// 古い id（今の控えがない）・重複した結果は、数えない
		h.result(RenameResult{ID: 4, Outcome: RenameLater})
		h.result(RenameResult{ID: 99, Outcome: RenamePreconditionsChanged})
		if h.core.rn.deferred != 4 || writeFailedShown(t, h) {
			t.Fatalf("数えた: %d", h.core.rn.deferred)
		}
		// 候補がなくなる評価（OBS が元の名前へ）で戻る
		h.sendMap(testMap())
		h.settle()
		if h.core.rn.deferred != 0 {
			t.Errorf("候補なしで戻らない: %d", h.core.rn.deferred)
		}
		// 成功で戻る
		h.sendMap(standbyRenamed("Standby2"))
		req := e.take(t)
		h.result(RenameResult{ID: req.ID, Outcome: RenameLater})
		h.sendMap(standbyRenamed("Standby2"))
		req = e.take(t)
		h.result(RenameResult{ID: req.ID, Outcome: RenameWritten, Names: names("Standby2")})
		if h.core.rn.deferred != 0 || h.core.rn.latch {
			t.Errorf("成功で戻らない: %+v", h.core.rn)
		}
	})
	t.Run("RW-T09 設定の保存が生む結果（Later）も、設定の入力のあとの引き直しで数える", func(t *testing.T) {
		e := newRenameEnv(t, false)
		h := e.newHarness(t)
		h.start()
		h.settle()
		h.connectIn(testCollection)
		e.durable(h)
		h.sendMap(standbyRenamed("Standby2"))
		req := e.take(t)
		h.result(RenameResult{ID: req.ID, Outcome: RenameLater})
		sc := h.core.Settings().Scenes
		h.save(SettingsChange{Scenes: &sc}) // 設定の入力のあと、一致の引き直しが新しい控えを作る
		e.durable(h)
		if r := e.take(t); r.ID != 2 {
			t.Errorf("設定の入力のあとの依頼 = %+v", r)
		}
		if h.core.rn.deferred != 1 {
			t.Errorf("回数 = %d, want 1", h.core.rn.deferred)
		}
	})
}

// ---- RW-T11 ----

func TestRWT11BlockedAllOrNothing(t *testing.T) {
	rows := withRows(switcher.FallbackRow{Scene: camera, Fallback: talk})
	t.Run("RW-T11 重なる候補があれば、全部の候補を書かず、両方の名前の注意が出る。人が片方に別の名前を選ぶと、残りが書ける", func(t *testing.T) {
		e := newRenameEnv(t, false)
		h := e.newHarness(t, rows)
		h.start()
		h.settle()
		h.connectIn(testCollection)
		e.durable(h)
		h.sendMap(sameNamed("Merged", standby, talk))
		e.durable(h)
		e.none(t)
		if h.writing() != nil {
			t.Fatalf("控えを作った: %+v", h.writing())
		}
		overlap := 0
		var others []string
		for _, w := range h.core.Snapshot().OBS.Warnings {
			if w.Code == "notice.scene_rename_overlap" {
				overlap++
				others = append(others, w.Values["other"].(string))
			}
		}
		if overlap != 2 {
			t.Fatalf("重なりの注意 = %d件: %v", overlap, codes(h.core.Snapshot()))
		}
		for _, lang := range []i18n.Lang{i18n.JA, i18n.EN} {
			for _, w := range h.core.Snapshot().OBS.Warnings {
				if w.Code == "notice.scene_rename_overlap" {
					if s := i18n.Render(lang, w); s == w.Code || !strings.Contains(s, "Merged") || !strings.Contains(s, w.Values["other"].(string)) {
						t.Errorf("%s の文が、変更先と重なった相手を出さない: %q", lang, s)
					}
				}
			}
		}
		// 古い名前のまま選び直しても、記録は生きたまま、改名したシーンにつながり続ける
		sc := h.core.Settings().Scenes
		h.save(SettingsChange{Scenes: &sc})
		if tb := h.core.ids.tbl; tb.Bindings[standby] != standby {
			t.Errorf("古い名前のままの選び直しで結び付きが変わった: %+v", tb.Bindings)
		}
		// 人が待機に別の名前を選ぶと、重なりが解け、待機先の候補（Talk → Merged）だけが書ける
		sc = h.core.Settings().Scenes
		sc.Standby = "Standby3"
		h.save(SettingsChange{Scenes: &sc})
		e.durable(h)
		req := e.take(t)
		if req.After.Fallbacks[0].Fallback != "Merged" || req.After.Standby != "Standby3" {
			t.Errorf("依頼 = %+v", req)
		}
		h.result(RenameResult{ID: req.ID, Outcome: RenameWritten, Names: req.After})
		if f, ok := entryOfRow(h.core.ids.file, sceneids.ItemFallbackFallback, camera); !ok || f.UUID != talk || f.Name != "Merged" {
			t.Errorf("待機先の記録 = %+v ok=%v", f, ok)
		}
	})
	t.Run("RW-T11 名前の検証に通らない候補は、全部書かない（検証の誤り）", func(t *testing.T) {
		e := newRenameEnv(t, false)
		h := e.newHarness(t, rows)
		h.start()
		h.settle()
		h.connectIn(testCollection)
		e.durable(h)
		// 待機先の Talk を、行の scene の Camera と同じ名前に改名（自分自身を待機先にする）
		h.sendMap(renamedMap(talk, camera))
		h.settle()
		e.durable(h)
		e.none(t)
		if h.writing() != nil {
			t.Errorf("検証に通らないのに控えを作った: %+v", h.writing())
		}
	})
}

func entryOfRow(f sceneids.File, item sceneids.Item, row string) (sceneids.Entry, bool) {
	for _, e := range f.Entries {
		if e.Item == item && e.Row == row {
			return e, true
		}
	}
	return sceneids.Entry{}, false
}

// ---- RW-T03（core の分: 書けた結果と通常保存の列の順） ----

// swappedRows は待機先の2行（Camera:Talk、Camera2:Talk）の scene どうしが OBS で入れ替わった地図。
func swappedRows() *scenemap.Map {
	m := testMap()
	a, b := m.Scenes[camera], m.Scenes[camera2]
	a.Name, b.Name = camera2, camera
	m.Scenes[camera], m.Scenes[camera2] = a, b
	return m
}

func twoRows() option {
	return withRows(switcher.FallbackRow{Scene: camera, Fallback: talk}, switcher.FallbackRow{Scene: camera2, Fallback: talk})
}

func TestRWT03WrittenThenNormalFourForms(t *testing.T) {
	// 書けた結果（行の scene の入れ替え）のあとに、通常保存が続く。ファイルの順どおりに処理され、通常保存が書いた値が最後に残る。
	forms := map[string]func(sc *SceneSettings, change *SettingsChange){
		"シーン切替": func(sc *SceneSettings, _ *SettingsChange) { sc.Standby = camera2 },
		"カメラだけ": func(_ *SceneSettings, c *SettingsChange) {
			c.Cameras = []CameraSettings{{ID: mainCam, Name: "別名", OnBad: scenemap.MotionStandby, Thresholds: testThresholds}}
		},
		"対象だけ":     func(_ *SceneSettings, c *SettingsChange) { v := otherCollection; c.SceneCollection = &v },
		"無効Start名": func(sc *SceneSettings, _ *SettingsChange) { sc.StartSceneName = "Opening2" },
	}
	for name, form := range forms {
		t.Run("RW-T03 "+name+"×行の入れ替え: 結果、通常保存の順に処理する", func(t *testing.T) {
			e := newRenameEnv(t, false)
			h := e.newHarness(t, twoRows(), func(_ *switcher.Config, d *Deps) { d.StartSceneName = opening })
			h.start()
			h.settle()
			h.connectIn(testCollection)
			e.durable(h)
			h.sendMap(swappedRows())
			req := e.take(t)
			// 結果と通常保存を、ファイルを書いた順に列へ入れる（通常保存は書けたあとの名前から作る）
			if err := h.core.EnqueueRenameResult(RenameResult{ID: req.ID, Outcome: RenameWritten, Names: req.After}); err != nil {
				t.Fatal(err)
			}
			sc := SceneSettings{Standby: req.After.Standby, AutoEnabled: true, StartSceneName: opening}
			for _, r := range req.After.Fallbacks {
				sc.SceneFallbacks = append(sc.SceneFallbacks, switcher.FallbackRow{Scene: r.Scene, Fallback: r.Fallback})
			}
			change := SettingsChange{Scenes: &sc}
			form(&sc, &change)
			h.save(change)
			h.settle()
			s := h.core.Settings().Scenes
			wantStandby := req.After.Standby
			if name == "シーン切替" {
				wantStandby = camera2
			}
			if s.Standby != wantStandby {
				t.Errorf("待機 = %q, want %q", s.Standby, wantStandby)
			}
			if name == "無効Start名" && s.StartSceneName != "Opening2" {
				t.Errorf("開始時のシーン = %q", s.StartSceneName)
			}
			if name == "カメラだけ" && (s.Standby != standby || s.SceneFallbacks[0].Scene != camera2 || s.SceneFallbacks[1].Scene != camera) {
				t.Errorf("カメラだけの保存で名前が戻った: %+v", s)
			}
			if name == "対象だけ" {
				return // 対象を替えると記録は全部捨てる
			}
			if name != "シーン切替" {
				k1, _ := entryOfRow(h.core.ids.file, sceneids.ItemFallbackScene, camera2)
				k2, _ := entryOfRow(h.core.ids.file, sceneids.ItemFallbackScene, camera)
				if k1.UUID != camera || k2.UUID != camera2 {
					t.Errorf("入れ替えで取り違えた: %+v %+v", k1, k2)
				}
			}
		})
	}
	t.Run("RW-T03 書けた結果は、配信中でも settings_applied を出さない", func(t *testing.T) {
		e := newRenameEnv(t, false)
		h := e.newHarness(t)
		sub := h.core.SubscribeEvents(100)
		h.start()
		h.settle()
		h.connect(true, camera) // 配信中
		e.durable(h)
		h.sendMap(standbyRenamed("Standby2"))
		req := e.take(t)
		h.result(RenameResult{ID: req.ID, Outcome: RenameWritten, Names: names("Standby2")})
		for {
			select {
			case ev := <-sub.C:
				if ev.Kind() == "settings_applied" {
					t.Fatalf("書けた結果で settings_applied が出た: %+v", ev)
				}
				continue
			default:
			}
			break
		}
		// 通常の保存は、同じ配信中なら出す（対照）
		sc := h.core.Settings().Scenes
		h.save(SettingsChange{Scenes: &sc})
		select {
		case ev := <-sub.C:
			if ev.Kind() != "settings_applied" {
				t.Errorf("event = %s", ev.Kind())
			}
		case <-time.After(wait):
			t.Errorf("通常の保存で settings_applied が出ない（対照）")
		}
	})
}

// ---- RW-T10（core の分: 合わない結果は何もしない） ----

func TestRWT10UnmatchedResults(t *testing.T) {
	t.Run("RW-T10 id の合わない Failed・Later・前提変更は、記録・名前・控え・回数・注意の何も変えない", func(t *testing.T) {
		e := newRenameEnv(t, false)
		h := e.newHarness(t)
		h.start()
		h.settle()
		h.connectIn(testCollection)
		e.durable(h)
		h.sendMap(standbyRenamed("Standby2"))
		req := e.take(t)
		rev, entries, deferred := h.core.ids.rev, h.entriesOf(), h.core.rn.deferred
		for _, o := range []RenameOutcome{RenameFailed, RenameLater, RenamePreconditionsChanged} {
			h.result(RenameResult{ID: req.ID + 10, Outcome: o})
		}
		if h.core.ids.rev != rev || !slices.Equal(entries, h.entriesOf()) || h.core.rn.deferred != deferred || h.core.rn.latch {
			t.Errorf("合わない結果で状態が変わった: rev %d→%d %+v", rev, h.core.ids.rev, h.core.rn)
		}
		if w := h.writing(); w == nil || w.ID != req.ID {
			t.Errorf("控えが消えた: %+v", w)
		}
		if writeFailedShown(t, h) {
			t.Errorf("注意が出た")
		}
	})
	t.Run("RW-T10 対象を変えて控えを捨てたあとの古い Written は、記録を移さず・お知らせも出さず、名前だけ列の順に取り入れる", func(t *testing.T) {
		e := newRenameEnv(t, false)
		h := e.newHarness(t)
		h.start()
		h.settle()
		h.connectIn(testCollection)
		e.durable(h)
		h.sendMap(standbyRenamed("Standby2"))
		req := e.take(t)
		h.saveTarget(otherCollection) // 対象を変えた。記録と控えを全部捨てる
		if h.writing() != nil || len(h.entriesOf()) != 0 {
			t.Fatalf("捨てていない: %+v %v", h.writing(), h.entriesOf())
		}
		h.result(RenameResult{ID: req.ID, Outcome: RenameWritten, Names: names("Standby2")})
		if got := h.core.Settings().Scenes.Standby; got != "Standby2" {
			t.Errorf("名前を取り入れていない: %q", got)
		}
		if len(h.entriesOf()) != 0 {
			t.Errorf("記録を移した: %v", h.entriesOf())
		}
		if got := eventCodes(h.core.Snapshot().Notices); len(got) != 0 {
			t.Errorf("お知らせが出た: %v", got)
		}
	})
	t.Run("RW-T10 結果が閉じたあとに届いても何もしない（停止の開始後）", func(t *testing.T) {
		e := newRenameEnv(t, false)
		h := e.newHarness(t)
		h.start()
		h.settle()
		h.connectIn(testCollection)
		e.durable(h)
		h.sendMap(standbyRenamed("Standby2"))
		req := e.take(t)
		h.core.Stopping(context.Background())
		if err := h.core.EnqueueRenameResult(RenameResult{ID: req.ID, Outcome: RenameWritten, Names: names("Standby2")}); !errors.Is(err, ErrStopped) {
			t.Errorf("停止のあとの投入 = %v, want ErrStopped", err)
		}
		if got := h.core.Settings().Scenes.Standby; got != standby {
			t.Errorf("名前が替わった: %q", got)
		}
	})
}

// ---- RW-T13 ----

// sceneCodes は status の警告のうち、シーンの設定の注意の文（コード→文の JA）。
func statusSceneMsgs(s Snapshot) map[string]bool {
	out := map[string]bool{}
	for _, w := range s.OBS.Warnings {
		switch w.Code {
		case "obs.scene_missing", "notice.scene_unresolvable", "notice.scene_rename_blocked", "notice.scene_rename_overlap", "notice.scene_write_failed":
			out[i18n.Render(i18n.JA, w)] = true
		}
	}
	return out
}

func bellSceneMsgs(s Snapshot) map[string]bool {
	out := map[string]bool{}
	for _, it := range s.Notices.Items {
		if it.Kind == kindCondition && it.Page == pageSwitching {
			out[i18n.Render(i18n.JA, it.Message)] = true
		}
	}
	return out
}

func sameSet(a, b map[string]bool) bool {
	if len(a) != len(b) {
		return false
	}
	for k := range a {
		if !b[k] {
			return false
		}
	}
	return true
}

func TestRWT13AllResolveNotes(t *testing.T) {
	restored := func(entries ...sceneids.Entry) option {
		return func(_ *switcher.Config, d *Deps) {
			d.SceneIDsTarget = idsTarget
			d.SceneIDsRestored = sceneids.File{Target: idsTarget, Entries: entries}
		}
	}
	type tc struct {
		name string
		opts []option
		m    *scenemap.Map
		want []string // status に出るコード（重複なし、順不同）
	}
	taken := testMap() // Talk のシーンが Standby に改名され、旧 Standby は消えた
	delete(taken.Scenes, standby)
	tc1 := taken.Scenes[talk]
	tc1.Name = standby
	taken.Scenes[talk] = tc1
	rebuilt := testMap() // 待機の記録の UUID のシーンは消え、同じ名前の別のシーンがある
	rs := rebuilt.Scenes[standby]
	delete(rebuilt.Scenes, standby)
	rebuilt.Scenes["standby-new"] = rs
	cases := []tc{
		{"引けない（taken）と、重なって直せなかった改名（blocked）",
			[]option{withRows(switcher.FallbackRow{Scene: camera, Fallback: talk}), restored(sceneids.Entry{Item: sceneids.ItemFallbackFallback, Row: camera, Name: talk, UUID: talk})},
			taken, []string{"notice.scene_unresolvable", "notice.scene_rename_overlap"}},
		{"引けない（conflict: 同じ名前に2つの UUID）",
			[]option{withRows(switcher.FallbackRow{Scene: camera, Fallback: standby}), restored(
				sceneids.Entry{Item: sceneids.ItemStandby, Name: standby, UUID: standby}, sceneids.Entry{Item: sceneids.ItemFallbackFallback, Row: camera, Name: standby, UUID: talk})},
			testMap(), []string{"notice.scene_unresolvable"}},
		{"作り直し（rebuilt）は注意でなくできごと", []option{restored(sceneids.Entry{Item: sceneids.ItemStandby, Name: standby, UUID: standby})}, rebuilt, nil},
		{"待機と有効な開始時のシーンの欠落（同じ名前は1件）",
			[]option{withStandby("Nope"), withStartScene("Nope")}, testMap(), []string{"obs.scene_missing"}},
		{"空の待機・無効な開始時のシーンの欠落は出さない", []option{withStandby(""), func(_ *switcher.Config, d *Deps) { d.StartSceneName = "Nope" }}, testMap(), nil},
	}
	for _, c := range cases {
		t.Run("RW-T13 "+c.name, func(t *testing.T) {
			h := newHarness(t, c.opts...) // 既定の注意の入口（nil Deps）で、実際に評価する
			h.start()
			h.settle()
			h.connectWith(c.m)
			h.settle()
			h.settle()
			s := h.core.Snapshot()
			var got []string
			for code := range map[string]bool{"obs.scene_missing": true, "notice.scene_unresolvable": true, "notice.scene_rename_blocked": true, "notice.scene_rename_overlap": true} {
				n := 0
				for _, w := range s.OBS.Warnings {
					if w.Code == code {
						n++
					}
				}
				if n > 0 {
					got = append(got, code)
				}
			}
			slices.Sort(got)
			want := slices.Clone(c.want)
			slices.Sort(want)
			if !slices.Equal(got, want) {
				t.Errorf("status の注意 = %v, want %v", got, want)
			}
			if !sameSet(statusSceneMsgs(s), bellSceneMsgs(s)) {
				t.Errorf("status とベルの文が違う:\n status %v\n bell   %v", statusSceneMsgs(s), bellSceneMsgs(s))
			}
			if strings := eventCodes(s.Notices); c.name == "作り直し（rebuilt）は注意でなくできごと" && !slices.Equal(strings, []string{"notice.scene_rebuilt"}) {
				t.Errorf("できごと = %v", strings)
			}
		})
	}
	t.Run("RW-T13 待機先の行の欠落は、名前ごとに1件で、status とベルの文が同じ（同じ名前が複数の行にあっても1件）", func(t *testing.T) {
		h := newHarness(t, withRows(switcher.FallbackRow{Scene: camera, Fallback: "Gone"}, switcher.FallbackRow{Scene: camera2, Fallback: "Gone"}))
		h.start()
		h.settle()
		h.connectIn(testCollection)
		h.settle()
		h.settle()
		s := h.core.Snapshot()
		if n := countItems(s.Notices, "obs.scene_missing"); n != 1 {
			t.Errorf("ベル %d件", n)
		}
		n := 0
		for _, w := range s.OBS.Warnings {
			if w.Code == "obs.scene_missing" && w.Values["name"] == "Gone" {
				n++
			}
		}
		if n != 1 {
			t.Errorf("status %d件: %v", n, codes(s))
		}
		if !sameSet(statusSceneMsgs(s), bellSceneMsgs(s)) {
			t.Errorf("status とベルの文が違う:\n status %v\n bell   %v", statusSceneMsgs(s), bellSceneMsgs(s))
		}
		// 行ごとの Machine の警告は、その行への影響だけを言い、理由（OBS にない・引けない）は言わない。理由は名前単位の注意だけが言う
		rowWarn := 0
		for _, w := range s.OBS.Warnings {
			if w.Code != "fallback.target" && w.Code != "fallback.scene" {
				continue
			}
			rowWarn++
			for _, lang := range []i18n.Lang{i18n.JA, i18n.EN} {
				txt := i18n.Render(lang, w)
				if strings.Contains(txt, "OBS にない") || strings.Contains(txt, "not in OBS") || !strings.Contains(txt, "Gone") {
					t.Errorf("%s: 行の警告が理由を言うか、名前を出さない: %q", lang, txt)
				}
			}
		}
		if rowWarn != 2 {
			t.Errorf("行ごとの警告 = %d件, want 2（行ごと）: %v", rowWarn, codes(s))
		}
	})
	t.Run("RW-T13 同じ名前を複数の役割・行で使っても、欠落は名前ごと1件（status もベルも）", func(t *testing.T) {
		h := newHarness(t, withStandby("Nope"), withStartScene("Nope"), withRows(switcher.FallbackRow{Scene: camera, Fallback: "Nope"}, switcher.FallbackRow{Scene: camera2, Fallback: "Nope"}))
		h.start()
		h.settle()
		h.connectIn(testCollection)
		h.settle()
		h.settle()
		s := h.core.Snapshot()
		if n := countItems(s.Notices, "obs.scene_missing"); n != 1 {
			t.Errorf("ベル %d件", n)
		}
		n := 0
		for _, w := range s.OBS.Warnings {
			if w.Code == "obs.scene_missing" && w.Values["name"] == "Nope" {
				n++
			}
		}
		if n != 1 {
			t.Errorf("status %d件: %v", n, codes(s))
		}
	})
	t.Run("RW-T13 評価済みの空で消え、不一致・空の地図では並べず番号を保ち、作り直しのできごとは読み直しで増えない", func(t *testing.T) {
		h := newHarness(t, withStandby("Nope"))
		h.start()
		h.settle()
		h.connectIn(testCollection)
		h.settle()
		h.settle()
		id := noticeIDOf(h, "obs.scene_missing")
		if id == 0 {
			t.Fatal("欠落の注意が出ない")
		}
		h.mapIn(otherCollection) // 不一致: 並べず、番号を保つ
		h.settle()
		h.settle()
		if noticeIDOf(h, "obs.scene_missing") != 0 {
			t.Errorf("不一致で並んだ")
		}
		h.sendMap(&scenemap.Map{Collection: testCollection, Scenes: map[string]scenemap.Container{}, Groups: map[string]scenemap.Container{}})
		h.settle()
		h.mapIn(testCollection) // 一致へ戻る
		h.settle()
		h.settle()
		if got := noticeIDOf(h, "obs.scene_missing"); got != id {
			t.Errorf("番号が変わった: %d → %d", id, got)
		}
		// 欠落が解けると消える（評価済みの空）
		m := testMap()
		m.Scenes["Nope"] = scenemap.Container{Name: "Nope"}
		h.sendMap(m)
		h.settle()
		h.settle()
		if noticeIDOf(h, "obs.scene_missing") != 0 {
			t.Errorf("解けても消えない")
		}
	})
	t.Run("RW-T13 作り直しのできごとは、地図の読み直しで増えない", func(t *testing.T) {
		h := newHarness(t, restored(sceneids.Entry{Item: sceneids.ItemStandby, Name: standby, UUID: standby}))
		h.start()
		h.settle()
		h.connectWith(rebuilt)
		h.settle()
		for range 3 {
			h.sendMap(rebuilt) // 30秒ごとの読み直し
			h.settle()
		}
		h.settle()
		if got := eventCodes(h.core.Snapshot().Notices); !slices.Equal(got, []string{"notice.scene_rebuilt"}) {
			t.Errorf("できごと = %v", got)
		}
	})
}

// ---- RW-T14 ----

func TestRWT14WrittenAndRenameDuringWrite(t *testing.T) {
	t.Run("RW-T14 A→B の書き込み中に OBS が C へ改名しても、書けたあとは (B, uuid)、次の候補は B→C。名前・公開の設定・記録・待機の持ち主が更新される", func(t *testing.T) {
		e := newRenameEnv(t, false)
		h := e.newHarness(t)
		h.start()
		h.settle()
		h.autoStandby(camera)
		e.durable(h)
		h.sendMap(standbyRenamed("Standby2"))
		req := e.take(t)
		h.sendMap(standbyRenamed("Standby3")) // 書いている間に、また改名
		h.settle()
		e.none(t) // 結果待ちの間は、別の依頼を作らない
		calls := len(h.obs.Calls())
		h.result(RenameResult{ID: req.ID, Outcome: RenameWritten, Names: req.After})
		if got := h.core.Settings().Scenes.Standby; got != "Standby2" {
			t.Errorf("公開の設定 = %q", got)
		}
		if e, _ := entryOf(h.core.ids.file, sceneids.ItemStandby); e.Name != "Standby2" || e.UUID != standby {
			t.Errorf("記録 = %+v", e)
		}
		if w := h.writing(); w == nil || w.ID != 2 || w.Before.Standby != "Standby2" || w.After.Standby != "Standby3" {
			t.Fatalf("次の候補の控え = %+v", w)
		}
		e.durable(h)
		if r := e.take(t); r.ID != 2 || r.Before.Standby != "Standby2" || r.After.Standby != "Standby3" {
			t.Errorf("次の依頼 = %+v", r)
		}
		if got := h.core.Snapshot().SceneDetails[standby].Name; got != "Standby3" {
			t.Errorf("表示 = %q", got)
		}
		if s := h.core.Snapshot(); !standbyIs("auto", camera)(s) {
			t.Errorf("待機の持ち主・戻り先が変わった: %+v", s.OBS.Standby)
		}
		if n := len(h.obs.Calls()); n != calls {
			t.Errorf("OBS の操作が出た: %v", h.obs.Calls()[calls:])
		}
		if got := eventCodes(h.core.Snapshot().Notices); !slices.Equal(got, []string{"notice.scene_renamed"}) {
			t.Errorf("できごと = %v", got)
		}
	})
	t.Run("RW-T14 成功のできごとは変更項目ごと（同じ名前の複数項目も別件）。重複した結果では増えない", func(t *testing.T) {
		e := newRenameEnv(t, false)
		h := e.newHarness(t, withRows(switcher.FallbackRow{Scene: camera, Fallback: standby}))
		h.start()
		h.settle()
		h.connectIn(testCollection)
		e.durable(h)
		h.sendMap(standbyRenamed("Standby2"))
		req := e.take(t)
		if n := len(h.writing().Changes); n != 2 {
			t.Fatalf("変更 = %d件 %+v", n, h.writing().Changes)
		}
		h.result(RenameResult{ID: req.ID, Outcome: RenameWritten, Names: req.After})
		h.result(RenameResult{ID: req.ID, Outcome: RenameWritten, Names: req.After}) // 重複
		if got := eventCodes(h.core.Snapshot().Notices); len(got) != 2 {
			t.Errorf("できごと = %v, want 2件（待機と待機先）", got)
		}
	})
	t.Run("RW-T14 行の scene だけの改名では、行の鍵だけを移した fallback の側にお知らせを出さない", func(t *testing.T) {
		e := newRenameEnv(t, false)
		h := e.newHarness(t, withRows(switcher.FallbackRow{Scene: camera, Fallback: talk}))
		h.start()
		h.settle()
		h.connectIn(testCollection)
		e.durable(h)
		h.sendMap(renamedMap(camera, "CameraX"))
		req := e.take(t)
		if n := len(h.writing().Changes); n != 2 {
			t.Fatalf("変更 = %d件 %+v（scene と、鍵だけ移る fallback）", n, h.writing().Changes)
		}
		h.result(RenameResult{ID: req.ID, Outcome: RenameWritten, Names: req.After})
		if got := eventCodes(h.core.Snapshot().Notices); len(got) != 1 {
			t.Errorf("できごと = %v, want 1件", got)
		}
		if f, ok := entryOfRow(h.core.ids.file, sceneids.ItemFallbackFallback, "CameraX"); !ok || f.UUID != talk {
			t.Errorf("fallback の記録が新しい行の鍵に移っていない: %+v ok=%v", f, ok)
		}
	})
}

// ---- RW-T16 ----

func TestRWT16RestartAndCrashThreePoints(t *testing.T) {
	// 1つ目の core が、控えを保存して依頼を出した（結果は返らない）ところまで進め、止める。ディスクに残る控えと記録を引き継ぐ。
	crashed := func(t *testing.T, e *renameEnv, rows bool, m *scenemap.Map, opts ...option) {
		t.Helper()
		var o []option
		if rows {
			o = append(o, twoRows())
		}
		h := e.newHarness(t, append(o, opts...)...)
		h.start()
		h.settle()
		h.connectIn(testCollection)
		e.durable(h)
		h.sendMap(m)
		e.take(t)
		e.durable(h)
		h.cancel()
		<-h.runDone
	}
	next := func(t *testing.T, e *renameEnv, opts ...option) *harness {
		t.Helper()
		<-time.After(0)
		h := newHarness(t, append([]option{e.optRename(t)}, opts...)...) // LoadSceneIDs でディスクから読む
		e.watch(h)
		return h
	}
	t.Run("RW-T16 控えを書く前に落ちた: 控えはなく、次の地図で同じ候補をもう一度作る", func(t *testing.T) {
		e := newRenameEnv(t, false)
		h := e.newHarness(t)
		h.start()
		h.settle()
		h.connectIn(testCollection)
		e.durable(h)
		h.cancel()
		<-h.runDone
		h2 := next(t, e)
		if h2.writing() != nil {
			t.Fatalf("控えがある: %+v", h2.writing())
		}
		h2.start()
		h2.settle()
		h2.connectWith(standbyRenamed("Standby2"))
		if r := e.take(t); r.After.Standby != "Standby2" {
			t.Errorf("依頼 = %+v", r)
		}
	})
	t.Run("RW-T16 控えを保存したあと・設定を書く前に落ちた（設定は before）: 控えだけ消し、記録は維持し、次の地図でもう一度候補", func(t *testing.T) {
		e := newRenameEnv(t, false)
		crashed(t, e, false, standbyRenamed("Standby2"))
		if f := readIDs(t, e.path); f.Writing == nil {
			t.Fatalf("控えが保存されていない")
		}
		h2 := next(t, e) // 設定の待機は Standby（before）
		if h2.writing() != nil {
			t.Fatalf("控えが残った: %+v", h2.writing())
		}
		if e, _ := entryOf(h2.core.ids.file, sceneids.ItemStandby); e.Name != standby || e.UUID != standby {
			t.Errorf("記録 = %+v", e)
		}
		h2.start()
		h2.settle()
		h2.connectWith(standbyRenamed("Standby2"))
		if r := e.take(t); r.ID != 1 || r.After.Standby != "Standby2" {
			t.Errorf("もう一度の候補 = %+v", r)
		}
		if got := eventCodes(h2.core.Snapshot().Notices); len(got) != 0 {
			t.Errorf("お知らせが出た: %v", got)
		}
	})
	t.Run("RW-T16 設定を書いたあと・記録を移す前に落ちた（設定は after）: 控えのとおりに記録を移し、成功のお知らせは出さない", func(t *testing.T) {
		e := newRenameEnv(t, false)
		crashed(t, e, false, standbyRenamed("Standby2"))
		h2 := next(t, e, withStandby("Standby2"))
		if h2.writing() != nil {
			t.Fatalf("控えが残った: %+v", h2.writing())
		}
		if e, _ := entryOf(h2.core.ids.file, sceneids.ItemStandby); e.Name != "Standby2" || e.UUID != standby {
			t.Errorf("記録 = %+v", e)
		}
		h2.start()
		h2.settle()
		h2.connectWith(standbyRenamed("Standby2"))
		e.durable(h2)
		e.none(t) // 候補はもうない
		if got := eventCodes(h2.core.Snapshot().Notices); len(got) != 0 {
			t.Errorf("起動復旧でお知らせが出た: %v", got)
		}
		if tb := h2.core.ids.tbl; tb.Bindings["Standby2"] != standby {
			t.Errorf("結び付き = %+v", tb)
		}
	})
	t.Run("RW-T16 行の scene の入れ替えが after で残った: 二重に入れ替えず、同じ UUID を保つ", func(t *testing.T) {
		e := newRenameEnv(t, false)
		crashed(t, e, true, swappedRows())
		after := []switcher.FallbackRow{{Scene: camera2, Fallback: talk}, {Scene: camera, Fallback: talk}}
		h2 := next(t, e, withRows(after...))
		f1, _ := entryOfRow(h2.core.ids.file, sceneids.ItemFallbackScene, camera2)
		f2, _ := entryOfRow(h2.core.ids.file, sceneids.ItemFallbackScene, camera)
		if f1.UUID != camera || f2.UUID != camera2 {
			t.Errorf("入れ替えの記録 = %+v %+v", f1, f2)
		}
		h2.start()
		h2.settle()
		h2.connectWith(swappedRows())
		e.durable(h2)
		e.none(t)
	})
	t.Run("RW-T16 どちらでもない（止まっている間に人が直した）: 控えに関わる記録だけ捨て、名前で引き直す", func(t *testing.T) {
		e := newRenameEnv(t, false)
		crashed(t, e, false, standbyRenamed("Standby2"))
		h2 := next(t, e, withStandby(talk))
		if h2.writing() != nil {
			t.Fatalf("控えが残った: %+v", h2.writing())
		}
		if _, ok := entryOf(h2.core.ids.file, sceneids.ItemStandby); ok {
			t.Errorf("関わる記録が残った")
		}
		h2.start()
		h2.settle()
		h2.connectWith(standbyRenamed("Standby2"))
		h2.settle()
		if e, _ := entryOf(h2.core.ids.file, sceneids.ItemStandby); e.UUID != talk {
			t.Errorf("名前で引き直していない: %+v", e)
		}
	})
}

// ---- RW-T17（core の分） ----

func TestRWT17StoresAcrossRestartRestore(t *testing.T) {
	setup := func(t *testing.T, nstore *NoticesStore, npath string, e *renameEnv) {
		t.Helper()
		h := e.newHarness(t, withNoticesPath(npath), withNoticesStore(nstore))
		h.start()
		h.settle()
		h.connectIn(testCollection)
		e.durable(h)
		h.sendMap(standbyRenamed("Standby2"))
		req := e.take(t)
		h.result(RenameResult{ID: req.ID, Outcome: RenameFailed}) // 書込失敗（番号 N）
		h.sendMap(standbyRenamed("Standby2"))
		e.take(t) // 新しい控え（id 2）を保存・依頼した。結果は返らない
		h.cancel()
		<-h.runDone
	}
	t.Run("RW-T17 再起動して反映: 未決の控えと書込失敗の番号が続く。最初の評価までは status もベルも並べず、候補が残れば同じ番号で出る", func(t *testing.T) {
		e := newRenameEnv(t, false)
		nstore, npath := NewNoticesStore(), noticesFileIn(t)
		setup(t, nstore, npath, e)
		h2 := newHarness(t, e.optRename(t), withNoticesPath(npath), withNoticesStore(nstore))
		e.watch(h2)
		if h2.writing() != nil {
			t.Fatalf("起動で控えが残った（設定は before）: %+v", h2.writing())
		}
		if writeFailedShown(t, h2) {
			t.Fatalf("最初の評価の前に並んだ")
		}
		h2.start()
		h2.settle()
		h2.connectWith(standbyRenamed("Standby2"))
		h2.settle()
		h2.settle()
		if !writeFailedShown(t, h2) {
			t.Fatalf("候補が残っているのに出ない: %v", codes(h2.core.Snapshot()))
		}
		if noticeIDOf(h2, "notice.scene_write_failed") == 0 {
			t.Errorf("番号がない")
		}
		if r := e.take(t); r.ID != 1 {
			t.Errorf("新しい core の依頼の id = %d, want 1", r.ID)
		}
	})
	t.Run("RW-T17 再起動で候補がなければ、書込失敗は消える", func(t *testing.T) {
		e := newRenameEnv(t, false)
		nstore, npath := NewNoticesStore(), noticesFileIn(t)
		setup(t, nstore, npath, e)
		h2 := newHarness(t, e.optRename(t), withNoticesPath(npath), withNoticesStore(nstore))
		e.watch(h2)
		h2.start()
		h2.settle()
		h2.connectIn(testCollection) // OBS が元の名前へ戻っていた
		h2.settle()
		h2.settle()
		if writeFailedShown(t, h2) {
			t.Errorf("候補がないのに残った")
		}
	})
	t.Run("RW-T17 控えが after（書けていた）と分かった起動では、書込失敗を消す。成功のお知らせは出さない", func(t *testing.T) {
		e := newRenameEnv(t, false)
		nstore, npath := NewNoticesStore(), noticesFileIn(t)
		setup(t, nstore, npath, e)
		h2 := newHarness(t, e.optRename(t), withNoticesPath(npath), withNoticesStore(nstore), withStandby("Standby2"))
		e.watch(h2)
		h2.start()
		h2.settle()
		h2.connectWith(standbyRenamed("Standby2"))
		h2.settle()
		h2.settle()
		if writeFailedShown(t, h2) {
			t.Errorf("書けたと分かったのに残った")
		}
		if got := eventCodes(h2.core.Snapshot().Notices); len(got) != 0 {
			t.Errorf("できごと = %v", got)
		}
	})
	t.Run("RW-T17 保存失敗・停止の待ち切れでも、未決の控えは共通の入れ物から続く（旧い完了で戻らない）", func(t *testing.T) {
		e := newRenameEnv(t, true)
		h := e.newHarness(t)
		h.start()
		h.settle()
		h.connectIn(testCollection)
		e.durable(h)
		e.fs.failWrite.Store(true)
		h.sendMap(standbyRenamed("Standby2"))
		e.ft.nextOf(t, 5*time.Second, nil) // 控えの保存の失敗（再試行の待ち）
		h.settle()
		e.none(t)
		// 保存できないまま止める。最後の保存の合計の上限は、偽の時計で鳴らす
		done := make(chan struct{})
		go func() { h.core.Stopping(context.Background()); close(done) }()
		lim := e.ft.nextOf(t, 2*time.Second, nil)
		lim.fire()
		<-done
		h.cancel()
		<-h.runDone
		e.fs.failWrite.Store(false)
		ld := LoadSceneIDs(e.store, e.path, testQuietLog())
		if !ld.InheritedDirty || ld.File.Writing == nil || ld.File.Writing.ID != 1 {
			t.Errorf("未保存の控えが次へ引き継がれない: %+v", ld)
		}
	})
}

// ---- 実ファイルの障壁（送る瞬間の永続化）と、依頼の通常の保存の番号 ----

func TestRWT01RealFileBarrierAtSend(t *testing.T) {
	t.Run("RW-T01 前の revision の保存を止めている間に控えを作り、前の revision の完了では送らず、控えが書けてから送る", func(t *testing.T) {
		e := newRenameEnv(t, false)
		h := e.newHarness(t)
		h.start()
		h.settle()
		var once sync.Once
		gate, entered := make(chan struct{}), make(chan struct{})
		e.fs.beforeRename = func(from, to string) {
			once.Do(func() { close(entered); <-gate })
		}
		h.connectIn(testCollection) // 記録（結び付き）を作る。この保存が止まる
		<-entered
		h.sendMap(standbyRenamed("Standby2")) // 控えを作る。前の保存の中に入っていない新しい revision
		h.settle()
		e.none(t)
		close(gate)
		req := e.take(t) // 送る瞬間に、控えがファイルにあることを take が確かめる
		if req.After.Standby != "Standby2" {
			t.Errorf("依頼 = %+v", req)
		}
		e.durable(h)
	})
}

func TestRWT10RequestCarriesSaveSeq(t *testing.T) {
	t.Run("RW-T10 依頼は、処理した通常の保存の最新の番号を持つ。起動の番号から始まる", func(t *testing.T) {
		e := newRenameEnv(t, false)
		h := e.newHarness(t, func(_ *switcher.Config, d *Deps) { d.SaveSeq = 3 })
		h.start()
		h.settle()
		h.connectIn(testCollection)
		e.durable(h)
		sc := h.core.Settings().Scenes
		h.save(SettingsChange{Scenes: &sc, SaveSeq: 7}) // 通常の保存（名前は同じ）
		h.sendMap(standbyRenamed("Standby2"))
		if req := e.take(t); req.SaveSeq != 7 {
			t.Errorf("SaveSeq = %d, want 7", req.SaveSeq)
		}
	})
	t.Run("RW-T10 取り消し済みの ctx の保存も列へ入り、番号が追いつき、次の依頼が通る", func(t *testing.T) {
		e := newRenameEnv(t, false)
		h := e.newHarness(t, func(_ *switcher.Config, d *Deps) { d.SaveSeq = 3 })
		h.start()
		h.settle()
		h.connectIn(testCollection)
		e.durable(h)
		ctx, cancel := context.WithCancel(context.Background())
		cancel() // 投入の前に期限が切れている
		sc := h.core.Settings().Scenes
		if err := h.core.ApplySettings(ctx, SettingsChange{Scenes: &sc, SaveSeq: 4}); err != nil && !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
		// 応答を待っていないので、ループが入力を取り出すのを待つ（settle の Tick は別の口で、先に処理されうる）
		eventually(t, "入力を取り出す", func() bool {
			h.core.settingsMu.Lock()
			defer h.core.settingsMu.Unlock()
			return len(h.core.settingsQ) == 0
		})
		h.settle()
		h.sendMap(standbyRenamed("Standby2"))
		if req := e.take(t); req.SaveSeq != 4 {
			t.Errorf("SaveSeq = %d, want 4（入力は core に届く）", req.SaveSeq)
		}
	})
	t.Run("RW-T10 起動の番号をそのまま持ち、古い番号の保存では戻らない", func(t *testing.T) {
		e := newRenameEnv(t, false)
		h := e.newHarness(t, func(_ *switcher.Config, d *Deps) { d.SaveSeq = 3 })
		h.start()
		h.settle()
		h.connectIn(testCollection)
		e.durable(h)
		h.sendMap(standbyRenamed("Standby2"))
		if req := e.take(t); req.SaveSeq != 3 {
			t.Errorf("SaveSeq = %d, want 3", req.SaveSeq)
		}
	})
	t.Run("RW-T10 送信済みの依頼のあとに A→Z→A（別の UUID）と保存すると、記録は新しい UUID のまま。古い結果（前提が変わった）は何も変えない", func(t *testing.T) {
		e := newRenameEnv(t, false)
		h := e.newHarness(t)
		h.start()
		h.settle()
		h.connectIn(testCollection)
		e.durable(h)
		m := standbyRenamed("Standby2")
		m.Scenes["uuid9"] = scenemap.Container{Name: standby} // 旧い名前の新しいシーン
		h.sendMap(m)
		req := e.take(t) // 送信済み（結果はまだ）
		for i, name := range []string{talk, standby} {
			sc := h.core.Settings().Scenes
			sc.Standby = name
			h.save(SettingsChange{Scenes: &sc, SaveSeq: uint64(i + 1)})
		}
		e.durable(h)
		if got, _ := entryOf(h.core.ids.file, sceneids.ItemStandby); got.UUID != "uuid9" {
			t.Fatalf("選び直した記録 = %+v, want uuid9", got)
		}
		// app は番号が違うので書かず、前提が変わったと返す
		h.result(RenameResult{ID: req.ID, Outcome: RenamePreconditionsChanged})
		if got, _ := entryOf(h.core.ids.file, sceneids.ItemStandby); got.UUID != "uuid9" || got.Name != standby {
			t.Errorf("記録が変わった: %+v", got)
		}
		if h.core.Settings().Scenes.Standby != standby {
			t.Errorf("名前が変わった: %q", h.core.Settings().Scenes.Standby)
		}
	})
}
