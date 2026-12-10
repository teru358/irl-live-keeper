import {html,render,nothing} from '../vendor/lit-html-3.3.3/lit-html.js';
import {live} from '../vendor/lit-html-3.3.3/directives/live.js';
import {repeat} from '../vendor/lit-html-3.3.3/directives/repeat.js';
import {createStore} from './store.js';
import {emptyFold,initFold,setFold,openCard,cardOpen,switchOpen,commonOpen,commonUnsaved,cardSummary,cardKeys,cameraCardView,pendingCard as pendingCardView,commonView,focusAddedCard} from './camera-fold.js';
import {dirty,fieldGroup,leafGroup,groups as settingsGroups,restartMarked,settingText,specificSettings,quietLabel,confirmationSpec,nextCameraID,cameraAddReason,cameraHeading,focusSettingError,removedCameraIDs,cameraUsage,removeCamera,undoCameraRemoval,cameraCards,numberBounds,SWITCH_KEYS,switchKeys,emptySwitch,fieldInvalid,clearFieldError} from './settings-state.js';
import {saveBar,restartZone} from './save-bar.js';
import {askConfirm} from './confirm.js';
import {confirmSpec,confirmContent,showConfirm} from './confirm-dialog.js';
import {normalize} from './settings-pages.js';
import {passwordEye} from './eye.js';
import {failureState,nothingToSave,noChangesNotice,finishAccept,barClosing,createBarCloser,restartSaveDone,confirmReload,applyStatus,sceneReadNeeded,restartBlocked,restartDirtyNotice,receiveErrors,applyLoaded} from './settings-flow.js';
import {focusHeading} from './navigation.js';
import {sceneFieldMode,sceneOfflineNote} from './scene-field.js';
import {isThresholdPath,cellClass,cellWords,thresholdBar,THRESHOLD_KEYS} from './threshold-bar.js';
import {clearNotice,clearNetworkNotice,applyKey,reloadAfterApply} from './connection.js';
import {isLockedError} from './collection-gate.js';
import {collectionFieldMode,collectionOptions} from './collection-field.js';
export function mountSettings(t,request,page='settings'){
// The camera page: the common settings (the thresholds of the line) and the cards. The switching page: one group, drawn leaf by leaf in the order of switchingLeaves.
const groups=page==='cameras'?{common:['switch'],camera:['cameras']}:page==='switching'?{switching:['switch','obs','on_stream_start']}:settingsGroups;

const store=createStore({data:null,values:null,baseline:'',group:page==='cameras'?'common':page==='switching'?'switching':'admin',busy:false,notice:'',quietNotice:'',noticeNetwork:false,applyNotice:'',errors:{},visible:{},removedCameraIDs:[],removedRows:{},scenes:[],collections:[],closingNotice:'',streaming:false,obs:false,preview:null,usage:null,action:'',payload:null,updateOBS:false,carryErrors:false,fold:emptyFold()});
const update=fn=>store.update(fn),closer=createBarCloser({get:store.get,update}),root=document.querySelector('#'+page+'-panel'),dialog=document.querySelector('#'+page+'-confirm');
// A fold that the user opens or closes is written to the draft state (so it is kept while the pages are changed); one that is already so changes nothing.
function toggleFold(kind,id,e){
 const open=e.target.open,s=store.get(),now=kind==='common'?commonOpen(s):kind==='cards'?cardOpen(s,id):switchOpen(s,id);
 if(now!==open)update(x=>{setFold(x,kind,id,open);});
}
const orders={stream:['obs_read_host','read_user','read_pass'],obs:['host','port','password'],mediamtx:['binary','rtmp_enabled','rtmp_port','srt_enabled','srt_port','rtsp_port','api_port'],switch:SWITCH_KEYS};
const parts=path=>path.replace(/\[([^\]]+)\]/g,'.$1').split('.');
function set(path,value){update(s=>{clearNotice(s);clearFieldError(s,path);const keys=parts(path),key=keys.pop();let obj=s.values;for(const k of keys)obj=Array.isArray(obj)&&k.startsWith('cam')?obj.find(c=>c.id===k):obj[k];obj[key]=value;});}
async function load(background=false){try{const data=await request('settings');let scenes=[];if(store.get().obs)try{scenes=await request('obs/scenes');}catch(_){}update(s=>{applyLoaded(s,{data,scenes,page,background,t,normalize});initFold(s);});loadCollections();return true;}catch(e){if(!background)failure(e,false);return false;}}
async function loadScenes(){try{const scenes=await request('obs/scenes');update(s=>{if(s.obs)s.scenes=scenes;});}catch(_){}}
// The collections of OBS, for the field of the target (the settings page only): read while OBS is connected, so the name is chosen, not typed.
async function loadCollections(){if(page!=='settings'||!store.get().obs)return;try{const list=await request('obs/collections');update(s=>{if(s.obs)s.collections=list.collections||[];});}catch(_){}}
// saving=false: the failure of a read, which is not a failure to save. A wrong field of the other page goes to that page first, then the page is shown.
function failure(e,saving=true){if(isLockedError(e))return;let target='';update(s=>{target=failureState(s,e,t,page,saving);});if(target){window.dispatchEvent(new CustomEvent('keeper-field-errors',{detail:{page:target,errors:e.fields,message:store.get().notice,network:!!e.network}}));window.dispatchEvent(new CustomEvent('keeper-navigate',{detail:target}));}queueMicrotask(()=>focusSettingError(e.fields,document));}
function lock(busy){update(s=>{s.busy=busy;});}
const specOf=s=>s.preview?confirmationSpec(s.action,s.payload,s.preview,s.streaming,t,s.data?.values,s.usage,!s.data?.local?(s.preview.fields||[]).filter(f=>f.local_only).map(()=>t('settings_local')):[],page):confirmSpec(t,{title:'',lines:[]});
async function preview(action,payload,opener=document.activeElement){if(store.get().busy)return;lock(true);try{update(clearNotice);if(!store.get().data&&!await load())return;if(nothingToSave(action,store.get())){update(s=>noChangesNotice(s,t));return;}if(restartBlocked(action,store.get())){update(s=>restartDirtyNotice(s,t));return;}const s=store.get();payload=payload||{values:structuredClone(s.values),page,hash:s.data.page_hashes[page]};const result=action==='restart'?{apply:'restart'}:action==='regenerate'?{apply:payload.target==='admin'?'immediate':'restart',obs_url_changes:payload.target==='read'}:await request('settings/preview',payload);let usage=null;if(removedCameraIDs(result).length){try{usage=cameraUsage(await request('sources'));}catch(_){usage=cameraUsage(null);}}update(x=>{x.action=action;x.payload=payload;x.preview=result;x.usage=usage;x.updateOBS=!!result.obs_url_changes;});queueMicrotask(()=>showConfirm(dialog,specOf(store.get()),opener));}catch(e){failure(e,action!=='restart');}finally{lock(false);}}
async function accept(){if(store.get().busy)return;lock(true);const s=store.get();try{const payload={...s.payload,update_obs_input:s.updateOBS};const result=await request(s.action==='restart'?'restart':s.action==='save'?'settings':'settings/'+s.action,s.action==='restart'?{}:payload,s.action==='save'?'PUT':'POST');await finishAccept({action:s.action,result,values:s.values,preview:s.preview,updateOBS:s.updateOBS,t,update,page,load,closeDialog:()=>dialog.close(),done:text=>closer.schedule(text),dispatch:(name,detail)=>window.dispatchEvent(new CustomEvent(name,{detail})),go:url=>setTimeout(()=>location.assign(url),1500)});if(s.action==='save')setTimeout(()=>focusHeading(root),50);}catch(e){dialog.close();failure(e,s.action!=='restart');}finally{lock(false);}}
const settingsMode=(s,p)=>s.data.apply_modes?.[p.replace(/\[(?:\d+|cam[1-8])\]/g,'[]')]||'restart';
function field(s,value,key,path){
// A block that holds the leaves of two groups (obs) is drawn leaf by leaf: each group draws its own (renderGroup is set by groupView).
if(page==='settings'&&renderGroup&&(Array.isArray(value)||value===null||typeof value!=='object')&&leafGroup(path,s.data.field_locations)!==renderGroup)return '';
if(Array.isArray(value)){
 const cameras=path==='cameras',reason=cameras?cameraAddReason(s.data.values.cameras,value,s.removedCameraIDs):'';
 function remove(i){
  if(!cameras){set(path,value.filter((_,n)=>n!==i));return;}
  const id=value[i].id;update(x=>{clearNotice(x);removeCamera(x,id);});
  queueMicrotask(()=>document.querySelector('#camera-'+id+' [data-card-action]')?.focus());
 }
 function undoRemove(id){update(x=>{clearNotice(x);undoCameraRemoval(x,id);});queueMicrotask(()=>document.querySelector('#camera-'+id+' [data-card-action]')?.focus());}
 const cameraName=row=>cameraHeading(row,t);
 const cameraCard=(v,i)=>cameraCardView(html,{info:cardSummary(s,v,t,cameraHeading),open:cardOpen(s,v.id),onToggle:e=>toggleFold('cards',v.id,e),fields:field(s,v,i,path+'['+v.id+']'),destination:s.data.values.cameras.some(c=>c.id===v.id),remove:()=>remove(i),removeLabel:t('settings_remove_camera').replace('{camera}',()=>cameraName(v)),removeText:t('settings_remove'),t});
 const pendingCard=row=>pendingCardView(html,{id:row.id,title:cameraName(row),note:t('settings_remove_pending'),undo:()=>undoRemove(row.id),undoLabel:t('settings_remove_undo_camera').replace('{camera}',()=>cameraName(row)),undoText:t('settings_remove_undo')});
 function add(){
  const id=cameras?nextCameraID(s.data.values.cameras,value,s.removedCameraIDs):null;
  if(cameras&&!id)return;
  const row=cameras?{id,name:'',on_bad:'standby',switch:emptySwitch()}:{scene:s.scenes[0]?.name||'',fallback:s.scenes[0]?.name||''};
  const rows=[...value,row];if(cameras)rows.sort((a,b)=>a.id.localeCompare(b.id));
  // A card that is added opens, so that its name can be written at once.
  if(cameras)update(x=>{openCard(x,id);});
  set(path,rows);
  // The page is sent to the new card and its name field has the focus (after the card is drawn).
  if(cameras)queueMicrotask(()=>focusAddedCard(document,id));
 }
 return html`${cameras?html`<p id="setting-cameras" tabindex="-1" class="warn field-error" role="alert">${s.errors.cameras||''}</p>`:''}${key==='scene_fallbacks'?html`<h4>${t('setting_'+key)}</h4><small class="settings-help settings-help-block">${t('setting_'+key+'_help')}</small>`:''}${cameras?repeat(cameraCards(value,s.data.values.cameras,s.removedCameraIDs,s.removedRows),card=>card.id,card=>card.removing?pendingCard(card.row):cameraCard(card.row,value.indexOf(card.row))):value.map((v,i)=>html`<fieldset class="settings-card"><legend>${t('setting_'+key)+' '+(i+1)}</legend>${field(s,v,i,path+'['+i+']')}<button type="button" class="btn stop" @click=${()=>remove(i)}>${t('settings_remove')}</button></fieldset>`)}<button type="button" class="btn" ?disabled=${!!reason||(!cameras&&sceneFieldMode(s.obs)==='disabled')} aria-describedby=${cameras?'settings-camera-add-reason':nothing} @click=${add}>${t('settings_add')}</button>${cameras?html`<p id="settings-camera-add-reason">${reason?t(reason):''}</p>`:''}`;
}
// The block switch (the common settings, or a card): the five thresholds go in the bar (spec v0.74), the other keys are drawn as before.
const switchBody=()=>{const keys=switchKeys(value||{}),cells={};for(const k of THRESHOLD_KEYS)if(keys.includes(k))cells[k]=field(s,value[k],k,path+'.'+k);return html`${thresholdBar(html,{t,cells})}${keys.filter(k=>!THRESHOLD_KEYS.includes(k)).map(k=>field(s,value[k],k,path+'.'+k))}`;};
const switchMatch=path.match(/^cameras\[(cam[1-8])\]\.switch$/);
if(switchMatch)return html`<details class="fold" ?open=${switchOpen(s,switchMatch[1])} @toggle=${e=>toggleFold('sw',switchMatch[1],e)}><summary>${t('setting_switch')}</summary><div class="fold-fields">${switchBody()}</div></details>`;
if(path==='switch'&&page==='cameras'&&value&&typeof value==='object')return switchBody();
if(/(?:^|\.)scene_fallbacks\[\d+\]$/.test(path)&&value&&typeof value==='object')return html`<div class="fallback-pair">${field(s,value.scene,'scene',path+'.scene')}<span class="fallback-arrow" aria-hidden="true"></span>${field(s,value.fallback,'fallback',path+'.fallback')}</div>`;
if(value!==null&&typeof value==='object')return html`${(/^cameras\[cam[1-8]\]$/.test(path)?cardKeys(value):[...new Set([...(orders[key]||[]).filter(k=>k in value),...Object.keys(value)])]).map(k=>html`${field(s,value[k],k,path+'.'+k)}`)}`;
if(!path.startsWith('cameras[')&&s.data.field_locations?.[path.replace(/\[(?:\d+|cam[1-8])\]/g,'[]')]?.page!==page)return '';
if(key==='id'&&path.startsWith('cameras['))return html`<div class="settings-field"><span>${t('setting_id')}</span><p id=${'setting-'+path} tabindex="-1">${value}</p><p class="warn field-error" role="alert">${s.errors[path]||''}</p></div>`;
const choices={language:['auto','ja','en'],on_bad:['standby','hide'],studio_mode_hide:['standby','ignore','hide'],close_action:['minimize','confirm','quit']}[key],bool=typeof value==='boolean',number=typeof value==='number'||(value===null&&path.includes('.switch.')),secret=/password|_pass$/.test(key),localOnly=!s.data.local&&['mediamtx.binary','log.dir'].includes(path),id='setting-'+path;
let placeholder='';if(['mediamtx.binary','stream.obs_read_host'].includes(path))placeholder=t('settings_default_'+key);if(value===null&&path.includes('.switch.'))placeholder=String(s.values.switch[key]);
const bounds=number?numberBounds(path,key):{},scene=['scene','fallback','standby_scene'].includes(key),offline=scene&&sceneFieldMode(s.obs)==='disabled',listed=scene&&!offline,missingScene=listed&&!!value&&!s.scenes.some(x=>x.name===value);
// The target collection (obs.scene_collection): a select of the collections of OBS while OBS is connected, otherwise the typed name (the draft is the same).
const collectionPick=path==='obs.scene_collection'&&collectionFieldMode(s.obs,s.collections)==='select'?collectionOptions(value,s.collections,t):null;
// OBS is not connected (spec v0.54): an empty field that cannot be typed in, and the note under it. The value of the draft is not touched.
const collectionSelect=collectionPick?html`<select id=${id} data-setting-path=${path} aria-describedby=${id+'-error'} aria-invalid=${fieldInvalid(s.errors,path)||nothing} .value=${live(value)} @change=${e=>set(path,e.target.value)}>${collectionPick.options.map(o=>html`<option value=${o.value} ?selected=${o.selected}>${o.label}</option>`)}</select>`:'';
const sceneOffline=html`<select id=${id} data-setting-path=${path} aria-describedby=${id+'-note '+id+'-error'} disabled><option value="" selected></option></select>`;
const sceneSelect=html`<select id=${id} data-setting-path=${path} aria-describedby=${id+'-error'} aria-invalid=${fieldInvalid(s.errors,path)||nothing} .value=${live(value)} @change=${e=>set(path,e.target.value)}>${value?'':html`<option value="" disabled selected>${t('settings_scene_choose')}</option>`}${missingScene?html`<option value=${value} selected>${value}</option>`:''}${s.scenes.map(x=>html`<option value=${x.name} ?selected=${value===x.name}>${x.name}</option>`)}</select>`;
const input=e=>{if(path==='admin.lan'&&e.target.checked){const box=e.target;box.checked=false;askConfirm(confirmSpec(t,{title:t('confirm_lan'),lines:[t('settings_lan_notice')]}),box).then(ok=>{if(ok)set(path,true);});return;}set(path,bool?e.target.checked:number?(e.target.value===''?(path.includes('.switch.')?null:0):Number(e.target.value)):e.target.value);};
const control=collectionPick?collectionSelect:choices?html`<select id=${id} data-setting-path=${path} aria-describedby=${id+'-error'} aria-invalid=${fieldInvalid(s.errors,path)||nothing} .value=${live(value)} @change=${input}>${choices.map(v=>html`<option value=${v} ?selected=${v===value}>${t('setting_option_'+v)}</option>`)}</select>`:html`<input id=${id} data-setting-path=${path} type=${bool?'checkbox':secret&&!s.visible[path]?'password':number?'number':'text'} role=${bool?'switch':nothing} .checked=${live(bool&&value)} .value=${live(bool?'':String(value??''))} ?readonly=${localOnly} autocomplete=${secret?'new-password':'off'} placeholder=${placeholder} min=${bounds.min??nothing} max=${bounds.max??nothing} aria-describedby=${id+'-error'} aria-invalid=${fieldInvalid(s.errors,path)||nothing} @input=${input}>`;
const errorText=(s.errors[path]||'').replace(/[a-z_]+(?:\[\d+\])?(?:\.[a-z_]+)+/g,p=>specificSettings.includes(p)?t('setting_'+p):p.split('.').map(k=>t('setting_'+k.replace(/\[\d+\]/g,''))).join(' / '));
// The threshold fields of the camera page (spec v0.74): the name is hidden (read aloud), the input sits between its words, the error is right under it.
if(page==='cameras'&&isThresholdPath(path)){const w=cellWords(t,key);return html`<div class=${'settings-field '+cellClass(key)}><label for=${id} class="sr-only">${settingText(t,path,key)}<small class="settings-badge">${settingsMode(s,path)==='restart'?t('settings_restart_mark'):''}</small></label>${w.prefix?html`<span class="tb-prefix tb-m" aria-hidden="true">${w.prefix}</span>`:''}<span class="tb-line">${w.pre?html`<span class="tb-word tb-m" aria-hidden="true">${w.pre}</span>`:''}${control}<span class="tb-word tb-d" aria-hidden="true">${w.post}</span><span class="tb-word tb-m" aria-hidden="true">${w.postM}</span></span>${w.note?html`<small class="tb-note tb-d" aria-hidden="true">${w.note}</small>`:''}<p id=${id+'-error'} class="warn field-error" role="alert">${errorText}</p></div>`;}
const regenerate=page==='settings'?{'stream.read_pass':'read','admin.password':'admin'}[path]:undefined;
return html`<div class=${'settings-field'+(number||bool?' compact':'')} ?hidden=${path==='on_stream_start.scene'&&!s.values.on_stream_start.enabled}><label for=${id} class=${quietLabel(path)?'sr-only':nothing}>${settingText(t,path,key)}<small class="settings-badge">${settingsMode(s,path)==='restart'?t('settings_restart_mark'):''}</small></label>${quietLabel(path)?'':html`<small class="settings-help">${settingText(t,path,key,'_help')}</small>`}${offline?sceneOffline:listed?sceneSelect:''}${scene?'':html`<span class=${secret?'password-control':''}>${control}${secret?passwordEye({label:t(s.visible[path]?'sender_hide':'sender_show'),pressed:s.visible[path],toggle:()=>update(x=>{x.visible[path]=!x.visible[path];})}):''}</span>`}${collectionPick?.missing?html`<small>${t('settings_collection_missing')}</small>`:''}${localOnly?html`<small>${t('settings_local')}</small>`:''}${path==='admin.lan'?html`<p class="warn">${t('settings_lan_notice_short')}</p>`:''}${offline?html`<small class="settings-help scene-offline" id=${id+'-note'}>${sceneOfflineNote(t,value)}</small>`:scene?html`<small ?hidden=${!s.scenes.length||!value||s.scenes.some(x=>x.name===value)}>${t('settings_scene_missing')}</small>`:''}<p id=${id+'-error'} class="warn field-error" role="alert">${errorText}</p></div>${regenerate?html`<button type="button" class="btn regenerate" data-regenerate=${regenerate} ?disabled=${s.busy} @click=${()=>window.dispatchEvent(new CustomEvent('keeper-regenerate',{detail:regenerate}))}>${t('settings_regenerate_'+regenerate)}</button>`:''}`;
}
// The camera page folds its common settings (spec v0.38): one fold; since v0.52 it holds the thresholds of the line only, so its one part has no small heading.
const commonParts={switch:''};
// The settings page draws each group by leaf (field() filters by renderGroup). The standby group has no heading over the obs block (its fields are named by themselves).
let renderGroup=null;
// A section that is one field (language) is not given a heading that repeats the name of the field (spec v0.60).
const headingOf=(g,k)=>g==='mediamtx'&&k==='stream'||k==='language'?'':t('setting_'+k);
// The switching page (spec v0.52): the fields in this order, drawn leaf by leaf (the blocks obs and on_stream_start are shared with other pages, so no heading of a block).
const switchingLeaves=[['switch','auto_enabled'],['obs','standby_scene'],['obs','scene_fallbacks'],['on_stream_start','enabled'],['on_stream_start','scene'],['obs','studio_mode_hide']];
function groupView(s,[g,keys]){
 const present=keys.filter(k=>s.values[k]!==undefined);
 if(page==='cameras'&&g==='common')return commonView(html,{open:commonOpen(s),onToggle:e=>toggleFold('common','',e),unsaved:commonUnsaved(s),t,parts:present.map(k=>({key:k,title:t(commonParts[k]),body:field(s,s.values[k],k,k)}))});
 if(page==='switching')return html`<div>${switchingLeaves.map(([block,k])=>s.values[block]&&k in s.values[block]?field(s,s.values[block][k],k,block+'.'+k):'')}</div>`;
 renderGroup=g;
 let body;
 try{body=present.map(k=>html`${headingOf(g,k)?html`<h3>${headingOf(g,k)}</h3>`:''}${field(s,s.values[k],k,k)}`);}finally{renderGroup=null;}
 return html`<div ?hidden=${page==='settings'&&s.group!==g}>${body}</div>`;
}
// The note that saving restarts the app (settings_restart_note) is shown where a field of the page that is shown has the restart mark (the settings page: the group that is open).
const restartNote=s=>!!s.data&&(page==='cameras'||restartMarked(s.values,s.data.field_locations,s.data.apply_modes,s.group));
const pageTitle={cameras:'settings_cameras',switching:'settings_switching',settings:'settings'}[page];
function draw(s){render(html`<h2 id=${page+'-heading'}>${t(pageTitle)}</h2>${page==='cameras'?html`<div id="camera-address"></div>`:''}<div class="settings-layout"><nav ?hidden=${page!=='settings'} id=${page+'-groups'} aria-labelledby=${page+'-heading'}>${Object.keys(groups).map(g=>html`<button type="button" aria-pressed=${String(s.group===g)} @click=${()=>update(x=>{x.group=g;})}>${t('settings_group_'+g)}</button>`)}</nav><div id=${page+'-fields'}>${s.data?Object.entries(groups).map(entry=>groupView(s,entry)):''}${restartNote(s)?html`<p class="settings-note">${t('settings_restart_note')}</p>`:''}</div></div><p id=${page+'-local'} class="hint" ?hidden=${!s.data||s.data.local}>${t('settings_local')}</p>${saveBar(html,{page,dirty:dirty(s),busy:s.busy,notice:s.notice,quietNotice:s.quietNotice,applyNotice:s.applyNotice,closing:barClosing(s),t,onSave:e=>preview('save',undefined,e.currentTarget),onReload:async e=>{const opener=e.currentTarget;if(!await confirmReload(store.get(),()=>askConfirm(confirmSpec(t,{title:t('settings_discard'),lines:[t('confirm_discard_note')],danger:true}),opener),t))return;const hadDraft=dirty(store.get());update(clearNotice);if(await load())update(x=>{x.notice=t(hadDraft?'settings_discarded':'settings_reloaded');x.quietNotice=x.notice;});}})}${restartZone(html,{page,busy:s.busy,t,onRestart:e=>preview('restart',undefined,e.currentTarget)})}`,root);
const spec=specOf(s);render(confirmContent(html,spec,{ids:{title:page+'-confirm-title',lines:page+'-preview',yes:page+'-accept',no:page+'-cancel'},linesClass:s.streaming?'danger':'',disabled:s.busy,onYes:accept,onNo:()=>dialog.close(),extra:html`<label id=${page+'-update-label'} ?hidden=${!s.preview?.obs_url_changes}><input id=${page+'-update'} type="checkbox" role="switch" .checked=${live(s.updateOBS)} @change=${e=>update(x=>{x.updateOBS=e.target.checked;})}>${t('settings_update')}</label>`}),dialog);}
const safeDraw=s=>{try{draw(s);window.dispatchEvent(new CustomEvent('keeper-draft',{detail:{page,dirty:dirty(s)}}));if(page==='cameras')window.dispatchEvent(new Event('keeper-camera-render'));}catch(e){console.error(e);}};store.subscribe(safeDraw);safeDraw(store.get());window.addEventListener('keeper-page',e=>{if(e.detail!==page)update(clearNotice);if(e.detail===page&&!store.get().data)load();});window.addEventListener('keeper-reconnected',()=>update(clearNetworkNotice));window.addEventListener('keeper-regenerate',async e=>{const opener=document.activeElement;const target=typeof e.detail==='object'?e.detail.target:e.detail;const camera=typeof e.detail==='object'?e.detail.camera:undefined;if((target==='publish'?'cameras':'settings')!==page)return;if(dirty(store.get())){update(s=>{s.notice=t('settings_regenerate_dirty');});return;}if(await load())preview('regenerate',{target,camera},opener);});
window.addEventListener('beforeunload',e=>{if(dirty(store.get())){e.preventDefault();e.returnValue='';}});
window.addEventListener('keeper-settings-refresh',e=>{if(e.detail===page)return;load(true);});
// 「送信先 ›」 of the status page: the card of that camera opens (main.js opens its destination and scrolls).
window.addEventListener('keeper-camera-open',e=>{if(page==='cameras')update(s=>{openCard(s,e.detail);});});
// The gate of the scene collection closed this page: its draft goes without asking, and the settings are read again.
window.addEventListener('keeper-collection-closed',e=>{if(e.detail.from!==page)return;update(clearNotice);load();});
window.addEventListener('keeper-settings-group',e=>{if(page==='settings'&&Object.hasOwn(groups,e.detail))update(s=>{s.group=e.detail;});});
window.addEventListener('keeper-field-errors',e=>{if(e.detail.page!==page)return;update(s=>receiveErrors(s,e.detail));setTimeout(()=>focusSettingError(e.detail.errors,document),0);});
// A save that restarts the application is applied later: when the status says so, the settings are read again and the notice of the save is finished.
let previousApply;window.addEventListener('keeper-status',e=>{const status=e.detail,key=applyKey(status),previous=previousApply,wasObs=store.get().obs;previousApply=key;update(s=>applyStatus(s,status,t));if(sceneReadNeeded(wasObs,store.get())){loadScenes();loadCollections();}if(reloadAfterApply(previous,key,status)&&store.get().data){load(true).then(()=>{let finished=false;update(s=>{finished=restartSaveDone(s,status,t);});if(finished)closer.schedule(store.get().notice);});}});
}
