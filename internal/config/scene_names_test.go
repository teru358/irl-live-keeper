package config

import (
	"reflect"
	"strings"
	"testing"
)

// sceneNameErrs は Validate の誤りのうち、シーンの名前の決まりの項目だけを、見つけた順に取り出す。
func sceneNameErrs(t *testing.T, c *Config) []FieldError {
	t.Helper()
	err := c.Validate()
	if err == nil {
		return nil
	}
	ve, ok := err.(*ValidationError)
	if !ok {
		t.Fatalf("ValidationError ではない: %v", err)
	}
	var out []FieldError
	for _, f := range ve.Fields {
		if f.Field == "on_stream_start.scene" || strings.HasPrefix(f.Field, "obs.scene_fallbacks[") {
			out = append(out, f)
		}
	}
	return out
}

// 名前だけの検証は、Validate の中のシーンの名前の決まりと同じ結果（項目名・文・順）を返す。
func TestValidateSceneNames_Validateと同じ結果(t *testing.T) {
	cases := []struct {
		name         string
		standby      string
		startEnabled bool
		start        string
		rows         []SceneFallback
		wantFields   []string
	}{
		{name: "空", standby: "待機"},
		{name: "ふつうの行", standby: "待機", rows: []SceneFallback{{"A", "B"}, {"C", "D"}}},
		{name: "待機が空でも通る", standby: "", rows: []SceneFallback{{"A", "B"}}},
		{name: "scene が空", standby: "待機", rows: []SceneFallback{{"", "B"}}, wantFields: []string{"obs.scene_fallbacks[0].scene"}},
		{name: "fallback が空", standby: "待機", rows: []SceneFallback{{"A", ""}}, wantFields: []string{"obs.scene_fallbacks[0].fallback"}},
		{name: "待機を scene に書く", standby: "待機", rows: []SceneFallback{{"待機", "B"}}, wantFields: []string{"obs.scene_fallbacks[0].scene"}},
		{name: "scene の重なり", standby: "待機", rows: []SceneFallback{{"A", "B"}, {"A", "C"}}, wantFields: []string{"obs.scene_fallbacks[1].scene"}},
		{name: "自分自身", standby: "待機", rows: []SceneFallback{{"A", "A"}}, wantFields: []string{"obs.scene_fallbacks[0].fallback"}},
		{name: "輪", standby: "待機", rows: []SceneFallback{{"A", "B"}, {"B", "C"}, {"C", "A"}}, wantFields: []string{"obs.scene_fallbacks[0].fallback"}},
		{name: "輪と重なり", standby: "待機", rows: []SceneFallback{{"A", "B"}, {"B", "A"}, {"B", "C"}}, wantFields: []string{"obs.scene_fallbacks[2].scene", "obs.scene_fallbacks[0].fallback"}},
		{name: "開始時が空（有効）", standby: "待機", startEnabled: true, start: "", wantFields: []string{"on_stream_start.scene"}},
		{name: "開始時が待機と同じ（有効）", standby: "待機", startEnabled: true, start: "待機", wantFields: []string{"on_stream_start.scene"}},
		{name: "開始時が待機と同じでも無効なら通る", standby: "待機", startEnabled: false, start: "待機"},
		{name: "開始時が空でも無効なら通る", standby: "待機", startEnabled: false, start: ""},
		{name: "開始時と行の誤りが両方", standby: "待機", startEnabled: true, start: "待機", rows: []SceneFallback{{"待機", "B"}},
			wantFields: []string{"on_stream_start.scene", "obs.scene_fallbacks[0].scene"}},
		{name: "開始時のシーンが行に出てもよい", standby: "待機", startEnabled: true, start: "A", rows: []SceneFallback{{"A", "B"}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := valid()
			c.OBS.StandbyScene = tc.standby
			c.OnStreamStart.Enabled = tc.startEnabled
			c.OnStreamStart.Scene = tc.start
			c.OBS.SceneFallbacks = tc.rows
			want := sceneNameErrs(t, c)
			got := ValidateSceneNames(tc.standby, tc.startEnabled, tc.start, tc.rows)
			if len(got) == 0 {
				got = nil
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("Validate と違う\n got: %+v\nwant: %+v", got, want)
			}
			var fields []string
			for _, f := range got {
				fields = append(fields, f.Field)
			}
			if !reflect.DeepEqual(fields, tc.wantFields) {
				t.Fatalf("項目 %v、期待 %v", fields, tc.wantFields)
			}
			for _, f := range got {
				if f.Reason == "" || f.Message.Code == "" {
					t.Errorf("文が空: %+v", f)
				}
			}
		})
	}
}
