package core

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"time"

	"github.com/teru358/irl-live-keeper/internal/i18n"
)

// notices.json の形（表 §1）。版は1。visible・known・unread は保存しない。
const noticesFileVersion = 1

// noticesFile は保存する全量の、不変な写し。loop が作り、persister へ渡す。値は JSON のまま持つので、
// 作ったあとに loop の状態や Msg の値を共有しない。
type noticesFile struct {
	Version    int         `json:"version"`
	Latest     uint64      `json:"latest"`
	Seen       uint64      `json:"seen"`
	Events     []fileEvent `json:"events"`
	Conditions []fileCond  `json:"conditions"`
}

type fileEvent struct {
	ID      uint64    `json:"id"`
	Kind    string    `json:"kind"`
	Type    string    `json:"type"`
	At      time.Time `json:"at"`
	Message fileMsg   `json:"message"`
	Page    string    `json:"page"`
}

type fileCond struct {
	Key     fileKey   `json:"key"`
	ID      uint64    `json:"id"`
	Kind    string    `json:"kind"`
	At      time.Time `json:"at"`
	Message fileMsg   `json:"message"`
	Page    string    `json:"page"`
}

type fileKey struct {
	Type   string               `json:"type"`
	Values map[string]fileValue `json:"values"`
}

type fileMsg struct {
	Code   string               `json:"code"`
	Values map[string]fileValue `json:"values"`
}

// fileValue は Msg の値1つ。type は string / number / bool / null / msg / msgs。
// map[string]any への単純な Unmarshal では、入れ子の文（CameraMsg など）と文の配列が壊れるため、型を付けて持つ。
type fileValue struct {
	Type  string          `json:"type"`
	Value json.RawMessage `json:"value"`
}

func mustJSON(v any) json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil {
		return json.RawMessage("null")
	}
	return b
}

func encodeValues(vals map[string]any) map[string]fileValue {
	out := make(map[string]fileValue, len(vals))
	for k, v := range vals {
		out[k] = encodeValue(v)
	}
	return out
}

func encodeValue(v any) fileValue {
	switch x := v.(type) {
	case nil:
		return fileValue{Type: "null", Value: json.RawMessage("null")}
	case string:
		return fileValue{Type: "string", Value: mustJSON(x)}
	case bool:
		return fileValue{Type: "bool", Value: mustJSON(x)}
	case i18n.Msg:
		return fileValue{Type: "msg", Value: mustJSON(encodeMsg(x))}
	case []i18n.Msg:
		list := make([]fileMsg, len(x))
		for i, m := range x {
			list[i] = encodeMsg(m)
		}
		return fileValue{Type: "msgs", Value: mustJSON(list)}
	}
	if f, ok := numberOf(v); ok {
		if f == float64(int64(f)) {
			return fileValue{Type: "number", Value: json.RawMessage(strconv.FormatInt(int64(f), 10))}
		}
		return fileValue{Type: "number", Value: json.RawMessage(strconv.FormatFloat(f, 'g', -1, 64))}
	}
	// 知らない型は文字列にする（表示は同じ）
	return fileValue{Type: "string", Value: mustJSON(fmt.Sprint(v))}
}

func encodeMsg(m i18n.Msg) fileMsg {
	return fileMsg{Code: m.Code, Values: encodeValues(m.Values)}
}

func decodeValues(in map[string]fileValue) (map[string]any, error) {
	out := make(map[string]any, len(in))
	for k, fv := range in {
		v, err := decodeValue(fv)
		if err != nil {
			return nil, fmt.Errorf("value %q: %w", k, err)
		}
		out[k] = v
	}
	return out, nil
}

func decodeMsg(f fileMsg) (i18n.Msg, error) {
	if f.Code == "" {
		return i18n.Msg{}, errors.New("message code is empty")
	}
	vals, err := decodeValues(f.Values)
	if err != nil {
		return i18n.Msg{}, err
	}
	return i18n.Msg{Code: f.Code, Values: vals}, nil
}

func decodeValue(fv fileValue) (any, error) {
	raw := bytes.TrimSpace(fv.Value)
	if fv.Type != "null" && (len(raw) == 0 || string(raw) == "null") {
		return nil, fmt.Errorf("%s: value is missing", fv.Type)
	}
	switch fv.Type {
	case "null":
		return nil, nil
	case "string":
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			return nil, fmt.Errorf("string: %w", err)
		}
		return s, nil
	case "bool":
		var b bool
		if err := json.Unmarshal(raw, &b); err != nil {
			return nil, fmt.Errorf("bool: %w", err)
		}
		return b, nil
	case "number":
		var n json.Number
		d := json.NewDecoder(bytes.NewReader(raw))
		d.UseNumber()
		if len(raw) == 0 || raw[0] == '"' || d.Decode(&n) != nil {
			return nil, errors.New("number: not a number")
		}
		if i, err := n.Int64(); err == nil {
			return i, nil
		}
		f, err := n.Float64()
		if err != nil {
			return nil, fmt.Errorf("number: %w", err)
		}
		return f, nil
	case "msg":
		var m fileMsg
		if err := json.Unmarshal(raw, &m); err != nil {
			return nil, fmt.Errorf("msg: %w", err)
		}
		return decodeMsg(m)
	case "msgs":
		var list []fileMsg
		if err := json.Unmarshal(raw, &list); err != nil || list == nil {
			return nil, errors.New("msgs: not a list")
		}
		out := make([]i18n.Msg, len(list))
		for i, f := range list {
			m, err := decodeMsg(f)
			if err != nil {
				return nil, err
			}
			out[i] = m
		}
		return out, nil
	}
	return nil, fmt.Errorf("unknown value type %q", fv.Type)
}

// file は保存用の全量の写しを作る。loop だけが呼ぶ。
func (s *noticeState) file() *noticesFile {
	f := &noticesFile{Version: noticesFileVersion, Latest: s.latest, Seen: s.seen,
		Events: make([]fileEvent, 0, len(s.events)), Conditions: make([]fileCond, 0, len(s.conds))}
	for _, e := range s.events {
		f.Events = append(f.Events, fileEvent{ID: e.id, Kind: kindEvent, Type: e.typ, At: e.at, Message: encodeMsg(e.msg), Page: e.page})
	}
	for _, c := range s.conds {
		f.Conditions = append(f.Conditions, fileCond{Key: fileKey{Type: c.typ, Values: encodeValues(c.vals)}, ID: c.id, Kind: kindCondition, At: c.at, Message: encodeMsg(c.msg), Page: c.page})
	}
	return f
}

// encodeNotices は全量を notices.json の中身にする。
func encodeNotices(f *noticesFile) []byte {
	b, _ := json.MarshalIndent(f, "", "  ")
	return append(b, '\n')
}

// parseNotices は notices.json の中身を検証して状態にする（表 §1 の検証）。
// 版1の中の知らない type の項目だけは読み捨て、latest と seen は保つ。そのほかの構造の破れは、全体をエラーにする。
func parseNotices(b []byte) (*noticeState, error) {
	var top struct {
		Version    int               `json:"version"`
		Latest     uint64            `json:"latest"`
		Seen       uint64            `json:"seen"`
		Events     []json.RawMessage `json:"events"`
		Conditions []json.RawMessage `json:"conditions"`
	}
	if err := json.Unmarshal(b, &top); err != nil {
		return nil, err
	}
	if top.Version != noticesFileVersion {
		return nil, fmt.Errorf("unknown version %d", top.Version)
	}
	if top.Seen > top.Latest {
		return nil, fmt.Errorf("seen %d is larger than latest %d", top.Seen, top.Latest)
	}
	if len(top.Events) > noticeEventLimit {
		return nil, fmt.Errorf("%d events (up to %d)", len(top.Events), noticeEventLimit)
	}
	s := &noticeState{latest: top.Latest, seen: top.Seen}
	ids := map[uint64]bool{}
	checkID := func(id uint64) error {
		if id == 0 || id > top.Latest {
			return fmt.Errorf("id %d is out of range", id)
		}
		if ids[id] {
			return fmt.Errorf("id %d is duplicated", id)
		}
		ids[id] = true
		return nil
	}
	for i, raw := range top.Events {
		// 項目はオブジェクトで、type は空でない文字列でなければ壊れている（null や {} は、未知の type にしない）
		var peek struct {
			Type *string `json:"type"`
		}
		if err := json.Unmarshal(raw, &peek); err != nil {
			return nil, fmt.Errorf("events[%d]: %w", i, err)
		}
		if peek.Type == nil || *peek.Type == "" {
			return nil, fmt.Errorf("events[%d]: type is missing", i)
		}
		if !knownEventType(*peek.Type) {
			continue // 新しい版の種類。読み捨てる
		}
		var fe fileEvent
		if err := json.Unmarshal(raw, &fe); err != nil {
			return nil, fmt.Errorf("events[%d]: %w", i, err)
		}
		if fe.Kind != kindEvent || fe.At.IsZero() {
			return nil, fmt.Errorf("events[%d]: invalid kind or time", i)
		}
		if err := checkID(fe.ID); err != nil {
			return nil, fmt.Errorf("events[%d]: %w", i, err)
		}
		msg, err := decodeMsg(fe.Message)
		if err != nil {
			return nil, fmt.Errorf("events[%d]: %w", i, err)
		}
		s.events = append(s.events, noticeEvent{id: fe.ID, typ: fe.Type, at: fe.At.UTC(), msg: msg, page: fe.Page})
	}
	sort.Slice(s.events, func(i, j int) bool { return s.events[i].id < s.events[j].id })
	keys := map[string]bool{}
	for i, raw := range top.Conditions {
		var peek struct {
			Key *struct {
				Type *string `json:"type"`
			} `json:"key"`
		}
		if err := json.Unmarshal(raw, &peek); err != nil {
			return nil, fmt.Errorf("conditions[%d]: %w", i, err)
		}
		if peek.Key == nil || peek.Key.Type == nil || *peek.Key.Type == "" {
			return nil, fmt.Errorf("conditions[%d]: key type is missing", i)
		}
		if !knownCondType(*peek.Key.Type) {
			continue
		}
		var fc fileCond
		if err := json.Unmarshal(raw, &fc); err != nil {
			return nil, fmt.Errorf("conditions[%d]: %w", i, err)
		}
		if fc.Kind != kindCondition || fc.At.IsZero() {
			return nil, fmt.Errorf("conditions[%d]: invalid kind or time", i)
		}
		if err := checkID(fc.ID); err != nil {
			return nil, fmt.Errorf("conditions[%d]: %w", i, err)
		}
		vals, err := decodeValues(fc.Key.Values)
		if err != nil {
			return nil, fmt.Errorf("conditions[%d]: %w", i, err)
		}
		msg, err := decodeMsg(fc.Message)
		if err != nil {
			return nil, fmt.Errorf("conditions[%d]: %w", i, err)
		}
		key := condKey(fc.Key.Type, vals)
		if keys[key] {
			return nil, fmt.Errorf("conditions[%d]: duplicated key", i)
		}
		keys[key] = true
		s.conds = append(s.conds, &noticeCond{typ: fc.Key.Type, vals: vals, id: fc.ID, at: fc.At.UTC(), msg: msg, page: fc.Page})
	}
	slices.SortFunc(s.conds, func(a, b *noticeCond) int { return cmp.Compare(a.id, b.id) })
	return s, nil
}

// stateFromFile は、保存の入れ物が持つ未保存の全量（loop が作った写し）から状態を戻す。
func stateFromFile(f *noticesFile) (*noticeState, error) {
	return parseNotices(encodeNotices(f))
}
