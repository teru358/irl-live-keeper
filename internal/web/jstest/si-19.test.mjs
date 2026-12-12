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
test('createRevWatcher: a read for a newer version is wanted at most twice per version, and the count starts again for the next version',()=>{
 const w=createRevWatcher(),held={boot:'a',n:1};
 assert.equal(MAX_REV_READS,2);
 assert.equal(w.wantRead(held),false,'no status yet');
 w.note(undefined);w.note({boot:3});
 assert.equal(w.wantRead(held),false,'a status without a version changes nothing');
 w.note({boot:'a',n:2});
 assert.equal(w.wantRead(held),true);
 w.note({boot:'a',n:2});
 assert.equal(w.wantRead(held),true,'the same version again is the same count: the second read');
 w.note({boot:'a',n:2});
 assert.equal(w.wantRead(held),false,'no third read for one version');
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
 const server={boot:'b1',n:1,standby:'待機A',start:'',rev,gets:0,puts:[]};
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
   const snap=snapshot(),h=holds.find(x=>x.kind==='GET'&&!x.used);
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
  server,store,session,sent,shown,failures,calls,
  get dialogOpen(){return dialogOpen;},
  holdNext(kind){const h={kind,gate:deferred(),used:false};holds.push(h);return h.gate;},
  // what the status carries
  rev:()=>server.rev?{boot:server.boot,n:server.n}:undefined,
  // a rename made in OBS: the file is written, the version goes up, the status says so
  rename(name){server.standby=name;server.n++;session.noteRev(this.rev());},
  edit(path,value){store.update(s=>{const keys=path.split('.'),key=keys.pop();let o=s.values;for(const k of keys)o=o[k];o[key]=value;});},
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

// ---- the wiring of the real files ----
test('the wiring: settings.js tells the session the version of every status after what it did before; the session reads it again in the background',()=>{
 assert.match(settingsSource,/window\.addEventListener\('keeper-status',e=>\{[^\n]*reloadAfterApply\(previous,key,status\)[^\n]*session\.noteRev\(status\.settings_rev\);\}\);/);
 assert.match(settingsSource,/const \{load,accept,discard\}=session/);
 assert.match(sessionSource,/createRevWatcher\(\)/);
 assert.match(sessionSource,/if\(held&&revs\.wantRead\(held\.settings_rev\)\)load\(true\);/);
 assert.match(sessionSource,/if\(background&&revStale\(data\.settings_rev,get\(\)\.data\?\.settings_rev\)\)return false;/);
 assert.match(sessionSource,/finally\{reading--;checkRev\(\);\}/);
 // nothing of the other paths changed: the refresh events and the apply still read as before, the version never replaces them
 assert.match(settingsSource,/window\.addEventListener\('keeper-settings-refresh',e=>\{if\(e\.detail===page\)return;load\(true\);\}\);/);
});
test('the wiring: the options of the scene field are keyed by the name, so that a renamed scene is a new option and the select shows it (an option that keeps its place with a new name left the select empty)',()=>{
 assert.match(settingsSource,/\$\{repeat\(s\.scenes,x=>x\.name,x=>html`<option value=\$\{x\.name\} \?selected=\$\{value===x\.name\}>\$\{x\.name\}<\/option>`\)\}<\/select>/);
 assert.ok(!/s\.scenes\.map\(x=>html`<option value=\$\{x\.name\} \?selected/.test(settingsSource));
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
