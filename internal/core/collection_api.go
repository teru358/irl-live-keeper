package core

import (
	"errors"

	"github.com/teru358/irl-live-keeper/internal/obs"
)

// collectionAccess は、OBS の層（補助の接続）が持つ、コレクションの一覧と切替（spec 第4.6節）。
// 管理ページの /api/obs/collections と /api/obs/collection が使う。
type collectionAccess interface {
	CollectionList() (obs.CollectionList, error)
	SwitchCollection(name string) (obs.CollectionSwitchResult, error)
}

// CollectionList は OBS のシーンコレクションの一覧（OBS の並び）と今の名前を、補助の接続で読む。
func (c *Core) CollectionList() (obs.CollectionList, error) {
	if a, ok := c.obs.(collectionAccess); ok {
		return a.CollectionList()
	}
	return obs.CollectionList{}, obs.ErrAuxUnavailable
}

// SwitchCollection は OBS のシーンコレクションを name に切り替える。人が押したときだけ呼ぶ。
// コレクションの門が閉じていても送る（第4.2節の例外）。結果の分け方は obs.Aux.SwitchCollection のとおり。
func (c *Core) SwitchCollection(name string) (obs.CollectionSwitchResult, error) {
	if a, ok := c.obs.(collectionAccess); ok {
		return a.SwitchCollection(name)
	}
	return obs.CollectionSwitchNotSent, errors.Join(obs.ErrAuxNotSent, obs.ErrAuxUnavailable)
}
