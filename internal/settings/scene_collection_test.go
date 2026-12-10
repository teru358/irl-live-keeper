package settings

import (
	"testing"

	"github.com/teru358/irl-live-keeper/internal/config"
)

// obs.scene_collection は「設定」のページの OBS の区分にあり、すぐ反映する。
func TestSceneCollectionFieldPolicy(t *testing.T) {
	loc, ok := ConfigFieldLocations()["obs.scene_collection"]
	if !ok || loc.Page != "settings" || loc.Group != "obs" {
		t.Fatalf("置き場所が違う: %+v (%v)", loc, ok)
	}
	if got := modeForPath("obs.scene_collection"); got != ApplyImmediate {
		t.Fatalf("すぐ反映でない: %s", got)
	}
}

// 別のタブで対象を変えたあと、古いタブの下書きの保存を hash_conflict にするため、
// 3ページの hash に obs.scene_collection が入る。ほかのページは変わらない（spec 第4.5節）。
func TestPageHashIncludesSceneCollection(t *testing.T) {
	a, b := testConfig(t), testConfig(t)
	b.OBS.SceneCollection = "IRL"
	for _, page := range AdminPages {
		if PageHash(a, page) == PageHash(b, page) {
			t.Errorf("%s の hash が対象の変更で変わらない", page)
		}
	}
	if PageHash(a, PageConfigFile) != PageHash(b, PageConfigFile) {
		t.Error("config の hash が変わった")
	}
	// 同じ値なら同じ hash。
	c := testConfig(t)
	c.OBS.SceneCollection = "IRL"
	for _, page := range AdminPages {
		if PageHash(b, page) != PageHash(c, page) {
			t.Errorf("%s の hash が同じ値で違う", page)
		}
	}
}

// 混ぜた項目は、設定のページだけが持つ（PageOwnsValues は今までどおり）。
func TestSceneCollectionStaysOwnedBySettingsPage(t *testing.T) {
	v := map[string]any{"obs": map[string]any{"scene_collection": "IRL"}}
	if !PageOwnsValues("settings", v) {
		t.Error("設定のページが持たない")
	}
	for _, page := range []string{"cameras", "switching"} {
		if PageOwnsValues(page, v) {
			t.Errorf("%s が持った", page)
		}
	}
}

func TestClassifyChangesSceneCollectionWarning(t *testing.T) {
	const (
		stops  = "settings.collection_stops"
		starts = "settings.collection_starts"
	)
	cases := []struct {
		name       string
		before     string
		after      string
		known      bool
		current    string
		want       string // 空は何も出ない
		wantFields int
	}{
		{"空にする（分かっている）", "IRL", "", true, "IRL", stops, 1},
		{"空にする（分からない）", "IRL", "", false, "", stops, 1},
		{"今と違う名前にする", "IRL", "Other", true, "IRL", stops, 1},
		{"今と違う名前に変える（もともと空）", "", "Other", true, "IRL", stops, 1},
		{"今の名前にする（前は違う）", "Other", "IRL", true, "IRL", starts, 1},
		{"今の名前にする（前は空）", "", "IRL", true, "IRL", starts, 1},
		{"分からないとき、名前を入れても何も出ない", "", "IRL", false, "", "", 1},
		{"分からないとき、別の名前に変えても何も出ない", "A", "B", false, "", "", 1},
		{"変えていない（空のまま）", "", "", true, "IRL", "", 0},
		{"変えていない（今の名前のまま）", "IRL", "IRL", true, "IRL", "", 0},
		{"空白だけ違うのは別の名前", "IRL", "IRL ", true, "IRL", stops, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			old, next := testConfig(t), testConfig(t)
			old.OBS.SceneCollection, next.OBS.SceneCollection = tc.before, tc.after
			got := ClassifyChanges(old, next, true, WithOBSCollection(tc.current, tc.known))
			if len(got.Fields) != tc.wantFields {
				t.Fatalf("項目の数: %+v", got.Fields)
			}
			if tc.wantFields == 1 && (got.Fields[0].Path != "obs.scene_collection" || got.Fields[0].Apply != ApplyImmediate) {
				t.Errorf("項目: %+v", got.Fields[0])
			}
			if tc.want == "" {
				if len(got.Warnings) != 0 {
					t.Fatalf("何も出ないはずが出た: %+v", got.Warnings)
				}
				return
			}
			if len(got.Warnings) != 1 || got.Warnings[0].Code != tc.want {
				t.Fatalf("警告: %+v", got.Warnings)
			}
			if got.Apply != ApplyImmediate {
				t.Errorf("すぐ反映でない: %s", got.Apply)
			}
		})
	}
}

// 選択肢を渡さない呼び出しは「分からない」と同じ。
func TestClassifyChangesSceneCollectionDefaultUnknown(t *testing.T) {
	old, next := testConfig(t), testConfig(t)
	old.OBS.SceneCollection = "IRL"
	got := ClassifyChanges(old, next, true)
	if len(got.Warnings) != 1 || got.Warnings[0].Code != "settings.collection_stops" {
		t.Fatalf("空にする警告が出ない: %+v", got.Warnings)
	}
	old.OBS.SceneCollection, next.OBS.SceneCollection = "", "IRL"
	if got := ClassifyChanges(old, next, true); len(got.Warnings) != 0 {
		t.Fatalf("分からないのに警告が出た: %+v", got.Warnings)
	}
}

// 対象の文は、ほかの警告（LAN を閉じる）と一緒に出る。nil の設定でも落ちない。
func TestClassifyChangesSceneCollectionWithOtherWarnings(t *testing.T) {
	old, next := testConfig(t), testConfig(t)
	old.Admin.LAN, next.Admin.LAN = true, false
	old.OBS.SceneCollection = "IRL"
	got := ClassifyChanges(old, next, false)
	if len(got.Warnings) != 2 {
		t.Fatalf("警告の数: %+v", got.Warnings)
	}
	_ = ClassifyChanges((*config.Config)(nil), next, true, WithOBSCollection("IRL", true))
}
