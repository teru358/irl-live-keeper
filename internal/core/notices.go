package core

import (
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/teru358/irl-live-keeper/internal/i18n"
)

// お知らせ（ベル）の状態（SI-10。表 notices-table v0.2、spec v1.07 第6.1〜6.2節）。
// noticeState は中核ループ（New の間は New の呼び出し元）だけが触る。HTTP や保存の goroutine へは、
// 公開の写し（Snapshot.Notices）と、保存用の不変な写し（noticesFile）だけを渡す。

const (
	// noticeEventLimit はできごとの上限（NT-D02。条件は別枠）。
	noticeEventLimit = 20
	// お知らせの種類（公開の kind）。
	kindEvent     = "event"
	kindCondition = "condition"
)

// できごとの内部の種類。公開の items には出さない。
const (
	evError   = "error"
	evRenamed = "renamed"
	evRebuilt = "rebuilt"
)

// 条件の内部の種類（キーの type）。公開の items には出さない。
const (
	condCollectionUnset    = "collection_unset"
	condCollectionMismatch = "collection_mismatch"
	condSceneMissing       = "scene_missing"
	condSceneUnresolvable  = "scene_unresolvable"
	condSceneRenameBlocked = "scene_rename_blocked"
	condSceneWriteFailed   = "scene_write_failed"
)

// 関係するページ（公開の page）。関係なければ空。
const (
	pageSettings  = "settings"
	pageSwitching = "switching"
)

func knownEventType(t string) bool {
	return t == evError || t == evRenamed || t == evRebuilt
}

func knownCondType(t string) bool {
	switch t {
	case condCollectionUnset, condCollectionMismatch, condSceneMissing, condSceneUnresolvable, condSceneRenameBlocked, condSceneWriteFailed:
		return true
	}
	return false
}

func condPage(typ string) string {
	switch typ {
	case condCollectionUnset, condCollectionMismatch:
		return pageSettings
	}
	return pageSwitching
}

// Notice は status の notices.items の1件。Message は生の文（Render で表示の言語に直す）。
type Notice struct {
	ID      uint64    `json:"id"`
	Kind    string    `json:"kind"` // event / condition
	At      time.Time `json:"at"`
	Message i18n.Msg  `json:"message"`
	Page    string    `json:"page"`
}

// Notices は status の notices。Items は今ベルに並べるもの（条件の id 降順、そのあとできごとの id 降順）。
// Unread は Items のうち Seen より新しいものの数（Latest-Seen ではない）。
type Notices struct {
	Latest uint64   `json:"latest"`
	Seen   uint64   `json:"seen"`
	Unread int      `json:"unread"`
	Items  []Notice `json:"items"`
}

type noticeEvent struct {
	id   uint64
	typ  string
	at   time.Time
	msg  i18n.Msg
	page string
}

// noticeCond は続いている状態の記録。vis は「今並べるか」で、保存しない（再起動のあと実際の設定・接続と照合して決める）。
type noticeCond struct {
	typ  string
	vals map[string]any // キーの値（NT-D05）。文の値の元にもなる
	id   uint64
	at   time.Time
	msg  i18n.Msg
	page string
	vis  bool
}

func (k *noticeCond) key() string { return condKey(k.typ, k.vals) }

func condKey(typ string, vals map[string]any) string {
	return typ + "|" + canonValues(vals)
}

type noticeState struct {
	latest uint64
	seen   uint64
	events []noticeEvent // id の昇順
	conds  []*noticeCond // 作った順
	// rev は保存する中身を変えるたびに進める。公開のための見え方（vis）の変化では進めない。
	rev uint64

	// 以下は保存しない入力。
	wfWanted bool // setWriteFailed の最後の値（SI-17 の「あとで」や失敗が重なった状態）
	evalDone bool // New のあとの最初の第5.3節の評価が済んだか（書けなかった注意の「分かるとき」）
}

// ---- 正規形 ----

// dateTimePrefix は external.detail などの先頭の日付・時刻（MediaMTX の ERR 行の「2026/11/20 17:05:10 」など）。
// 同じエラーのまとめの比較（NT-D03）から外す。表示と保存の原文は保つ。
var dateTimePrefix = regexp.MustCompile(`^\s*\d{4}[/-]\d{2}[/-]\d{2}[ T]\d{2}:\d{2}:\d{2}(\.\d+)?(Z|[+-]\d{2}:?\d{2})?\s*`)

func canonValues(vals map[string]any) string {
	keys := make([]string, 0, len(vals))
	for k := range vals {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	b.WriteByte('{')
	for _, k := range keys {
		b.WriteString(strconv.Quote(k))
		b.WriteByte(':')
		b.WriteString(canonValue(k, vals[k]))
		b.WriteByte(',')
	}
	b.WriteByte('}')
	return b.String()
}

// canonValue は値の型付きの正規形。文字列と数は型の印を付けて区別し、入れ子の文と文の配列もたどる。
// name が detail / error の文字列は、先頭の日付・時刻を外す（NT-D03）。
func canonValue(name string, v any) string {
	switch x := v.(type) {
	case nil:
		return "null"
	case string:
		if name == "detail" || name == "error" {
			x = dateTimePrefix.ReplaceAllString(x, "")
		}
		return "s" + strconv.Quote(x)
	case bool:
		return "b" + strconv.FormatBool(x)
	case i18n.Msg:
		return canonMsg(x)
	case []i18n.Msg:
		parts := make([]string, len(x))
		for i, m := range x {
			parts[i] = canonMsg(m)
		}
		return "[" + strings.Join(parts, ",") + "]"
	}
	if f, ok := numberOf(v); ok {
		return "n" + strconv.FormatFloat(f, 'g', -1, 64)
	}
	return "s" + strconv.Quote(fmt.Sprint(v))
}

func canonMsg(m i18n.Msg) string {
	return "m(" + strconv.Quote(m.Code) + canonValues(m.Values) + ")"
}

// numberOf は Go の数の型を float64 にする（同じ値は同じ正規形にする）。
func numberOf(v any) (float64, bool) {
	switch x := v.(type) {
	case int:
		return float64(x), true
	case int8:
		return float64(x), true
	case int16:
		return float64(x), true
	case int32:
		return float64(x), true
	case int64:
		return float64(x), true
	case uint:
		return float64(x), true
	case uint8:
		return float64(x), true
	case uint16:
		return float64(x), true
	case uint32:
		return float64(x), true
	case uint64:
		return float64(x), true
	case float32:
		return float64(x), true
	case float64:
		return x, true
	}
	return 0, false
}

// cloneValues は Msg の値の深い写し（入れ子の文と文の配列も）。
func cloneValues(vals map[string]any) map[string]any {
	out := make(map[string]any, len(vals))
	for k, v := range vals {
		switch x := v.(type) {
		case i18n.Msg:
			out[k] = cloneMsg(x)
		case []i18n.Msg:
			list := make([]i18n.Msg, len(x))
			for i, m := range x {
				list[i] = cloneMsg(m)
			}
			out[k] = list
		default:
			out[k] = v
		}
	}
	return out
}

func cloneMsg(m i18n.Msg) i18n.Msg {
	if m.Values == nil && m.Code == "" {
		return i18n.Msg{}
	}
	return i18n.Msg{Code: m.Code, Values: cloneValues(m.Values)}
}

// ---- できごと ----

// addEvent はできごとを足す。種類が error で、直前のできごと（種類を問わない最新の1件）が同じ文のエラーなら、
// その行を置き換えて id と時刻だけを進める（NT-D03）。戻り値は新しい id と、置き換えた行の古い id（なければ 0）。
// 新規・まとめ直しのどちらでも latest を進める。
func (s *noticeState) addEvent(typ string, msg i18n.Msg, page string, at time.Time) (id, replaced uint64) {
	msg = cloneMsg(msg)
	if typ == evError && len(s.events) > 0 {
		last := s.events[len(s.events)-1]
		if last.typ == evError && canonMsg(last.msg) == canonMsg(msg) {
			s.events = s.events[:len(s.events)-1]
			replaced = last.id
		}
	}
	s.latest++
	s.rev++
	s.events = append(s.events, noticeEvent{id: s.latest, typ: typ, at: at.UTC(), msg: msg, page: page})
	if over := len(s.events) - noticeEventLimit; over > 0 {
		s.events = slices.Clone(s.events[over:])
	}
	return s.latest, replaced
}

// ---- 条件 ----

// condWant は、分かるときに今あるべき条件1件。
type condWant struct {
	vals map[string]any
	msg  i18n.Msg
}

func (s *noticeState) findCond(key string) *noticeCond {
	for _, c := range s.conds {
		if c.key() == key {
			return c
		}
	}
	return nil
}

// reconcile は種類 typ の条件を、分かるか（known）と今あるべき条件（want）で照合する。
// 分からない間は何も消さず、並べず（vis=false）、番号も進めない。分かるときは、あるべき条件を並べ
// （新しいキーなら新しい id と初出時刻を付ける）、なくなった条件の記録を捨てる。
func (s *noticeState) reconcile(typ string, known bool, want []condWant, now time.Time) {
	if !known {
		for _, c := range s.conds {
			if c.typ == typ {
				c.vis = false
			}
		}
		return
	}
	keep := make(map[string]bool, len(want))
	for _, w := range want {
		key := condKey(typ, w.vals)
		keep[key] = true
		if c := s.findCond(key); c != nil {
			c.vis = true
			continue
		}
		s.latest++
		s.rev++
		s.conds = append(s.conds, &noticeCond{typ: typ, vals: cloneValues(w.vals), id: s.latest, at: now.UTC(), msg: cloneMsg(w.msg), page: condPage(typ), vis: true})
	}
	n := len(s.conds)
	s.conds = slices.DeleteFunc(s.conds, func(c *noticeCond) bool { return c.typ == typ && !keep[c.key()] })
	if len(s.conds) != n {
		s.rev++
	}
}

// sceneNoteKind はシーンの設定の注意の種類。強い順（先に出すもの）に並べる（NT-D06）。
type sceneNoteKind int

const (
	noteRenameBlocked sceneNoteKind = iota // 改名に合わせて直せなかった
	noteUnresolvable                       // 引けない
	noteMissing                            // OBS にない
)

func (k sceneNoteKind) condType() string {
	switch k {
	case noteRenameBlocked:
		return condSceneRenameBlocked
	case noteUnresolvable:
		return condSceneUnresolvable
	}
	return condSceneMissing
}

// sceneNote は、第5.3節の評価（と今ある名前ベースの注意）から作る、名前ごとの注意の候補。
// Values は注意の種類ごとの値（理由や変更先）。キーは「種類＋名前＋Values」。
type sceneNote struct {
	Name   string
	Kind   sceneNoteKind
	Values map[string]any
}

func (n sceneNote) vals() map[string]any {
	out := cloneValues(n.Values)
	out["name"] = n.Name
	return out
}

// pickSceneNotes は候補を名前ごとに集め、強い順に1件を選ぶ。同順位は正規形の辞書順。空の名前は対象外。
func pickSceneNotes(notes []sceneNote) []sceneNote {
	best := map[string]sceneNote{}
	for _, n := range notes {
		if n.Name == "" {
			continue
		}
		cur, ok := best[n.Name]
		if !ok || n.Kind < cur.Kind || (n.Kind == cur.Kind && canonValues(n.vals()) < canonValues(cur.vals())) {
			best[n.Name] = n
		}
	}
	out := make([]sceneNote, 0, len(best))
	for _, n := range best {
		out = append(out, n)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// condMessage は条件の文（翻訳前）。値はキーの値から作る。
func condMessage(typ string, vals map[string]any) i18n.Msg {
	str := func(k string) string { s, _ := vals[k].(string); return s }
	switch typ {
	case condCollectionUnset:
		return i18n.New("obs.collection_unset")
	case condCollectionMismatch:
		return i18n.New("obs.collection_mismatch", "current", str("current"), "setting", str("setting"))
	case condSceneMissing:
		return i18n.New("obs.scene_missing", "name", str("name"))
	case condSceneUnresolvable:
		m := i18n.New("notice.scene_unresolvable", "name", str("name"))
		for k, v := range vals {
			if k != "name" {
				m.Values[k] = v
			}
		}
		return cloneMsg(m)
	case condSceneRenameBlocked:
		m := i18n.New("notice.scene_rename_blocked", "name", str("name"))
		for k, v := range vals {
			if k != "name" {
				m.Values[k] = v
			}
		}
		return cloneMsg(m)
	}
	return i18n.New("notice.scene_write_failed")
}

// ---- 既読 ----

// markSeen は既読のカーソルを max(seen, min(upto, latest)) にする。下げず、latest を超えない。
func (s *noticeState) markSeen(upto uint64) {
	n := min(upto, s.latest)
	if n > s.seen {
		s.seen = n
		s.rev++
	}
}

// ---- 公開 ----

// project は status に出す写し。Items は空でも nil にしない。文は深く写す。
func (s *noticeState) project() Notices {
	var visible []*noticeCond
	for _, c := range s.conds {
		if c.vis {
			visible = append(visible, c)
		}
	}
	sort.Slice(visible, func(i, j int) bool { return visible[i].id > visible[j].id })
	out := Notices{Latest: s.latest, Seen: s.seen, Items: make([]Notice, 0, len(visible)+len(s.events))}
	for _, c := range visible {
		out.Items = append(out.Items, Notice{ID: c.id, Kind: kindCondition, At: c.at, Message: cloneMsg(c.msg), Page: c.page})
	}
	for i := len(s.events) - 1; i >= 0; i-- {
		e := s.events[i]
		out.Items = append(out.Items, Notice{ID: e.id, Kind: kindEvent, At: e.at, Message: cloneMsg(e.msg), Page: e.page})
	}
	for _, it := range out.Items {
		if it.ID > s.seen {
			out.Unread++
		}
	}
	return out
}

// ---- Core との接続 ----

// recordErrorEvent は本体のエラーの新規発生をできごとに記録する。時刻が古く last_error に選ばれない発生も記録する。
// 戻り値は、その発生の番号と、まとめて置き換えた古い番号（なければ 0）。
func (c *Core) recordErrorEvent(e LastError) (id, replaced uint64) {
	msg := e.Message
	if msg.Code == "" {
		msg = i18n.Text("")
	}
	return c.notices.addEvent(evError, msg, "", e.At)
}

// addEvent は改名の成功・作り直しへの再結合などのできごとを足す（SI-16・17 が呼ぶ受け口）。
func (c *Core) addEvent(typ string, msg i18n.Msg, page string) uint64 {
	id, _ := c.notices.addEvent(typ, msg, page, c.now())
	return id
}

// setWriteFailed は「シーンの名前の変更を設定ファイルに書けませんでした」の状態を渡す（SI-17 が呼ぶ受け口）。
// 値のない1件で、名前ごとのまとめの外にある。起動し直したあとは、最初の評価まで並べない。
func (c *Core) setWriteFailed(failed bool) {
	n := c.notices
	n.wfWanted = failed
	n.reconcileWriteFailed(c.now())
}

func (s *noticeState) reconcileWriteFailed(now time.Time) {
	typ := condSceneWriteFailed
	key := condKey(typ, map[string]any{})
	if !s.evalDone {
		// 分からない間も、番号は保つ。新しく失敗したなら記録だけ作って、並べない
		if s.wfWanted && s.findCond(key) == nil {
			s.latest++
			s.rev++
			s.conds = append(s.conds, &noticeCond{typ: typ, vals: map[string]any{}, id: s.latest, at: now.UTC(), msg: condMessage(typ, nil), page: condPage(typ)})
		}
		return
	}
	var want []condWant
	if s.wfWanted {
		want = []condWant{{vals: map[string]any{}, msg: condMessage(typ, nil)}}
	}
	s.reconcile(typ, true, want, now)
}

// setSceneNotes はシーンの設定の注意を渡す入口（表 §2）。evaluated=false は未評価（接続していない・一致でない・
// 空の地図）で、記録を消さず並べない。評価済みの空の集合（evaluated=true、notes なし）は「ない」と分かったこと。
func (c *Core) setSceneNotes(evaluated bool, notes []sceneNote) {
	n, now := c.notices, c.now()
	if evaluated {
		n.evalDone = true
	}
	picked := map[string][]condWant{}
	if evaluated {
		for _, note := range pickSceneNotes(notes) {
			t := note.Kind.condType()
			v := note.vals()
			picked[t] = append(picked[t], condWant{vals: v, msg: condMessage(t, v)})
		}
	}
	for _, t := range []string{condSceneRenameBlocked, condSceneUnresolvable, condSceneMissing} {
		n.reconcile(t, evaluated, picked[t], now)
	}
	n.reconcileWriteFailed(now)
}

// sceneNotesFromNames は、結び付き（SI-16）がまだない間の、名前ベースの注意の候補。
// 一致で接続していて地図にシーンがあるときだけ評価済みとし、待機シーンと有効な開始時のシーンの名前が地図にない
// ものと、Machine の逃がし先の警告の名前を「OBS にない」にする。WarningMessages 全体は見ない。
// SI-16 が結び付きの評価に替えるまでの入口。止めるときは useNameBasedSceneNotes を false にする
// （表 §2 は、SI-16 まで製品の入力は evaluated=false のままとしている）。
func (c *Core) sceneNotesFromNames(view collectionView, fallbackNames []string) (bool, []sceneNote) {
	if !useNameBasedSceneNotes || view.State != collMatch || c.mapCopy == nil || len(c.mapCopy.Scenes) == 0 {
		return false, nil
	}
	have := make(map[string]bool, len(c.mapCopy.Scenes))
	for _, sc := range c.mapCopy.Scenes {
		have[sc.Name] = true
	}
	targets := append([]string{c.standbyName}, fallbackNames...)
	if s := c.settings.Load(); s != nil && s.Scenes.StartScene != nil {
		targets = append(targets, *s.Scenes.StartScene)
	}
	var notes []sceneNote
	for _, name := range targets {
		if name != "" && !have[name] {
			notes = append(notes, sceneNote{Name: name, Kind: noteMissing})
		}
	}
	return true, notes
}

// useNameBasedSceneNotes は、結び付きの前の名前ベースの注意をベルに出すか（上の説明）。
const useNameBasedSceneNotes = true

// reconcileNotices は publish のたびに、条件を今の設定・接続・地図と照合する。
func (c *Core) reconcileNotices(fallbackNames []string, view collectionView) {
	n, now := c.notices, c.now()
	// コレクションの未指定: 古い OBS の間は分からない。それ以外はいつでも分かる
	var want []condWant
	if view.State == collUnset {
		want = []condWant{{vals: map[string]any{}, msg: condMessage(condCollectionUnset, nil)}}
	}
	n.reconcile(condCollectionUnset, view.State != collLegacy, want, now)
	// 不一致: 古い OBS でなくつながっていて、今の名前が読めている間だけ分かる
	want = nil
	known := c.connected && !c.legacy && view.Name != ""
	if known && view.Setting != "" && view.Name != view.Setting {
		v := map[string]any{"current": view.Name, "setting": view.Setting}
		want = []condWant{{vals: v, msg: condMessage(condCollectionMismatch, v)}}
	}
	n.reconcile(condCollectionMismatch, known, want, now)
	evaluated, notes := c.sceneNotes(view, fallbackNames)
	c.setSceneNotes(evaluated, notes)
}
