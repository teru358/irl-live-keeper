// The stream button of the status page (spec v0.37, decision 10): one button that follows the stream state, with the words of OBS
// (「配信開始」「配信終了」). Starting and ending are the same filled blue of the live tally (S2-99), so the button keeps its colour and only the words change. OBS not connected: not pressable, and the reason is written. No DOM.
import {confirmSpec} from './confirm-dialog.js';

// status is the /api/status data (obs.streaming, obs.connected).
export function streamControl(status,t){
 const streaming=!!status?.obs?.streaming,connected=!!status?.obs?.connected;
 return {
  path:streaming?'stream/stop':'stream/start',
  label:t(streaming?'stop':'start'),
  cls:'btn live wide',
  disabled:!connected,
  reason:connected?'':t('stream_need_obs'),
 };
}

// The scene that starting the stream switches to (on_stream_start in the settings values), or ''.
export const startScene=settings=>{const v=settings?.values?.on_stream_start;return v?.enabled&&v.scene?v.scene:'';};

// The confirmation of the button: starting is a blue 「はい」; ending is blue too, and opens with the focus on 「いいえ」. The lines say what happens and
// do not say the title again: starting names the scene that is switched to (when there is one), ending says that the viewers lose the picture.
export function streamConfirm(path,t,scene=''){
 if(path==='stream/stop')return confirmSpec(t,{title:t('stream_stop_title'),lines:[t('stream_stop_note')],tone:'primary',focus:'no'});
 return confirmSpec(t,{title:t('stream_start_title'),lines:[scene?t('stream_start_scene').replace('{scene}',()=>scene):''],danger:false});
}
