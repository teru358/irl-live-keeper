// The model of one scene card of the status page (spec v0.43). The name is the first line; the kind 「待機用」 is a small mark (the line colour says the rest);
// the scene that is on air has no word (the thick frame says it, and aria-pressed); the cameras are named like everywhere. No DOM.
import {cameraHeading} from './camera-name.js';

// scene is an item of /api/obs/scenes, data the /api/status data, lang 'ja' or 'en'.
export function sceneCard(scene,data,t,lang){
 const separator=lang==='ja'?'、':', ',plus=lang==='ja'?'＋':' + ',o=data?.obs||{};
 return {
  name:scene.name,
  kindText:scene.kind==='standby'?t('kind_standby'):'',
  cameras:(scene.cameras||[]).map(id=>cameraHeading((data?.cameras||[]).find(c=>c.id===id)||{id},t)).join(plus),
  fallback:scene.fallback_of?.length?t('fallback_of').replace('{scenes}',()=>scene.fallback_of.join(separator)):'',
  current:scene.uuid===o.scene_uuid,
  returnText:scene.name&&scene.name===(o.standby?.return_scene||'')?t('return_scene'):'',
 };
}
