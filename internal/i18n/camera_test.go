package i18n

import "testing"

func TestCameraName(t *testing.T) {
	for _, tc := range []struct {
		lang       Lang
		name, want string
	}{
		{JA, "", "カメラ 8（cam8）"}, {EN, "", "Camera 8 (cam8)"},
		{JA, "後方", "後方（cam8）"}, {EN, "Rear", "Rear (cam8)"},
	} {
		if got := CameraName(tc.lang, "cam8", tc.name); got != tc.want {
			t.Fatalf("%q want %q", got, tc.want)
		}
	}
}
