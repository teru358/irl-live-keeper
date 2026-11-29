// Package scenemap は、シーンの地図（どのシーンにどのカメラが映るか）の型と、純粋な関数を持つ。
// OBS も goobs も知らない（カメラの spec 第3節、第4節）。
package scenemap

import (
	"net/url"
	"sort"
	"strconv"
	"strings"
)

// Map はシーンコレクション1つの地図。Scenes、Groups、Inputs の鍵は OBS の UUID。
type Map struct {
	Collection string
	Scenes     map[string]Container
	Groups     map[string]Container
	Inputs     map[string]Input
}

// Container はシーンかグループと、その項目の列（OBS の順）。
type Container struct {
	Name  string
	Items []Item
}

// Input は OBS の入力。カメラのメディアソースでなければ CameraID は空。
type Input struct {
	Name     string
	CameraID string
	// LegacyCameraID は、URL の path が今までの1段の形（カメラの id だけ）で、app があるため映らない
	// メディアソースの、そのカメラの id。CameraID とは同時に入らない。
	LegacyCameraID string
	// StaleCameraID は、URL の path はカメラの path と同じだが、資格情報が今の設定と違う（またはない）
	// メディアソースの、そのカメラの id。CameraID・LegacyCameraID とは同時に入らない。ソースとは数えない
	// が、URL の書き換えが探すのと、警告に使う。
	StaleCameraID string
}

// SourceKind は項目が指すソースの種類。
type SourceKind string

const (
	InputSource SourceKind = "input"
	SceneSource SourceKind = "scene"
	GroupSource SourceKind = "group"
)

// Item はシーンかグループの項目1つ。Enabled は OBS の表示・非表示。
type Item struct {
	ID         int
	SourceUUID string
	SourceKind SourceKind
	Enabled    bool
}

// ItemKey は項目の識別（持ち主のシーンかグループの UUID と、項目の ID）。
type ItemKey struct {
	ContainerUUID string
	ItemID        int
}

// CameraState はカメラの回線の状態（健康の計算に使う。ingest に依存しないための小さな型）。
type CameraState string

const (
	StateOK   CameraState = "OK"
	StateLow  CameraState = "LOW"
	StateDown CameraState = "DOWN"
)

// Motion は回線が悪いときの動き（設定の on_bad）。
type Motion string

const (
	MotionStandby Motion = "standby"
	MotionHide    Motion = "hide"
	// MotionIgnore は Studio Mode の studio_mode_hide=ignore の有効な動き。集合には残すが、不良と数えない
	// （健康の全 hide 不良の判定にも再投入しない）。設定の on_bad の値ではない。
	MotionIgnore Motion = "ignore"
)

// Class はシーンの分類。
type Class string

const (
	Standby   Class = "Standby"
	Monitored Class = "Monitored"
	Other     Class = "Other"
	Unknown   Class = "Unknown"
)

// CameraPath はカメラの id と MediaMTX の path（`live/main` など。app が空なら id と同じ）。
type CameraPath struct {
	ID   string
	Path string
}

// Credentials はメディアソースの URL の読み取りの資格情報（stream.read_user・read_pass）。
type Credentials struct {
	User, Pass string
}

// parseTarget は、照合の対象のメディアソースの URL（is_local_file が false と明示され、スキームが rtsp、
// ポートが rtspPort（省略は 554））の path（前後の / を除く）と、userinfo を復号した資格情報を返す。
// 対象でなければ ok は false。userinfo がなければ資格情報は空。
func parseTarget(rawURL string, isLocalFile *bool, rtspPort int) (path string, cred Credentials, ok bool) {
	if isLocalFile == nil || *isLocalFile {
		return "", Credentials{}, false
	}
	u, err := url.Parse(rawURL)
	if err != nil || !strings.EqualFold(u.Scheme, "rtsp") || u.Opaque != "" || u.Hostname() == "" {
		return "", Credentials{}, false
	}
	port := 554
	if p := u.Port(); p != "" {
		parsed, err := strconv.Atoi(p)
		if err != nil {
			return "", Credentials{}, false
		}
		port = parsed
	}
	if port != rtspPort {
		return "", Credentials{}, false
	}
	path = strings.Trim(u.Path, "/")
	if path == "" {
		return "", Credentials{}, false
	}
	if u.User != nil {
		cred.User = u.User.Username()
		cred.Pass, _ = u.User.Password()
	}
	return path, cred, true
}

// MatchCamera はメディアソースの URL をカメラの id に照合する。is_local_file が false と明示されたもの
// だけを対象にし（既定は true）、スキームが rtsp、ポートが rtspPort（省略は 554）、path（前後の / を除く）が
// カメラの path（app があれば `<app>/<id>`）と同じで、URL の資格情報（userinfo を復号したもの）が cred
// と同じなら一致。host は見ない。資格情報のない URL は、cred が空のときだけ一致する。
func MatchCamera(rawURL string, isLocalFile *bool, rtspPort int, cameras []CameraPath, cred Credentials) (id string, ok bool) {
	path, got, matched := parseTarget(rawURL, isLocalFile, rtspPort)
	if !matched || got != cred {
		return "", false
	}
	for _, c := range cameras {
		if path == c.Path {
			return c.ID, true
		}
	}
	return "", false
}

// MatchStale は、path はカメラの path と同じだが、資格情報が cred と違う（またはない）メディアソースの URL を、
// そのカメラの id に照合する（古い設定のまま残ったパスワードを見つけるため。MatchCamera の一致するものは含まない）。
func MatchStale(rawURL string, isLocalFile *bool, rtspPort int, cameras []CameraPath, cred Credentials) (id string, ok bool) {
	path, got, matched := parseTarget(rawURL, isLocalFile, rtspPort)
	if !matched || got == cred {
		return "", false
	}
	for _, c := range cameras {
		if path == c.Path {
			return c.ID, true
		}
	}
	return "", false
}

// MatchLegacy は、MatchCamera では一致しないが、path が今までの1段の形（カメラの id だけ）に
// 一致し、資格情報が cred と同じメディアソースの URL を、そのカメラの id に照合する。app があるとき、
// MediaMTX にその path がないので映らない、古い URL を見つけるための照合。app が空なら Path と id が
// 同じなので、いつも一致しない。
func MatchLegacy(rawURL string, isLocalFile *bool, rtspPort int, cameras []CameraPath, cred Credentials) (id string, ok bool) {
	path, got, matched := parseTarget(rawURL, isLocalFile, rtspPort)
	if !matched || got != cred {
		return "", false
	}
	if _, isCamera := MatchCamera(rawURL, isLocalFile, rtspPort, cameras, cred); isCamera {
		return "", false
	}
	for _, c := range cameras {
		if c.Path != c.ID && path == c.ID {
			return c.ID, true
		}
	}
	return "", false
}

// CamerasIn は、sceneUUID から項目をたどって映るカメラの id を、重複なしで辞書順に返す。
// 入れ子のシーンとグループの中まで、表示の道だけをたどる（1本でも途中がすべて表示なら映る。循環はたどらない）。
// countToolHiddenAsShown が true なら「映る」: 本体が隠した項目（hiddenByTool が true）を表示として数える。
// false なら「実際に表示」: 本体が隠した項目を、地図でまだ表示でも（送ったがイベントがまだの「隠す」）非表示として数える。
// 人が非表示にした項目は、どちらでも数えない。
func CamerasIn(m Map, sceneUUID string, hiddenByTool func(ItemKey) bool, countToolHiddenAsShown bool) []string {
	return CamerasInWith(m, sceneUUID, func(k ItemKey, it Item) bool {
		if hiddenByTool != nil && hiddenByTool(k) {
			return countToolHiddenAsShown
		}
		return it.Enabled
	})
}

// CamerasInWith は CamerasIn の一般形。項目ごとに「表示として数えるか」を enabled が決める（地図の Enabled は it.Enabled）。
// 本体が隠した項目の記録（V と A で扱いが違う）を項目の状態ごとに重ねるために使う。
func CamerasInWith(m Map, sceneUUID string, enabled func(ItemKey, Item) bool) []string {
	found := make(map[string]struct{})
	active := make(map[string]bool)
	var walk func(uuid string, kind SourceKind)
	walk = func(uuid string, kind SourceKind) {
		pathKey := string(kind) + "\x00" + uuid
		if active[pathKey] {
			return
		}
		var container Container
		var exists bool
		switch kind {
		case SceneSource:
			container, exists = m.Scenes[uuid]
		case GroupSource:
			container, exists = m.Groups[uuid]
		}
		if !exists {
			return
		}
		active[pathKey] = true
		defer delete(active, pathKey)
		for _, item := range container.Items {
			if !enabled(ItemKey{ContainerUUID: uuid, ItemID: item.ID}, item) {
				continue
			}
			switch item.SourceKind {
			case InputSource:
				if input, ok := m.Inputs[item.SourceUUID]; ok && input.CameraID != "" {
					found[input.CameraID] = struct{}{}
				}
			case SceneSource, GroupSource:
				walk(item.SourceUUID, item.SourceKind)
			}
		}
	}
	walk(sceneUUID, SceneSource)
	ids := make([]string, 0, len(found))
	for id := range found {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

// Classify は地図があるときのシーンの分類。地図にないシーンは Other。地図がないときは ClassifyWithMap を使う。
func Classify(m Map, sceneUUID, standbyUUID string) Class {
	return ClassifyWithMap(true, m, sceneUUID, standbyUUID)
}

// ClassifyWithMap は、地図がない（mapKnown が false）ときに Unknown を返す。待機シーンは、カメラが映っていても Standby。
func ClassifyWithMap(mapKnown bool, m Map, sceneUUID, standbyUUID string) Class {
	if !mapKnown {
		return Unknown
	}
	if standbyUUID != "" && sceneUUID == standbyUUID {
		return Standby
	}
	if _, exists := m.Scenes[sceneUUID]; !exists {
		return Other
	}
	if len(CamerasIn(m, sceneUUID, nil, true)) > 0 {
		return Monitored
	}
	return Other
}

// Health はシーンの健康を計算する。cameras は CamerasIn の「映る」の結果。カメラがなければ hasHealth は false。
// badCamera は悪いと判断したカメラのうち、いちばん悪いもの（同じなら cameraOrder の順で先）で、ログの kbps に使う。
// Studio Mode では hide のカメラを standby として数える。unusable（表示に戻すのに3回失敗）は DOWN として数える。
func Health(cameras []string, states map[string]CameraState, motions map[string]Motion, studioMode bool, unusable map[string]bool, cameraOrder []string) (health CameraState, badCamera string, hasHealth bool) {
	if len(cameras) == 0 {
		return "", "", false
	}
	rank := make(map[string]int, len(cameraOrder))
	for i, id := range cameraOrder {
		rank[id] = i
	}
	isBad := func(id string) bool {
		motion := motions[id]
		if studioMode && motion == MotionHide {
			motion = MotionStandby
		}
		if motion == MotionStandby {
			return states[id] != StateOK
		}
		return false
	}
	bad := make([]string, 0, len(cameras))
	for _, id := range cameras {
		if isBad(id) {
			bad = append(bad, id)
		}
	}
	if len(bad) == 0 {
		allHideAndUnusable := true
		for _, id := range cameras {
			motion := motions[id]
			if studioMode && motion == MotionHide {
				motion = MotionStandby
			}
			if motion != MotionHide || (states[id] == StateOK && !unusable[id]) {
				allHideAndUnusable = false
				break
			}
		}
		if !allHideAndUnusable {
			return StateOK, "", true
		}
		bad = append(bad, cameras...)
	}
	// いちばん悪い状態を選ぶ。同じなら設定の順で先のもの。
	selected := ""
	selectedRank := int(^uint(0) >> 1)
	selectedSeverity := 0
	for _, id := range bad {
		severity := 1
		if states[id] == StateDown || unusable[id] {
			severity = 2
		}
		if states[id] == StateOK && !unusable[id] {
			severity = 0
		}
		position, exists := rank[id]
		if !exists {
			position = len(rank) + 1
		}
		if selected == "" || severity > selectedSeverity || (severity == selectedSeverity && position < selectedRank) {
			selected, selectedSeverity, selectedRank = id, severity, position
		}
	}
	if selectedSeverity >= 2 {
		return StateDown, selected, true
	}
	return StateLow, selected, true
}
