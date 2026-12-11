package core

import (
	"log/slog"
	"maps"
	"slices"
	"sync/atomic"

	"github.com/teru358/irl-live-keeper/internal/i18n"
	"github.com/teru358/irl-live-keeper/internal/sceneids"
	"github.com/teru358/irl-live-keeper/internal/scenemap"
	"github.com/teru358/irl-live-keeper/internal/settings"
	"github.com/teru358/irl-live-keeper/internal/switcher"
)

// シーンの UUID の記録と結び付き（SI-16。表 docs/superpowers/plans/2026-12-10-bindings-wiring-table.md §2・§5、
// spec 第5.2〜5.4節）。core の中核ループが所有する。名前を書き替える前も同じ UUID を引き続けるため、
// 引き直し（sceneids.Resolve）の結果を「結び付き」にして、地図と設定のイベントに添える。

// sceneIDsState は中核ループだけが触る記録の状態。
type sceneIDsState struct {
	file sceneids.File // 今の記録（Target、Entries、Writing）
	rev  uint64        // 記録が変わるたびに進める revision（保存の単位）
	sent uint64        // 最後に persister へ渡した revision
	// tbl は最後に Machine へ渡した結び付きの全量（切断の間も捨てない）。
	tbl switcher.SceneBindings
	// res は最後に引き直した結果（空の地図で Skipped だったものは入れない）。Notes を保持する（SI-17 がベルへ渡す）。
	res *sceneids.Result
	// base は最後の評価で作った、名前ごとの注意の候補（引けない名前・直せなかった改名・待機と開始時のシーンの欠落）。
	// baseOK は評価済みか（空の地図・一致でないときは評価しない）。
	base   []sceneNote
	baseOK bool
	// connMatch は今の（切断なら直前の）接続の表示状態が一致だったか。切断の間も保ち、obs 由来の古い注意を戻さない。
	connMatch bool
	// logged は名前の注意のログを出した条件のキー（同じ評価結果で繰り返さない）。
	logged map[string]bool

	pers      *sceneIDsPersister // Run が作る
	store     *SceneIDsStore     // nil ならメモリだけ
	path      string
	timing    noticesTiming
	inherited bool          // 保存の入れ物から引き継いだ未保存の全量（Run の登録で保存する）
	savedRev  uint64        // 最後に書けた revision（中核ループが更新する）
	savedWake chan struct{} // 書けた revision の知らせ（容量1）
	savedAt   atomic.Uint64
}

// initSceneIDs は New の最初の Event より前に、記録を起動の決め（Startup）にかけ、今の設定から結び付きを作る（表 BW-E01・BW-P01）。
func (c *Core) initSceneIDs(d Deps) {
	st := &c.ids
	st.logged = map[string]bool{}
	st.savedWake = make(chan struct{}, 1)
	st.path, st.store = d.SceneIDsPath, d.SceneIDsStore
	st.timing = d.sceneIDsTiming
	st.inherited = d.SceneIDsInheritedDirty
	if st.path != "" && st.store == nil {
		fs := osNoticesFS()
		if d.sceneIDsFS != nil {
			fs = *d.sceneIDsFS
		}
		st.store = newSceneIDsStore(fs)
	}
	restored := cloneFile(d.SceneIDsRestored)
	file, res := sceneids.Startup(restored, d.SceneIDsTarget, c.sceneNames())
	st.file = file
	switch res {
	case sceneids.StartupTargetChanged:
		c.log.Info("scene records were discarded because the OBS target changed")
	case sceneids.StartupApplied:
		c.log.Info("scene rename records were moved to the written names")
	case sceneids.StartupNotWritten:
		c.log.Info("scene rename was not written before the last stop; the pending write was dropped")
	case sceneids.StartupDiverged:
		c.log.Info("scene names were changed by hand while stopped; the related records were dropped")
	}
	if !zeroFile(restored) && !sameFile(restored, file) {
		st.rev = 1 // 起動の決めで中身が変わった。Run の登録で保存する
	}
	st.tbl = projectBindings(c.sceneNames(), file.Entries)
}

func zeroFile(f sceneids.File) bool {
	return f.Target == (sceneids.Target{}) && len(f.Entries) == 0 && f.Writing == nil
}

// sameFile は2つの記録が同じ中身か（nil と空は同じ）。
func sameFile(a, b sceneids.File) bool {
	if a.Target != b.Target || !slices.Equal(a.Entries, b.Entries) {
		return false
	}
	switch {
	case a.Writing == nil && b.Writing == nil:
		return true
	case a.Writing == nil || b.Writing == nil:
		return false
	}
	x, y := cloneFile(a).Writing, cloneFile(b).Writing
	return x.ID == y.ID && x.Before.Equal(y.Before) && x.After.Equal(y.After) && slices.Equal(x.Changes, y.Changes)
}

// sceneNames は今の設定のシーンの名前の要約（settings.SceneNamesOf と同じ順。開始時のシーンは、無効でも入る）。
func (c *Core) sceneNames() settings.SceneNames {
	rows := make([]settings.SceneNameRow, 0, len(c.fallbackRows))
	for _, r := range c.fallbackRows {
		rows = append(rows, settings.SceneNameRow{Scene: r.Scene, Fallback: r.Fallback})
	}
	return settings.SceneNames{Standby: c.standbyName, Start: c.startName, Fallbacks: rows}
}

// ---- 地図なしの整えと投影 ----

// nameSlot は設定のシーンの名前の項目1つ（記録の鍵と、今の名前）。
type nameSlot struct {
	key  sceneids.Key
	name string
}

// nameSlots は設定の名前の項目を、設定の順（待機、開始時のシーン、待機先の行ごとに scene、fallback）に並べる。
// 名前が空の項目と、scene が空か先の行と重なる行は入れない（sceneids.Resolve の項目の数え方と同じ）。
func nameSlots(n settings.SceneNames) []nameSlot {
	var out []nameSlot
	if n.Standby != "" {
		out = append(out, nameSlot{sceneids.Key{Item: sceneids.ItemStandby}, n.Standby})
	}
	if n.Start != "" {
		out = append(out, nameSlot{sceneids.Key{Item: sceneids.ItemStart}, n.Start})
	}
	seen := map[string]bool{}
	for _, r := range n.Fallbacks {
		if r.Scene == "" || seen[r.Scene] {
			continue
		}
		seen[r.Scene] = true
		out = append(out, nameSlot{sceneids.Key{Item: sceneids.ItemFallbackScene, Row: r.Scene}, r.Scene})
		if r.Fallback != "" {
			out = append(out, nameSlot{sceneids.Key{Item: sceneids.ItemFallbackFallback, Row: r.Scene}, r.Fallback})
		}
	}
	return out
}

// tidyEntries は地図を使わない手順0・1（spec 第5.3節）。設定にない項目の記録と、値が記録の名前と違う項目の記録を捨てる。
// 並びは元のまま。Resolve が生きていると見る記録（名前が同じ項目）と同じ決め方を共有する（試験で同じ結果を確かめる）。
func tidyEntries(n settings.SceneNames, entries []sceneids.Entry) []sceneids.Entry {
	want := map[sceneids.Key]string{}
	for _, s := range nameSlots(n) {
		want[s.key] = s.name
	}
	out := make([]sceneids.Entry, 0, len(entries))
	for _, e := range entries {
		if name, ok := want[e.Key()]; ok && name == e.Name && e.UUID != "" {
			out = append(out, e)
		}
	}
	return out
}

// projectBindings は記録から結び付きを作る（地図を見ない投影。表 BW-D07）。記録の名前が今の名前と同じで UUID が
// 空でない項目だけを結ぶ。同じ名前に異なる UUID があれば、その名前は引けない名前にする。記録なし・値違いは何もしない。
// 返す値は独立した写しで、いつも非 nil の辞書を持つ（全量。空でも「全部消す」と明示する）。
func projectBindings(n settings.SceneNames, entries []sceneids.Entry) switcher.SceneBindings {
	byKey := map[sceneids.Key]sceneids.Entry{}
	for _, e := range entries {
		byKey[e.Key()] = e
	}
	uuids := map[string]map[string]bool{}
	for _, s := range nameSlots(n) {
		e, ok := byKey[s.key]
		if !ok || e.Name != s.name || e.UUID == "" {
			continue
		}
		if uuids[s.name] == nil {
			uuids[s.name] = map[string]bool{}
		}
		uuids[s.name][e.UUID] = true
	}
	out := switcher.SceneBindings{Bindings: map[string]string{}, Unresolvable: map[string]struct{}{}}
	for name, us := range uuids {
		if len(us) > 1 {
			out.Unresolvable[name] = struct{}{}
			continue
		}
		for u := range us {
			out.Bindings[name] = u
		}
	}
	return out
}

// bindingsOf は引き直しの結果から結び付きを作る（Unresolvable の true のキーだけを集合にする）。
func bindingsOf(res sceneids.Result) switcher.SceneBindings {
	out := switcher.SceneBindings{Bindings: maps.Clone(res.Bindings), Unresolvable: map[string]struct{}{}}
	if out.Bindings == nil {
		out.Bindings = map[string]string{}
	}
	for name, bad := range res.Unresolvable {
		if bad {
			out.Unresolvable[name] = struct{}{}
		}
	}
	return out
}

func emptyBindings() switcher.SceneBindings {
	return switcher.SceneBindings{Bindings: map[string]string{}, Unresolvable: map[string]struct{}{}}
}

// cloneBindings は結び付きの独立した写し（空でも非 nil の辞書にそろえる）。
func cloneBindings(b switcher.SceneBindings) switcher.SceneBindings {
	out := emptyBindings()
	maps.Copy(out.Bindings, b.Bindings)
	maps.Copy(out.Unresolvable, b.Unresolvable)
	return out
}

func sameTable(a, b switcher.SceneBindings) bool {
	return maps.Equal(a.Bindings, b.Bindings) && maps.Equal(a.Unresolvable, b.Unresolvable)
}

// ---- 記録の更新 ----

// setEntries は記録の項目を置き換える。中身が変われば revision を進める（保存の依頼は publish が出す）。
func (c *Core) setEntries(entries []sceneids.Entry) {
	if entries == nil {
		entries = []sceneids.Entry{}
	}
	if slices.Equal(c.ids.file.Entries, entries) {
		return
	}
	c.ids.file.Entries = append([]sceneids.Entry{}, entries...)
	c.ids.rev++
}

// discardRecords は対象を変えたとき、記録と控えと結果を全部捨てる（spec 第5.2節）。新しい対象のコレクションを記録に入れる。
func (c *Core) discardRecords(collection string) {
	st := &c.ids
	st.file.Target.Collection = collection
	st.file.Entries = []sceneids.Entry{}
	st.file.Writing = nil
	st.res, st.base, st.baseOK, st.connMatch = nil, nil, false, false
	clear(st.logged)
	st.rev++
}

// ---- 結び付きを作って添える ----

// bindingsNow は、今の状態で Machine へ渡す結び付きを決める。引き直しは、表示状態が一致で、停止の開始前のときだけ
// （outerAllowed は legacy も通すので使わない）。停止の開始後は、引き直しも記録の変更もせず、最後の表をそのまま返す。
//   - 一致: 地図で引き直す。空の地図は Skipped を尊重し、候補を変えず、記録から投影する
//   - 切断: 切断の間は、最後の表を保つ。設定が届いたときだけ、記録から全量を投影する（forceProject）
//   - legacy・unset・mismatch（接続中）: 引き直さず、空の表を明示して、別の対象の結び付きを使わせない
func (c *Core) bindingsNow(forceProject bool) switcher.SceneBindings {
	st := &c.ids
	if c.stop.started {
		return cloneBindings(st.tbl)
	}
	view := c.collectionView()
	switch view.State {
	case collMatch:
		st.connMatch = true
		return c.resolveMatch()
	case collOffline:
		if forceProject {
			return projectBindings(c.sceneNames(), st.file.Entries)
		}
		return cloneBindings(st.tbl)
	default:
		st.connMatch = false
		st.baseOK = false
		return emptyBindings()
	}
}

// resolveMatch は一致の状態で引き直す（spec 第5.3節）。
func (c *Core) resolveMatch() switcher.SceneBindings {
	st := &c.ids
	names := c.sceneNames()
	res := sceneids.Resolve(sceneids.Input{
		Map: c.mapCopy, Names: names, StartEnabled: c.startScene != nil,
		Entries: st.file.Entries, Writing: st.file.Writing != nil,
	})
	if res.Skipped {
		// 空の地図。候補も記録も変えず、評価もしない。結び付きは整えた記録から投影する
		st.baseOK = false
		return projectBindings(names, st.file.Entries)
	}
	c.setEntries(res.Entries)
	st.res = &res
	st.base, st.baseOK = c.buildBase(res, names), true
	for _, n := range res.Notes {
		if n.Kind == sceneids.NoteRebuilt {
			c.addEvent(evRebuilt, i18n.New("notice.scene_rebuilt", "name", n.Name), pageSwitching)
		}
	}
	return bindingsOf(res)
}

// attachBindings は地図に関わる接続の入口（OBSConnected、SceneMapChanged）の元イベントに、非 nil の全量の結び付きを添える。
// attachGate のあとに呼ぶ（新しい地図と門と表を同時に渡すため。表 BW-E02・E03）。
func (c *Core) attachBindings(ev switcher.Event) switcher.Event {
	switch e := ev.(type) {
	case switcher.OBSConnected:
		t := c.bindingsNow(false)
		c.ids.tbl = t
		e.SceneBindings = addrOf(cloneBindings(t))
		return e
	case switcher.SceneMapChanged:
		t := c.bindingsNow(false)
		c.ids.tbl = t
		e.SceneBindings = addrOf(cloneBindings(t))
		return e
	}
	return ev
}

// ---- 注意（status・ログ・ベルの共通の評価） ----

// resolveName は設定の名前を、地図と結び付きで UUID に引く（switcher の resolveScene と同じ契約。表 §5）。
// 名前が空・地図なしなら引けない。引けない名前なら引けない。結び付きの UUID が地図にあればそれ。なければ完全一致の名前
// （前後の空白は trim しない。同名が複数なら UUID の辞書順で先）。
func resolveName(m *scenemap.Map, name string, b switcher.SceneBindings) string {
	if m == nil || name == "" {
		return ""
	}
	if _, bad := b.Unresolvable[name]; bad {
		return ""
	}
	if u := b.Bindings[name]; u != "" {
		if _, ok := m.Scenes[u]; ok {
			return u
		}
	}
	found := ""
	for uuid, sc := range m.Scenes {
		if sc.Name == name && (found == "" || uuid < found) {
			found = uuid
		}
	}
	return found
}

// buildBase は引き直しの結果から、名前ごとの注意の候補を作る（表 §5 の共通入口、BW-S03）。
// 引けない名前（記録のシーンを別の項目が使う・同じ名前に2つの UUID）、直せなかった改名、
// 待機と有効な開始時のシーン（欠落の注意の対象。無効の開始時のシーンは対象にしない）の欠落。
// 欠落は、結び付きでも名前でも引けず、引けない名前でも直せなかった改名でもない名前だけ。
func (c *Core) buildBase(res sceneids.Result, names settings.SceneNames) []sceneNote {
	var notes []sceneNote
	unres := map[string]bool{}
	for _, n := range res.Notes {
		switch n.Kind {
		case sceneids.NoteTaken:
			notes = append(notes, sceneNote{Name: n.Name, Kind: noteUnresolvable, Values: map[string]any{"reason": "taken"}})
			unres[n.Name] = true
		case sceneids.NoteConflict:
			notes = append(notes, sceneNote{Name: n.Name, Kind: noteUnresolvable, Values: map[string]any{"reason": "conflict"}})
			unres[n.Name] = true
		case sceneids.NoteRenameBlocked:
			v := map[string]any{"to": n.Reason.Candidate.To, "reason": blockReason(n.Reason.Kind)}
			notes = append(notes, sceneNote{Name: n.Name, Kind: noteRenameBlocked, Values: v})
		}
	}
	b := bindingsOf(res)
	targets := []string{names.Standby}
	if c.startScene != nil {
		targets = append(targets, names.Start)
	}
	for _, name := range targets {
		if name == "" || unres[name] || slices.ContainsFunc(notes, func(n sceneNote) bool { return n.Name == name && n.Kind == noteRenameBlocked }) {
			continue
		}
		if resolveName(c.mapCopy, name, b) == "" {
			notes = append(notes, sceneNote{Name: name, Kind: noteMissing})
		}
	}
	return notes
}

func blockReason(k sceneids.BlockKind) string {
	if k == sceneids.BlockOverlap {
		return "overlap"
	}
	return "invalid"
}

// evalSceneNotes は、setSceneNotes（シーンの設定の注意の共通入口。SI-10）に渡せる評価結果を作る（SI-16）。
// 一致で、空でない地図を引き直しているときだけ評価済み。fallbackNames は Machine が引けなかった名前（待機先の行を名前単位にした欠落）。
// それ以外（一致でない、空の地図）は未評価（false）で、保存から戻した条件を消さず並べない。
// ベルへの接続は SI-17 が行う（既定の c.sceneNotes は未評価のまま）。
func (c *Core) evalSceneNotes(view collectionView, fallbackNames []string) (bool, []sceneNote) {
	if view.State != collMatch || !c.ids.baseOK {
		return false, nil
	}
	notes := slices.Clone(c.ids.base)
	for _, n := range fallbackNames {
		if n != "" {
			notes = append(notes, sceneNote{Name: n, Kind: noteMissing})
		}
	}
	return true, notes
}

// sceneNoteMessages は status に出す、名前ごとの注意の文（強い順に名前ごと1件、名前の辞書順。ベルと同じ文）。
func sceneNoteMessages(notes []sceneNote) []i18n.Msg {
	var out []i18n.Msg
	for _, n := range pickSceneNotes(notes) {
		out = append(out, condMessage(n.Kind.condType(), n.vals()))
	}
	return out
}

// applySceneNotes は status の注意に、結び付きで評価したシーン名の注意を入れる（表 BW-S03〜S05）。
//   - 一致: obs 由来の obs.scene_missing を外し、core の評価結果（引けない名前・直せなかった改名・欠落）を足す。
//     空の地図は、obs の missing は外すが、新しい注意は作らない
//   - 直前の接続が一致だった切断中: obs 由来の古い obs.scene_missing は戻さず、最後に評価した結果を保つ
//   - legacy（従来の名前の注意）・一致でない（collection の注意と、sceneWarningCodes の抑止）は、そのまま
//
// 名前の注意のログは、評価結果が変わったときに1回ずつ出す（一致のときだけ）。
func (c *Core) applySceneNotes(warnings []i18n.Msg, view collectionView) []i18n.Msg {
	st := &c.ids
	var show []sceneNote
	switch {
	case view.State == collMatch:
		if st.baseOK {
			show = st.base
		}
	case view.State == collOffline && st.connMatch:
		if st.baseOK {
			show = st.base
		}
	default:
		return warnings
	}
	out := slices.DeleteFunc(slices.Clone(warnings), func(m i18n.Msg) bool { return m.Code == "obs.scene_missing" })
	msgs := sceneNoteMessages(show)
	if view.State == collMatch {
		c.logSceneNotes(show, msgs)
	}
	return append(out, msgs...)
}

// logSceneNotes は、新しく出た名前の注意だけを Warn で1行ずつログに書く。消えて、また出たら、もう一度出す。
func (c *Core) logSceneNotes(show []sceneNote, msgs []i18n.Msg) {
	st := &c.ids
	picked := pickSceneNotes(show)
	cur := make(map[string]bool, len(picked))
	for i, n := range picked {
		key := condKey(n.Kind.condType(), n.vals())
		cur[key] = true
		if !st.logged[key] {
			c.log.Warn("scene setting warning", slog.String("msg", i18n.Render(i18n.EN, msgs[i])))
		}
	}
	st.logged = cur
}

// ---- 保存 ----

// sceneIDsPublished は publish のたびに、記録が変わっていれば最新の全量を persister へ渡す（止まらない）。
func (c *Core) sceneIDsPublished() {
	st := &c.ids
	if st.pers == nil || st.rev == st.sent {
		return
	}
	st.sent = st.rev
	st.pers.submit(st.file, st.rev)
}

// startSceneIDs は Run の始めに世代を登録し、最新の全量を同期的に渡してから、書き込みの管理を始める。
func (c *Core) startSceneIDs() {
	st := &c.ids
	if st.store == nil || st.path == "" {
		return
	}
	dirty := st.inherited || st.rev > 0
	g := st.store.register(st.file, st.rev, dirty)
	st.pers = newSceneIDsPersister(st.store, st.path, g, c.log, st.timing, c.onSceneIDsWritten)
	st.sent = st.rev
	go st.pers.run()
	if dirty {
		st.pers.submit(st.file, st.rev)
	}
}

// onSceneIDsWritten は書けた revision を中核ループへ知らせる（persister の goroutine から呼ぶ。止まらない）。
func (c *Core) onSceneIDsWritten(rev uint64) {
	c.ids.savedAt.Store(rev)
	select {
	case c.ids.savedWake <- struct{}{}:
	default:
	}
}

// onSceneIDsSaved は書けた revision の知らせを取り込む（中核ループだけが呼ぶ）。SI-17 は、控えの永続化にこの知らせを使う。
func (c *Core) onSceneIDsSaved() {
	rev := c.ids.savedAt.Load()
	if rev > c.ids.savedRev {
		c.ids.savedRev = rev
		if c.observe != nil {
			c.observe(sceneIDsSaved{Rev: rev})
		}
	}
}

// sceneIDsSaved は observe に渡す、書けた revision の記録。
type sceneIDsSaved struct{ Rev uint64 }

// stopSceneIDs は停止の開始（beginStop）と、beginStop を通らない Run の終わりで、最後の revision を確定して保存を始める。
// 待たない。何度呼んでもよい。
func (c *Core) stopSceneIDs() {
	st := &c.ids
	if st.pers == nil {
		return
	}
	c.sceneIDsPublished()
	st.pers.startFinal()
}

// waitSceneIDs は最後の保存を、合計の上限（beginStop で数え始めた2秒）まで待つ。finishStop と Run の終わりの両方から呼ぶ。
func (c *Core) waitSceneIDs() {
	if c.ids.pers != nil {
		c.ids.pers.waitFinal()
	}
}
