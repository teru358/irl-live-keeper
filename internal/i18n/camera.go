package i18n

import "strings"

// CameraMsg is how a camera is named on every screen: the name first, then the id in brackets ("メイン（cam1）", "Main (cam1)").
// A camera with no name is "カメラ1（cam1）" / "Camera1 (cam1)" (no space: spec v0.60).
func CameraMsg(id, name string) Msg {
	if name != "" {
		return New("camera.named", "name", name, "id", id)
	}
	return New("camera.unnamed", "n", strings.TrimPrefix(id, "cam"), "id", id)
}

// CameraName is CameraMsg written in lang.
func CameraName(lang Lang, id, name string) string {
	return Render(lang, CameraMsg(id, name))
}
