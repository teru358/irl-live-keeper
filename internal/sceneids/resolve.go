package sceneids

import (
	"sort"

	"github.com/teru358/irl-live-keeper/internal/config"
	"github.com/teru358/irl-live-keeper/internal/scenemap"
	"github.com/teru358/irl-live-keeper/internal/settings"
)

// validateNames は名前だけの検証（手順 4。試験で差し替える）。
var validateNames = config.ValidateSceneNames

// Input は引き方（spec 第5.3節）の入力。
type Input struct {
	// Map は地図（シーンの UUID と名前）。nil かシーンもグループもない地図では何もしない。
	Map *scenemap.Map
	// Names は今の設定のシーンの名前の要約（開始時のシーンは、配信開始時の切替が無効でも入っている）。
	Names settings.SceneNames
	// StartEnabled は配信開始時の切替が有効か（名前だけの検証と、名前の重なりの確かめに要る）。
	StartEnabled bool
	// Entries は今の記録。
	Entries []Entry
	// Writing は書き込みの控えがあるか（書いている途中）。あれば書き込みを頼まない。
	Writing bool
}

// Result は引き方の出力。
type Result struct {
	// Skipped は空の地図で何もしなかったこと（Entries は入力のまま）。
	Skipped bool
	// Entries は新しい記録（手順 0 の不要な行の破棄、作り直しのつなぎ直し、記録のない項目の記録）。
	// 設定の順（待機、開始時のシーン、待機先の行ごとに scene、fallback）に並ぶ。
	Entries []Entry
	// Bindings は設定の名前 → UUID（結び付いたもの全部）。Unresolvable は引けない名前。
	// Machine は丸ごと置き換えて受ける（spec 第5.4節）。
	Bindings     map[string]string
	Unresolvable map[string]bool
	// Candidates は改名の候補（待機、開始時のシーン、待機先の行の順）。
	Candidates []Change
	// After は候補を全部当てたときのシーンの名前の要約。Blocked のときは当てないので、書き込みには使わない。
	After settings.SceneNames
	// Blocked は手順 4 の確かめに当たったこと。候補は全部当てない（結び付きはそのまま）。Reasons に理由。
	Blocked bool
	Reasons []BlockReason
	// RequestWrite は手順 5 の「設定ファイルへの書き込みを頼む」。候補があり、Blocked でなく、
	// 書いている途中でもないときだけ真。
	RequestWrite bool
	// Notes は注意とお知らせの種。文そのものは core が作る。
	Notes []Note
}

// BlockKind は候補を当てられない理由の種類。
type BlockKind int

const (
	// BlockOverlap は、もとは別だった2つの名前が1つになること。
	BlockOverlap BlockKind = iota + 1
	// BlockInvalid は、名前だけの検証（config.ValidateSceneNames）に新しい誤りが出ること。
	BlockInvalid
)

// Slot は設定の名前の項目1つ。
type Slot struct {
	Item Item
	Row  string
	Name string
}

// BlockReason は、候補を当てられない理由。
type BlockReason struct {
	Kind BlockKind
	// Candidate は当てられなかった候補。
	Candidate Change
	// Other は BlockOverlap で、候補の新しい名前と重なった項目（その古い名前）。
	Other Slot
	// Errors は BlockInvalid で、新しく出た検証の誤り。
	Errors []config.FieldError
}

// NoteKind は注意とお知らせの種類。
type NoteKind int

const (
	// NoteRebuilt: 作り直されていたので、新しいシーンにつなぎ直した（できごと）。Name は名前、OldUUID と UUID。
	NoteRebuilt NoteKind = iota + 1
	// NoteTaken: 引いたシーンがほかの項目の記録のシーン（改名の候補を含む）なので、引けない名前にした。
	// Name は名前、UUID は引いたシーン。
	NoteTaken
	// NoteConflict: 同じ名前に2つ以上の UUID が結び付くので、引けない名前にした。UUIDs は辞書順。
	NoteConflict
	// NoteRenameBlocked: 改名を設定に当てられない（Reason に、どの候補が何と重なったか）。
	NoteRenameBlocked
)

// Note は注意とお知らせの種。
type Note struct {
	Kind    NoteKind
	Name    string
	UUID    string
	OldUUID string
	UUIDs   []string
	Reason  *BlockReason
}

type slotKind int

const (
	slotStandby slotKind = iota
	slotStart
	slotRowScene
	slotRowFallback
)

// item は設定の名前の項目1つ（引き方の作業用）。
type item struct {
	key  Key
	name string
	kind slotKind
	row  int // 待機先の行の添字（待機・開始時のシーンでは -1）

	rec   *Entry  // 生きている記録
	uuid  string  // 結び付けた UUID（なければ空）
	final *Entry  // 新しい記録（なければ nil）
	cand  *Change // 改名の候補
}

func (it *item) slot() Slot { return Slot{it.key.Item, it.key.Row, it.name} }

func mapIsEmpty(m *scenemap.Map) bool {
	return m == nil || (len(m.Scenes) == 0 && len(m.Groups) == 0)
}

// buildItems は設定の名前の項目を、設定の順（待機、開始時のシーン、待機先の行ごとに scene、fallback）に並べる。
// 名前が空の項目と、scene が空か先の行と重なる行（検証で弾かれる）は入れない。
func buildItems(n settings.SceneNames) []*item {
	var items []*item
	if n.Standby != "" {
		items = append(items, &item{key: Key{Item: ItemStandby}, name: n.Standby, kind: slotStandby, row: -1})
	}
	if n.Start != "" {
		items = append(items, &item{key: Key{Item: ItemStart}, name: n.Start, kind: slotStart, row: -1})
	}
	seen := map[string]bool{}
	for i, r := range n.Fallbacks {
		if r.Scene == "" || seen[r.Scene] {
			continue
		}
		seen[r.Scene] = true
		items = append(items, &item{key: Key{ItemFallbackScene, r.Scene}, name: r.Scene, kind: slotRowScene, row: i})
		if r.Fallback != "" {
			items = append(items, &item{key: Key{ItemFallbackFallback, r.Scene}, name: r.Fallback, kind: slotRowFallback, row: i})
		}
	}
	return items
}

// markLive は手順 0・1。設定の項目ごとに、鍵が同じで名前が記録の名前と同じ記録を「生きている記録」にする。
// Resolve と Tidy が同じ決め方を使う。
func markLive(items []*item, entries []Entry) {
	recByKey := map[Key]*Entry{}
	for i := range entries {
		recByKey[entries[i].Key()] = &entries[i]
	}
	for _, it := range items {
		if e := recByKey[it.key]; e != nil && e.Name == it.name {
			it.rec = e
		}
	}
}

// Tidy は地図を使わない手順 0・1（spec 第5.5節）。設定にない項目の記録と、値が記録の名前と違う項目の記録を捨てる。
// 並びは記録の元のまま。純粋で、Resolve と同じ生きている記録の決め方（markLive）を使う。
func Tidy(n settings.SceneNames, entries []Entry) []Entry {
	entries = normalize(entries)
	items := buildItems(n)
	markLive(items, entries)
	live := map[Key]bool{}
	for _, it := range items {
		if it.rec != nil {
			live[it.key] = true
		}
	}
	out := make([]Entry, 0, len(entries))
	for _, e := range entries {
		if live[e.Key()] {
			out = append(out, e)
		}
	}
	return out
}

// Slots は設定の名前の項目を、設定の順（待機、開始時のシーン、待機先の行ごとに scene、fallback）に返す。
func Slots(n settings.SceneNames) []Slot {
	items := buildItems(n)
	out := make([]Slot, 0, len(items))
	for _, it := range items {
		out = append(out, it.slot())
	}
	return out
}

// withNames は n の写しに、items のうち pick が真の候補の新しい名前を当てた要約を返す。
func withNames(n settings.SceneNames, items []*item, pick func(*item) bool) settings.SceneNames {
	out := n
	out.Fallbacks = append([]settings.SceneNameRow{}, n.Fallbacks...)
	for _, it := range items {
		if it.cand == nil || !pick(it) {
			continue
		}
		switch it.kind {
		case slotStandby:
			out.Standby = it.cand.To
		case slotStart:
			out.Start = it.cand.To
		case slotRowScene:
			out.Fallbacks[it.row].Scene = it.cand.To
		case slotRowFallback:
			out.Fallbacks[it.row].Fallback = it.cand.To
		}
	}
	return out
}

func rowsOf(n settings.SceneNames) []config.SceneFallback {
	rows := make([]config.SceneFallback, 0, len(n.Fallbacks))
	for _, r := range n.Fallbacks {
		rows = append(rows, config.SceneFallback{Scene: r.Scene, Fallback: r.Fallback})
	}
	return rows
}

func validate(n settings.SceneNames, startEnabled bool) []config.FieldError {
	return validateNames(n.Standby, startEnabled, n.Start, rowsOf(n))
}

func errKey(e config.FieldError) string { return e.Field + "\x00" + e.Reason }

// Resolve は引き方（spec 第5.3節の手順 0〜6）を1回行う。純粋で、I/O はしない。
func Resolve(in Input) Result {
	entries := normalize(in.Entries)
	if mapIsEmpty(in.Map) {
		return Result{Skipped: true, Entries: entries, After: in.Names}
	}
	items := buildItems(in.Names)

	// 地図の名前 → UUID（辞書順）
	byName := map[string][]string{}
	for u, sc := range in.Map.Scenes {
		byName[sc.Name] = append(byName[sc.Name], u)
	}
	for _, us := range byName {
		sort.Strings(us)
	}

	var notes []Note
	noted := map[string]bool{} // 種類と名前ごとに1件にする
	unres := map[string]bool{} // 引けない名前

	// 手順 0・1: 設定にない項目の記録を捨て（items に鍵がないもの）、値が記録の名前と同じ項目だけ「生きている」。
	markLive(items, entries)
	// ほかの項目の生きている記録の UUID（改名の候補の UUID を含む）か。名前の違う項目だけを数える。
	takenByOther := func(u, name string) bool {
		for _, o := range items {
			if o.rec != nil && o.rec.UUID == u && o.name != name {
				return true
			}
		}
		return false
	}

	// 手順 2: 記録が生きている項目
	for _, it := range items {
		if it.rec == nil {
			continue
		}
		rec := *it.rec
		if sc, ok := in.Map.Scenes[rec.UUID]; ok {
			it.uuid = rec.UUID
			it.final = &rec
			if sc.Name != it.name {
				it.cand = &Change{Item: it.key.Item, Row: it.key.Row, From: it.name, To: sc.Name, UUID: rec.UUID}
			}
			continue
		}
		it.final = &rec
		us := byName[it.name]
		if len(us) == 0 {
			continue // 地図になく、同じ名前もない。結び付けず、記録は残す
		}
		if takenByOther(us[0], it.name) {
			unres[it.name] = true
			noteTaken(&notes, noted, it.name, us[0])
			continue
		}
		it.uuid = us[0]
		rec.UUID = us[0]
		if k := "r\x00" + it.name; !noted[k] {
			noted[k] = true
			notes = append(notes, Note{Kind: NoteRebuilt, Name: it.name, OldUUID: it.rec.UUID, UUID: us[0]})
		}
	}

	// 手順 3: 記録がない項目（1で捨てたものを含む）
	for _, it := range items {
		if it.rec != nil {
			continue
		}
		var sib *item
		for _, o := range items {
			if o != it && o.name == it.name && o.uuid != "" {
				sib = o
				break
			}
		}
		u := ""
		if sib != nil {
			u = sib.uuid
		} else if us := byName[it.name]; len(us) > 0 {
			if takenByOther(us[0], it.name) {
				unres[it.name] = true
				noteTaken(&notes, noted, it.name, us[0])
				continue
			}
			u = us[0]
		}
		if u == "" {
			continue
		}
		it.uuid = u
		it.final = &Entry{Item: it.key.Item, Row: it.key.Row, Name: it.name, UUID: u}
	}

	// 手順 6: 同じ名前に2つの UUID が結び付くときは、引けない名前にする
	uuidsOf := map[string]map[string]bool{}
	for _, it := range items {
		if it.uuid == "" {
			continue
		}
		if uuidsOf[it.name] == nil {
			uuidsOf[it.name] = map[string]bool{}
		}
		uuidsOf[it.name][it.uuid] = true
	}
	var conflictNames []string
	for name, us := range uuidsOf {
		if len(us) > 1 {
			conflictNames = append(conflictNames, name)
		}
	}
	sort.Strings(conflictNames)
	for _, name := range conflictNames {
		var us []string
		for u := range uuidsOf[name] {
			us = append(us, u)
		}
		sort.Strings(us)
		unres[name] = true
		notes = append(notes, Note{Kind: NoteConflict, Name: name, UUIDs: us})
	}

	res := Result{Entries: []Entry{}, Bindings: map[string]string{}, Unresolvable: unres}
	for _, it := range items {
		if it.final != nil {
			res.Entries = append(res.Entries, *it.final)
		}
		if it.uuid != "" && !unres[it.name] {
			res.Bindings[it.name] = it.uuid
		}
		if it.cand != nil {
			res.Candidates = append(res.Candidates, *it.cand)
		}
	}

	// 候補を全部当てたときの名前と、待機先の行の鍵（row_after）
	all := func(*item) bool { return true }
	res.After = withNames(in.Names, items, all)
	for _, it := range items {
		if it.cand == nil {
			continue
		}
		switch it.kind {
		case slotRowScene:
			it.cand.RowAfter = it.cand.To
		case slotRowFallback:
			it.cand.RowAfter = res.After.Fallbacks[it.row].Scene
		}
	}
	res.Candidates = res.Candidates[:0]
	for _, it := range items {
		if it.cand != nil {
			res.Candidates = append(res.Candidates, *it.cand)
		}
	}

	// 手順 4: 候補をまとめて確かめる
	if len(res.Candidates) > 0 {
		res.Reasons = checkCandidates(in, items, res.After)
		res.Blocked = len(res.Reasons) > 0
		for i := range res.Reasons {
			r := res.Reasons[i]
			notes = append(notes, Note{Kind: NoteRenameBlocked, Name: r.Candidate.From, Reason: &r})
		}
	}
	// 手順 5
	res.RequestWrite = len(res.Candidates) > 0 && !res.Blocked && !in.Writing
	res.Notes = notes
	return res
}

func noteTaken(notes *[]Note, noted map[string]bool, name, uuid string) {
	k := "t\x00" + name
	if noted[k] {
		return
	}
	noted[k] = true
	*notes = append(*notes, Note{Kind: NoteTaken, Name: name, UUID: uuid})
}

// checkCandidates は手順 4。候補を全部当てたときに、もとは別だった2つの名前が1つになる、または名前だけの
// 検証に新しい誤りが出るときの理由を返す（なければ nil）。
func checkCandidates(in Input, items []*item, after settings.SceneNames) []BlockReason {
	var reasons []BlockReason

	// 2つの名前が1つになる。ただし、同じ UUID に結び付いている2つの項目は、もとから同じシーンなので、
	// 同じ名前になっても「別だった2つ」ではない（同じ名前の項目の片方だけが先に改名された次の回など）。
	afterName := func(it *item) string {
		if it.cand != nil {
			return it.cand.To
		}
		return it.name
	}
	groups := map[string][]*item{}
	var order []string
	for _, it := range items {
		n := afterName(it)
		if _, ok := groups[n]; !ok {
			order = append(order, n)
		}
		groups[n] = append(groups[n], it)
	}
	overlapped := map[*item]bool{}
	for _, n := range order {
		for _, it := range groups[n] {
			if it.cand == nil {
				continue
			}
			for _, o := range groups[n] {
				if o.name != it.name && (it.uuid == "" || o.uuid != it.uuid) {
					overlapped[it] = true
					reasons = append(reasons, BlockReason{Kind: BlockOverlap, Candidate: *it.cand, Other: o.slot()})
					break
				}
			}
		}
	}
	// 候補の順に並べ直す（理由は候補の並びと同じ順にする）
	sort.SliceStable(reasons, func(i, j int) bool {
		return candIndex(items, reasons[i].Candidate) < candIndex(items, reasons[j].Candidate)
	})

	// 名前だけの検証。候補を全部当てた名前の誤り全体で止める（spec 第5.3節の手順 4）。
	// 通らなかった候補の特定だけは、もとからある誤りを除いて、1つずつ当てて新しく出る誤りで決める。
	base := map[string]bool{}
	for _, e := range validate(in.Names, in.StartEnabled) {
		base[errKey(e)] = true
	}
	fresh := func(n settings.SceneNames) []config.FieldError {
		var out []config.FieldError
		for _, e := range validate(n, in.StartEnabled) {
			if !base[errKey(e)] {
				out = append(out, e)
			}
		}
		return out
	}
	if errs := validate(after, in.StartEnabled); len(errs) > 0 {
		// 1つだけ当てて新しい誤りが出る候補を、通らなかった候補とする。どれも単独では出なければ（組み合わせで
		// 出る）全部を挙げる。重なりで挙げた候補は、重ねて挙げない。
		var blamed []*item
		for _, it := range items {
			if it.cand == nil {
				continue
			}
			if len(fresh(withNames(in.Names, items, func(o *item) bool { return o == it }))) > 0 {
				blamed = append(blamed, it)
			}
		}
		if len(blamed) == 0 {
			for _, it := range items {
				if it.cand != nil {
					blamed = append(blamed, it)
				}
			}
		}
		for _, it := range blamed {
			if overlapped[it] {
				continue
			}
			reasons = append(reasons, BlockReason{Kind: BlockInvalid, Candidate: *it.cand, Errors: errs})
		}
	}
	return reasons
}

func candIndex(items []*item, c Change) int {
	for i, it := range items {
		if it.cand != nil && it.key.Item == c.Item && it.key.Row == c.Row {
			return i
		}
	}
	return len(items)
}

// NewWriting は、候補から書き込みの控えを作る（id は呼び出し側が数える）。before は書く前のシーンの名前の
// 要約。changes は候補に、改名しない項目でも行の scene が替わる行の fallback の側（記録があるもの）を足す。
func NewWriting(id int, before settings.SceneNames, r Result) Writing {
	changes := append([]Change{}, r.Candidates...)
	have := map[Key]bool{}
	for _, c := range r.Candidates {
		have[Key{c.Item, c.Row}] = true
	}
	entry := map[Key]Entry{}
	for _, e := range r.Entries {
		entry[e.Key()] = e
	}
	for _, c := range r.Candidates {
		if c.Item != ItemFallbackScene || c.Row == c.RowAfter {
			continue
		}
		k := Key{ItemFallbackFallback, c.Row}
		if have[k] {
			continue
		}
		if e, ok := entry[k]; ok {
			changes = append(changes, Change{Item: k.Item, Row: c.Row, RowAfter: c.RowAfter, From: e.Name, To: e.Name, UUID: e.UUID})
		}
	}
	return Writing{ID: id, Before: before, After: r.After, Changes: changes}
}
