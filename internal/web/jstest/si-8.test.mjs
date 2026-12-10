// SI-8 (spec scene-identity v1.04, 4.4-4.6 and 7): the gate of the scene collection on the admin page.
// The grey navigation, the closing of the pages, the buttons of the status page, the first guide in two steps, the two buttons of the notice and their windows,
// and the collection field of the settings page. The decisions have no DOM; the wiring is read from the source, as the other tests of this folder do.
import {test} from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {createStore} from '../assets/app/store.js';
import {createAPI} from '../assets/app/api.js';
import {createRouter} from '../assets/app/navigation.js';
import {setNotice} from '../assets/app/connection.js';
import {standbyControl} from '../assets/app/standby-control.js';
import {streamControl} from '../assets/app/stream-control.js';
import {obsGuideVisible} from '../assets/app/obs-guide.js';
import {confirmationLines,dirty} from '../assets/app/settings-state.js';
import {createSettingsSession} from '../assets/app/settings-session.js';
import {emptyFold} from '../assets/app/camera-fold.js';
import {GATED_PAGES,lockedState,collectionLocked,collectionSnapshot,pageLocked,navReason,opsReason,gateReaction,isLockedError,createGate} from '../assets/app/collection-gate.js';
import {guideKind,noticeText,guideModel,backSpec,changeSpec,guideView,visibleWarnings} from '../assets/app/collection-guide.js';
import {createCollectionActions} from '../assets/app/collection-actions.js';
import {collectionFieldMode,collectionOptions,collectionLines} from '../assets/app/collection-field.js';

const dir=new URL('../assets/',import.meta.url);
const read=name=>readFileSync(new URL(name,dir),'utf8');
const file=lang=>JSON.parse(readFileSync(new URL('../../i18n/locales/'+lang+'.json',import.meta.url),'utf8'));
const ui={ja:file('ja').ui,en:file('en').ui},messages={ja:file('ja').messages,en:file('en').messages};
const tja=key=>ui.ja[key],ten=key=>ui.en[key];
const main=read('app/main.js'),shell=read('app/shell.js'),settings=read('app/settings.js'),sources=read('app/sources.js'),css=read('style.css');

// A status of the body: only the fields the gate reads.
const status=(state,{connected=true,setting='本番',collection='本番',streaming=false,password=true}={})=>({obs:{connected,streaming,collection_state:state,collection,collection_setting:setting,password_set:password,scene_uuid:'u1',scene_class:'monitored',standby:{owner:'none'}}});

// ---- the words ----
test('the words: ja and en have every key, with the same placeholders; the notices are the sentences of the messages table',()=>{
 const keys=['collection_unset_notice','collection_mismatch_notice','collection_unknown_notice','collection_guide_start','collection_pick_label','collection_pick_button','collection_back','collection_back_title','collection_back_line','collection_change','collection_change_title','collection_change_to','collection_change_note','collection_change_starts','collection_closed_notice','nav_locked_unset','nav_locked_mismatch','collection_ops_unset','collection_ops_mismatch','setting_scene_collection','setting_scene_collection_help','settings_collection_unset','settings_collection_missing','settings_collection_stops','settings_collection_starts'];
 for(const key of keys){
  assert.ok(ui.ja[key]&&ui.en[key],key);
  const names=text=>[...text.matchAll(/\{([a-z]+)\}/g)].map(m=>m[1]).sort().join();
  assert.equal(names(ui.ja[key]),names(ui.en[key]),key);
 }
 // The top notice and the list of warnings are the same sentence: the list drops the one that the notice already says.
 for(const lang of ['ja','en']){
  assert.equal(ui[lang].collection_unset_notice,messages[lang]['obs.collection_unset']);
  assert.equal(ui[lang].collection_mismatch_notice,messages[lang]['obs.collection_mismatch']);
  assert.equal(ui[lang].collection_unknown_notice,messages[lang]['obs.collection_unknown']);
  assert.equal(ui[lang].settings_collection_stops,messages[lang]['settings.collection_stops']);
  assert.equal(ui[lang].settings_collection_starts,messages[lang]['settings.collection_starts']);
 }
 assert.equal(tja('nav_locked_unset'),'OBS につないで、シーンコレクションを選ぶと開けます');
 assert.equal(tja('nav_locked_mismatch'),'OBS のシーンコレクションが設定と違うため開けません');
 assert.equal(tja('collection_closed_notice'),'シーンコレクションの状態が変わったため、編集中の内容を捨てました。');
 assert.equal(tja('collection_pick_button'),'このコレクションにする');
 assert.equal(tja('collection_guide_start'),'OBS を起動してください。つながったら、シーンコレクションを選びます。');
});

// ---- 1. the grey navigation ----
test('the gate is shut by 未指定 and 不一致 only: 未接続, 古い OBS, 一致 and a body that sends no state open the pages',()=>{
 assert.deepEqual(GATED_PAGES,['cameras','switching','sources']);
 for(const state of ['unset','mismatch'])assert.equal(lockedState(state),true,state);
 for(const state of ['offline','legacy','match','',undefined])assert.equal(lockedState(state),false,String(state));
 assert.equal(collectionLocked(status('unset')),true);
 assert.equal(collectionLocked(status('match')),false);
 assert.equal(collectionLocked({obs:{connected:true}}),false,'an older body');
 assert.equal(collectionLocked(null),false);
 assert.deepEqual(collectionSnapshot(status('mismatch',{setting:'本番'})),{state:'mismatch',setting:'本番'});
 assert.equal(collectionSnapshot(null),null);
});
test('the three pages cameras, switching and sources are grey while the gate is shut; the status and settings pages never are',()=>{
 for(const state of ['unset','mismatch'])for(const page of ['cameras','switching','sources'])assert.equal(pageLocked(page,{state}),true,state+page);
 for(const state of ['unset','mismatch'])for(const page of ['status','settings'])assert.equal(pageLocked(page,{state}),false,state+page);
 for(const state of ['offline','legacy','match'])for(const page of ['status','cameras','switching','sources','settings'])assert.equal(pageLocked(page,{state}),false,state+page);
});
test('the reason of the grey pages is one sentence per state, in both languages',()=>{
 assert.equal(navReason({state:'unset'},tja),'OBS につないで、シーンコレクションを選ぶと開けます');
 assert.equal(navReason({state:'mismatch'},tja),'OBS のシーンコレクションが設定と違うため開けません');
 assert.equal(navReason({state:'unset'},ten),ui.en.nav_locked_unset);
 for(const state of ['match','offline','legacy',''])assert.equal(navReason({state},tja),'',state);
 assert.equal(navReason(null,tja),'');
});
test('the navigation of the shell greys the three items with aria-disabled, a reason and no move; a grey item does not take the place of a page',()=>{
 assert.match(shell,/aria-disabled=\$\{locked\?'true':nothing\}/);
 assert.match(shell,/pageLocked\(page,s\.collection\)/);
 assert.match(shell,/navReason\(s\.collection,t\)/);
 assert.match(shell,/class="nav-reason"/);
 // a move to a grey page is refused before keeper-before-page is asked (the sources draft does not ask)
 assert.match(shell,/before:page=>\{if\(pageLocked\(page,store\.get\(\)\.collection\)\)return false;/);
 assert.match(shell,/createGate\(\{win:window,getPage:\(\)=>store\.get\(\)\.page,moveToStatus:/);
 assert.match(css,/\.nav-locked\b/);
 assert.match(css,/\.nav-reason\b/);
});

// ---- 2. a page that is open when the gate shuts ----
test('the reaction of the gate: a gated page that is open when the gate shuts is closed, with the notice once',()=>{
 const was=state=>({state,setting:'本番'});
 // the gate shuts under the open page
 for(const page of ['cameras','switching','sources'])for(const state of ['unset','mismatch']){
  assert.deepEqual(gateReaction({prev:was('match'),next:was(state),page}),{move:true,notice:true},page+state);
 }
 // the status page and the settings page are never closed
 for(const page of ['status','settings'])assert.deepEqual(gateReaction({prev:was('match'),next:was('mismatch'),page}),{move:false,notice:false},page);
 // the gate stays open
 for(const page of ['cameras','switching','sources'])assert.deepEqual(gateReaction({prev:was('match'),next:was('match'),page}),{move:false,notice:false},page);
 // a connection that drops is not a closing: the page stays
 assert.deepEqual(gateReaction({prev:was('match'),next:was('offline'),page:'cameras'}),{move:false,notice:false});
 assert.deepEqual(gateReaction({prev:was('offline'),next:was('match'),page:'cameras'}),{move:false,notice:false});
});
test('the reaction of the gate: the setting changed in another tab closes cameras and switching (also while OBS is not connected), not sources',()=>{
 const was=(state,setting)=>({state,setting});
 for(const page of ['cameras','switching']){
  assert.deepEqual(gateReaction({prev:was('match','A'),next:was('match','B'),page}),{move:true,notice:true},page);
  assert.deepEqual(gateReaction({prev:was('offline','A'),next:was('offline','B'),page}),{move:true,notice:true},page+' offline');
  assert.deepEqual(gateReaction({prev:was('legacy','A'),next:was('legacy','B'),page}),{move:true,notice:true},page+' legacy');
 }
 assert.deepEqual(gateReaction({prev:was('match','A'),next:was('match','B'),page:'sources'}),{move:false,notice:false});
 assert.deepEqual(gateReaction({prev:was('match','A'),next:was('match','B'),page:'settings'}),{move:false,notice:false});
 assert.deepEqual(gateReaction({prev:was('match','A'),next:was('match','A'),page:'cameras'}),{move:false,notice:false});
});
test('the reaction of the gate: the first status after the page was opened on #cameras moves without the notice (nothing was edited)',()=>{
 assert.deepEqual(gateReaction({prev:null,next:{state:'unset',setting:''},page:'cameras'}),{move:true,notice:false});
 assert.deepEqual(gateReaction({prev:null,next:{state:'mismatch',setting:'本番'},page:'sources'}),{move:true,notice:false});
 assert.deepEqual(gateReaction({prev:null,next:{state:'match',setting:'本番'},page:'cameras'}),{move:false,notice:false});
});

function fakeWindow(){
 const target=new EventTarget(),log=[];
 target.addEventListener('keeper-collection-closed',e=>log.push(e.detail));
 return {win:target,log,send:(type,detail)=>target.dispatchEvent(new CustomEvent(type,{detail}))};
}
function gateOf(page){
 const w=fakeWindow(),state={page,moves:[]},changes=[];
 const gate=createGate({win:w.win,getPage:()=>state.page,moveToStatus:()=>{state.moves.push(state.page);state.page='status';},onChange:snap=>changes.push(snap)});
 return {...w,state,gate,changes};
}
test('createGate: a status that shuts the gate moves the open page to the status page and says so once; the page is told where it came from',()=>{
 const g=gateOf('cameras');
 g.send('keeper-status',status('match'));
 assert.deepEqual(g.state.moves,[]);
 g.send('keeper-status',status('mismatch',{collection:'予備'}));
 assert.deepEqual(g.state.moves,['cameras']);
 assert.deepEqual(g.log,[{from:'cameras',notice:true}]);
 assert.equal(g.state.page,'status');
 // on the status page the next statuses do nothing more
 g.send('keeper-status',status('mismatch',{collection:'予備'}));
 g.send('keeper-status',status('match'));
 assert.equal(g.log.length,1);
 assert.deepEqual(g.changes.map(c=>c.state),['match','mismatch','mismatch','match']);
});
test('createGate: a changed setting closes the open switching page and the draft is told to go (from)',()=>{
 const g=gateOf('switching');
 g.send('keeper-status',status('match',{setting:'A',collection:'A'}));
 g.send('keeper-status',status('match',{setting:'B',collection:'A'}));
 assert.deepEqual(g.log,[{from:'switching',notice:true}]);
});
test('createGate: the first status closes #cameras without the notice, and does not touch the settings page',()=>{
 const direct=gateOf('cameras');
 direct.send('keeper-status',status('unset',{setting:'',collection:'本番'}));
 assert.deepEqual(direct.log,[{from:'cameras',notice:false}]);
 const settingsPage=gateOf('settings');
 settingsPage.send('keeper-status',status('unset',{setting:''}));
 assert.deepEqual(settingsPage.state.moves,[]);
 assert.deepEqual(settingsPage.log,[]);
});
test('createGate: collection.locked from the server (a tab that did not know yet) closes an open gated page and nothing else',()=>{
 const open=gateOf('sources');
 open.send('keeper-collection-locked');
 assert.deepEqual(open.log,[{from:'sources',notice:true}]);
 for(const page of ['status','settings']){
  const g=gateOf(page);
  g.send('keeper-collection-locked');
  assert.deepEqual(g.log,[],page);
  assert.deepEqual(g.state.moves,[],page);
 }
});

test('createGate: collection.locked keeps the gate shut for every move until a new status comes (a tab whose last status said 一致)',()=>{
 const w=fakeWindow(),state={page:'status'},changes=[];
 createGate({win:w.win,getPage:()=>state.page,moveToStatus:()=>{state.page='status';},onChange:snap=>changes.push(snap)});
 w.send('keeper-status',status('match'));
 assert.equal(pageLocked('cameras',changes.at(-1)),false);
 w.send('keeper-collection-locked');
 const held=changes.at(-1);
 for(const page of ['cameras','switching','sources'])assert.equal(pageLocked(page,held),true,page);
 for(const page of ['status','settings'])assert.equal(pageLocked(page,held),false,page);
 assert.equal(navReason(held,tja),ui.ja.nav_locked_mismatch);
 // nothing else moves it: the same snapshot stays, and only the next status opens the gate
 w.send('keeper-status',status('match'));
 assert.equal(pageLocked('cameras',changes.at(-1)),false);
 // the router of the shell uses the snapshot: Back, the menu, keeper-navigate and an address all go through before()
 const entries=['#status'],ls={};let i=0;
 const win={location:{get hash(){return entries[i];}},history:{pushState(_a,_b,url){entries.splice(i+1);entries.push(url);i++;}},addEventListener(type,f){(ls[type]??=[]).push(f);}};
 const cur={page:'status'};
 const router=createRouter({win,current:()=>cur.page,before:page=>!pageLocked(page,held),show:page=>{cur.page=page;}});
 for(const page of ['cameras','switching','sources'])assert.equal(router.go(page),false,page);
 entries.push('#cameras');i++;ls.hashchange.forEach(f=>f());
 assert.equal(cur.page,'status');
});
test('the move that closes a page does not ask: the router takes force, and keeper-before-page is not sent for it (the draft of the sources page is not asked about)',()=>{
 const win=(()=>{const entries=[''],ls={};let i=0;return {entries,location:{get hash(){return entries[i];}},history:{pushState(_a,_b,url){entries.splice(i+1);entries.push(url);i++;}},addEventListener(type,f){(ls[type]??=[]).push(f);}};})();
 const state={page:'sources'},asked=[];
 const router=createRouter({win,current:()=>state.page,before:page=>{asked.push(page);return false;},show:page=>{state.page=page;}});
 assert.equal(router.go('status'),false,'a person is refused when the page asks');
 assert.equal(router.go('status',{force:true}),true);
 assert.equal(state.page,'status');
 assert.deepEqual(asked,['status'],'force does not ask');
 assert.match(shell,/moveToStatus:\(\)=>\{router\.go\('status',\{force:true\}\);setTimeout\(\(\)=>window\.scrollTo\(0,0\),0\);\}/,'the moved-to page starts at the top, where the notice is');
});
test('Back or an address typed for a grey page leaves the status page where it is (the refused move is pushed again)',()=>{
 const entries=['#status'],ls={};let i=0;
 const win={location:{get hash(){return entries[i];}},history:{pushState(_a,_b,url){entries.splice(i+1);entries.push(url);i++;}},addEventListener(type,f){(ls[type]??=[]).push(f);}};
 const state={page:'status'},snap={state:'unset'};
 createRouter({win,current:()=>state.page,before:page=>!pageLocked(page,snap),show:page=>{state.page=page;}});
 entries.splice(i+1);entries.push('#cameras');i++;
 ls.hashchange.forEach(f=>f());
 assert.equal(state.page,'status');
 assert.equal(entries[i],'#status');
});

test('the wiring: the pages are told by keeper-collection-closed (the settings pages discard through the session, the sources editor leaves without asking), the notice is drawn on the status page',()=>{
 assert.match(settings,/window\.addEventListener\('keeper-collection-closed',e=>\{if\(e\.detail\.from===page\)discard\(\);\}\);/);
 assert.match(sources,/window\.addEventListener\('keeper-collection-closed',e=>\{if\(e\.detail\.from==='sources'\)leaveEditor\(\);\}\);/);
 assert.match(main,/window\.addEventListener\('keeper-collection-closed',e=>update\(s=>\{s\.closedNotice=!!e\.detail\.notice;\}\)\);/);
 assert.match(main,/window\.addEventListener\('keeper-page',\(\)=>update\(s=>\{s\.closedNotice=false;\}\)\);/);
});

// The settings page with fakes: the real session (reads, preview, accept, discard) over a store, a window and a request that are counted.
function deferred(){let resolve,reject;const promise=new Promise((a,b)=>{resolve=a;reject=b;});return {promise,resolve,reject};}
const wait=()=>new Promise(r=>setTimeout(r,0));
const settingsData=()=>({values:{switch:{fail_kbps:300}},local:true,apply_modes:{},field_locations:{'switch.fail_kbps':{page:'cameras'}},page_hashes:{cameras:'h1'}});
function settingsApp(handlers={}){
 const store=createStore({data:null,values:null,baseline:'',notice:'',noticeNetwork:false,errors:{},removedCameraIDs:[],removedRows:{},scenes:[],applyNotice:'',closingNotice:'',busy:false,preview:null,payload:null,action:'',usage:null,updateOBS:false,carryErrors:false,fold:emptyFold(),streaming:false,obs:false,closing:''});
 const sent=[],shown=[],failures=[];let dialogOpen=false;
 const request=(path,body,method)=>{
  sent.push({path,method:method||(body===undefined?'GET':'POST')});
  return (handlers[path]||(()=>Promise.resolve(path==='settings'?settingsData():{fields:[{path:'switch.fail_kbps'}],apply:'immediate'})))(body,method);
 };
 const dialog={close(){dialogOpen=false;}};
 const session=createSettingsSession({page:'cameras',t:tja,request,get:store.get,update:store.update,dialog,showConfirm:()=>{dialogOpen=true;shown.push(1);},specOf:()=>({title:'',lines:[]}),failure:e=>failures.push(e)});
 const edit=value=>store.update(s=>{s.values.switch.fail_kbps=value;});
 return {store,session,sent,shown,failures,edit,get dialogOpen(){return dialogOpen;},writes:()=>sent.filter(x=>x.method==='PUT'||(x.method==='POST'&&x.path!=='settings/preview'))};
}
test('discard: the draft is thrown away before anything is asked, and a read that fails leaves the page unread (nothing of the draft stays)',async()=>{
 const a=settingsApp({settings:()=>Promise.resolve(settingsData())});
 await a.session.load();
 a.edit(900);
 assert.equal(dirty(a.store.get()),true);
 // the read after the discard fails (the first one, before it, was fine)
 let reads=0;
 const b=settingsApp({settings:()=>++reads===1?Promise.resolve(settingsData()):Promise.reject(Object.assign(Error('down'),{network:true}))});
 await b.session.load();
 b.edit(900);
 const reading=b.session.discard();
 // in the same tick, before the answer of the read
 assert.equal(b.store.get().values,null,'thrown away without waiting for the read');
 assert.equal(b.store.get().data,null);
 assert.equal(dirty(b.store.get()),false);
 await reading;
 assert.equal(b.store.get().data,null,'the failed read leaves it unread');
 assert.equal(b.store.get().values,null);
 assert.equal(dirty(b.store.get()),false);
 assert.equal(b.sent.filter(x=>x.path==='settings').length,2);
});
test('discard: a read that was asked before the close is dropped when it arrives',async()=>{
 const late=deferred();
 let n=0;
 const b=settingsApp({settings:()=>++n===1?late.promise:Promise.reject(Error('x'))});
 const old=b.session.load();
 await b.session.discard();
 late.resolve(settingsData());
 await old;
 assert.equal(b.store.get().data,null,'the old answer did not come back');
 assert.equal(b.store.get().values,null);
});
test('discard: a preview that was asked before the close opens no window and keeps nothing when it arrives',async()=>{
 const slow=deferred(),a=settingsApp({'settings/preview':()=>slow.promise});
 await a.session.load();
 a.edit(900);
 const asking=a.session.preview('save',undefined,null);
 await wait();
 assert.equal(a.sent.filter(x=>x.path==='settings/preview').length,1);
 a.session.discard();
 slow.resolve({fields:[{path:'switch.fail_kbps'}],apply:'immediate'});
 await asking;
 await wait();
 assert.equal(a.shown.length,0,'no window');
 assert.equal(a.store.get().preview,null);
 assert.equal(a.store.get().payload,null);
 assert.equal(a.dialogOpen,false);
 assert.equal(a.store.get().busy,false);
 assert.deepEqual(a.writes(),[]);
});
test('discard: a save that was sent before the close does not touch the draft of the reopened page, and says nothing, when its answer comes',async()=>{
 const slow=deferred();
 const a=settingsApp({settings:(body,method)=>method==='PUT'?slow.promise:Promise.resolve(settingsData())});
 const calls={done:[],after:[],events:[]};
 // the same session as settingsApp, with the callbacks that the answer would call counted
 const session=createSettingsSession({page:'cameras',t:tja,request:(path,body,method)=>{a.sent.push({path,method:method||(body===undefined?'GET':'POST')});return method==='PUT'?slow.promise:Promise.resolve(path==='settings'?settingsData():{fields:[{path:'switch.fail_kbps'}],apply:'immediate'});},get:a.store.get,update:a.store.update,dialog:{close(){}},showConfirm:()=>{},specOf:()=>({title:'',lines:[]}),failure:()=>{},done:text=>calls.done.push(text),afterSave:()=>calls.after.push(1),dispatch:(name)=>calls.events.push(name)});
 await session.load();
 a.edit(900);
 await session.preview('save',undefined,null);
 await wait();
 const accepting=session.accept();
 await wait();
 assert.equal(a.sent.filter(x=>x.method==='PUT').length,1,'the save is on its way');
 // the gate closes the page, the page is opened again and edited
 await session.discard();
 assert.equal(dirty(a.store.get()),false);
 a.edit(777);
 assert.equal(a.store.get().values.switch.fail_kbps,777);
 const readsBefore=a.sent.filter(x=>x.path==='settings'&&x.method==='GET').length;
 // the old answer comes
 slow.resolve({ok:true,apply:'immediate'});
 await accepting;
 await wait();
 assert.equal(a.store.get().values.switch.fail_kbps,777,'the new draft stays');
 assert.equal(dirty(a.store.get()),true);
 assert.equal(a.store.get().notice,'','no notice of the old save');
 assert.deepEqual(calls,{done:[],after:[],events:[]},'no callback of the old save');
 assert.equal(a.sent.filter(x=>x.path==='settings'&&x.method==='GET').length,readsBefore,'no read after the old save');
 assert.equal(a.store.get().busy,false);
});
test('discard: the close during the read that follows a save stops the notice and the callbacks that come after it',async()=>{
 const late=deferred();
 let reads=0;
 const a=settingsApp({settings:(body,method)=>{if(method==='PUT')return Promise.resolve({ok:true,apply:'immediate'});reads++;return reads===2?late.promise:Promise.resolve(settingsData());}});
 const calls=[];
 const session=createSettingsSession({page:'cameras',t:tja,request:(path,body,method)=>{a.sent.push({path,method:method||(body===undefined?'GET':'POST')});if(path==='settings'&&method==='PUT')return Promise.resolve({ok:true,apply:'immediate'});if(path==='settings'){reads++;return reads===2?late.promise:Promise.resolve(settingsData());}return Promise.resolve({fields:[{path:'switch.fail_kbps'}],apply:'immediate'});},get:a.store.get,update:a.store.update,dialog:{close(){}},showConfirm:()=>{},specOf:()=>({title:'',lines:[]}),failure:()=>{},done:text=>calls.push('done'),afterSave:()=>calls.push('after')});
 await session.load();
 a.edit(900);
 await session.preview('save',undefined,null);
 await wait();
 const accepting=session.accept();
 await wait();
 // the read after the save (the 2nd read) is waiting: the page is closed now
 await session.discard();
 late.resolve(settingsData());
 await accepting;
 await wait();
 assert.deepEqual(calls,[],'no callback');
 assert.notEqual(a.store.get().notice,tja('settings_applied'));
});

test('discard: a window that is open when the page is closed is closed, and 「はい」 after the state is 一致 again sends nothing',async()=>{
 const a=settingsApp();
 await a.session.load();
 a.edit(900);
 await a.session.preview('save',undefined,null);
 await wait();
 assert.equal(a.shown.length,1);
 assert.equal(a.dialogOpen,true);
 a.session.discard();
 assert.equal(a.dialogOpen,false,'the window is closed');
 assert.equal(a.store.get().payload,null);
 assert.equal(a.store.get().preview,null);
 await wait();
 // the state came back to 一致 and the old 「はい」 is pressed
 await a.session.accept();
 assert.deepEqual(a.writes(),[],'nothing is sent');
 // a window of the new epoch works as before
 a.edit(800);
 await a.session.preview('save',undefined,null);
 await wait();
 assert.equal(a.shown.length,2);
 await a.session.accept();
 assert.deepEqual(a.writes().map(x=>x.path+' '+x.method),['settings PUT']);
});

// ---- 3. collection.locked ----
test('collection.locked: the request throws an error with the code, and tells the page (once per answer); it is not shown as an error',async()=>{
 const sent=[];
 const request=createAPI({lang:'ja',t:()=>'',login:false},async()=>({status:409,ok:false,json:async()=>({error:'未指定',code:'collection.locked'})}),()=>{},()=>sent.push('locked'));
 const error=await request('standby/on',{}).then(()=>null,e=>e);
 assert.equal(error.code,'collection.locked');
 assert.equal(isLockedError(error),true);
 assert.deepEqual(sent,['locked']);
 const other=await createAPI({lang:'ja',t:()=>'',login:false},async()=>({status:409,ok:false,json:async()=>({error:'x',code:'settings.hash_conflict'})}),()=>{},()=>sent.push('other'))('settings',{},'PUT').then(()=>null,e=>e);
 assert.equal(isLockedError(other),false);
 assert.deepEqual(sent,['locked']);
 // the notice of an operation ignores it
 const s={notice:'',noticeNetwork:false};
 setNotice(s,error);
 assert.equal(s.notice,'');
 setNotice(s,other);
 assert.equal(s.notice,'x');
});
test('collection.locked is ignored where an error would be written: the settings page, the sources page and the operations',()=>{
 assert.match(settings,/function failure\(e,saving=true\)\{if\(isLockedError\(e\)\)return;/);
 assert.match(sources,/const fail=e=>\{if\(isLockedError\(e\)\)return;update\(/);
 assert.match(read('app/source-field.js'),/export function saveFailed\(state,error\)\{\n? ?if\(isLockedError\(error\)\)return '';/);
 assert.match(read('app/api.js'),/keeper-collection-locked/);
});

// ---- 4. the buttons of the status page ----
test('while the gate is shut, the standby button cannot be pressed and says why; the stream button is pressed as before',()=>{
 for(const [state,key] of [['unset','collection_ops_unset'],['mismatch','collection_ops_mismatch']]){
  const s=status(state);s.obs.streaming=true;
  const c=standbyControl(s,tja);
  assert.equal(c.disabled,true,state);
  assert.equal(c.reason,ui.ja[key],state);
  assert.equal(c.hint,'',state);
  assert.equal(streamControl(s,tja).disabled,false,'the stream button stays '+state);
  assert.equal(opsReason(s,tja),ui.ja[key]);
 }
 for(const state of ['match','offline','legacy']){
  const s=status(state);s.obs.streaming=true;
  assert.equal(standbyControl(s,tja).disabled,false,state);
  assert.equal(standbyControl(s,tja).reason,'',state);
  assert.equal(opsReason(s,tja),'',state);
 }
});
test('while the gate is shut, the scene cards and 「すべて戻す」 cannot be pressed and the reason is written; the stream button has no such rule',()=>{
 assert.match(main,/\?disabled=\$\{!!s\.pendingScene\|\|locked\}/);
 assert.match(main,/\?disabled=\$\{!!store\.get\(\)\.busy\|\|\(locked&&path==='cameras\/show-all'\)\}/);
 assert.match(main,/locked=collectionLocked\(data\)/);
 assert.match(main,/id="scenes-locked"/);
 assert.match(main,/id="show-all-locked"/);
 assert.ok(!/stream-button[^>]*locked/.test(main),'the stream button does not look at the gate');
});

// ---- 5. the first guide in two steps ----
test('the guide kind: 未指定 and not connected shows step 1 (with or without a password), connected shows step 2, 不一致 shows the notice, the other states keep the old guide',()=>{
 assert.equal(guideKind(status('unset',{connected:false,password:false,setting:''})),'password');
 assert.equal(guideKind(status('unset',{connected:false,password:true,setting:''})),'start');
 assert.equal(guideKind(status('unset',{connected:true,setting:''})),'pick');
 assert.equal(guideKind(status('mismatch')),'mismatch');
 assert.equal(guideKind(status('match')),'');
 assert.equal(guideKind(status('offline',{connected:false,password:true})),'');
 assert.equal(guideKind(status('offline',{connected:false,password:false})),'password','the old guide of the password is kept');
 assert.equal(guideKind(status('legacy')),'');
 assert.equal(guideKind(null),'');
 assert.equal(guideKind({obs:{connected:false,password_set:false}}),'password','a body without a state');
 assert.equal(obsGuideVisible({obs:{connected:false,password_set:false}}),true,'the old test of the guide stays');
});
test('the model of step 1: the sentence of the password, or 「OBS を起動してください」 when the password is set; the notice is on top (strong) in both',()=>{
 const noPassword=guideModel({status:status('unset',{connected:false,password:false,setting:''}),t:tja});
 assert.equal(noPassword.kind,'password');
 assert.equal(noPassword.strong,true);
 assert.equal(noPassword.notice,tja('collection_unset_notice'));
 assert.equal(noPassword.text,tja('obs_guide'));
 assert.equal(noPassword.settingsButton,true);
 const withPassword=guideModel({status:status('unset',{connected:false,password:true,setting:''}),t:tja});
 assert.equal(withPassword.kind,'start');
 assert.equal(withPassword.text,'OBS を起動してください。つながったら、シーンコレクションを選びます。');
 assert.equal(withPassword.settingsButton,false);
 assert.equal(withPassword.pick,null);
});
test('the model of step 2: a select of the collections of OBS (the one in use is chosen first) and 「このコレクションにする」',()=>{
 const base={status:status('unset',{setting:'',collection:'本番'}),t:tja,collections:['予備','本番','テスト'],current:'本番'};
 let m=guideModel({...base,pick:''});
 assert.equal(m.kind,'pick');
 assert.equal(m.strong,true);
 assert.equal(m.notice,tja('collection_unset_notice'));
 assert.equal(m.pick.label,'OBS のシーンコレクション');
 assert.deepEqual(m.pick.options,['予備','本番','テスト']);
 assert.equal(m.pick.selected,'本番','the default is the collection in use');
 assert.equal(m.pick.button,'このコレクションにする');
 assert.equal(m.pick.disabled,false);
 m=guideModel({...base,pick:'テスト'});
 assert.equal(m.pick.selected,'テスト');
 m=guideModel({...base,pick:'',busy:true});
 assert.equal(m.pick.disabled,true);
 m=guideModel({...base,collections:[],current:'',pick:''});
 assert.equal(m.pick.disabled,true,'nothing to choose');
 m=guideModel({...base,error:'失敗しました'});
 assert.equal(m.error,'失敗しました');
 // the name of the collection that is in use is chosen even when the list has it later or when the status knows it
 m=guideModel({...base,current:'',collections:['A','B'],status:status('unset',{setting:'',collection:'B'})});
 assert.equal(m.pick.selected,'B');
});
test('the guide in English reads the same keys',()=>{
 const m=guideModel({status:status('unset',{connected:false,password:true,setting:''}),t:ten});
 assert.equal(m.notice,ui.en.collection_unset_notice);
 assert.equal(m.text,ui.en.collection_guide_start);
});
test('the guide root draws the notice, the step and the closed-notice of a page that was closed; the first view says nothing when the gate is open',()=>{
 assert.match(main,/\['obs-guide',s=>guideRoot\(s\)\]/);
 assert.match(main,/guideView\(html,/);
 assert.match(main,/closedNotice/);
});

// ---- 6. the two buttons of the notice and their windows ----
test('不一致: the notice has two buttons, 「OBS を戻す」 and 「設定を変える」, named with the two names',()=>{
 const m=guideModel({status:status('mismatch',{setting:'本番',collection:'予備'}),t:tja});
 assert.equal(m.kind,'mismatch');
 assert.equal(m.notice,'OBS のシーンコレクションが『予備』になっています。設定のコレクションは『本番』です。自動の切替を止めています。');
 assert.equal(m.strong,false);
 assert.deepEqual(m.buttons,[{id:'back',label:'OBS を『本番』に戻す'},{id:'change',label:'設定のコレクションを『予備』に変える'}]);
 const en=guideModel({status:status('mismatch',{setting:'Main',collection:'Spare'}),t:ten});
 assert.equal(en.notice,'OBS is using scene collection "Spare". The configured collection is "Main". Automatic switching is paused.');
 assert.deepEqual(en.buttons.map(b=>b.label),['Switch OBS back to "Main"','Change the configured collection to "Spare"']);
});
test('不一致 while the name of the collection of OBS cannot be read: the sentence says so, and 「設定を変える」 is not offered (SI-5)',()=>{
 const m=guideModel({status:status('mismatch',{setting:'本番',collection:''}),t:tja});
 assert.equal(m.notice,'OBS のシーンコレクションの名前を読めません。自動の切替を止めています。');
 assert.deepEqual(m.buttons.map(b=>b.id),['back']);
 assert.equal(noticeText(status('mismatch',{setting:'本番',collection:''}),tja),m.notice);
});
test('the window of 「OBS を戻す」: the sentence of the spec; while streaming the lines are red and the focus is on 「いいえ」',()=>{
 const calm=backSpec(status('mismatch',{setting:'本番',collection:'予備'}),tja);
 assert.equal(calm.title,'OBS のシーンコレクションを戻しますか？');
 assert.deepEqual(calm.lines,['OBS のシーンコレクションを『本番』に切り替えます。OBS がシーンを読み込み直すので、配信の画面が変わります。']);
 assert.equal(calm.linesClass,'');
 assert.equal(calm.focus,'yes');
 const live=backSpec(status('mismatch',{setting:'本番',collection:'予備',streaming:true}),tja);
 assert.equal(live.linesClass,'danger');
 assert.equal(live.focus,'no');
 assert.equal(live.yesLabel,'はい');
 assert.equal(live.noLabel,'いいえ');
});
test('the window of 「設定を変える」: the sentence of the spec in three lines',()=>{
 const spec=changeSpec(status('mismatch',{setting:'本番',collection:'予備'}),tja);
 assert.equal(spec.title,'設定のコレクションを変えますか？');
 assert.deepEqual(spec.lines,['設定の対象を『予備』に変えます。','待機シーンなどの設定は名前のまま残り、このコレクションのシーンに名前でつなぎます。見つからない名前は注意になります。','変えると自動の切替が動き始めます。']);
 assert.equal(spec.yesClass,'btn primary');
});
test('the dialog of a question shows the class of its lines (createAsk draws the spec.linesClass)',()=>{
 assert.match(read('app/confirm-dialog.js'),/linesClass:spec\.linesClass\|\|''/);
});

function fakeApp({settingsData={page_hashes:{settings:'h1'}},failOn={},status:st=status('mismatch',{setting:'本番',collection:'予備'}),answer=true}={}){
 const calls=[],events=[],asked=[];
 const store=createStore({status:st,collections:[],collectionCurrent:'',pick:'',collectionBusy:false,collectionError:''});
 const request=async(path,body,method)=>{
  calls.push({path,body,method});
  if(failOn[path]){const e=Error(failOn[path].message);e.code=failOn[path].code;e.fields=failOn[path].fields;throw e;}
  if(path==='obs/collections')return {current:'予備',collections:['予備','本番']};
  if(path==='settings'&&method==='PUT')return {ok:true,apply:'immediate'};
  if(path==='settings')return settingsData;
  return {ok:true};
 };
 const actions=createCollectionActions({request,ask:async spec=>{asked.push(spec);return answer;},get:store.get,update:store.update,t:tja,dispatch:(name,detail)=>events.push([name,detail])});
 return {calls,events,asked,store,actions};
}
test('「OBS を戻す」: asks first, then POSTs the name of the setting to /api/obs/collection; 「いいえ」 sends nothing',async()=>{
 const a=fakeApp();
 await a.actions.back(null);
 assert.equal(a.asked.length,1);
 assert.equal(a.asked[0].title,'OBS のシーンコレクションを戻しますか？');
 assert.deepEqual(a.calls,[{path:'obs/collection',body:{name:'本番'},method:undefined}]);
 assert.equal(a.store.get().collectionBusy,false);
 assert.equal(a.store.get().collectionError,'');
 const no=fakeApp({answer:false});
 await no.actions.back(null);
 assert.deepEqual(no.calls,[]);
});
test('「OBS を戻す」: the refusal of OBS or the server is written near the buttons (a name OBS does not have, a failure)',async()=>{
 for(const [code,message] of [['api.collection_missing','OBS に『本番』のコレクションがありません。'],['api.collection_failed','OBS のシーンコレクションの切替に失敗しました。'],['api.disconnected','OBS につながっていません。']]){
  const a=fakeApp({failOn:{'obs/collection':{code,message}}});
  await a.actions.back(null);
  assert.equal(a.store.get().collectionError,message,code);
  assert.equal(a.store.get().collectionBusy,false);
 }
});
test('「設定のコレクションを変える」: reads the hash, then saves obs.scene_collection of the settings page through the ordinary save (PUT /api/settings), and the other pages read again',async()=>{
 const a=fakeApp();
 await a.actions.change(null);
 assert.equal(a.asked.length,1);
 assert.equal(a.asked[0].title,'設定のコレクションを変えますか？');
 assert.deepEqual(a.calls,[
  {path:'settings',body:undefined,method:undefined},
  {path:'settings',body:{page:'settings',hash:'h1',values:{obs:{scene_collection:'予備'}},update_obs_input:false},method:'PUT'},
 ]);
 assert.deepEqual(a.events,[['keeper-settings-refresh','collection']]);
 const no=fakeApp({answer:false});
 await no.actions.change(null);
 assert.deepEqual(no.calls,[]);
});
test('「設定のコレクションを変える」: not offered and not sent when the name of OBS is not known; a refusal of the save is written',async()=>{
 const unknown=fakeApp({status:status('mismatch',{setting:'本番',collection:''})});
 await unknown.actions.change(null);
 assert.deepEqual(unknown.calls,[]);
 assert.deepEqual(unknown.asked,[]);
 const a=fakeApp({failOn:{settings:{code:'settings.hash_conflict',message:'ほかの画面で設定が変わりました'}}});
 a.calls.length=0;
 await a.actions.change(null);
 assert.equal(a.store.get().collectionError,'ほかの画面で設定が変わりました');
 assert.deepEqual(a.events,[]);
});
test('the first guide saves at once (no window): 「このコレクションにする」 saves the chosen name through the ordinary save; the list is read from /api/obs/collections',async()=>{
 const a=fakeApp({status:status('unset',{setting:'',collection:'予備'})});
 await a.actions.loadList();
 assert.deepEqual(a.calls,[{path:'obs/collections',body:undefined,method:undefined}]);
 assert.deepEqual(a.store.get().collections,['予備','本番']);
 assert.equal(a.store.get().collectionCurrent,'予備');
 a.calls.length=0;
 a.actions.choose('本番');
 await a.actions.pick();
 assert.deepEqual(a.asked,[]);
 assert.deepEqual(a.calls[1],{path:'settings',body:{page:'settings',hash:'h1',values:{obs:{scene_collection:'本番'}},update_obs_input:false},method:'PUT'});
 assert.equal(a.store.get().pick,'');
 assert.deepEqual(a.events,[['keeper-settings-refresh','collection']]);
 // without a choice the name in use is saved
 const b=fakeApp({status:status('unset',{setting:'',collection:'予備'})});
 await b.actions.loadList();
 await b.actions.pick();
 assert.equal(b.calls.at(-1).body.values.obs.scene_collection,'予備');
});
test('the list of the collections is read only while OBS is connected and the state is 未指定; a failed read leaves the list empty without an error',async()=>{
 const off=fakeApp({status:status('unset',{connected:false,setting:''})});
 await off.actions.loadList();
 assert.deepEqual(off.calls,[]);
 const failing=fakeApp({status:status('unset',{setting:''}),failOn:{'obs/collections':{code:'api.disconnected',message:'x'}}});
 await failing.actions.loadList();
 assert.deepEqual(failing.store.get().collections,[]);
 assert.equal(failing.store.get().collectionError,'');
});

test('the views: step 2 draws the select and the button; mismatch draws the two buttons; the notice is strong only for 未指定',()=>{
 const html=(strings,...values)=>strings.reduce((out,s,i)=>out+s+(i<values.length?render(values[i]):''),'');
 const render=v=>Array.isArray(v)?v.map(render).join(''):typeof v==='function'?'[fn]':v===undefined||v===null||v===false?'':String(v);
 const handlers={onSettings(){},onSelect(){},onPick(){},onBack(){},onChange(){}};
 const pick=guideView(html,guideModel({status:status('unset',{setting:'',collection:'本番'}),t:tja,collections:['予備','本番'],current:'本番'}),handlers);
 // lit-html attributes are not quoted: class=${...} is drawn as class=obs-guide collection-notice strong
 assert.match(pick,/class=obs-guide collection-notice strong role="status"/);
 assert.match(pick,/OBS のシーンコレクションを選んでください。/);
 assert.match(pick,/<option value=予備 \?selected=>/,'false draws nothing in this fake');
 assert.match(pick,/<option value=本番 \?selected=true>/);
 assert.match(pick,/このコレクションにする/);
 const bad=guideView(html,guideModel({status:status('mismatch',{setting:'本番',collection:'予備'}),t:tja}),handlers);
 assert.match(bad,/class=obs-guide collection-notice role="status"/);
 assert.ok(!/strong/.test(bad));
 assert.match(bad,/OBS を『本番』に戻す/);
 assert.match(bad,/設定のコレクションを『予備』に変える/);
 assert.equal(guideView(html,guideModel({status:status('match'),t:tja}),handlers),'');
 const old=guideView(html,guideModel({status:status('offline',{connected:false,password:false}),t:tja}),handlers);
 assert.match(old,/class=obs-guide role="status"/);
 assert.match(old,/OBS の設定を開く/);
});
test('the list of warnings drops the sentence that the notice already says, and keeps the others',()=>{
 const s=status('mismatch',{setting:'本番',collection:'予備'});
 const notice=tja('collection_mismatch_notice').replace('{current}','予備').replace('{setting}','本番');
 assert.deepEqual(visibleWarnings([notice,'別の注意'],s,tja),['別の注意']);
 const u=status('unset',{setting:''});
 assert.deepEqual(visibleWarnings([tja('collection_unset_notice'),'別の注意'],u,tja),['別の注意']);
 assert.deepEqual(visibleWarnings(['別の注意'],status('match'),tja),['別の注意']);
 assert.deepEqual(visibleWarnings([tja('collection_unset_notice')],status('match'),tja),[tja('collection_unset_notice')],'only while the notice is on top');
});

// ---- 7. the settings page ----
test('the collection field: a select while OBS is connected and the list is read, otherwise the typed name',()=>{
 assert.equal(collectionFieldMode(true,['A']),'select');
 assert.equal(collectionFieldMode(true,[]),'input');
 assert.equal(collectionFieldMode(false,['A']),'input');
 assert.equal(collectionFieldMode(false,[]),'input');
});
test('the options of the select: 未指定 first, the collections of OBS in its order, and a name that OBS does not have is kept and marked missing',()=>{
 let o=collectionOptions('B',['A','B','C'],tja);
 assert.deepEqual(o.options,[{value:'',label:'未指定',selected:false},{value:'A',label:'A',selected:false},{value:'B',label:'B',selected:true},{value:'C',label:'C',selected:false}]);
 assert.equal(o.missing,false);
 o=collectionOptions('',['A'],tja);
 assert.deepEqual(o.options.map(x=>x.selected),[true,false]);
 o=collectionOptions('Z',['A','B'],tja);
 assert.deepEqual(o.options.map(x=>x.value),['','A','B','Z']);
 assert.equal(o.options.at(-1).selected,true);
 assert.equal(o.missing,true);
});
test('the settings page: the field is drawn by collection-field, with the note under it; the list is read when OBS is connected',()=>{
 assert.match(settings,/collectionFieldMode\(s\.obs,s\.collections\)/);
 assert.match(settings,/collectionOptions\(value,s\.collections,t\)/);
 assert.match(settings,/async function loadCollections\(\)/);
 assert.match(settings,/t\('settings_collection_missing'\)/);
 assert.match(settings,/collections:\[\]/);
});
test('the window of a save that changes the target: the lines of the spec (4.6) and the result of the change (止まります / 動き始めます)',()=>{
 const payload={values:{obs:{scene_collection:'本番'}},page:'settings'};
 const preview={apply:'immediate',fields:[{path:'obs.scene_collection',apply:'immediate'}],warnings:[{Code:'settings.collection_starts',Values:{}}]};
 assert.deepEqual(collectionLines(preview,payload,tja),['設定の対象を『本番』に変えます。','待機シーンなどの設定は名前のまま残り、このコレクションのシーンに名前でつなぎます。見つからない名前は注意になります。','自動の切替が動き始めます。']);
 const stops={apply:'immediate',fields:[{path:'obs.scene_collection'}],warnings:[{Code:'settings.collection_stops',Values:{}}]};
 assert.deepEqual(collectionLines(stops,{values:{obs:{scene_collection:'予備'}}},tja).at(-1),'自動の切替が止まります。');
 // emptied: no sentence of the change, only the result
 assert.deepEqual(collectionLines(stops,{values:{obs:{scene_collection:''}}},tja),['自動の切替が止まります。']);
 // no change of the target: nothing; unknown codes and the warning of the LAN are not drawn here
 assert.deepEqual(collectionLines({apply:'immediate',fields:[{path:'log.keep_days'}],warnings:[]},payload,tja),[]);
 assert.deepEqual(collectionLines({fields:[{path:'obs.scene_collection'}],warnings:[{Code:'settings.admin_lan_close'}]},payload,tja).slice(2),[]);
 // an unconnected OBS gives no warning (SI-2): only the sentence of the change
 assert.equal(collectionLines({fields:[{path:'obs.scene_collection'}]},payload,tja).length,2);
 // the confirmation window of the settings page has them
 const lines=confirmationLines('save',payload,preview,false,tja,{});
 assert.ok(lines.includes('自動の切替が動き始めます。'));
 assert.ok(lines.includes('設定の対象を『本番』に変えます。'));
 assert.ok(lines.includes(tja('setting_scene_collection')),'the field is named in its list too');
});
test('the setting is named and explained on the settings page',()=>{
 assert.equal(tja('setting_scene_collection'),'シーンコレクション');
 assert.equal(ten('setting_scene_collection'),'Scene collection');
 assert.ok(tja('setting_scene_collection_help').includes('自動の切替'));
});

// ---- 8. the style and the book ----
test('the style: the grey item, the reason, the strong notice, and the buttons of the notice have rules',()=>{
 for(const selector of ['.collection-notice','.collection-notice.strong','.collection-actions','.nav-locked','.nav-reason'])assert.ok(css.includes(selector),selector);
});
test('the README of the admin page tells the gate',()=>{
 const readme=read('app/README.md');
 for(const word of ['collection-gate.js','collection-guide.js','collection-actions.js','collection-field.js'])assert.ok(readme.includes(word),word);
});
test('index.js imports this file (a test that is not imported is not counted)',()=>{
 const index=readFileSync(new URL('./index.js',import.meta.url),'utf8');
 assert.ok(index.includes("import './si-8.test.mjs';"));
});
