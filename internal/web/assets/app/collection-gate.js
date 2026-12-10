// The gate of the scene collection on the admin page (scene-identity spec v1.04, sections 4.5 and 4.6). No DOM: the window and the page are handed in, so Node can run it with fakes.
// While the state of the collection is 未指定 (unset) or 不一致 (mismatch), the pages of the cameras, the scene switching and the sources cannot be opened,
// and a page that is open is closed: the draft is dropped and the status page is shown with one notice. 未接続, 古い OBS and 一致 leave the pages open.
// status.obs.collection_state is one of unset / mismatch / offline / match / legacy; a body that does not send it (an older one) is never locked.

export const GATED_PAGES=['cameras','switching','sources'];
// The pages that read the saved settings: when the setting of the collection changes in another tab, their draft was made for another target.
const SETTINGS_PAGES=['cameras','switching'];

export const lockedState=state=>state==='unset'||state==='mismatch';
export const collectionLocked=status=>lockedState(status?.obs?.collection_state);
// What the page remembers of a status: the state and the target of the setting. null while there is no status.
export const collectionSnapshot=status=>status?.obs?{state:status.obs.collection_state||'',setting:status.obs.collection_setting||''}:null;
// provisional: the server said collection.locked while the last status did not (a tab that did not know yet). The gate stays shut until a new status comes.
export const pageLocked=(page,snap)=>GATED_PAGES.includes(page)&&(lockedState(snap?.state)||!!snap?.provisional);

// The reason that is written beside the grey pages, and the one beside the buttons of the status page that cannot be pressed.
export const navReason=(snap,t)=>snap?.state==='unset'?t('nav_locked_unset'):snap?.state==='mismatch'||snap?.provisional?t('nav_locked_mismatch'):'';
export const opsReason=(status,t)=>{const state=status?.obs?.collection_state;return state==='unset'?t('collection_ops_unset'):state==='mismatch'?t('collection_ops_mismatch'):'';};

// The error of the server that says the gate is shut (409, code collection.locked): the page treats it as a closed page and writes no error.
export const isLockedError=e=>e?.code==='collection.locked';

// What a new status does to the open page. prev is the snapshot of the last status (null for the first one), next is the snapshot now.
// move: the page is closed (the draft is dropped, the status page is shown). notice: say so once (nothing is said for a page that was opened by the address
// before the first status came: nothing was edited).
export function gateReaction({prev,next,page}){
 const none={move:false,notice:false};
 if(!GATED_PAGES.includes(page))return none;
 if(lockedState(next.state))return {move:true,notice:!!prev};
 if(prev&&SETTINGS_PAGES.includes(page)&&prev.setting!==next.setting)return {move:true,notice:true};
 return none;
}

// Joins the window, the page and the move. win: the window (addEventListener, dispatchEvent). getPage(): the page on the screen.
// moveToStatus(): shows the status page without asking (the draft is dropped, so nothing is asked). onChange(snap): every status, for the navigation.
// keeper-collection-closed {from, notice} is sent after the move: the page it came from drops its draft, and the status page says it once.
export function createGate({win,getPage,moveToStatus,onChange=()=>{}}){
 let prev=null;
 // The server refused (collection.locked): until the next status the gate is shut for every way of moving (the menu, Back, keeper-navigate, an address).
 const close=notice=>{
  const from=getPage();
  moveToStatus();
  win.dispatchEvent(new CustomEvent('keeper-collection-closed',{detail:{from,notice}}));
 };
 win.addEventListener('keeper-status',e=>{
  const next=collectionSnapshot(e.detail);
  if(!next)return;
  // a new status: the answer of the server is known again
  const action=gateReaction({prev,next,page:getPage()});
  prev=next;
  onChange(next);
  if(action.move)close(action.notice);
 });
 // A tab that did not know yet (the server refused): the same as a closed page.
 win.addEventListener('keeper-collection-locked',()=>{
  onChange({...(prev||{state:'',setting:''}),provisional:true});
  if(GATED_PAGES.includes(getPage()))close(true);
 });
}
