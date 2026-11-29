// The scene fields of the switching page (spec v0.54): while OBS is not connected the field is empty and disabled, with a small note under it (the value is kept as it is).
export const sceneFieldMode=connected=>connected?'select':'disabled';
// 「OBS につなぐと選べます（今の値: …）」; no parentheses when the value is empty. t has the two keys settings_scene_offline and settings_scene_offline_value.
export function sceneOfflineNote(t,value){return value?t('settings_scene_offline_value').replace('{value}',()=>value):t('settings_scene_offline');}
