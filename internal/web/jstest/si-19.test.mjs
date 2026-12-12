// SI-19 (the fix of what the check on Windows found): (1) a long name in the buttons of the notice of the scene collection does not push the page wider;
// (2) the page of the settings reads them again in the background when the status says that the settings file has a newer version (settings_rev {boot, n}),
// so that the field of the standby scene follows a rename made in OBS. The decisions have no DOM; the real session runs over a fake body.
import {test} from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {createStore} from '../assets/app/store.js';
import {createSettingsSession} from '../assets/app/settings-session.js';
import {validRev,revNewer,revStale,createRevWatcher,MAX_REV_READS} from '../assets/app/settings-flow.js';
import {dirty} from '../assets/app/settings-state.js';
import {emptyFold} from '../assets/app/camera-fold.js';
import {optionKeys,sceneOptions} from '../assets/app/scene-field.js';
import {collectionOptions,keyedCollectionOptions} from '../assets/app/collection-field.js';

const dir=new URL('../assets/',import.meta.url);
const read=name=>readFileSync(new URL(name,dir),'utf8');
const ui={ja:JSON.parse(readFileSync(new URL('../../i18n/locales/ja.json',import.meta.url),'utf8')).ui};
const tja=key=>ui.ja[key];
const settingsSource=read('app/settings.js'),sessionSource=read('app/settings-session.js'),css=read('style.css');

// ---- the decisions ----
test('revNewer: another boot, or the same boot and a bigger n; nothing when either side has no version',()=>{
 const r=(boot,n)=>({boot,n});
 assert.equal(revNewer(r('a',2),r('a',1)),true);
 assert.equal(revNewer(r('a',1),r('a',1)),false);
 assert.equal(revNewer(r('a',1),r('a',2)),false,'an older status');
 assert.equal(revNewer(r('b',0),r('a',9)),true,'another boot is newer whatever n is');
 for(const none of [undefined,null,{},{boot:'a'},{n:1},'x',{boot:1,n:1},{boot:'a',n:'1'}]){
  assert.equal(revNewer(none,r('a',1)),false,JSON.stringify(none));
  assert.equal(revNewer(r('a',5),none),false,JSON.stringify(none));
 }
 assert.equal(validRev({boot:'',n:0}),true,'an App made without a boot still has a version');
});
test('revStale: only the same boot with a smaller n is overtaken; another boot is not',()=>{
 const r=(boot,n)=>({boot,n});
 assert.equal(revStale(r('a',1),r('a',2)),true);
 assert.equal(revStale(r('a',2),r('a',2)),false);
 assert.equal(revStale(r('a',3),r('a',2)),false);
 assert.equal(revStale(r('b',1),r('a',2)),false);
 assert.equal(revStale(undefined,r('a',2)),false);
 assert.equal(revStale(r('a',1),undefined),false);
});
test('createRevWatcher: only an answer that arrived and did not reach the version is counted (twice at most per version); the count starts again for the next version',()=>{
 const w=createRevWatcher(),held={boot:'a',n:1};
 assert.equal(MAX_REV_READS,2);
 assert.equal(w.wantRead(held),false,'no status yet');
 w.note(undefined);w.note({boot:3});
 assert.equal(w.wantRead(held),false,'a status without a version changes nothing');
 w.note({boot:'a',n:2});
 assert.equal(w.wantRead(held),true);
 assert.equal(w.wantRead(held),true,'asking does not count: a read that failed is not counted');
 w.answered({boot:'a',n:2});
 assert.equal(w.wantRead(held),true,'an answer that reached the version is not counted');
 w.answered(held);
 assert.equal(w.wantRead(held),true,'one answer that did not reach it: one more read');
 w.note({boot:'a',n:2});
 w.answered(held);
 assert.equal(w.wantRead(held),false,'two answers that did not reach it: no more');
 w.note({boot:'a',n:3});
 assert.equal(w.wantRead(held),true,'a newer version is read');
 assert.equal(w.wantRead({boot:'a',n:3}),false,'reached');
});

// ---- the session over a fake body ----
function deferred(){let resolve,reject;const promise=new Promise((a,b)=>{resolve=a;reject=b;});return {promise,resolve,reject};}
const wait=()=>new Promise(r=>setTimeout(r,0));
const locations={'obs.standby_scene':{page:'switching'},'obs.scene_fallbacks[].scene':{page:'switching'},'obs.scene_fallbacks[].fallback':{page:'switching'},'on_stream_start.scene':{page:'switching'},'on_stream_start.enabled':{page:'switching'}};
// The body: config.yaml is server.standby / server.start, written by a save (PUT) or by a rename (server.rename). rev:false is an older body that sends no version.
function rig({rev=true}={}){
 const server={boot:'b1',n:1,standby:'待機A',start:'',rev,gets:0,puts:[],failNext:0,freeze:null};
 const holds=[];
 const snapshot=()=>({values:{obs:{standby_scene:server.standby,scene_fallbacks:[]},on_stream_start:{enabled:false,scene:server.start}},local:true,apply_modes:{},field_locations:locations,page_hashes:{switching:'h:'+server.standby+'|'+server.start},...(server.rev?{settings_rev:{boot:server.boot,n:server.n}}:{})});
 const store=createStore({data:null,values:null,baseline:'',notice:'',noticeNetwork:false,errors:{},removedCameraIDs:[],removedRows:{},scenes:[],applyNotice:'',closingNotice:'',busy:false,preview:null,payload:null,action:'',usage:null,updateOBS:false,carryErrors:false,fold:emptyFold(),streaming:false,obs:false,closing:''});
 const sent=[],shown=[],failures=[],calls={done:[],after:[],events:[]};let dialogOpen=false;
 const request=(path,body,method)=>{
  sent.push({path,method:method||(body===undefined?'GET':'POST')});
  if(path==='settings'&&method==='PUT'){
   server.puts.push(body);
   // the body checks the hash and writes the file when the request comes; the answer can be late (a hold)
   let result;
   if(body.hash!=='h:'+server.standby+'|'+server.start)result=Promise.reject(Object.assign(Error('conflict'),{code:'settings.hash_conflict',status:409}));
   else{server.standby=body.values.obs.standby_scene;server.start=body.values.on_stream_start.scene;server.n++;result=Promise.resolve({ok:true,apply:'immediate'});}
   result.catch(()=>{});
   const h=holds.find(x=>x.kind==='PUT'&&!x.used);
   if(h){h.used=true;return h.gate.promise.then(()=>result);}
   return result;
  }
  if(path==='settings'){
   server.gets++;
   if(server.failNext>0){server.failNext--;return Promise.reject(Object.assign(Error('down'),{network:true}));}
   const snap=server.freeze?structuredClone(server.freeze):snapshot(),h=holds.find(x=>x.kind==='GET'&&!x.used);
   if(h){h.used=true;return h.gate.promise.then(()=>snap);}
   return Promise.resolve(snap);
  }
  if(path==='settings/preview')return Promise.resolve({fields:[{path:'obs.standby_scene'}],apply:'immediate'});
  return Promise.resolve({});
 };
 const dialog={close(){dialogOpen=false;}};
 const session=createSettingsSession({page:'switching',t:tja,request,get:store.get,update:store.update,dialog,showConfirm:()=>{dialogOpen=true;shown.push(1);},specOf:()=>({title:'',lines:[]}),failure:e=>failures.push(e),
  done:text=>calls.done.push(text),afterSave:()=>calls.after.push(1),dispatch:name=>calls.events.push(name)});
 return {
  server,store,session,sent,shown,failures,calls,snapshot,
  get dialogOpen(){return dialogOpen;},
  holdNext(kind){const h={kind,gate:deferred(),used:false};holds.push(h);return h.gate;},
  // what the status carries
  rev:()=>server.rev?{boot:server.boot,n:server.n}:undefined,
  // a rename made in OBS: the file is written, the version goes up, the status says so
  rename(name){server.standby=name;server.n++;session.noteRev(this.rev());},
  edit(path,value){store.update(s=>{const keys=path.split('.'),key=keys.pop();let o=s.values;for(const k of keys)o=o[k];o[key]=value;});},
  // a body whose answers are the old file from now on (an answer that was taken before)
  freezeNow(){server.freeze=snapshot();},
  gets:()=>sent.filter(x=>x.path==='settings'&&x.method==='GET').length,
  standby:()=>store.get().values?.obs.standby_scene,
  heldRev:()=>store.get().data?.settings_rev,
 };
}
const settle=async()=>{for(let i=0;i<6;i++)await wait();};

test('a newer version of the status makes one read in the background: the field of the standby scene follows, the draft of another field stays',async()=>{
 const a=rig();
 await a.session.load();
 assert.equal(a.standby(),'待機A');
 assert.deepEqual(a.heldRev(),{boot:'b1',n:1});
 a.edit('on_stream_start.scene','開始');
 assert.equal(dirty(a.store.get()),true);
 a.rename('待機B');
 await settle();
 assert.equal(a.gets(),2,'one more read');
 assert.equal(a.standby(),'待機B');
 assert.equal(a.store.get().values.on_stream_start.scene,'開始','the draft of the other field is kept');
 assert.equal(dirty(a.store.get()),true);
 assert.equal(a.store.get().notice,'','nothing was in conflict');
 assert.deepEqual(a.heldRev(),{boot:'b1',n:2});
 // the same status again (every status of the body carries it) reads nothing
 for(let i=0;i<5;i++)a.session.noteRev(a.rev());
 await settle();
 assert.equal(a.gets(),2);
});
test('a rename of the field that the person edited is told as a conflict (rebaseDraft as it is): the new name comes, the draft of that field goes',async()=>{
 const a=rig();
 await a.session.load();
 a.edit('obs.standby_scene','自分の待機');
 a.rename('待機B');
 await settle();
 assert.equal(a.standby(),'待機B');
 assert.ok(a.store.get().notice.startsWith(tja('settings_conflicts')),a.store.get().notice);
 assert.equal(dirty(a.store.get()),false,'nothing else was drafted');
});
test('no read: the same or an older version, no data yet, a status without a version, data without a version (an older body)',async()=>{
 const a=rig();
 a.session.noteRev({boot:'b1',n:5});
 await settle();
 assert.equal(a.gets(),0,'the page that is not opened yet reads nothing (opening reads)');
 a.server.n=5;
 await a.session.load();
 assert.equal(a.gets(),1,'the version that was told before is the one of the open read: no second read');
 for(const rev of [{boot:'b1',n:5},{boot:'b1',n:4},{boot:'b1',n:0},undefined,null,{}]){a.session.noteRev(rev);await settle();}
 assert.equal(a.gets(),1);
 const old=rig({rev:false});
 await old.session.load();
 old.session.noteRev({boot:'b1',n:9});
 await settle();
 assert.equal(old.gets(),1,'data without a version cannot be compared: as before');
 const none=rig({rev:false});
 await none.session.load();
 none.rename('x');
 await settle();
 assert.equal(none.gets(),1,'a body that sends no version at all: as before');
 assert.equal(none.standby(),'待機A');
});
test('a version told while the open read is on its way is looked at when that read is done',async()=>{
 const a=rig();
 const gate=a.holdNext('GET');
 const opening=a.session.load();
 a.rename('待機B');
 await settle();
 assert.equal(a.gets(),1,'a read is on its way: no second one now');
 gate.resolve();
 await opening;await settle();
 // the open read was taken before the rename (n:1): one more read follows
 assert.equal(a.gets(),2);
 assert.equal(a.standby(),'待機B');
 assert.deepEqual(a.heldRev(),{boot:'b1',n:2});
});
test('a rename that comes while the background read is on its way: one more read, then it stops',async()=>{
 const a=rig();
 await a.session.load();
 const gate=a.holdNext('GET');
 a.rename('待機B');
 await settle();
 assert.equal(a.gets(),2,'the read that waits');
 a.rename('待機C');
 await settle();
 assert.equal(a.gets(),2,'the second rename does not start a read while one is on its way');
 gate.resolve();
 await settle();
 assert.equal(a.gets(),3,'the answer (n:2) is older than the status (n:3): read once more');
 assert.equal(a.standby(),'待機C');
 assert.deepEqual(a.heldRev(),{boot:'b1',n:3});
 await settle();
 assert.equal(a.gets(),3);
});
test('an answer that is older than what the page holds is dropped (a read that another read overtook)',async()=>{
 const a=rig();
 await a.session.load();
 const gate=a.holdNext('GET');
 a.rename('待機B');          // the background read (it will answer n:2, late)
 await settle();
 a.server.standby='待機C';a.server.n++;   // another rename, then a read that the person asked for
 const asked=await a.session.load();
 assert.equal(asked,true);
 assert.equal(a.standby(),'待機C');
 gate.resolve();
 await settle();
 assert.equal(a.standby(),'待機C','the late n:2 did not come back');
 assert.deepEqual(a.heldRev(),{boot:'b1',n:3});
});
test('another boot is read once; a boot that the read never reaches is not read again by every status',async()=>{
 const a=rig();
 await a.session.load();
 // the body was started again: a new boot, the file is the same
 a.server.boot='b2';
 a.session.noteRev({boot:'b2',n:1});
 await settle();
 assert.equal(a.gets(),2);
 assert.deepEqual(a.heldRev(),{boot:'b2',n:1});
 for(let i=0;i<10;i++)a.session.noteRev({boot:'b2',n:1});
 await settle();
 assert.equal(a.gets(),2,'reached: no more reads');
 // a status whose boot the read never sees: two reads for it, and then nothing, however many statuses come
 const b=rig();
 await b.session.load();
 for(let i=0;i<20;i++){b.session.noteRev({boot:'ghost',n:1});await settle();}
 assert.equal(b.gets(),1+MAX_REV_READS);
});
test('a version that the file never reaches (the status is ahead of the answers) is read twice and then left alone, and says nothing',async()=>{
 const a=rig();
 await a.session.load();
 a.session.noteRev({boot:'b1',n:2});
 await settle();
 assert.equal(a.gets(),1+MAX_REV_READS);
 for(let i=0;i<10;i++)a.session.noteRev({boot:'b1',n:2});
 await settle();
 assert.equal(a.gets(),1+MAX_REV_READS);
 assert.deepEqual(a.failures,[]);
 assert.equal(a.store.get().notice,'');
});
test('the gate: a read in the background that was asked before the close is dropped, nothing of the draft comes back, and the page is read again at the version of now',async()=>{
 const a=rig();
 await a.session.load();
 a.edit('on_stream_start.scene','開始');
 const gate=a.holdNext('GET');
 a.rename('待機B');
 await settle();
 const reading=a.session.discard();
 assert.equal(a.store.get().data,null);
 assert.equal(dirty(a.store.get()),false);
 await reading;
 assert.equal(a.standby(),'待機B');
 assert.equal(a.store.get().values.on_stream_start.scene,'','the draft is gone');
 gate.resolve();
 await settle();
 assert.equal(a.store.get().values.on_stream_start.scene,'');
 assert.deepEqual(a.heldRev(),{boot:'b1',n:2});
 assert.equal(a.gets(),3,'open, the background read, the read of the close; no more');
});
test('a save of the person: the status with the new version comes before the answer of the PUT and the read that it starts answers after the save is done: the result is the same as without it',async()=>{
 const a=rig();
 await a.session.load();
 a.edit('obs.standby_scene','待機B');
 await a.session.preview('save',undefined,null);
 await wait();
 assert.equal(a.shown.length,1);
 const put=a.holdNext('PUT'),late=a.holdNext('GET');
 const accepting=a.session.accept();
 await settle();
 assert.equal(a.server.n,2,'the body wrote the file');
 a.session.noteRev(a.rev());
 await settle();
 assert.equal(a.gets(),2,'the read of the status is on its way (held)');
 assert.equal(a.dialogOpen,true,'the window waits for the answer');
 put.resolve();
 await accepting;
 await settle();
 assert.equal(a.gets(),3,'the read after the save');
 assert.equal(a.store.get().notice,tja('settings_applied'));
 assert.equal(dirty(a.store.get()),false,'no draft');
 assert.equal(a.dialogOpen,false);
 assert.equal(a.store.get().busy,false);
 assert.deepEqual(a.failures,[]);
 assert.deepEqual(a.calls.done,[tja('settings_applied')]);
 assert.deepEqual(a.calls.after,[1]);
 late.resolve();      // the answer of the read of the status, late (it holds n:2 as the other one does)
 await settle();
 assert.equal(a.store.get().notice,tja('settings_applied'),'the late answer does not take the notice away');
 assert.equal(dirty(a.store.get()),false);
 assert.equal(a.standby(),'待機B');
 assert.equal(a.gets(),3,'and nothing more');
});
test('a save of the person: the status comes and its read answers before the answer of the PUT: no draft is left, no notice is made, the window and the final notice are right',async()=>{
 const a=rig();
 await a.session.load();
 a.edit('obs.standby_scene','待機B');
 await a.session.preview('save',undefined,null);
 await wait();
 const put=a.holdNext('PUT');
 const accepting=a.session.accept();
 await settle();
 a.session.noteRev(a.rev());
 await settle();
 assert.equal(a.gets(),2);
 assert.equal(dirty(a.store.get()),false,'the draft is the saved value: nothing is left of it');
 assert.equal(a.store.get().notice,'','the rebase said nothing');
 assert.equal(a.dialogOpen,true);
 assert.equal(a.store.get().busy,true);
 put.resolve();
 await accepting;
 await settle();
 assert.equal(a.dialogOpen,false);
 assert.equal(a.store.get().busy,false);
 assert.equal(a.store.get().notice,tja('settings_applied'));
 assert.equal(dirty(a.store.get()),false);
 assert.deepEqual(a.failures,[]);
 assert.equal(a.gets(),3);
});
test('a rename while the window of the save is open: the window stays, the save is stopped by the hash (409), as before',async()=>{
 const a=rig();
 await a.session.load();
 a.edit('on_stream_start.scene','開始');
 await a.session.preview('save',undefined,null);
 await wait();
 assert.equal(a.dialogOpen,true);
 const payloadBefore=a.store.get().payload;
 a.rename('待機B');
 await settle();
 assert.equal(a.standby(),'待機B');
 assert.equal(a.dialogOpen,true,'the window is not closed or redrawn by the read');
 assert.deepEqual(a.store.get().payload,payloadBefore);
 assert.equal(a.store.get().preview.apply,'immediate');
 await a.session.accept();
 await settle();
 assert.equal(a.server.puts.length,1);
 assert.equal(a.server.puts[0].hash,payloadBefore.hash,'the hash of the page that the window was made from');
 assert.equal(a.failures.length,1);
 assert.equal(a.failures[0].code,'settings.hash_conflict');
 assert.equal(a.server.standby,'待機B','the rename was not overwritten');
 assert.equal(a.store.get().busy,false);
});


// ---- a read that fails is not counted, and nothing is read again right after it ----
test('a read that fails is not counted and is not tried again at once: the next status of the same version reads again, one read for each status',async()=>{
 const a=rig();
 await a.session.load();
 a.server.failNext=1;
 a.rename('待機B');
 await settle();
 assert.equal(a.gets(),2,'one read, which failed; no second one right after it');
 assert.equal(a.standby(),'待機A');
 assert.deepEqual(a.failures,[],'a read in the background says nothing');
 a.session.noteRev(a.rev());      // the same version again (the next status)
 await settle();
 assert.equal(a.gets(),3);
 assert.equal(a.standby(),'待機B');
 assert.deepEqual(a.heldRev(),{boot:'b1',n:2});
});
test('failures that go on: one read for each status, however many, and the first status after the body is back reads the new values',async()=>{
 const a=rig();
 await a.session.load();
 a.server.failNext=1000;
 a.rename('待機B');
 await settle();
 for(let i=0;i<6;i++){a.session.noteRev(a.rev());await settle();}
 assert.equal(a.gets(),1+7,'the first status and six more: seven reads');
 a.server.failNext=0;
 a.session.noteRev(a.rev());
 await settle();
 assert.equal(a.standby(),'待機B');
 assert.equal(a.gets(),1+8);
 for(let i=0;i<3;i++){a.session.noteRev(a.rev());await settle();}
 assert.equal(a.gets(),1+8,'reached: nothing more');
});
test('a read that was dropped because the page was closed meanwhile counts as neither a failure nor an answer',async()=>{
 const a=rig();
 await a.session.load();
 a.server.freeze=null;
 const gate=a.holdNext('GET');
 a.session.noteRev({boot:'ghost',n:1});   // read 1, held
 await settle();
 assert.equal(a.gets(),2);
 await a.session.discard();              // the page is read again by the close
 const before=a.gets();
 gate.resolve();
 await settle();
 assert.equal(a.gets(),before,'the dropped answer starts nothing');
});

// ---- a read that the person asked for, and an answer that is older than what the page holds ----
test('a read that the person asked for, answered late with an older file, does not put the older values back: it reads once more and uses that',async()=>{
 const a=rig();
 await a.session.load();
 const gate=a.holdNext('GET');
 const asked=a.session.load();           // asked at n:1, answers late
 await settle();
 a.rename('待機B');
 await a.session.load();                  // another read: n:2
 assert.equal(a.standby(),'待機B');
 const shown=[];
 a.store.subscribe(st=>shown.push(st.values?.obs.standby_scene));
 gate.resolve();
 const result=await asked;
 await settle();
 assert.ok(!shown.includes('待機A'),'the older name was never on the page again: '+shown.join());
 assert.equal(result,true,'the read that came again is used');
 assert.equal(a.standby(),'待機B','the older values did not come back');
 assert.deepEqual(a.heldRev(),{boot:'b1',n:2});
 assert.equal(a.gets(),1+1+1+1,'open, the late one, the other one, and one more read');
});
test('an answer that is older twice is not put in: false, the page and the draft stay as they are',async()=>{
 const a=rig();
 await a.session.load();
 const old=a.snapshot();                  // the file of n:1
 a.rename('待機B');
 await settle();                          // the page holds n:2
 assert.deepEqual(a.heldRev(),{boot:'b1',n:2});
 a.edit('on_stream_start.scene','開始');
 a.server.freeze=old;                     // the answers are the file of n:1 from now on
 const before=a.gets();
 const result=await a.session.load();
 assert.equal(result,false);
 assert.equal(a.gets(),before+2,'asked, and once more; no third');
 assert.equal(a.standby(),'待機B');
 assert.equal(a.store.get().values.on_stream_start.scene,'開始','the draft is still there');
 assert.deepEqual(a.heldRev(),{boot:'b1',n:2});
 assert.deepEqual(a.failures,[]);
});
test('another boot: an answer of a request that was made before the one that is in the page is older, and a request that was made after it is newer',async()=>{
 const a=rig();
 await a.session.load();
 const gate=a.holdNext('GET');
 const first=a.session.load();            // asked first, answers b1 late
 await settle();
 a.server.boot='b2';a.server.n=1;a.server.standby='待機N';
 await a.session.load();                  // asked second: b2, in the page
 assert.deepEqual(a.heldRev(),{boot:'b2',n:1});
 gate.resolve();
 await first;await settle();
 assert.deepEqual(a.heldRev(),{boot:'b2',n:1},'the b1 answer of the older request was not used');
 assert.equal(a.standby(),'待機N');
 // a request that is made after the one in the page and answers another boot is the new one
 a.server.boot='b3';
 await a.session.load();
 assert.deepEqual(a.heldRev(),{boot:'b3',n:1});
});
test('the answers without a version are taken as before, in whatever order they come',async()=>{
 const a=rig({rev:false});
 await a.session.load();
 const gate=a.holdNext('GET');
 const late=a.session.load();
 await settle();
 a.server.standby='待機B';
 await a.session.load();
 assert.equal(a.standby(),'待機B');
 gate.resolve();
 assert.equal(await late,true);
 assert.equal(a.standby(),'待機A','as before: the answer is put in');
 assert.equal(a.gets(),3,'no read again for it');
});
test('the read after a save: an answer that is older than the page does not leave the page busy or take the notice away',async()=>{
 const a=rig();
 await a.session.load();
 const old=a.snapshot();
 a.rename('待機B');
 await settle();                          // the page holds n:2
 assert.deepEqual(a.heldRev(),{boot:'b1',n:2});
 a.edit('obs.standby_scene','待機C');
 await a.session.preview('save',undefined,null);
 await wait();
 a.server.freeze=old;                     // the read after the save answers the file of n:1, twice
 await a.session.accept();
 await settle();
 assert.equal(a.server.n,3,'the save was written');
 assert.equal(a.store.get().busy,false);
 assert.equal(a.dialogOpen,false);
 assert.equal(a.store.get().notice,tja('settings_applied'));
 assert.deepEqual(a.failures,[]);
 assert.equal(a.standby(),'待機C','the page was not put back to the older file (the save kept it)');
});
test('a save that restarts the app: the status that reloads after the apply and the version come in the same status, and one read is made',async()=>{
 // settings.js: reloadAfterApply starts load(true) and then session.noteRev(status.settings_rev) in the same handler
 const a=rig();
 await a.session.load();
 a.rename('待機B');
 await settle();
 const before=a.gets();
 a.server.standby='待機C';a.server.n++;
 const reading=a.session.load(true);
 a.session.noteRev(a.rev());
 await reading;await settle();
 assert.equal(a.gets(),before+1,'the read of the apply is the read of the version');
 assert.equal(a.standby(),'待機C');
 // the same, with an answer that is older than the status: one more read, and no more
 const gate=a.holdNext('GET');
 a.server.standby='待機D';a.server.n++;
 const r2=a.session.load(true);
 a.server.standby='待機E';a.server.n++;
 a.session.noteRev(a.rev());
 gate.resolve();
 await r2;await settle();
 assert.equal(a.gets(),before+1+2);
 assert.equal(a.standby(),'待機E');
});
test('the password is made again (the page reads, then asks) and the version goes up in between: no stuck state, the page ends at the new version',async()=>{
 // settings.js: if(await load())preview('regenerate',{target},opener)
 const a=rig();
 await a.session.load();
 const gate=a.holdNext('GET');
 const regenerate=(async()=>{if(await a.session.load())await a.session.preview('regenerate',{target:'admin'},null);})();
 await settle();
 a.rename('待機B');                       // the version goes up while the read is on its way
 gate.resolve();
 await regenerate;await settle();
 assert.equal(a.store.get().busy,false);
 assert.deepEqual(a.heldRev(),{boot:'b1',n:2});
 assert.equal(a.standby(),'待機B');
 assert.equal(a.shown.length,1,'the window of the password was opened once');
 assert.deepEqual(a.failures,[]);
});

// ---- the options of a select: a key for each, so that a changed name is a new option ----
test('optionKeys: the same kind and name get the same key, a second one of the same name gets another, and a kind that changes changes the key',()=>{
 const keys=entries=>optionKeys(entries).map(e=>e.key);
 assert.deepEqual(keys([{kind:'scene',name:'A'},{kind:'scene',name:'B'}]),keys([{kind:'scene',name:'A'},{kind:'scene',name:'B'}]));
 const dup=keys([{kind:'scene',name:'Live'},{kind:'scene',name:'Live'},{kind:'scene',name:'Live'}]);
 assert.equal(new Set(dup).size,3,'duplicated names: no key twice');
 assert.equal(keys([{kind:'scene',name:'Live'}])[0],dup[0],'the first one keeps the plain key');
 assert.notEqual(keys([{kind:'missing',name:'X'}])[0],keys([{kind:'scene',name:'X'}])[0]);
 // names that would run together if the key were joined badly
 assert.equal(new Set(keys([{kind:'scene',name:'a'},{kind:'scene',name:'a\u00001'}])).size,2);
});
const names=list=>list.map(n=>({name:n}));
test('sceneOptions: missing A to missing B changes the key, a missing name that enters the list becomes a listed option, the placeholder goes when a value is chosen',()=>{
 const key=(value,list)=>sceneOptions(value,names(list)).map(o=>o.key);
 const A=key('A',['Live']),B=key('B',['Live']);
 assert.equal(A.length,2);
 assert.notEqual(A[0],B[0],'missing A and missing B are different options');
 assert.equal(A[1],B[1],'the listed option keeps its key');
 const before=sceneOptions('X',names(['Live'])),after=sceneOptions('X',names(['X','Live']));
 assert.equal(before[0].kind,'missing');
 assert.deepEqual(after.map(o=>o.kind),['scene','scene']);
 assert.ok(!after.some(o=>o.key===before[0].key),'it is a new option, not the old one with another place');
 assert.deepEqual(sceneOptions('',names(['Live'])).map(o=>o.kind),['choose','scene']);
 assert.deepEqual(sceneOptions('Live',names(['Live'])).map(o=>o.kind),['scene']);
 assert.equal(new Set(key('Live',['Live','Live','Cam'])).size,3);
 assert.deepEqual(sceneOptions('A',names(['A','B'])).map(o=>o.name),['A','B']);
});
test('keyedCollectionOptions: the unset option, the listed ones and the missing one have keys, and the missing one is another key when its name changes',()=>{
 const keys=(value,list)=>{const o=collectionOptions(value,list,tja);return keyedCollectionOptions(o).map(x=>x.key);};
 const a=keys('Z',['A','B']),b=keys('Y',['A','B']);
 assert.equal(a.length,4);
 assert.notEqual(a[3],b[3]);
 assert.deepEqual(a.slice(0,3),b.slice(0,3));
 assert.equal(new Set(keys('',['A','A','B'])).size,4,'a name twice');
 const listed=keys('Z',['A','B','Z']);
 assert.ok(!listed.includes(a[3]),'a missing name that OBS now has is a new option');
 const o=keyedCollectionOptions(collectionOptions('B',['A','B'],tja));
 assert.deepEqual(o.map(x=>[x.value,x.label,x.selected]),[['','未指定',false],['A','A',false],['B','B',true]]);
});
test('the wiring: the options of the scene field and of the collection field are one repeat each, with the keys; the fixed choices are not changed',()=>{
 assert.match(settingsSource,/repeat\(sceneOptions\(value,s\.scenes\),o=>o\.key,/);
 assert.match(settingsSource,/repeat\(keyedCollectionOptions\(collectionPick\),o=>o\.key,/);
 assert.ok(!/s\.scenes\.map\(x=>html`<option/.test(settingsSource));
 assert.ok(!/collectionPick\.options\.map\(/.test(settingsSource));
 assert.match(settingsSource,/choices\.map\(v=>html`<option value=\$\{v\} \?selected=\$\{v===value\}>\$\{t\('setting_option_'\+v\)\}<\/option>`\)/);
});

// ---- the wiring of the real files ----
test('the wiring: settings.js tells the session the version of every status after what it did before; the session reads it again in the background',()=>{
 assert.match(settingsSource,/window\.addEventListener\('keeper-status',e=>\{[^\n]*reloadAfterApply\(previous,key,status\)[^\n]*session\.noteRev\(status\.settings_rev\);\}\);/);
 assert.match(settingsSource,/const \{load,accept,discard\}=session/);
 assert.match(sessionSource,/createRevWatcher\(\)/);
 assert.match(sessionSource,/if\(held&&revs\.wantRead\(held\.settings_rev\)\)load\(true\);/);
 assert.match(sessionSource,/if\(revStale\(data\.settings_rev,get\(\)\.data\?\.settings_rev,ask,heldAsk\)\)return 'stale';/);
 assert.match(sessionSource,/if\(result==='stale'&&!background\)result=await attempt\(false,mine\);/);
 assert.match(sessionSource,/if\(result==='put'\|\|result==='stale'\)\{revs\.answered\(get\(\)\.data\?\.settings_rev\);checkRev\(\);\}/);
 // nothing of the other paths changed: the refresh events and the apply still read as before, the version never replaces them
 assert.match(settingsSource,/window\.addEventListener\('keeper-settings-refresh',e=>\{if\(e\.detail===page\)return;load\(true\);\}\);/);
});
test('the three pages mount the same code (cameras, switching and settings read the version the same way)',()=>{
 const main=read('app/main.js');
 for(const page of ["mountSettings(t,request)","mountSettings(t,request,'cameras')","mountSettings(t,request,'switching')"])assert.ok(main.includes(page),page);
});

// ---- the CSS: a long name in the buttons of the notice ----
const rules=[...css.replace(/\/\*[^]*?\*\//g,'').matchAll(/([^{}]+)\{([^{}]*)\}/g)].map((m,i)=>({selector:m[1].replace(/\s+/g,' ').trim(),body:m[2],index:i}));
const ruleOf=selector=>rules.filter(r=>r.selector===selector);
test('CSS: the buttons of the collection notice shrink and wrap inside the page, and the later rule beats `.obs-guide .btn { flex: none }`; the guide button of the password stays as it was',()=>{
 const guide=ruleOf('.obs-guide .btn'),actions=ruleOf('.collection-actions .btn');
 assert.equal(guide.length,1);
 assert.match(guide[0].body,/flex:\s*none/,'the button of the password guide is not changed');
 assert.equal(actions.length,1);
 assert.match(actions[0].body,/flex:\s*0 1 auto/);
 assert.match(actions[0].body,/min-width:\s*0/);
 assert.match(actions[0].body,/max-width:\s*100%/);
 assert.ok(actions[0].index>guide[0].index,'the same specificity: the later one wins');
 // the box that holds them can shrink too, and so can the choice field of step 2
 assert.match(ruleOf('.collection-actions')[0].body,/min-width:\s*0/);
 assert.match(ruleOf('.collection-actions select')[0].body,/max-width:\s*100%/);
 // the sentences and the lines of the windows hold the names: they break anywhere in a name that has no space
 assert.match(ruleOf('.obs-guide.collection-notice p')[0].body,/overflow-wrap:\s*anywhere/);
 assert.match(ruleOf('.confirm-lines p')[0].body,/overflow-wrap:\s*anywhere/);
});
