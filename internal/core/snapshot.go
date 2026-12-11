package core

import (
	"github.com/teru358/irl-live-keeper/internal/i18n"
	"github.com/teru358/irl-live-keeper/internal/obs"
	"github.com/teru358/irl-live-keeper/internal/scenemap"
	"reflect"
	"slices"
	"strconv"
	"time"

	"github.com/teru358/irl-live-keeper/internal/ingest"
	"github.com/teru358/irl-live-keeper/internal/supervisor"
	"github.com/teru358/irl-live-keeper/internal/switcher"
)

// Snapshot は status の JSON（9章）になる読み取り専用の状態。
// キーは null のときも省かない。
type Snapshot struct {
	SceneDetails map[string]obs.Scene `json:"-"`
	Cameras      []CameraStatus       `json:"cameras"` // 設定の順
	OBS          OBSStatus            `json:"obs"`
	MediaMTX     string               `json:"mediamtx"`
	URLs         []CameraURLs         `json:"urls"` // カメラごと。設定の順
	LastError    *LastError           `json:"last_error"`
	// Notices はベル（お知らせ）。Items は並べるものだけで、空でも [] にする（Render）。
	Notices Notices `json:"notices"`
}

// CameraStatus はカメラ1台の設定と、受信状態と最後の Sample の値。
type CameraStatus struct {
	StateSince  time.Time  `json:"-"`
	FailKbps    float64    `json:"fail_kbps"`
	RecoverKbps float64    `json:"recover_kbps"`
	ID          string     `json:"id"`
	Name        string     `json:"name"`
	OnBad       string     `json:"on_bad"` // standby / hide
	State       string     `json:"state"`  // OK / LOW / DOWN
	Kbps        float64    `json:"kbps"`
	Online      bool       `json:"online"`
	Protocol    string     `json:"protocol"`
	SRT         *SRTStatus `json:"srt"` // SRT のときだけ
	// Sources はカメラのメディアソースの名前（地図から。なければ []）。
	Sources []string `json:"sources"`
	// Hidden は本体が隠している項目の数（今の接続先とシーンコレクションの記録。隠しかけと未決着を含む）。
	Hidden int `json:"hidden"`
	// UserShown は人が戻した印（印のある間は、本体は隠さない）。Unusable は隠す・戻す操作に続けて3回失敗したこと。
	UserShown bool `json:"user_shown"`
	Unusable  bool `json:"unusable"`
}

// SRTStatus は SRT 接続の表示用の統計（MediaMTX の /v3/srt/conns/list の値のまま）。
// LossRate は % （packetsReceivedLossRate。gosrt の PktRecvLossRate「受け取ったデータに対する再送されたデータの割合」）。
// 0.76 は 0.76%。RecvMbps は SRT の段階で受け取った速さで、MediaMTX が読めないデータ（暗号化の違いなど）も数える。
type SRTStatus struct {
	RTTMs    float64 `json:"rtt_ms"`
	LossRate float64 `json:"loss_rate"`
	RecvMbps float64 `json:"recv_mbps"`
}

// OBSStatus は OBS の接続と、switcher が追っている状態。
type OBSStatus struct {
	Connected  bool   `json:"connected"`
	Streaming  bool   `json:"streaming"`
	SceneUUID  string `json:"scene_uuid"`
	Scene      string `json:"scene"`       // 地図の名前（なければ UUID）
	SceneClass string `json:"scene_class"` // monitored / standby / other / unknown
	// SceneCameras は今のシーンに映るカメラの id（辞書順。空でも [] にする）。
	SceneCameras []string `json:"scene_cameras"`
	// SceneHealth は今のシーンの健康（OK / LOW / DOWN）。監視対象のシーンでなければ null。
	SceneHealth *string `json:"scene_health"`
	// StudioMode は OBS の Studio Mode がオンか。
	StudioMode  bool          `json:"studio_mode"`
	Standby     StandbyStatus `json:"standby"`
	AutoEnabled bool          `json:"auto_enabled"`
	Warnings    []i18n.Msg    `json:"warnings"` // 空でも [] にする
	// CollectionState は legacy / unset / offline / match / mismatch のどれか。
	CollectionState string `json:"collection_state"`
	// Collection は今の接続で確かめた OBS のコレクションの名前。分からなければ空文字。
	Collection string `json:"collection"`
	// CollectionSetting は今反映している対象のコレクション。空は未指定。
	CollectionSetting string `json:"collection_setting"`
}

// StandbyStatus は待機の持ち主と戻り先（シーンの名前）。戻り先がなければ ReturnScene は null。
//
// Stack は auto のスタック（下→上、今の地図での名前。0c）。auto 以外は空。ReturnScene は manual の単独の戻り先、
// auto ならスタックの最下段。
type StandbyStatus struct {
	Since       time.Time `json:"-"`
	Owner       string    `json:"owner"` // none / auto / manual
	ReturnScene *string   `json:"return_scene"`
	Stack       []string  `json:"stack"` // 空でも [] にする
}

// LastError は最後に記録したエラー。Source は switcher か mediamtx。
type LastError struct {
	At      time.Time `json:"at"`
	Source  string    `json:"source"`
	Message i18n.Msg  `json:"message"`
	// NoticeID はベルのできごとの番号（同じ文のエラーが続いたときは、まとめた行の新しい番号）。
	// ベルで既読になっても last_error は消さない。
	NoticeID uint64 `json:"notice_id"`
}

// last_error の出どころ。
const (
	SourceSwitcher = "switcher"
	SourceMediaMTX = "mediamtx"
)

// CameraURLs はカメラ1台の status に出す固定の URL。止めたプロトコルの送信用は空文字。
type CameraURLs struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	PublishSRT  string `json:"publish_srt"`
	PublishRTMP string `json:"publish_rtmp"`
	OBSRead     string `json:"obs_read"`
}

// publish は今の状態から Snapshot を作って公開する。New と、中核ループが入力を1つ処理するたびに呼ぶ。
func (c *Core) publish() {
	ms := c.m.Snapshot()
	c.logStateChanges(ms)
	c.onHiddenChanged(ms)
	s := Snapshot{
		Cameras: make([]CameraStatus, len(c.cams)),
		OBS: OBSStatus{
			Connected:    ms.Connected,
			Streaming:    ms.Streaming,
			SceneUUID:    ms.Scene,
			Scene:        c.sceneLabel(ms.Scene, ms.SceneName),
			SceneClass:   ms.Class.String(),
			SceneCameras: append([]string{}, ms.VisibleCameras...),
			StudioMode:   ms.Connected && ms.StudioMode,
			Standby:      StandbyStatus{Owner: ms.Standby.Owner.String(), Stack: []string{}},
			AutoEnabled:  ms.AutoEnabled,
			Warnings:     []i18n.Msg{},
		},
		URLs: make([]CameraURLs, len(c.cams)),
	}
	// 種類と逃がし先の親は、一致の間だけ結び付きで引く（一致でないときは空の表。別の対象の結び付きを使わない）
	view := c.collectionView()
	bind := emptyBindings()
	if view.State == collMatch {
		bind = c.ids.tbl
	}
	s.SceneDetails = sceneDetails(c.mapCopy, c.standbyName, c.fallbackRows, ms.HiddenEntries, bind)
	for i, cam := range c.cams {
		cs := CameraStatus{
			FailKbps: cam.cfg.Thresholds.FailKbps, RecoverKbps: cam.cfg.Thresholds.RecoverKbps,
			ID: cam.cfg.ID, Name: cam.cfg.Name, OnBad: string(cam.cfg.OnBad),
			State: cam.judge.State().String(), Kbps: cam.judge.AvgKbps(), Online: cam.sample.Online, Protocol: cam.sample.Protocol,
			Sources: append([]string{}, c.sourceNames[cam.cfg.ID]...),
		}
		for _, h := range ms.HiddenEntries {
			if h.CameraID == cam.cfg.ID {
				cs.Hidden++
			}
		}
		for _, ci := range ms.Cameras {
			if ci.ID == cam.cfg.ID {
				cs.UserShown, cs.Unusable = ci.UserShown, ci.Unusable
			}
		}
		if st := cam.sample.SRT; st != nil {
			cs.SRT = &SRTStatus{RTTMs: st.RTTMs, LossRate: st.LossRate, RecvMbps: st.RecvMbps}
		}
		s.Cameras[i] = cs
		s.URLs[i] = cam.cfg.URLs
		s.URLs[i].ID, s.URLs[i].Name = cam.cfg.ID, cam.cfg.Name
	}
	if ms.HasHealth {
		h := string(c.sceneHealth(ms))
		s.OBS.SceneHealth = &h
	}
	if r := ms.Standby.ReturnScene; r != "" {
		name := c.sceneLabel(r, ms.Standby.ReturnSceneName)
		s.OBS.Standby.ReturnScene = &name
	}
	for i, u := range ms.Standby.Stack {
		name := ""
		if i < len(ms.Standby.StackNames) {
			name = ms.Standby.StackNames[i]
		}
		s.OBS.Standby.Stack = append(s.OBS.Standby.Stack, c.sceneLabel(u, name))
	}
	for _, w := range ms.FallbackWarnings {
		switch {
		case w.Index < 0:
		case w.Field == "scene":
			s.OBS.Warnings = append(s.OBS.Warnings, i18n.New("fallback.scene", "row", strconv.Itoa(w.Index+1), "name", w.Name))
		default:
			s.OBS.Warnings = append(s.OBS.Warnings, i18n.New("fallback.target", "row", strconv.Itoa(w.Index+1), "name", w.Name))
		}
	}
	if c.standbyName == "" {
		// 待機シーンを選んでいない（空）。名前を選んだのに OBS にない場合は、OBS の側の「シーン …が OBS にありません」で出す
		s.OBS.Warnings = append(s.OBS.Warnings, i18n.New("obs.standby_unset"))
	}
	if c.warningMessages != nil {
		s.OBS.Warnings = append(s.OBS.Warnings, c.warningMessages()...)
	}
	if c.media != nil {
		s.OBS.Warnings = append(s.OBS.Warnings, c.media.w.WarningMessages()...)
	}
	s.OBS.Warnings = append(s.OBS.Warnings, c.slowReaderWarnings()...)
	if w := c.warnStudioMode(ms); w.Code != "" {
		s.OBS.Warnings = append(s.OBS.Warnings, w)
	}
	if n := len(ms.RetainedEntries); ms.Connected && n > 0 {
		s.OBS.Warnings = append(s.OBS.Warnings, i18n.New("hidden.retained", "count", strconv.Itoa(n)))
	}
	if c.loadMessage.Code != "" {
		s.OBS.Warnings = append(s.OBS.Warnings, c.loadMessage)
	}
	if c.store != nil && c.store.failing.Load() {
		s.OBS.Warnings = append(s.OBS.Warnings, i18n.New("hidden.write"))
	}
	// お知らせの記録。読めなかった警告と、書けない間の警告は、ベルには加えず status とログにだけ出す（NT-D10）
	if c.noticeLoad.Code != "" {
		s.OBS.Warnings = append(s.OBS.Warnings, c.noticeLoad)
	}
	if c.noticesStore != nil && c.noticesStore.failing.Load() {
		s.OBS.Warnings = append(s.OBS.Warnings, i18n.New("notices.write"))
	}
	// シーンの名前の注意は、一致の間（と、直前が一致の切断中）は、obs 由来の欠落を外して、結び付きの評価結果を使う（SI-16）
	s.OBS.Warnings = c.applySceneNotes(s.OBS.Warnings, view, fallbackNames(ms))
	// コレクションの状態と注意（SI-5）。シーン名とソースの注意は、門が閉じている間は外す
	s.OBS.CollectionState, s.OBS.Collection, s.OBS.CollectionSetting = view.State, view.Name, view.Setting
	s.OBS.Warnings = c.applyCollectionWarnings(s.OBS.Warnings, view)
	if c.mediamtx != nil {
		st := c.mediamtx()
		s.MediaMTX = st.State
		c.noteMediaMTXError(st.ErrorSeq, st.LastError, st.LastMessage)
		if c.lastErr != nil && c.lastErr.Source == SourceMediaMTX && st.LastMessage.Code != "" {
			c.lastErr.Message = st.LastMessage
		}
	}
	c.noteSwitcherError(ms.LastError)
	// お知らせ。エラーの検出（上）のあとに条件を照合し、並べるものだけを公開する
	c.reconcileNotices(fallbackNames(ms), view)
	// 書込失敗の注意は status にも、ベルと同じ条件・同じ文で出す（最初の評価のあと、接続や一致に依らず。SI-17 RW-N06）
	if c.notices.writeFailedVisible() {
		s.OBS.Warnings = append(s.OBS.Warnings, condMessage(condSceneWriteFailed, nil))
	}
	s.Notices = c.notices.project()
	c.noticesPublished()
	c.sceneIDsPublished()
	if c.lastErr != nil {
		e := *c.lastErr
		s.LastError = &e
	}
	s.recordSince(c.snap.Load(), c.now())
	c.snap.Store(&s)
	// 公開の順は Machine への適用、外の遷移、Snapshot、制御情報、通知（通知を先に読んで未確定の値を使う窓を作らない）
	c.publishControl()
	c.notifySnapshot()
}

// last_error は switcher と MediaMTX の2か所から来る。どちらも消えずに上書きされるだけなので、
// 前回から変わった方を新しい記録とみなし、時刻の新しい方を出す。switcher の記録は自分の時刻を持ち、
// MediaMTX の記録は変わったことに気づいた時刻を付ける。時刻が同じなら、後から気づいた方を出す。

func (c *Core) noteSwitcherError(e *switcher.ErrorInfo) {
	if e == nil {
		return
	}
	v := *e
	if p := c.prevSwErr; p != nil && p.At.Equal(v.At) && reflect.DeepEqual(p.Localized, v.Localized) {
		return
	}
	c.prevSwErr = &v
	c.offerError(LastError{At: v.At, Source: SourceSwitcher, Message: c.withCameraName(v.Localized)})
}

// withCameraName writes the camera of a message the way every screen names it (the name, then the id in brackets; spec v0.43).
// The switcher only knows the id, so the name is added here. A message with no camera is left as it is.
func (c *Core) withCameraName(m i18n.Msg) i18n.Msg {
	id, ok := m.Values["camera"].(string)
	if !ok {
		return m
	}
	name := ""
	for _, cam := range c.cams {
		if cam.cfg.ID == id {
			name = cam.cfg.Name
		}
	}
	values := make(map[string]any, len(m.Values))
	for k, v := range m.Values {
		values[k] = v
	}
	values["camera"] = i18n.CameraMsg(id, name)
	return i18n.Msg{Code: m.Code, Values: values}
}

// noteMediaMTXError は supervisor の LastError を見る。空になっても前の記録は消さない。
// 新しい発生かどうかは文字列ではなく ErrorSeq の変化で決める（同じ文が続いても、お知らせの時刻と番号を進めるため）。
func (c *Core) noteMediaMTXError(seq uint64, msg string, message i18n.Msg) {
	if seq == c.prevMtxSeq {
		return
	}
	c.prevMtxSeq = seq
	if msg != "" {
		c.offerError(LastError{At: c.now(), Source: SourceMediaMTX, Message: message})
	}
}

func (c *Core) offerError(e LastError) {
	// 新規の発生はまず履歴に残す。時刻が古く last_error に選ばれない発生も残す
	id, replaced := c.recordErrorEvent(e)
	// まとめて置き換えた行を、上書きされない last_error が指していたら、新しい番号にする
	if replaced != 0 && c.lastErr != nil && c.lastErr.NoticeID == replaced {
		c.lastErr.NoticeID = id
	}
	e.NoticeID = id
	if c.lastErr == nil || !e.At.Before(c.lastErr.At) {
		c.lastErr = &e
	}
}

// fallbackNames は Machine の逃がし先の警告にある名前（地図で引けなかった名前）。
func fallbackNames(ms switcher.Snapshot) []string {
	names := make([]string, 0, len(ms.FallbackWarnings))
	for _, w := range ms.FallbackWarnings {
		names = append(names, w.Name)
	}
	return names
}

// logStateChanges は前回の状態と比べ、変わったものを1行ずつログに書く。最初の Snapshot では書かない。
// 人の切替は switcher の SceneEpoch（人の切替とみなした回数）が増えたことで知る。
func (c *Core) logStateChanges(ms switcher.Snapshot) {
	prev := c.prevSw
	c.prevSw = &ms
	if prev == nil {
		return
	}
	if ms.Streaming != prev.Streaming {
		c.log.Info("stream state", "streaming", ms.Streaming)
	}
	if ms.SceneEpoch != prev.SceneEpoch {
		msg := "scene changed by user" // OBS や IRL Link での人の切替
		if ms.AdminSceneEpoch != prev.AdminSceneEpoch {
			msg = "scene changed from admin page" // 管理ページの意図（S2-58）による人の切替
		}
		c.log.Info(msg, "from", c.sceneLabel(prev.Scene, prev.SceneName), "to", c.sceneLabel(ms.Scene, ms.SceneName))
	}
	if ms.Standby.Owner != prev.Standby.Owner || ms.Standby.ReturnScene != prev.Standby.ReturnScene ||
		ms.Standby.ReturnSceneName != prev.Standby.ReturnSceneName || !slices.Equal(ms.Standby.Stack, prev.Standby.Stack) {
		c.log.Info("standby changed", "owner", ms.Standby.Owner.String(), "return_scene", c.sceneLabel(ms.Standby.ReturnScene, ms.Standby.ReturnSceneName))
	}
}

// slowReaderWarnings は、読み手（OBS）が追いつかないカメラの警告をカメラごとに1行返す。
// 切り替わりはログに出す。警告だけで、健康や切替には関わらない。
func (c *Core) slowReaderWarnings() []i18n.Msg {
	if c.slowRead == nil {
		return nil
	}
	slow := map[string]supervisor.SlowReader{}
	for _, r := range c.slowRead() {
		slow[r.Path] = r
	}
	now := c.now()
	var out []i18n.Msg
	for _, cam := range c.cams {
		r, ok := slow[cam.cfg.Path]
		if cam.cfg.Path == "" {
			ok = false
		}
		// 止まった（DOWN の）カメラには出さない。DOWN のあいだに残った記録でも、つなぎ直したあとに出さない
		// （T-15 の2日目: カメラが止まっても約60秒残った）。つなぎ直したあとの新しい記録では、また出す。
		// 理由が down（途切れた）の DOWN だけ。低い状態が続いた DOWN では、カメラはまだ送っている。
		down := cam.judge.DownReason() == ingest.DownReasonDown
		if down {
			cam.downAt = now
			ok = false
		} else if ok && !r.Last.After(cam.downAt) {
			ok = false
		}
		if ok {
			out = append(out, i18n.New("obs.slow_reader", "name", cam.cfg.Name))
		}
		if ok != cam.slow {
			cam.slow = ok
			if ok {
				c.log.Info("obs reader too slow", "camera", cam.cfg.ID, "count", r.Count)
			} else {
				reason := "caught_up"
				if down {
					reason = "camera_down"
				}
				c.log.Info("obs reader caught up", "camera", cam.cfg.ID, "count", 0, "reason", reason)
			}
		}
	}
	return out
}

// Render は共有の Snapshot を変えず、表示文だけを要求の言語にする。
func (s Snapshot) Render(lang i18n.Lang) any {
	type obsStatus struct {
		OBSStatus
		Warnings []string `json:"warnings"`
	}
	type lastError struct {
		*LastError
		Message string `json:"message"`
	}
	// notices は各文を要求の言語にした写し。元の Snapshot と Msg の値は変えない。items は空でも []。
	type renderedNotice struct {
		Notice
		Message string `json:"message"`
	}
	type renderedNotices struct {
		Notices
		Items []renderedNotice `json:"items"`
	}
	rn := renderedNotices{Notices: s.Notices, Items: make([]renderedNotice, 0, len(s.Notices.Items))}
	for _, it := range s.Notices.Items {
		rn.Items = append(rn.Items, renderedNotice{Notice: it, Message: i18n.Render(lang, it.Message)})
	}
	var last *lastError
	if s.LastError != nil {
		last = &lastError{s.LastError, i18n.Render(lang, s.LastError.Message)}
	}
	return struct {
		Snapshot
		OBS       obsStatus       `json:"obs"`
		LastError *lastError      `json:"last_error"`
		Notices   renderedNotices `json:"notices"`
	}{s, obsStatus{s.OBS, i18n.Strings(lang, s.OBS.Warnings)}, last, rn}
}

// sceneDetails は公開用の種類と逃がし先の親を地図から作る。本体が隠した項目（hidden）は映ると数える（switcher の「映る」と同じ。S2-107）。
// 設定の名前は、Machine と同じ規則（引けない名前、結び付き、完全一致の名前。trim しない）で UUID に引く（SI-16。表 BW-S01・S02）。
// 表示の Name と FallbackOf の親の名前は、今の地図の名前。
func sceneDetails(m *scenemap.Map, standby string, rows []switcher.FallbackRow, hidden []switcher.HiddenEntry, b switcher.SceneBindings) map[string]obs.Scene {
	out := make(map[string]obs.Scene)
	if m == nil {
		return out
	}
	for uuid, sc := range m.Scenes {
		cameras := scenemap.CamerasInWith(*m, uuid, shownWithTool(*m, hidden))
		ids := make([]string, 0, len(cameras))
		for _, id := range cameras {
			ids = append(ids, id)
		}
		slices.Sort(ids)
		out[uuid] = obs.Scene{UUID: uuid, Name: sc.Name, Kind: "none", Cameras: ids, FallbackOf: []string{}}
	}
	standbyUUID := resolveName(m, standby, b)
	// 逃がし先になるシーン（待機と、全部の行の fallback）。明示行は scene ごとに先の行が優先で、fallback が空の行は明示行にしない
	targets := map[string]bool{}
	if standbyUUID != "" {
		targets[standbyUUID] = true
	}
	explicit := map[string]string{} // 親の UUID → 宛先の UUID（引けなければ空）
	seen := map[string]bool{}
	for _, row := range rows {
		to := resolveName(m, row.Fallback, b)
		if to != "" {
			targets[to] = true
		}
		if seen[row.Scene] {
			continue
		}
		seen[row.Scene] = true
		if from := resolveName(m, row.Scene, b); from != "" && row.Fallback != "" {
			explicit[from] = to
		}
	}
	for uuid, sc := range out {
		if len(sc.Cameras) > 0 {
			sc.Kind = "camera"
		} else if targets[uuid] {
			sc.Kind = "standby"
		}
		for parentUUID, parent := range out {
			// 明示行があって宛先を引けなければ、共通の待機へ暗黙で逃がさない。明示行のない親だけが共通の待機へ逃げる
			if to, ok := explicit[parentUUID]; ok {
				if to != "" && to == uuid {
					sc.FallbackOf = append(sc.FallbackOf, parent.Name)
				}
			} else if standbyUUID != "" && uuid == standbyUUID && parentUUID != standbyUUID && len(parent.Cameras) > 0 {
				sc.FallbackOf = append(sc.FallbackOf, parent.Name)
			}
		}
		slices.Sort(sc.FallbackOf)
		out[uuid] = sc
	}
	return out
}

// shownWithTool は項目を「映る」と数える関数。本体が隠した項目の記録が今の項目と合うとき（入力の UUID と、その入力のカメラが記録と同じ。
// switcher の validEntry と同じ）は、地図で非表示でも映ると数える。それ以外（人が隠した項目など）は地図の Enabled。
func shownWithTool(m scenemap.Map, hidden []switcher.HiddenEntry) func(scenemap.ItemKey, scenemap.Item) bool {
	byKey := make(map[scenemap.ItemKey]switcher.HiddenEntry, len(hidden))
	for _, e := range hidden {
		byKey[e.Key()] = e
	}
	return func(k scenemap.ItemKey, it scenemap.Item) bool {
		if e, ok := byKey[k]; ok && it.SourceKind == scenemap.InputSource && it.SourceUUID == e.SourceUUID {
			if in, ok := m.Inputs[it.SourceUUID]; ok && in.CameraID == e.CameraID {
				return true
			}
		}
		return it.Enabled
	}
}

// recordSince は中核ループで公開する状態の開始時刻だけを記録する。
func (s *Snapshot) recordSince(prev *Snapshot, now time.Time) {
	for i := range s.Cameras {
		cam := &s.Cameras[i]
		cam.StateSince = now
		if prev != nil {
			for _, old := range prev.Cameras {
				if old.ID == cam.ID && old.State == cam.State {
					cam.StateSince = old.StateSince
					break
				}
			}
		}
	}
	s.OBS.Standby.Since = time.Time{}
	if s.OBS.Standby.Owner != "none" {
		s.OBS.Standby.Since = now
		if prev != nil && prev.OBS.Standby.Owner != "none" {
			s.OBS.Standby.Since = prev.OBS.Standby.Since
		}
	}
}

// sceneHealth はシーンの状態。switcher の結果（LOW を OK として数えた計算）が OK で、映る（隠れていない）カメラに
// Judge の状態が LOW のものがあれば LOW にする（spec v0.71）。DOWN の扱いと隠れたカメラは switcher の計算のまま。
func (c *Core) sceneHealth(ms switcher.Snapshot) scenemap.CameraState {
	if ms.Health != scenemap.StateOK {
		return ms.Health
	}
	for _, cam := range c.cams {
		if cam.judge.State() != ingest.LinkLow || !slices.Contains(ms.VisibleCameras, cam.cfg.ID) {
			continue
		}
		hidden := false
		for _, h := range ms.HiddenEntries {
			if h.CameraID == cam.cfg.ID {
				hidden = true
				break
			}
		}
		if !hidden {
			return scenemap.StateLow
		}
	}
	return ms.Health
}
