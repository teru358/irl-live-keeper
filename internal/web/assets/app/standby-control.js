import {collectionLocked,opsReason} from './collection-gate.js';
// The one button of the manual standby (spec v0.39, chapter 14) and the banner of the scene tab. No DOM.
// 「待機へ切替」 (POST /api/standby/on) while the owner is none or auto, 「復帰」 (POST /api/standby/off) while it is manual.
// It cannot be pressed when OBS is not connected or the stream is off (the button is grey, and no reason is written: the page already says it), and, for the owner none,
// when the current scene is not monitored (that one says why). The owner auto can press it (the escape scene of an automatic switch included).

// status is the /api/status data.
export function standbyControl(status,t){
 const o=status?.obs||{},v=o.standby||{},owner=v.owner||'none',manual=owner==='manual',scene=v.return_scene||'';
 let reason='',blocked=!o.connected||!o.streaming;
 // The gate of the scene collection is shut (未指定, 不一致): the reason is written.
 if(collectionLocked(status)){blocked=true;reason=opsReason(status,t);}
 else if(!blocked&&owner==='none'&&o.scene_class!=='monitored'){blocked=true;reason=t('standby_need_monitored');}
 return {
  owner,
  path:manual?'standby/off':'standby/on',
  label:t(manual?'manual_off':'manual_on'),
  disabled:blocked,
  reason,
  // When it cannot be pressed, nothing is written about what a press would do (the reason, when there is one, is all).
  hint:blocked?'':manual?(scene?t('manual_off_hint').replace('{scene}',()=>scene):''):t(owner==='auto'?'manual_on_auto_hint':'manual_on_hint'),
 };
}

// The band of the scene tab: the state, and the name of the scene to return to (nothing when there is none). It has no button.
export function standbyBanner(status,t){
 const v=status?.obs?.standby||{},scene=v.return_scene||'';
 return {state:t(v.owner==='auto'?'standby_auto':'standby_manual'),returnText:scene?t('banner_return').replace('{scene}',()=>scene):''};
}

// A refusal because a switch is running gets its own sentence (the API says the reason in error.reason, the code of the text of the reason).
export const standbyNotice=(error,t)=>error?.reason==='api.reason_switch_in_process'?t('switch_busy'):null;
