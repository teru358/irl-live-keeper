// Package sceneids は、シーンの UUID の記録（state/scene-ids.json）と書き込みの控えの、純粋な部分を持つ
// （scene-identity の spec 第5.2節、第5.3節）。I/O は持たない。core が呼ぶ。
package sceneids

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/teru358/irl-live-keeper/internal/settings"
)

// Version はファイルの形の版。
const Version = 1

// ErrVersion は、ファイルの版が違うこと。
var ErrVersion = errors.New("シーンの UUID の記録の版が違います")

// Item は記録の項目。
type Item string

const (
	ItemStandby          Item = "standby"           // obs.standby_scene
	ItemStart            Item = "start"             // on_stream_start.scene（無効でも追う）
	ItemFallbackScene    Item = "fallback.scene"    // obs.scene_fallbacks[] の scene
	ItemFallbackFallback Item = "fallback.fallback" // obs.scene_fallbacks[] の fallback
)

func (i Item) known() bool {
	switch i {
	case ItemStandby, ItemStart, ItemFallbackScene, ItemFallbackFallback:
		return true
	}
	return false
}

// Target は記録の対象（接続先とコレクション）。
type Target struct {
	Host       string `json:"host"`
	Port       int    `json:"port"`
	Collection string `json:"collection"`
}

// Key は記録の鍵。standby・start は Item だけ、待機先は (Item, Row)。Row は行の scene の名前。
type Key struct {
	Item Item
	Row  string
}

// Entry は記録の1項目。
type Entry struct {
	Item Item   `json:"item"`
	Row  string `json:"row,omitempty"`
	Name string `json:"name"`
	UUID string `json:"uuid"`
}

// Key はこの記録の鍵。
func (e Entry) Key() Key { return mkKey(e.Item, e.Row) }

// mkKey は鍵を作る。standby・start の鍵は Item だけなので、Row は空にそろえる。
func mkKey(item Item, row string) Key {
	if item == ItemStandby || item == ItemStart {
		row = ""
	}
	return Key{item, row}
}

// Change は控えの項目ごとの置き換え。改名の候補にも同じ型を使う。
// Row・RowAfter は書く前と書いたあとの行の鍵（行の scene の名前。待機・開始時のシーンでは空）。
// From・To は古い名前と新しい名前（改名しない項目では同じ）、UUID はその項目が追っているシーン。
type Change struct {
	Item     Item   `json:"item"`
	Row      string `json:"row,omitempty"`
	RowAfter string `json:"row_after,omitempty"`
	From     string `json:"from"`
	To       string `json:"to"`
	UUID     string `json:"uuid"`
}

// rowAfter は書いたあとの行の鍵（空なら変わらない）。
func (c Change) rowAfter() string {
	if c.RowAfter == "" {
		return c.Row
	}
	return c.RowAfter
}

// Writing は書き込みの控え。改名を設定ファイルに書いている間だけある。
type Writing struct {
	ID      int                 `json:"id"`
	Before  settings.SceneNames `json:"before"`
	After   settings.SceneNames `json:"after"`
	Changes []Change            `json:"changes"`
}

// File は state/scene-ids.json の中身。
type File struct {
	Target  Target
	Entries []Entry
	Writing *Writing
}

type fileJSON struct {
	Version int      `json:"version"`
	Target  Target   `json:"target"`
	Entries []Entry  `json:"entries"`
	Writing *Writing `json:"writing,omitempty"`
}

// Parse はファイルの中身を読む。壊れている・版が違うときは誤りを返す（呼び出し側が読み捨ててログに1行）。
// 同じ鍵の記録が2つ以上あれば、その鍵の記録を全部捨てる。知らない項目と UUID の空の記録も捨てる。
func Parse(data []byte) (File, error) {
	var j fileJSON
	if err := json.Unmarshal(data, &j); err != nil {
		return File{}, fmt.Errorf("シーンの UUID の記録を読めません: %w", err)
	}
	if j.Version != Version {
		return File{}, ErrVersion
	}
	return File{Target: j.Target, Entries: normalize(j.Entries), Writing: j.Writing}, nil
}

// Marshal はファイルの中身を書く形にする（版は常に Version）。
func Marshal(f File) ([]byte, error) {
	j := fileJSON{Version: Version, Target: f.Target, Entries: f.Entries, Writing: f.Writing}
	if j.Entries == nil {
		j.Entries = []Entry{}
	}
	if w := j.Writing; w != nil {
		c := *w
		c.Before = nonNilRows(c.Before)
		c.After = nonNilRows(c.After)
		if c.Changes == nil {
			c.Changes = []Change{}
		}
		j.Writing = &c
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(j); err != nil {
		return nil, err
	}
	return bytes.TrimRight(buf.Bytes(), "\n"), nil
}

func nonNilRows(n settings.SceneNames) settings.SceneNames {
	if n.Fallbacks == nil {
		n.Fallbacks = []settings.SceneNameRow{}
	}
	return n
}

// normalize は、知らない項目と UUID の空の記録を捨て、同じ鍵の記録が2つ以上ある鍵の記録を全部捨てる。
// 並びは元のまま。
func normalize(in []Entry) []Entry {
	count := map[Key]int{}
	for _, e := range in {
		count[e.Key()]++
	}
	out := make([]Entry, 0, len(in))
	for _, e := range in {
		if !e.Item.known() || e.UUID == "" || count[e.Key()] > 1 {
			continue
		}
		e.Row = e.Key().Row // standby・start は Row を空にそろえる
		out = append(out, e)
	}
	return out
}

// touchedKeys は控えの changes に関わる鍵（書く前の鍵と書いたあとの鍵）。
func touchedKeys(w Writing) map[Key]bool {
	touched := map[Key]bool{}
	for _, c := range w.Changes {
		touched[mkKey(c.Item, c.Row)] = true
		touched[mkKey(c.Item, c.rowAfter())] = true
	}
	return touched
}

// ApplyWriting は、控えのとおりに記録を移す（書けたときと、起動したとき控えが after だったときに使う）。
// changes の項目ごとに、row_after の鍵、to の名前、uuid で記録する。移す前の記録から、まとめて作り直す
// （1つずつ移すと、行の入れ替え・玉突きで別の行の記録を上書きするため）。changes に関わらない記録はそのまま。
func ApplyWriting(entries []Entry, w Writing) []Entry {
	touched := touchedKeys(w)
	out := make([]Entry, 0, len(entries)+len(w.Changes))
	for _, e := range entries {
		if !touched[e.Key()] {
			out = append(out, e)
		}
	}
	for _, c := range w.Changes {
		out = append(out, Entry{Item: c.Item, Row: mkKey(c.Item, c.rowAfter()).Row, Name: c.To, UUID: c.UUID})
	}
	return normalize(out)
}

// dropChanged は、控えの changes に関わる項目の記録を捨てる。
func dropChanged(entries []Entry, w Writing) []Entry {
	touched := touchedKeys(w)
	out := make([]Entry, 0, len(entries))
	for _, e := range entries {
		if !touched[e.Key()] {
			out = append(out, e)
		}
	}
	return out
}

// StartupResult は起動したときの決めの結果の種類。
type StartupResult int

const (
	// StartupNone は控えがなかった（記録はそのまま）。
	StartupNone StartupResult = iota
	// StartupTargetChanged は対象が違ったので、記録と控えを全部捨てた。
	StartupTargetChanged
	// StartupApplied は控えが after と同じ（書けていた）ので、控えのとおりに記録を移して控えを消した。
	StartupApplied
	// StartupNotWritten は控えが before と同じ（書けていなかった）ので、控えを消しただけ。
	StartupNotWritten
	// StartupDiverged は控えがどちらでもない（止まっている間に人が手で直した）ので、控えを消し、
	// changes に関わる項目の記録を捨てた。
	StartupDiverged
)

// Startup は、起動したとき（core を作るとき）の決め。f は読んだ記録（ファイルがなければゼロ値）、
// target は今の設定の対象、names は今の設定のシーンの名前の要約。整えた記録を返す（Target は今の対象）。
func Startup(f File, target Target, names settings.SceneNames) (File, StartupResult) {
	out := File{Target: target, Entries: []Entry{}}
	if f.Target == (Target{}) && len(f.Entries) == 0 && f.Writing == nil {
		return out, StartupNone // 記録のファイルがない
	}
	if f.Target != target {
		return out, StartupTargetChanged
	}
	entries := normalize(f.Entries)
	w := f.Writing
	if w == nil {
		out.Entries = entries
		return out, StartupNone
	}
	switch {
	case names.Equal(w.After):
		out.Entries = ApplyWriting(entries, *w)
		return out, StartupApplied
	case names.Equal(w.Before):
		out.Entries = entries
		return out, StartupNotWritten
	default:
		out.Entries = dropChanged(entries, *w)
		return out, StartupDiverged
	}
}
