// The one button of the manual standby (spec v0.39, chapter 14) and the banner of the scene tab. No DOM.
// 「待機へ切替」 (POST /api/standby/on) while the owner is none or auto, 「復帰」 (POST /api/standby/off) while it is manual.
// It cannot be pressed (and says why) when OBS is not connected, when the stream is off, and, for the owner none, when the current scene is not monitored.
// The owner auto can always press it (the escape scene of an automatic switch included).

// status is the /api/status data.
export function standbyControl(status,t){
 const o=status?.obs||{},v=o.standby||{},owner=v.owner||'none',manual=owner==='manual',scene=v.return_scene||'';
 let reason='';
 if(!o.connected)reason=t('stream_need_obs');
 else if(!o.streaming)reason=t('standby_need_stream');
 else if(owner==='none'&&o.scene_class!=='monitored')reason=t('standby_need_monitored');
 return {
  owner,
  path:manual?'standby/off':'standby/on',
  label:t(manual?'manual_off':'manual_on'),
  disabled:reason!=='',
  reason,
  // When it cannot be pressed, only the reason is written (not also what a press would do).
  hint:reason?'':manual?(scene?t('manual_off_hint').replace('{scene}',()=>scene):''):t(owner==='auto'?'manual_on_auto_hint':'manual_on_hint'),
 };
}

// The band of the scene tab: the state, and the name of the scene to return to (nothing when there is none). It has no button.
export function standbyBanner(status,t){
 const v=status?.obs?.standby||{},scene=v.return_scene||'';
 return {state:t(v.owner==='auto'?'standby_auto':'standby_manual'),returnText:scene?t('banner_return').replace('{scene}',()=>scene):''};
}

// A refusal because a switch is running gets its own sentence (the API says the reason in error.reason, the code of the text of the reason).
export const standbyNotice=(error,t)=>error?.reason==='api.reason_switch_in_process'?t('switch_busy'):null;
