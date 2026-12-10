// The guide on top of the status page (scene-identity spec v1.04, sections 4.4, 4.6 and 7). The notice of the collection is shown here, above everything else:
// 未指定 is the strong one (automatic switching is stopped and the three pages are closed until a collection is chosen), 不一致 has the two buttons.
// The first guide has two steps: 1. connect to OBS (the sentence depends on the password), 2. choose the collection from the list of OBS.
// No DOM: lit-html's html is handed in to guideView, and the decisions are plain data (guideModel), so Node can run it with fakes.
import {confirmSpec} from './confirm-dialog.js';
import {obsGuideVisible} from './obs-guide.js';

// '' (nothing), 'password' (step 1, no OBS password yet: the old sentence), 'start' (step 1, a password is set), 'pick' (step 2), 'mismatch' (the notice with the buttons).
// A state other than 未指定 and 不一致 keeps the old guide of the password only.
export function guideKind(status){
 const o=status?.obs;
 if(!o)return '';
 if(o.collection_state==='unset')return o.connected?'pick':o.password_set===false?'password':'start';
 if(o.collection_state==='mismatch')return 'mismatch';
 return obsGuideVisible(status)?'password':'';
}

// The sentence of the notice (the same sentence as the warning of the server, which the list of warnings then leaves out). '' when there is none.
export function noticeText(status,t){
 const o=status?.obs||{};
 if(o.collection_state==='unset')return t('collection_unset_notice');
 if(o.collection_state!=='mismatch')return '';
 if(!o.collection)return t('collection_unknown_notice');
 return t('collection_mismatch_notice').replace('{current}',()=>o.collection).replace('{setting}',()=>o.collection_setting||'');
}
// The list of the warnings of the page, without the sentence that the notice on top says already.
export function visibleWarnings(list,status,t){
 const notice=noticeText(status,t);
 return notice?list.filter(w=>w!==notice):list;
}

// What the guide draws. collections / current: the list of OBS (/api/obs/collections), pick: the choice that is made (empty: the one in use), busy / error: the save.
export function guideModel({status,t,collections=[],current='',pick='',busy=false,error=''}){
 const kind=guideKind(status);
 if(!kind)return {kind:''};
 const o=status.obs,model={kind,notice:noticeText(status,t),strong:o.collection_state==='unset',text:'',settingsButton:false,settingsLabel:'',pick:null,buttons:[],error};
 if(kind==='password'){model.text=t('obs_guide');model.settingsButton=true;model.settingsLabel=t('scenes_open_settings');}
 if(kind==='start')model.text=t('collection_guide_start');
 if(kind==='pick'){
  const wanted=pick||current||o.collection||'',selected=collections.includes(wanted)?wanted:collections[0]||'';
  model.pick={label:t('collection_pick_label'),options:collections,selected,button:t('collection_pick_button'),disabled:busy||!collections.length};
 }
 if(kind==='mismatch'){
  model.buttons.push({id:'back',label:t('collection_back').replace('{name}',()=>o.collection_setting||'')});
  // When OBS does not tell its name (SI-5), there is no name to change the setting to.
  if(o.collection)model.buttons.push({id:'change',label:t('collection_change').replace('{name}',()=>o.collection)});
 }
 return model;
}

// A step 2 list is read when OBS has just connected (or the state has just become 未指定) while no collection is chosen.
export const collectionListNeeded=(old,next)=>{
 const now=next?.obs;
 return !!now&&now.connected&&now.collection_state==='unset'&&(!old||!old.obs.connected||old.obs.collection_state!=='unset');
};

// The window of 「OBS を『…』に戻す」 (4.6). While the stream is running the lines are red and the focus is on 「いいえ」 (the picture of the stream changes).
export function backSpec(status,t){
 const o=status?.obs||{},live=!!o.streaming;
 return {...confirmSpec(t,{title:t('collection_back_title'),lines:[t('collection_back_line').replace('{name}',()=>o.collection_setting||'')],focus:live?'no':'yes'}),linesClass:live?'danger':''};
}
// The window of 「設定のコレクションを『…』に変える」 (4.6).
export function changeSpec(status,t){
 const o=status?.obs||{};
 return confirmSpec(t,{title:t('collection_change_title'),lines:[t('collection_change_to').replace('{name}',()=>o.collection||''),t('collection_change_note'),t('collection_change_starts')]});
}

// The view. h: onSettings (open the OBS settings), onSelect (the choice of the select), onPick, onBack, onChange. An old guide (the password only) keeps its form.
export function guideView(html,model,h){
 if(!model.kind)return '';
 const cls='obs-guide'+(model.notice?' collection-notice'+(model.strong?' strong':''):'');
 const settings=model.settingsButton?html`<button type="button" class="btn" @click=${h.onSettings}>${model.settingsLabel}</button>`:'';
 const pick=model.pick?html`<div class="collection-actions"><label for="collection-pick">${model.pick.label}</label><select id="collection-pick" @change=${h.onSelect}>${model.pick.options.map(name=>html`<option value=${name} ?selected=${name===model.pick.selected}>${name}</option>`)}</select><button type="button" class="btn primary" data-collection="pick" ?disabled=${model.pick.disabled} @click=${h.onPick}>${model.pick.button}</button></div>`:'';
 const buttons=model.buttons.length?html`<div class="collection-actions">${model.buttons.map(b=>html`<button type="button" class="btn" data-collection=${b.id} @click=${b.id==='back'?h.onBack:h.onChange}>${b.label}</button>`)}</div>`:'';
 return html`<div class=${cls} role="status">${model.notice?html`<p class="collection-notice-text">${model.notice}</p>`:''}${model.text?html`<p>${model.text}</p>`:''}${settings}${pick}${buttons}${model.error?html`<p class="warn collection-error" role="alert">${model.error}</p>`:''}</div>`;
}
