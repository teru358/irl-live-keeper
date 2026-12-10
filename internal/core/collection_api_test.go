package core

import (
	"errors"
	"testing"

	"github.com/teru358/irl-live-keeper/internal/obs"
)

// SI-7: 管理ページの「コレクションの一覧」と「OBS を戻す」は、補助の接続を持つ OBS の層へ渡す。

// 本物の OBS の層（*obs.WS）が、core の使う形を満たす。
var _ collectionAccess = (*obs.WS)(nil)

// collectionOBS は fakeOBS に、コレクションの一覧と切替を足したもの。
type collectionOBS struct {
	*fakeOBS
	list      obs.CollectionList
	listErr   error
	result    obs.CollectionSwitchResult
	switchErr error
	switched  []string
}

func (f *collectionOBS) CollectionList() (obs.CollectionList, error) { return f.list, f.listErr }
func (f *collectionOBS) SwitchCollection(name string) (obs.CollectionSwitchResult, error) {
	f.switched = append(f.switched, name)
	return f.result, f.switchErr
}

func TestCoreCollectionListAndSwitchPassThrough(t *testing.T) {
	h := newHarness(t)
	f := &collectionOBS{fakeOBS: h.obs, list: obs.CollectionList{Current: "A", Names: []string{"A", "B"}}, result: obs.CollectionSwitchNotFound, switchErr: obs.ErrAuxRejected}
	h.core.obs = f
	list, err := h.core.CollectionList()
	if err != nil || list.Current != "A" || len(list.Names) != 2 {
		t.Fatalf("%+v %v", list, err)
	}
	res, err := h.core.SwitchCollection("B")
	if res != obs.CollectionSwitchNotFound || !errors.Is(err, obs.ErrAuxRejected) || len(f.switched) != 1 || f.switched[0] != "B" {
		t.Fatalf("%v %v %v", res, err, f.switched)
	}
}

// 補助の接続を持たない OBS の層では、一覧は ErrAuxUnavailable、切替は「送れなかった」。
func TestCoreCollectionWithoutAuxIsUnavailable(t *testing.T) {
	h := newHarness(t)
	if _, err := h.core.CollectionList(); !errors.Is(err, obs.ErrAuxUnavailable) {
		t.Fatalf("list: %v", err)
	}
	res, err := h.core.SwitchCollection("A")
	if res != obs.CollectionSwitchNotSent || !errors.Is(err, obs.ErrAuxNotSent) || !errors.Is(err, obs.ErrAuxUnavailable) {
		t.Fatalf("switch: %v %v", res, err)
	}
}
