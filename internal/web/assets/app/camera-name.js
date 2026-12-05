// How a camera is named on every screen (spec v0.43): the name first, then the id in brackets (「メイン（cam1）」, "Main (cam1)").
// A camera with no name is 「カメラ1（cam1）」 / "Camera1 (cam1)" (no space: spec v0.60). The Go side is i18n.CameraName.
export function cameraName(camera,t){return camera.name||t('settings_camera')+camera.id.slice(3);}
export function cameraHeading(camera,t){
 const ja=t('settings_camera')==='カメラ';
 const name=cameraName(camera,t);
 return ja?name+'（'+camera.id+'）':name+' ('+camera.id+')';
}
