package settings

import (
	"errors"
	"fmt"

	"github.com/teru358/irl-live-keeper/internal/config"
)

// ErrSceneNamesChanged は、今の設定ファイルのシーンの名前が、頼みの before と違うこと（人が保存した、手で直した）。
// app は「前提が変わった」として扱い、何も書かない。
var ErrSceneNamesChanged = errors.New("設定のシーンの名前が、書く前の想定と違います")

// ErrSceneNamesShape は、before と after の待機先の行の数が違うこと（改名は行を増やしも減らしもしない）。
var ErrSceneNamesShape = errors.New("シーンの名前の待機先の行の数が、書く前と書いたあとで違います")

// ErrSceneNamesVerify は、書き換えの結果を読み直したシーンの名前が after と違うこと。
var ErrSceneNamesVerify = errors.New("シーンの名前の書き換え結果が一致しません")

// SceneNameRow は待機先の1行の (scene, fallback)。
type SceneNameRow struct {
	Scene    string `json:"scene"`
	Fallback string `json:"fallback"`
}

// SceneNames は設定のシーンの名前の項目の要約。state/scene-ids.json の控えの before・after に入る。
// 並びは、待機、開始時のシーン（配信開始時の切替が無効でも）、待機先の行ごとの組（設定の行の順）。
type SceneNames struct {
	Standby   string         `json:"standby"`
	Start     string         `json:"start"`
	Fallbacks []SceneNameRow `json:"fallbacks"`
}

// SceneNamesOf は設定からシーンの名前の要約を作る。Fallbacks は空でも nil にしない（JSON で [] になる）。
func SceneNamesOf(cfg *config.Config) SceneNames {
	rows := make([]SceneNameRow, 0, len(cfg.OBS.SceneFallbacks))
	for _, r := range cfg.OBS.SceneFallbacks {
		rows = append(rows, SceneNameRow{Scene: r.Scene, Fallback: r.Fallback})
	}
	return SceneNames{Standby: cfg.OBS.StandbyScene, Start: cfg.OnStreamStart.Scene, Fallbacks: rows}
}

// Equal は2つの要約が完全に同じか（名前は完全一致、行の並びも見る。nil と空は同じ）。
func (n SceneNames) Equal(o SceneNames) bool {
	if n.Standby != o.Standby || n.Start != o.Start || len(n.Fallbacks) != len(o.Fallbacks) {
		return false
	}
	for i, r := range n.Fallbacks {
		if r != o.Fallbacks[i] {
			return false
		}
	}
	return true
}

// ApplySceneNames は src の設定の、シーンの名前を after のとおりに入れた内容を返す。
// src の要約が before と1つでも違えば ErrSceneNamesChanged（何も返さない）。
// 名前は、要約と同じ並びの所（添字）へまとめて入れる。名前で探して1つずつ替えない
// （行の scene どうしの入れ替えや玉突きで、替えたあとの名前で次の行を探してしまうため）。
// コメントと並びは Rewrite のとおり残る。ふつうの保存と同じ検証は、呼び出し側が行う
// （Rewrite の中の config.Parse の誤りは、そのまま返す）。
func ApplySceneNames(src []byte, before, after SceneNames) ([]byte, error) {
	if len(before.Fallbacks) != len(after.Fallbacks) {
		return nil, ErrSceneNamesShape
	}
	cfg, err := config.Parse(src)
	if err != nil {
		return nil, err
	}
	if !SceneNamesOf(cfg).Equal(before) {
		return nil, ErrSceneNamesChanged
	}
	var changes []Change
	if after.Standby != before.Standby {
		changes = append(changes, Change{Path: "obs.standby_scene", Value: after.Standby})
	}
	if after.Start != before.Start {
		changes = append(changes, Change{Path: "on_stream_start.scene", Value: after.Start})
	}
	for i, r := range after.Fallbacks {
		if r.Scene != before.Fallbacks[i].Scene {
			changes = append(changes, Change{Path: fmt.Sprintf("obs.scene_fallbacks[%d].scene", i), Value: r.Scene})
		}
		if r.Fallback != before.Fallbacks[i].Fallback {
			changes = append(changes, Change{Path: fmt.Sprintf("obs.scene_fallbacks[%d].fallback", i), Value: r.Fallback})
		}
	}
	if len(changes) == 0 {
		return append([]byte(nil), src...), nil
	}
	out, err := Rewrite(src, changes)
	if err != nil {
		return nil, err
	}
	got, err := config.Parse(out)
	if err != nil {
		return nil, err
	}
	if !SceneNamesOf(got).Equal(after) {
		return nil, ErrSceneNamesVerify
	}
	return out, nil
}
