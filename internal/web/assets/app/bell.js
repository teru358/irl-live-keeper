// The bell of the top bar (scene-identity spec v1.07, 6.3 and 6.2): the count of the new notices, the balloon under it, and the number that says what was read.
// No DOM and no lit-html here: the renderer (html), the icon and the window are handed in, so Node can run it with fakes.
// The notices are the `notices` of the status ({latest, seen, unread, items}); the sentences are already in the language of the page.
import {noticeTime} from './notices.js';
import {pageLocked} from './collection-gate.js';

// The pages that a notice can lead to (the `page` of an item), and the words of their links. A page that is closed by the gate has no link.
export const PAGE_LINKS={settings:'bell_open_settings',switching:'bell_open_switching'};

// The number on the corner of the bell: nothing for none, the number up to 9, 「9+」 from 10.
export const badgeText=n=>n>9?'9+':n>0?String(n):'';

// The notices of a status, made safe to read. A body that sends none (an older one) has none.
export function noticesOf(status){
 const n=status?.notices;
 if(!n||typeof n!=='object')return {latest:0,seen:0,unread:0,items:[]};
 const items=Array.isArray(n.items)?n.items.map(i=>({id:Number(i?.id)||0,kind:i?.kind||'',at:i?.at||'',message:String(i?.message??''),page:i?.page||''})):[];
 return {latest:Number(n.latest)||0,seen:Number(n.seen)||0,unread:Number(n.unread)||0,items};
}
// The biggest number that the balloon shows (0 for none).
export const maxId=items=>items.reduce((max,i)=>Math.max(max,i.id),0);

// The name of the bell: the real count, not 「9+」.
export const bellLabel=(t,unread)=>unread>0?t('bell_unread').replace('{count}',()=>String(unread)):t('bell');

// What the balloon lists, in the order of the body (the continuing states on top, then the events). mark: newer than baseline (the seen of the moment of opening).
// collection is the snapshot of the gate (collection-gate.js): the page that the gate closed has no link.
export function bellItems(notices,{baseline,collection,t}){
 return notices.items.map(i=>{
  const key=PAGE_LINKS[i.page];
  const link=key&&!pageLocked(i.page,collection)?{page:i.page,label:t(key)}:null;
  return {id:i.id,kind:i.kind,mark:i.id>baseline,time:noticeTime(i.at),message:i.message,link};
 });
}

// The state of the balloon and what is sent. getNotices(): the notices now. send(upto): POST /api/notices/seen. changed(): the state moved (the owner draws again).
// Only the opening of the balloon moves the seen of the body (the notices that come, a new status and a language do not): it sends the biggest number shown when it
// opens, and again when it closes if a newer one was shown meanwhile. The 「●」 are measured from the seen of the moment of opening (baseline).
// What was sent is kept in two parts: confirmed (the biggest number that the body accepted) and pending (numbers on the way). A failure only drops its own number
// from pending, so a failed 5 and a failed 6 can both be sent again. When the numbers of the body go back (a restart, a lost file: latest is smaller than something we sent)
// the record is dropped and the 「●」 start again from the seen of the body (also in a balloon that is open). A late status can look like that too; then the same number
// is simply sent once more (the body keeps max(seen, min(upto, latest)), so its seen never goes down).
// The limit: a body that went back is noticed only by a number that this page sent. If another browser had read everything (seen = latest) this page sent nothing, and the
// 「●」 of a balloon that is open stay off for that moment; the count of the bell (the unread of the body) is right, and the balloon is right the next time it is opened.
// The numbers go back only when the file of the notices was lost or broken.
export function createBell({getNotices,send,changed=()=>{}}){
 let open=false,baseline=0,confirmed=0,pending=new Map(),epoch=0,serial=0,focus='';
 const sentMax=()=>Math.max(confirmed,0,...pending.values());
 // The body went back: forget what was sent. true when it did.
 function rewind(){
  const n=getNotices();
  if(n.latest>=sentMax())return false;
  confirmed=0;pending=new Map();epoch++;
  if(open)baseline=n.seen;
  return true;
 }
 function flush(){
  rewind();
  const n=getNotices(),max=maxId(n.items);
  if(max<=n.seen||max<=sentMax())return;
  const mine=epoch,key=++serial;
  pending.set(key,max);
  const done=ok=>{
   if(mine!==epoch)return;
   pending.delete(key);
   if(ok)confirmed=Math.max(confirmed,max);
  };
  try{Promise.resolve(send(max)).then(()=>done(true),()=>done(false));}catch(_){done(false);}
 }
 function show(){
  rewind();
  open=true;
  // what was just sent is read even when the status has not said so yet
  baseline=Math.max(getNotices().seen,sentMax());
  focus='panel';
  flush();
  changed();
 }
 function close({focus:back=true}={}){
  if(!open)return;
  open=false;
  focus=back?'button':'';
  flush();
  changed();
 }
 return {
  get state(){return {open,baseline};},
  toggle(){if(open)close();else show();},
  close,
  // A status came (the owner has stored its notices): when the numbers of the body went back, the 「●」 start again; nothing opens and nothing is sent.
  observe(){if(rewind()&&open)changed();},
  // Escape closes an open balloon; true when the key was taken.
  onKey(e){
   if(!open||e.key!=='Escape')return false;
   e.preventDefault();
   close();
   return true;
  },
  // A press: inside is true when it was on the bell or in the balloon.
  onOutside(inside){if(open&&!inside)close();},
  // Where the focus goes after the draw: 'panel' (it opened), 'button' (it closed), '' (leave it). Asked once.
  takeFocus(){const f=focus;focus='';return f;},
 };
}

// The bell and its balloon. icon: the drawing of the bell. onToggle: the button. onLink(page, event): a link of an item.
export function bellView(html,{t,notices,open,baseline,collection,icon,onToggle,onLink}){
 const rows=bellItems(notices,{baseline,collection,t}),badge=badgeText(notices.unread);
 return html`<div class="bell"><button type="button" id="bell-button" class="bell-btn" aria-expanded=${String(open)} aria-controls="bell-panel" aria-label=${bellLabel(t,notices.unread)} @click=${onToggle}>${icon}${badge?html`<span class="bell-badge" aria-hidden="true">${badge}</span>`:''}</button><div id="bell-panel" class="bell-panel" role="dialog" aria-label=${t('bell')} tabindex="-1" ?hidden=${!open}>${rows.length?html`<ul class="bell-list">${rows.map(r=>html`<li class=${'bell-item'+(r.kind==='condition'?' bell-condition':'')} data-id=${r.id}>${r.mark?html`<span class="bell-dot" aria-hidden="true">●</span><span class="sr-only">${t('bell_new')}</span>`:''}${r.time?html`<time class="bell-time">${r.time}</time>`:''}<span class="bell-text">${r.message}</span>${r.link?html`<a class="bell-link" href=${'#'+r.link.page} @click=${e=>onLink(r.link.page,e)}>${r.link.label}</a>`:''}</li>`)}</ul>`:html`<p class="bell-empty">${t('bell_empty')}</p>`}</div></div>`;
}
