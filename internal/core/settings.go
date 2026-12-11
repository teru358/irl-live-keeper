package core

import (
	"context"
	"slices"
	"time"

	"github.com/teru358/irl-live-keeper/internal/ingest"
	"github.com/teru358/irl-live-keeper/internal/sceneids"
	"github.com/teru358/irl-live-keeper/internal/scenemap"
	"github.com/teru358/irl-live-keeper/internal/settings"
	"github.com/teru358/irl-live-keeper/internal/switcher"
)

// SettingsChange は検証済みのすぐ反映の要求。nil の区分は変更しない。
// カメラの追加・削除・ID変更は世代の再起動で扱う。
// URLs は app が host を再選択して作り直したカメラごとの URL。
type SettingsChange struct {
	Scenes  *SceneSettings
	Cameras []CameraSettings // nil は変更なし。name/on_bad と実効閾値をまとめて渡す。
	URLs    []CameraURLs
	// SceneCollection は対象の OBS のシーンコレクション。nil は変更なし、空への変更は空文字を指すポインタ。
	// trim も大小の変換もしない。
	SceneCollection *string
	// SaveSeq はこの保存が app で付けた通常の保存の番号（App.saveSeq。0 は付けない試験用）。core は処理した最新の番号を
	// 覚え、改名の依頼に添える（SI-17。app は依頼の番号が今と違えば書かない）。
	SaveSeq uint64
}

// SceneSettings は名前で指定するシーンの設定。
type SceneSettings struct {
	Standby        string
	SceneFallbacks []switcher.FallbackRow
	AutoEnabled    bool
	// StartScene は配信開始時の切替が有効なときの開始時のシーン。無効なら nil（実行の有効・無効に使う）。
	StartScene *string
	// StartSceneName は開始時のシーンの名前。無効でも名前を保つ（改名の追従の対象）。StartScene が非 nil のときは、
	// その値を使う（app は同じ名前を渡す）。
	StartSceneName string
	StudioModeHide string
}

// CameraSettings は秘密情報を持たないカメラの設定。閾値は上書きを合成済み。
type CameraSettings struct {
	ID         string
	Name       string
	OnBad      scenemap.Motion
	Thresholds ingest.Thresholds
}

// Settings は履歴の meta と settings_applied に使う現在の設定。
type Settings struct {
	Scenes  SceneSettings
	Cameras []CameraSettings
	// SceneCollection は今反映している対象のシーンコレクション（空は未指定）。
	SceneCollection string
}

// settingsInput は core へ渡す設定の列の1件（spec 第5.5節。表 §1・§3）。Change と Rename のどちらか一方だけが非 nil。
// Reply は通常の保存だけが持つ（容量1）。
type settingsInput struct {
	Change *SettingsChange
	Rename *RenameResult // SI-17 で消費する。SI-16 では受信枠の契約だけを固定する
	Reply  chan error
}

// RenameOutcome は改名の書き込みの結果の種類（SI-17）。
type RenameOutcome uint8

const (
	RenameWritten RenameOutcome = iota + 1
	RenameFailed
	RenameLater
	RenamePreconditionsChanged
)

// RenameResult は app が頼まれた core の列へ返す改名の結果（SI-17 が使う）。ID は控えの番号。
// Names は Written のときの、書いたあとのシーンの名前の全量（無効の開始時のシーンも含む）。
type RenameResult struct {
	ID      int
	Outcome RenameOutcome
	Names   settings.SceneNames
}

// EnqueueSettings は通常の保存を列の末尾へ入れる。受け手・I/O・応答を待たない（短い mutex の競合はある）。
// 受理（nil）なら返信のチャネルを返す。受理のあとで呼び出し側が諦めても、要求は取り消さない。
// 止め始めたあとと Run が終わったあとは ErrStopped。
func (c *Core) EnqueueSettings(change SettingsChange) (<-chan error, error) {
	in := settingsInput{Change: addrOf(cloneChange(change)), Reply: make(chan error, 1)}
	if err := c.pushInput(in); err != nil {
		return nil, err
	}
	return in.Reply, nil
}

// EnqueueRenameResult は改名の結果を列の末尾へ入れる（SI-17）。応答は待たない。止め始めたあとは ErrStopped。
func (c *Core) EnqueueRenameResult(r RenameResult) error {
	r.Names.Fallbacks = slices.Clone(r.Names.Fallbacks)
	return c.pushInput(settingsInput{Rename: &r})
}

func addrOf[T any](v T) *T { return &v }

// pushInput は末尾へ追加し、起床を（まとめて）知らせる。順序の確定点は末尾への追加。
func (c *Core) pushInput(in settingsInput) error {
	c.settingsMu.Lock()
	defer c.settingsMu.Unlock()
	if c.settingsClosed {
		return ErrStopped
	}
	c.settingsQ = append(c.settingsQ, in)
	select {
	case c.settingsWake <- struct{}{}:
	default:
	}
	return nil
}

// popInput は先頭の1件を外す（なければ ok=false）。残りがあれば起床を戻す。
func (c *Core) popInput() (settingsInput, bool) {
	c.settingsMu.Lock()
	defer c.settingsMu.Unlock()
	if len(c.settingsQ) == 0 {
		return settingsInput{}, false
	}
	in := c.settingsQ[0]
	c.settingsQ[0] = settingsInput{}
	c.settingsQ = c.settingsQ[1:]
	if len(c.settingsQ) > 0 {
		select {
		case c.settingsWake <- struct{}{}:
		default:
		}
	} else {
		c.settingsQ = nil
	}
	return in, true
}

// closeInputs は受理を閉じ、未処理の通常入力には ErrStopped を返し、改名の結果は捨てる（表 BW-Q07）。
// 閉じる操作と投入は同じ mutex で直列にするので、閉じたあとに入る要求はない。何度呼んでもよい。
func (c *Core) closeInputs() {
	c.settingsMu.Lock()
	c.settingsClosed = true
	rest := c.settingsQ
	c.settingsQ = nil
	c.settingsMu.Unlock()
	for _, in := range rest {
		if in.Reply != nil {
			in.Reply <- ErrStopped // 容量1で、返信は1回だけ
		}
	}
}

// ApplySettings は設定の列へ入れ、差し替えと Snapshot の公開を待つ（実行役の完了は待たない）。
// 停止していれば入れない。ctx が終わっていても、入力は必ず列へ入れる（投入は待たない。入力を失うと、app が付けた
// 通常の保存の番号が core に届かず、改名の依頼が回復しない: SI-17）。ctx の期限は、投入のあとの応答待ちにだけ使う。
// 受理のあとに ctx が終わっても、要求は取り消さない（停止で未処理を放す場合を除き、core があとで反映する）。
func (c *Core) ApplySettings(ctx context.Context, change SettingsChange) error {
	select {
	case <-c.stopped:
		return ErrStopped
	default:
	}
	reply, err := c.EnqueueSettings(change)
	if err != nil {
		return err
	}
	select {
	case err := <-reply:
		return err
	case <-ctx.Done():
		return ctx.Err()
	case <-c.stopped:
		// 停止と返信が同時なら、返信を優先する
		select {
		case err := <-reply:
			return err
		default:
			return ErrStopped
		}
	}
}

func cloneScenes(s SceneSettings) SceneSettings {
	s.SceneFallbacks = slices.Clone(s.SceneFallbacks)
	if s.StartScene != nil {
		v := *s.StartScene
		s.StartScene = &v
		s.StartSceneName = v // 有効なら、名前は StartScene の値
	}
	return s
}
func cloneChange(v SettingsChange) SettingsChange {
	if v.Scenes != nil {
		s := cloneScenes(*v.Scenes)
		v.Scenes = &s
	}
	v.Cameras = slices.Clone(v.Cameras)
	v.URLs = slices.Clone(v.URLs)
	if v.SceneCollection != nil {
		s := *v.SceneCollection
		v.SceneCollection = &s
	}
	return v
}

// Settings はどの goroutine からでも読める、独立した写しを返す。
func (c *Core) Settings() Settings {
	s := *c.settings.Load()
	s.Scenes = cloneScenes(s.Scenes)
	s.Cameras = slices.Clone(s.Cameras)
	return s
}
func (c *Core) currentSettings(auto bool, start *string) *Settings {
	s := &Settings{Scenes: cloneScenes(SceneSettings{Standby: c.standbyName, SceneFallbacks: c.fallbackRows, AutoEnabled: auto, StartScene: start, StartSceneName: c.startName, StudioModeHide: c.studioHide}), SceneCollection: c.collectionSetting}
	for _, cam := range c.cams {
		s.Cameras = append(s.Cameras, CameraSettings{cam.cfg.ID, cam.cfg.Name, cam.cfg.OnBad, cam.cfg.Thresholds})
	}
	return s
}
func (c *Core) applySettings(v SettingsChange) {
	c.rn.inputSeq = max(c.rn.inputSeq, v.SaveSeq)
	// 外の道の遷移の比べ元は、対象を更新する前の表示状態（更新後だけを見ると、開門を見逃す）
	prevState := c.outerState
	previous := c.Settings()
	scenes := previous.Scenes
	if v.Scenes != nil {
		scenes = *v.Scenes
	}
	for _, cfg := range v.Cameras {
		if cam := c.camByID(cfg.ID); cam != nil {
			cam.cfg.Name, cam.cfg.OnBad = cfg.Name, cfg.OnBad
			if cam.cfg.Thresholds != cfg.Thresholds {
				cam.cfg.Thresholds = cfg.Thresholds
				cam.judge.SetThresholds(cfg.Thresholds)
			}
		}
	}
	for _, u := range v.URLs {
		if cam := c.camByID(u.ID); cam != nil {
			cam.cfg.URLs = u
		}
	}
	c.standbyName, c.fallbackRows, c.studioHide = scenes.Standby, slices.Clone(scenes.SceneFallbacks), scenes.StudioModeHide
	c.autoEnabled, c.startScene = scenes.AutoEnabled, scenes.StartScene
	c.startName = scenes.StartSceneName
	if scenes.StartScene != nil {
		c.startName = *scenes.StartScene
	}
	if v.SceneCollection != nil {
		if *v.SceneCollection != c.collectionSetting && !c.stop.started {
			// 対象を変えた。記録と控えと結果を全部捨てる（新しい状態が一致なら、空の記録から引き直す）
			c.discardRecords(*v.SceneCollection)
		}
		c.collectionSetting = *v.SceneCollection
	}
	c.finishScenes(prevState, scenes, v.Scenes != nil || v.Cameras != nil)
	if c.m.Snapshot().Streaming {
		c.publishEvent(SettingsAppliedEvent{At: c.now(), Settings: c.Settings()})
	}
}

// finishScenes は設定の入力（通常の保存と、書けた改名の名前の取り込み）の後半。名前が替わったあとの記録を整え、
// 控えを確かめ、引き直して、ScenesConfigured に門と結び付きを一緒に渡す。sendScenes はシーン・カメラの入力があったこと。
func (c *Core) finishScenes(prevState string, scenes SceneSettings, sendScenes bool) {
	// 設定の入力のたびに、状態に依らず、地図なしの手順0・1（設定にない行・値違いの記録の破棄）を行う（spec 第5.3節）
	if !c.stop.started {
		c.setEntries(sceneids.Tidy(c.sceneNames(), c.ids.file.Entries))
		// 名前が控えの before と違えば（人が別の名前を保存した）、控えを全段階で捨てる（表 RW-D04）
		c.dropStaleWriting()
	}
	// 判定結果は1回だけ作り、ScenesConfigured に門と結び付きを一緒に渡す（表 §2。新しい設定と新しい門と表を同時に、1入力で1回）。
	// 送るのは、シーン・カメラの入力があるか、none でない門が控えと違うか、結び付きが変わったときだけ（none は変更に数えない）。
	view := c.collectionView()
	gateChanges := view.Gate != switcher.GateNone && view.Gate != c.gateSent
	tbl := c.bindingsNow(true)
	tblChanges := !sameTable(tbl, c.ids.tbl)
	c.ids.tbl = tbl
	if sendScenes || gateChanges || tblChanges {
		cfgs := make([]switcher.CameraConfig, 0, len(c.cams))
		c.anyHide = false
		for _, cam := range c.cams {
			cfgs = append(cfgs, switcher.CameraConfig{ID: cam.cfg.ID, OnBad: cam.cfg.OnBad})
			c.anyHide = c.anyHide || cam.cfg.OnBad == scenemap.MotionHide
		}
		send := cloneBindings(tbl)
		c.handle(switcher.ScenesConfigured{At: c.now(), Standby: scenes.Standby, SceneFallbacks: slices.Clone(scenes.SceneFallbacks), Cameras: cfgs, AutoEnabled: scenes.AutoEnabled, StartScene: scenes.StartScene, StudioModeHide: scenes.StudioModeHide, CollectionGate: view.Gate, SceneBindings: &send})
	}
	c.outerTransition(prevState, false)
	c.settings.Store(c.currentSettings(scenes.AutoEnabled, scenes.StartScene))
}

// SettingsAppliedEvent は秘密情報も URL も持たない。
type SettingsAppliedEvent struct {
	At       time.Time
	Settings Settings
}

func (SettingsAppliedEvent) Kind() string      { return "settings_applied" }
func (e SettingsAppliedEvent) Time() time.Time { return e.At }

// onSettingsInput は列の先頭の1件を取り出して処理する（中核ループだけが呼ぶ）。処理と公開は mutex の外。
// 止め始めたあとの通常の保存は ErrStopped（状態も番号も変えない）、改名の結果は捨てる。
// 1件ずつ処理するので、ほかの入力を飢えさせない（残りは起床が戻っている）。
func (c *Core) onSettingsInput() {
	in, ok := c.popInput()
	if !ok {
		return // 空の古い起床
	}
	switch {
	case in.Change != nil:
		if c.stop.started {
			in.Reply <- ErrStopped
			return
		}
		c.applySettings(*in.Change)
		c.publish()
		in.Reply <- nil
	case in.Rename != nil:
		if c.stop.started {
			return
		}
		// 順序の検査用に observe へ渡す（試験）。控えとの突き合わせと名前の取り込みは onRenameResult（SI-17）
		if c.observe != nil {
			c.observe(*in.Rename)
		}
		c.onRenameResult(*in.Rename)
		c.publish()
	}
}
