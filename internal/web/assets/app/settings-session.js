// The reads and the save of one settings page, with a generation (epoch): when the gate of the scene collection closes the page, the draft and the window of the save
// are thrown away and the epoch moves on, so an answer that was asked before (a read, a preview) is dropped when it arrives, and a 「はい」 of a window of the old
// epoch sends nothing. No DOM: the window (dialog), showConfirm, the request and the store are handed in, so Node can run it with fakes.
import {applyLoaded,nothingToSave,noChangesNotice,restartBlocked,restartDirtyNotice,finishAccept,discardDraft,createRevWatcher,revStale} from './settings-flow.js';
import {removedCameraIDs,cameraUsage} from './settings-state.js';
import {normalize} from './settings-pages.js';
import {initFold} from './camera-fold.js';
import {clearNotice} from './connection.js';

export function createSettingsSession({page,t,request,get,update,dialog,showConfirm,specOf,failure,afterLoad=()=>{},closeDialog=()=>dialog.close(),done=()=>{},dispatch=()=>{},go=()=>{},afterSave=()=>{}}){
 let epoch=0,shownIn=-1,reading=0,asks=0,heldAsk=0;
 const lock=busy=>update(s=>{s.busy=busy;});
 // SI-19: the version of the settings file that the status tells (settings_rev). When it is newer than the version of the settings the page holds, the page reads them
 // again in the background (the draft is put on the new values). A read that is on its way is waited for. When a read is done and the page still holds an older version,
 // it is read once more (at most twice for one version, createRevWatcher). A read that failed is not read again at once: the next status reads again.
 const revs=createRevWatcher();
 function checkRev(){
  if(reading>0)return;
  const held=get().data;
  if(held&&revs.wantRead(held.settings_rev))load(true);
 }
 // One request of the settings: 'put' (the answer is in the page), 'stale' (it is older than what the page holds, so it is not put in), 'failed', or 'dropped'
 // (the page was closed meanwhile; the answer is of no use). The number of the request (ask) is the order, for an answer of another boot that cannot be compared by n.
 async function attempt(background,mine){
  const ask=++asks;
  try{
   const data=await request('settings');
   let scenes=[];
   if(get().obs)try{scenes=await request('obs/scenes');}catch(_){}
   if(mine!==epoch)return 'dropped';
   if(revStale(data.settings_rev,get().data?.settings_rev,ask,heldAsk))return 'stale';
   heldAsk=ask;
   update(s=>{applyLoaded(s,{data,scenes,page,background,t,normalize});initFold(s);});
   afterLoad();
   return 'put';
  }catch(e){if(mine===epoch&&!background)failure(e,false);return 'failed';}
 }
 // A read in the background drops an answer that is older than the settings the page holds. A read that the person asked for (it replaces the draft: reload, the read
 // after a save) is made once more and that answer is used; when that one is older too the page is left as it is and false comes back. Only an answer that arrived is
 // counted for the version of the status (revs.answered): not a failure, not a read that the close dropped.
 async function load(background=false){
  const mine=epoch;
  let result='failed';
  reading++;
  try{
   result=await attempt(background,mine);
   if(result==='stale'&&!background)result=await attempt(false,mine);
  }finally{
   reading--;
   if(result==='put'||result==='stale'){revs.answered(get().data?.settings_rev);checkRev();}
  }
  return result==='put';
 }
 async function preview(action,payload,opener){
  if(get().busy)return;
  const mine=epoch;
  lock(true);
  try{
   update(clearNotice);
   if(!get().data&&!await load())return;
   if(mine!==epoch)return;
   if(nothingToSave(action,get())){update(s=>noChangesNotice(s,t));return;}
   if(restartBlocked(action,get())){update(s=>restartDirtyNotice(s,t));return;}
   const s=get();
   payload=payload||{values:structuredClone(s.values),page,hash:s.data.page_hashes[page]};
   const result=action==='restart'?{apply:'restart'}:action==='regenerate'?{apply:payload.target==='admin'?'immediate':'restart',obs_url_changes:payload.target==='read'}:await request('settings/preview',payload);
   let usage=null;
   if(mine===epoch&&removedCameraIDs(result).length){try{usage=cameraUsage(await request('sources'));}catch(_){usage=cameraUsage(null);}}
   if(mine!==epoch)return;
   update(x=>{x.action=action;x.payload=payload;x.preview=result;x.usage=usage;x.updateOBS=!!result.obs_url_changes;});
   queueMicrotask(()=>{if(mine!==epoch)return;shownIn=mine;showConfirm(dialog,specOf(get()),opener);});
  }catch(e){if(mine===epoch)failure(e,action!=='restart');}
  finally{if(mine===epoch)lock(false);}
 }
 async function accept(){
  // A window of an old epoch (the page was closed meanwhile) sends nothing.
  if(get().busy||shownIn!==epoch||!get().payload)return;
  const mine=epoch,fresh=()=>mine===epoch;
  lock(true);
  const s=get();
  try{
   const payload={...s.payload,update_obs_input:s.updateOBS};
   const result=await request(s.action==='restart'?'restart':s.action==='save'?'settings':'settings/'+s.action,s.action==='restart'?{}:payload,s.action==='save'?'PUT':'POST');
   // The page may have been closed (and opened again) while the answer was on its way: what the answer would do to the screen is not done for an old epoch.
   // The restart itself is real, so the notice of it and the move to the new address stay.
   await finishAccept({action:s.action,result,values:s.values,preview:s.preview,updateOBS:s.updateOBS,t,page,go,
    update:fn=>{if(fresh())update(fn);},
    closeDialog:()=>{if(fresh())closeDialog();},
    load:()=>fresh()?load():false,
    dispatch:(name,detail)=>{if(fresh()||name==='keeper-restarting')dispatch(name,detail);},
    done:text=>{if(fresh())done(text);}});
   if(s.action==='save'&&fresh())afterSave();
  }catch(e){if(fresh()){closeDialog();failure(e,s.action!=='restart');}}
  finally{if(fresh())lock(false);}
 }
 // The gate closed this page: the window of the save is closed, the draft is thrown away before anything is asked, and the settings are read again (a failed read leaves the page unread).
 function discard(){
  epoch++;shownIn=-1;
  closeDialog();
  update(discardDraft);
  return load();
 }
 return {load,preview,accept,discard,noteRev(rev){revs.note(rev);checkRev();},get epoch(){return epoch;}};
}
