package core

import (
	"context"
	"errors"
	"github.com/teru358/irl-live-keeper/internal/obs"
	"github.com/teru358/irl-live-keeper/internal/switcher"
	"sync/atomic"
	"time"
)

var ErrSceneMissing = errors.New("シーンが見つからない")

type Scene = obs.Scene

type sceneAccess interface {
	Scenes() ([]obs.Scene, error)
	SelectScene(string) error
}

type inputAccess interface {
	Inputs() ([]obs.Input, error)
}

// Inputs returns the current OBS input list for the media-source selector.
func (c *Core) Inputs() ([]obs.Input, error) {
	if a, ok := c.obs.(inputAccess); ok {
		return a.Inputs()
	}
	return nil, obs.ErrAuxUnavailable
}

func (c *Core) Scenes() ([]obs.Scene, error) {
	if a, ok := c.obs.(sceneAccess); ok {
		list, err := a.Scenes()
		details := c.Snapshot().SceneDetails
		for i, sc := range list {
			if d, ok := details[sc.UUID]; ok {
				list[i] = d
				list[i].Name = sc.Name
			} else {
				list[i].Kind = "none"
				list[i].Cameras = []string{}
				list[i].FallbackOf = []string{}
			}
		}
		return list, err
	}
	return nil, obs.ErrAuxUnavailable
}

var sceneIntentID atomic.Uint64
var errSceneAlreadyCurrent = errors.New("今のシーン")

// SelectScene は管理ページのシーン選択。一覧の読み取りは呼び出し側で行い（門の例外）、そのあとの
// 最終判定（停止・接続・表示状態）と意図の登録と補助接続への引き渡しは中核ループの1つの入力で行う。
// ループは OBS の応答を待たず、許した要求は専用の goroutine が補助接続へ送る。呼び出し側はその結果を待つ。
func (c *Core) SelectScene(ctx context.Context, uuid string) error {
	a, ok := c.obs.(sceneAccess)
	if !ok || !c.Snapshot().OBS.Connected {
		return obs.ErrAuxUnavailable
	}
	list, err := a.Scenes()
	if err != nil {
		return err
	}
	found := false
	for _, s := range list {
		if s.UUID == uuid {
			found = true
		}
	}
	if !found {
		return ErrSceneMissing
	}

	intent := switcher.HumanSceneSelected{ID: sceneIntentID.Add(1), SceneUUID: uuid}
	req := cmdReq{intent: &intent, sel: a, reply: make(chan error, 1)}
	select {
	case c.cmds <- req:
	case <-c.stopped:
		return ErrStopped
	case <-ctx.Done():
		return ctx.Err()
	}
	select {
	case err := <-req.reply:
		return err
	case <-c.stopped:
		return ErrStopped
	case <-ctx.Done():
		return ctx.Err()
	}
}

// selectScene は中核ループが人のシーン選択の要求を受けたときの処理。
// Cancel は接続・表示状態の検査を通さず Machine へ渡す（送信はしない）。通常の要求は、停止・接続・表示状態を
// 見直し、断るなら意図を登録せずに結果を返す。許すなら意図を登録し、同じシーンなら送らず、
// それ以外は直ちに専用の goroutine へ渡す（登録と引き渡しの間に別の入力を挟まない）。
func (c *Core) selectScene(req cmdReq) {
	intent := *req.intent
	if intent.Cancel {
		intent.At = c.now()
		c.handle(intent)
		req.reply <- nil
		return
	}
	if err := c.outerSelectGate(); err != nil {
		req.reply <- err
		return
	}
	intent.At = c.now()
	intent.Deadline = intent.At.Add(7 * time.Second) // 補助接続の2秒 + 余裕5秒
	same := c.m.Snapshot().Scene == intent.SceneUUID
	if err := c.handle(intent); err != nil {
		req.reply <- err
		return
	}
	if same {
		req.reply <- nil // 同じシーン。意図の処理は済ませ、OBS へは送らない
		return
	}
	go c.sendSelect(req.sel, intent, req.reply)
}

// outerSelectGate は、シーン選択を受けてよいかの最終判定（中核ループの中で）。
func (c *Core) outerSelectGate() error {
	switch {
	case c.stop.started:
		return switcher.ErrInvalidState{Reason: switcher.ReasonStopping}
	case !c.connected:
		return obs.ErrAuxUnavailable
	case !outerOpen(c.collectionView().State):
		return switcher.ErrInvalidState{Reason: switcher.ReasonCollectionLocked}
	}
	return nil
}

// sendSelect は引き渡された要求を補助接続へ送り、結果を返す（専用の goroutine。ループは待たない）。
func (c *Core) sendSelect(a sceneAccess, intent switcher.HumanSceneSelected, reply chan<- error) {
	err := a.SelectScene(intent.SceneUUID)
	// 送る前の失敗（ErrAuxNotSent）は、ErrAuxUncertain も持っていても適用されていないので取り消す。
	// 送ったあとの不確か（ErrAuxUncertain だけ）は、適用されたかもしれないので意図を残す。
	if err != nil && (errors.Is(err, obs.ErrAuxNotSent) || (!errors.Is(err, obs.ErrAuxUncertain) && (errors.Is(err, obs.ErrAuxRejected) || errors.Is(err, obs.ErrAuxUnavailable)))) {
		intent.Cancel = true
		// 登録済みの意図の後始末は、呼び出し元の期限に左右されない。閉門・切断・停止のときも Machine が受理する。
		c.cancelIntent(intent)
	}
	reply <- err // 容量1。呼び出し元が去っていても止まらない
}

// cancelIntent は取り消しを中核ループへ渡し、受理を待つ。ループが止まれば諦める。
func (c *Core) cancelIntent(intent switcher.HumanSceneSelected) {
	req := cmdReq{intent: &intent, reply: make(chan error, 1)}
	select {
	case c.cmds <- req:
	case <-c.stopped:
		return
	}
	select {
	case <-req.reply:
	case <-c.stopped:
	}
}
