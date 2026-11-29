import {canonStream} from './ports.js';
// What the camera page folds (spec v0.38, S2-100): the common settings, each camera card, and the switch of each card (DOM-free, so Node can run it).
// The open state is kept in the draft store (s.fold), so it stays while the pages are changed; a reload starts again from the beginning.
// The destination of a card is drawn by main.js; its open state stays in its own element (main.js opens it when 「送信先 ›」 brings the user here).
export const emptyFold=()=>({init:false,common:false,cards:{},sw:{}});
const fold=s=>s.fold??=emptyFold();
export const cardOpen=(s,id)=>!!s.fold?.cards?.[id];
export const switchOpen=(s,id)=>!!s.fold?.sw?.[id];
export const commonOpen=s=>!!s.fold?.common;
// The start: everything is folded, except the card of the only camera. Only the first read sets this; later reads keep what the user opened.
export function initFold(s){
 const f=fold(s);
 if(f.init||!s.data)return;
 f.init=true;
 const cameras=s.data.values?.cameras||[];
 if(cameras.length===1&&f.cards[cameras[0].id]===undefined)f.cards[cameras[0].id]=true;
}
// kind: 'common' (id is ignored), 'cards' or 'sw'. Returns whether the state changed (the toggle event of an element that is already as it should be changes nothing).
export function setFold(s,kind,id,open){
 const f=fold(s);
 if(kind==='common'){if(f.common===open)return false;f.common=open;return true;}
 if(!!f[kind][id]===open)return false;
 f[kind][id]=open;
 return true;
}
// A card that is added or reached from the status page opens (with its switch when switch is true).
export function openCard(s,id,{switchToo=false}={}){
 const f=fold(s);
 f.cards[id]=true;
 if(switchToo)f.sw[id]=true;
}
const cameraPath=/^cameras\[(cam[1-8])\](\..*)?$/;
const commonPath=/^(switch|mediamtx|stream)\./;
// The folds that hold the wrong fields open (the focus moves into them next).
export function openFieldFolds(s,errors){
 for(const path of Object.keys(errors||{})){
  const m=cameraPath.exec(path);
  if(m){openCard(s,m[1],{switchToo:/^\.switch(\.|$)/.test(m[2]||'')});continue;}
  if(commonPath.test(path))fold(s).common=true;
 }
}
const baselineOf=s=>{try{return JSON.parse(s.baseline||'null')||{};}catch(_){return {};}};
// 「未保存」 of the common settings: a value of the groups that the common settings hold differs from the saved one.
// A publish port that shows the receiving port is not a change (ports.js).
export function commonUnsaved(s){
 if(!s.data)return false;
 const base=baselineOf(s),receiving=s.data.values?.mediamtx;
 const of=(values,k)=>k==='stream'?canonStream(values?.[k],receiving):values?.[k];
 return ['switch','mediamtx','stream'].some(k=>JSON.stringify(of(s.values,k))!==JSON.stringify(of(base,k)));
}
// 「未保存」 of one card: a new card, or one whose row differs from the saved row.
export function cameraUnsaved(s,id){
 if(!s.data)return false;
 const row=s.values?.cameras?.find(c=>c.id===id);
 if(!row)return false;
 const saved=baselineOf(s).cameras?.find(c=>c.id===id);
 return !saved||JSON.stringify(saved)!==JSON.stringify(row);
}
// The way a camera sends: only what the status says it is receiving now (a camera that sends nothing shows no way, so the heading does not read as if it received RTMP).
export function cardProtocol(status){
 const live=String(status?.protocol||'').toLowerCase();
 return live==='srt'||live==='rtmp'?live.toUpperCase():'';
}
// What the folded heading of a card shows.
export function cardSummary(s,row,t,heading){
 const status=s.cameraStatus?.[row.id];
 return {title:heading(row,t),id:row.id,state:status?.state||'',protocol:cardProtocol(status),unsaved:cameraUnsaved(s,row.id)};
}
// The order of the fields in a card (audit D-7): the name, what happens when the connection is bad, the switch (a fold); then the destination, and the delete button at the bottom.
// The ID is in the heading (not a field), so it is left out here.
export const cardKeys=row=>[...new Set(['name','on_bad','switch',...Object.keys(row||{})])].filter(k=>k!=='id'&&row&&k in row);
const mark=(html,unsaved,t)=>unsaved?html`<small class="mark-unsaved">${t('settings_unsaved')}</small>`:'';
// The heading of a folded card: the name and the id in brackets (the id has no small text of its own), the state, the way of sending, 「未保存」. No button is in it (a summary is the button that folds).
export function cardHeading(html,info,t){
 return html`<summary><span class="sum-row"><h4 class="card-title">${info.title}</h4>${info.state?html`<span class="card-state" data-state=${info.state}><span class="state">${info.state}</span></span>`:''}${info.protocol?html`<span class="card-proto">${info.protocol}</span>`:''}${mark(html,info.unsaved,t)}</span></summary>`;
}
// A card that the save deletes does not fold: its heading, 「保存すると削除します」 and 「取り消す」 are always shown.
export function pendingCard(html,{id,title,note,undo,undoLabel,undoText}){
 return html`<section class="settings-card removing" id=${'camera-'+id}><div class="sum-row"><h4 class="card-title">${title}</h4></div><p class="warn removing-note">${note}</p><button type="button" class="btn" data-card-action="undo" aria-label=${undoLabel} @click=${undo}>${undoText}</button></section>`;
}
// A card that is open or folded: the heading, then the fields, the destination and the bottom row (a line, and the delete button at the right).
export function cameraCardView(html,{info,open,onToggle,fields,destination,remove,removeLabel,removeText,t}){
 return html`<section class="settings-card camera-card" id=${'camera-'+info.id}><details class="card-fold" ?open=${open} @toggle=${onToggle}>${cardHeading(html,info,t)}<div class="card-body">${fields}${destination?html`<div data-camera-sender=${info.id}></div>`:''}<div class="card-foot"><button type="button" class="btn stop" data-card-action="remove" aria-label=${removeLabel} @click=${remove}>${removeText}</button></div></div></details></section>`;
}
// A card that was just added (S2-103b): the page is sent to it (the scroll-margin of the card keeps it clear of the sticky header) and the name field has the focus.
// The focus does not scroll by itself, so that the card (and not only the field) is the target of the scroll.
export function focusAddedCard(doc,id){
 const card=doc.getElementById('camera-'+id),name=doc.getElementById('setting-cameras['+id+'].name');
 if(!card||!name)return false;
 name.focus({preventScroll:true});
 card.scrollIntoView({block:'start'});
 return true;
}
// The folded 「共通の設定」: one fold with its mark, and three parts under small headings.
export function commonView(html,{open,onToggle,unsaved,parts,t}){
 return html`<details class="common-fold" ?open=${open} @toggle=${onToggle}><summary><span class="sum-row"><h3 class="card-title">${t('settings_common')}</h3>${mark(html,unsaved,t)}</span></summary><div class="common-body">${parts.map(p=>html`<div class="common-part" data-part=${p.key}><h4>${p.title}</h4>${p.body}</div>`)}</div></details>`;
}
