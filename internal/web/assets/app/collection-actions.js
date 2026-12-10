// What the buttons of the collection notice do (scene-identity spec v1.04, sections 4.6 and 7). No DOM: request, ask, the store and dispatch are handed in.
// 「OBS を戻す」 asks, then POST /api/obs/collection (202 when it was sent). 「設定のコレクションを変える」 asks, then saves obs.scene_collection through the
// ordinary save of the settings page (PUT /api/settings with the hash of that page). The first guide saves the chosen name the same way, without a window.
// The store holds: status, collections, collectionCurrent, pick, collectionBusy, collectionError.
import {backSpec,changeSpec} from './collection-guide.js';

export function createCollectionActions({request,ask,get,update,t,dispatch}){
 const obs=()=>get().status?.obs||{};
 // The error of a save is written under the buttons: the field of the setting first (a wrong name), otherwise the sentence of the server.
 const say=e=>update(x=>{x.collectionError=e?.fields?.['obs.scene_collection']||e?.message||t('failed');});
 async function run(job){
  if(get().collectionBusy)return;
  update(x=>{x.collectionBusy=true;x.collectionError='';});
  try{await job();}catch(e){say(e);}finally{update(x=>{x.collectionBusy=false;});}
 }
 // The ordinary save of the settings page for one value: the hash is read just before, and the other pages read the settings again.
 async function save(name){
  const data=await request('settings');
  await request('settings',{page:'settings',hash:data.page_hashes.settings,values:{obs:{scene_collection:name}},update_obs_input:false},'PUT');
  dispatch('keeper-settings-refresh','collection');
 }
 return {
  // The list of the collections of OBS, for step 2 of the first guide. Only while OBS is connected and no collection is chosen; a failed read leaves it empty.
  async loadList(){
   const o=obs();
   if(!o.connected||o.collection_state!=='unset')return;
   try{
    const data=await request('obs/collections');
    update(x=>{x.collections=data.collections||[];x.collectionCurrent=data.current||'';});
   }catch(_){update(x=>{x.collections=[];x.collectionCurrent='';});}
  },
  choose(name){update(x=>{x.pick=name;});},
  // 「このコレクションにする」: the choice, or the collection that OBS uses now.
  pick(){return run(async()=>{
   const name=get().pick||get().collectionCurrent||obs().collection||'';
   if(!name)return;
   await save(name);
   update(x=>{x.pick='';});
  });},
  async back(opener){
   const name=obs().collection_setting;
   if(!name||!await ask(backSpec(get().status,t),opener))return;
   await run(()=>request('obs/collection',{name}));
  },
  async change(opener){
   const name=obs().collection;
   if(!name||!await ask(changeSpec(get().status,t),opener))return;
   await run(()=>save(name));
  },
 };
}
