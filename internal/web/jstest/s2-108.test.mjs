// S2-108 (spec v0.50, chapter 14, 「v0.50 の決め」): the review after the zip of the alpha was tried on Windows.
import {test} from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {shownPort,canonStream,canonValues,PUBLISH_PORTS} from '../assets/app/ports.js';
import {dirty,groups,fieldGroup,leafGroup,restartMarked} from '../assets/app/settings-state.js';
import {commonUnsaved} from '../assets/app/camera-fold.js';
import {barSticky,saveBar} from '../assets/app/save-bar.js';
import {finishAccept,barClosing,createBarCloser,restartSaveDone,SAVED_BAR_MS,BAR_FADE_MS} from '../assets/app/settings-flow.js';
import {testChoiceKey} from '../assets/app/sources-state.js';

const dir=new URL('../assets/',import.meta.url);
const read=name=>readFileSync(new URL(name,dir),'utf8');
const locale=lang=>JSON.parse(readFileSync(new URL('../../i18n/locales/'+lang+'.json',import.meta.url),'utf8')).ui;
const ui={ja:locale('ja'),en:locale('en')};
const tja=key=>ui.ja[key],ten=key=>ui.en[key];
function fakeHTML(){
 const text=v=>Array.isArray(v)?v.map(text).join(''):v&&typeof v==='object'?v.parts.map((p,i)=>p+(i<v.values.length?text(v.values[i]):'')).join(''):typeof v==='function'?'<fn>':v===undefined||v===null||v===false?'':String(v);
 return {html:(parts,...values)=>({parts:[...parts],values}),text};
}
// The field locations as the server sends them (internal/settings/pages.go).
const locations={
 'language':{page:'settings',group:'other'},'admin.port':{page:'settings',group:'admin'},'admin.lan':{page:'settings',group:'admin'},'admin.password':{page:'settings',group:'admin'},
 'mediamtx.binary':{page:'settings',group:'mediamtx'},'mediamtx.rtmp_port':{page:'settings',group:'mediamtx'},'mediamtx.srt_port':{page:'settings',group:'mediamtx'},
 'mediamtx.rtmp_enabled':{page:'cameras',group:'common'},'stream.publish_host':{page:'cameras',group:'common'},'stream.publish_rtmp_port':{page:'cameras',group:'common'},
 'stream.read_user':{page:'settings',group:'obs'},'stream.read_pass':{page:'settings',group:'obs'},'stream.obs_read_host':{page:'settings',group:'obs'},
 'obs.host':{page:'settings',group:'obs'},'obs.port':{page:'settings',group:'obs'},'obs.password':{page:'settings',group:'obs'},
 'obs.standby_scene':{page:'settings',group:'standby'},'obs.scene_fallbacks[].scene':{page:'settings',group:'standby'},'obs.scene_fallbacks[].fallback':{page:'settings',group:'standby'},
 'obs.studio_mode_hide':{page:'settings',group:'standby'},'on_stream_start.enabled':{page:'settings',group:'standby'},'on_stream_start.scene':{page:'settings',group:'standby'},
 'log.dir':{page:'settings',group:'other'},'gui.close_action':{page:'settings',group:'other'},
};

// ---- 1. the name of the first camera is made by the body (Go: config.GenerateFor); the pages show what the file says ----
test('the words of the review: 送信先, フォルダ, no LAN/Tailscale letters in the address list, no Tailscale in the LAN notice',()=>{
 for(const lang of ['ja','en'])for(const [key,text] of Object.entries(ui[lang])){
  assert.ok(!text.includes('送り先'),lang+' '+key);
  assert.ok(!text.includes('フォルダー'),lang+' '+key);
 }
 assert.deepEqual(['sender_link','sender_link_of','camera_destination','settings_common_publish'].map(tja),['送信先','{camera}の送信先','送信先','送信先']);
 assert.deepEqual(['sender_link','camera_destination','settings_common_publish'].map(ten),['Destination','Destination','Destination']);
 assert.equal(tja('sender_obs'),'OBS 用 URL');assert.equal(ten('sender_obs'),'OBS URL');
 assert.equal(tja('settings_default_binary'),'本体と同じフォルダ');assert.equal(tja('setting_dir_help'),'ログファイルを書き込むフォルダです。');
 for(const lang of ['ja','en']){
  for(const key of ['sender_lan','sender_tailscale','sender_copy_all','settings_group_stream','settings_same_port'])assert.ok(!(key in ui[lang]),lang+' '+key);
  assert.ok(!/Tailscale/.test(ui[lang].settings_lan_notice),lang);
 }
 // the same keys on both sides
 assert.deepEqual(Object.keys(ui.ja).sort(),Object.keys(ui.en).sort());
});
test('the destination address and publish_host say what they are: the address of this PC that the streaming app sends to, and how they are tied',()=>{
 for(const key of ['sender_address_help','setting_publish_host_help']){
  assert.ok(ui.ja[key].includes('配信アプリ（スマホなど）が映像を送る先の、この PC のアドレス'),key);
  assert.ok(/phone/.test(ui.en[key])&&/address of this PC/.test(ui.en[key]),key);
 }
 // the tie: writing publish_host puts it first in the list at the top of the camera page
 assert.ok(ui.ja.setting_publish_host_help.includes('先頭に並べて'));assert.ok(/listed first/.test(ui.en.setting_publish_host_help));
 assert.ok(ui.ja.sender_address_help.includes(tja('setting_publish_host')));assert.ok(ui.en.sender_address_help.includes(ten('setting_publish_host')));
 // the select shows addresses only
 const main=read('app/main.js'),phone=read('app/phone.js');
 assert.match(main,/<option value=\$\{a\.address\} \?selected=\$\{s\.host===a\.address\}>\$\{a\.address\}<\/option>/);
 assert.ok(!main.includes("'sender_'+a.kind")&&!phone.includes("'sender_'+a.kind"));
 assert.match(main,/aria-describedby="camera-address-help"/);
});
test('the LAN notice and the phone menu: no 「（Tailscale など）」; the phone icon is a line drawing in both menus',()=>{
 assert.ok(!tja('settings_lan_notice').includes('（Tailscale など）'));
 
 const shell=read('app/shell.js'),icons=read('app/icons.js');
 assert.equal(shell.split('${icon("phone","ni")}${t("phone_open")}').length-1,2,'the sheet and the wide menu');
 assert.match(icons,/^ phone:svg`<rect [^`]*`,$/m);
});

// ---- 2. the ports show the real value; showing it is not a change ----
test('the publish ports show the receiving port while they follow (0), and an empty field shows nothing',()=>{
 assert.deepEqual(Object.entries(PUBLISH_PORTS),[['publish_rtmp_port','rtmp_port'],['publish_srt_port','srt_port']]);
 assert.equal(shownPort(0,1935),'1935');assert.equal(shownPort(1936,1935),'1936');assert.equal(shownPort(null,1935),'');assert.equal(shownPort(0,undefined),'');
 const settings=read('app/settings.js');
 assert.match(settings,/\.value=\$\{live\(bool\?'':inheritedPort\?shownPort\(value,s\.data\.values\.mediamtx\?\.\[inheritedPort\]\):String\(value\?\?''\)\)\}/);
 assert.ok(!settings.includes('settings_same_port'));
 // an emptied field is a pending value (null), not 0: the number does not come back while the user is typing a new one
 assert.match(settings,/e\.target\.value===''\?\(path\.includes\('\.switch\.'\)\|\|inheritedPort\?null:0\)/);
});
test('the ports: empty, 0 and the receiving port all mean 「従う」 (0); only another number is written',()=>{
 const mm={rtmp_port:1935,srt_port:8890};
 assert.deepEqual(canonStream({publish_rtmp_port:0,publish_srt_port:0,app:'live'},mm),{publish_rtmp_port:0,publish_srt_port:0,app:'live'});
 assert.deepEqual(canonStream({publish_rtmp_port:1935,publish_srt_port:8890},mm),{publish_rtmp_port:0,publish_srt_port:0});
 assert.deepEqual(canonStream({publish_rtmp_port:null,publish_srt_port:8891},mm),{publish_rtmp_port:0,publish_srt_port:8891});
 // the srt number is not the rtmp number
 assert.deepEqual(canonStream({publish_rtmp_port:8890,publish_srt_port:1935},mm),{publish_rtmp_port:8890,publish_srt_port:1935});
 assert.deepEqual(canonValues({stream:{publish_rtmp_port:1935}},mm),{stream:{publish_rtmp_port:0}});
 assert.deepEqual(canonValues({switch:{}},mm),{switch:{}});
});
test('the draft: showing a port, typing the receiving port, and emptying the field are not unsaved; another port is, and so is going back',()=>{
 const values={switch:{fail_kbps:800},mediamtx:{rtmp_enabled:true,srt_enabled:true},stream:{app:'live',publish_host:'',publish_rtmp_port:0,publish_srt_port:0}};
 const s={data:{values:{mediamtx:{rtmp_port:1935,srt_port:8890,rtmp_enabled:true,srt_enabled:true}}},values:structuredClone(values),baseline:JSON.stringify(values)};
 assert.equal(dirty(s),false);assert.equal(commonUnsaved(s),false);
 for(const typed of [1935,null,0]){s.values.stream.publish_rtmp_port=typed;assert.equal(dirty(s),false,String(typed));assert.equal(commonUnsaved(s),false,String(typed));}
 s.values.stream.publish_rtmp_port=1936;assert.equal(dirty(s),true);assert.equal(commonUnsaved(s),true);
 s.values.stream.publish_rtmp_port=0;assert.equal(dirty(s),false);
 // another field is still a change
 s.values.stream.app='x';assert.equal(dirty(s),true);assert.equal(commonUnsaved(s),true);
 // a saved port that is the same number as the receiving port is not a change either (the file may have been written by hand)
 const hand={...values,stream:{...values.stream,publish_srt_port:8890}};
 const t={data:s.data,values:structuredClone(values),baseline:JSON.stringify(hand)};
 assert.equal(dirty(t),false);
 // the page that has no stream block, and a page that is not read yet
 assert.equal(dirty({data:{values:{}},values:{log:{keep_days:14}},baseline:JSON.stringify({log:{keep_days:14}})}),false);
 assert.equal(dirty({data:null,values:null,baseline:''}),false);
});
test('what is sent: the ports are reduced to their meaning (the receiving port is not written)',()=>{
 const settings=read('app/settings.js');
 assert.match(settings,/payload=payload\|\|\{values:canonValues\(structuredClone\(s\.values\),s\.data\.values\?\.mediamtx\),page,hash:s\.data\.page_hashes\[page\]\};/);
});

// ---- 3. the five groups ----
test('the settings page has five groups; each field is in the group of the table of the server (spec chapter 7)',()=>{
 assert.deepEqual(Object.keys(groups),['obs','standby','admin','mediamtx','other']);
 const where={'obs.host':'obs','obs.port':'obs','obs.password':'obs','stream.read_user':'obs','stream.read_pass':'obs','stream.obs_read_host':'obs',
  'obs.standby_scene':'standby','obs.scene_fallbacks':'standby','obs.studio_mode_hide':'standby','on_stream_start.enabled':'standby','on_stream_start.scene':'standby',
  'admin.port':'admin','admin.lan':'admin','admin.password':'admin','mediamtx.binary':'mediamtx','mediamtx.rtmp_port':'mediamtx','language':'other','log.dir':'other','gui.close_action':'other'};
 for(const [path,group] of Object.entries(where)){
  assert.equal(leafGroup(path,locations),group,path);
  // without the table of the server (an old reply) the same answer
  assert.equal(fieldGroup(path,{}),group,path+' (no table)');
 }
 // a row of the fallbacks and the errors of 422
 assert.equal(fieldGroup('obs.scene_fallbacks[0].fallback',locations),'standby');
 assert.equal(fieldGroup('obs.scene_fallbacks[2].scene',{}),'standby');
 assert.equal(fieldGroup('mediamtx.rtmp_enabled',locations),'common');
 for(const g of Object.keys(groups)){assert.ok(ui.ja['settings_group_'+g],g);assert.ok(ui.en['settings_group_'+g],g);}
 assert.deepEqual(Object.keys(groups).map(g=>tja('settings_group_'+g)),['OBS','待機','管理ページ','MediaMTX','その他']);
});
test('the group that opens: the state 「OBS の設定を開く」 goes to 「OBS」, a wrong field goes to its group, and the buttons are five',()=>{
 const main=read('app/main.js'),settings=read('app/settings.js');
 assert.match(main,/new CustomEvent\('keeper-settings-group',\{detail:'obs'\}\)/);
 assert.match(settings,/Object\.hasOwn\(groups,e\.detail\)/);
 assert.match(settings,/Object\.keys\(groups\)\.map\(g=>html`<button type="button" aria-pressed/);
 const css=read('style.css');
 // five buttons two in a row on the phone: the last one has the row to itself
 assert.match(css.replace(/\s+/g,''),/#settings-groupsbutton\{flex:1045%\}/);
});
test('the note about the restart is in a group only if a field of the group has the mark; the cameras page has it as before',()=>{
 const modes={'obs.host':'restart','obs.standby_scene':'immediate','obs.scene_fallbacks[].scene':'immediate','obs.scene_fallbacks[].fallback':'immediate','obs.studio_mode_hide':'immediate','on_stream_start.enabled':'immediate','on_stream_start.scene':'immediate','admin.port':'restart'};
 const values={obs:{host:'127.0.0.1',standby_scene:'x',scene_fallbacks:[{scene:'a',fallback:'b'}],studio_mode_hide:'standby'},on_stream_start:{enabled:false,scene:''},admin:{port:8787}};
 assert.equal(restartMarked(values,locations,modes,'obs'),true);
 assert.equal(restartMarked(values,locations,modes,'standby'),false);
 assert.equal(restartMarked(values,locations,modes,'admin'),true);
 // a mode that is not known is 'restart' (the page reads it so)
 assert.equal(restartMarked(values,locations,{},'standby'),true);
 assert.equal(restartMarked(values,locations,modes,'mediamtx'),false);
 assert.match(read('app/settings.js'),/const restartNote=s=>!!s\.data&&\(page==='cameras'\|\|restartMarked\(s\.values,s\.data\.field_locations,s\.data\.apply_modes,s\.group\)\);/);
});

// ---- 4. the scene of the stream start, the standby scene and the fallbacks: a choice while OBS gives the list ----
test('the scene fields are a select only while the scene list is there; no 「直接入力」 option; a scene that OBS does not have is kept and told',()=>{
 const settings=read('app/settings.js');
 assert.ok(!settings.includes("t('settings_direct')"));
 assert.ok(!settings.includes('s.direct')&&!settings.includes('direct:{}'));
 assert.match(settings,/listed=scene&&s\.scenes\.length>0,missingScene=listed&&!!value&&!s\.scenes\.some\(x=>x\.name===value\)/);
 // the select has the id of the field (the label, the focus of a wrong field and aria-describedby go to it); the text input is drawn only when there is no list
 assert.match(settings,/const sceneSelect=html`<select id=\$\{id\} data-setting-path=\$\{path\} aria-describedby=\$\{id\+'-error'\} aria-invalid=/);
 assert.match(settings,/\$\{listed\?sceneSelect:''\}\$\{listed\?'':html`<span class=/);
 // the note 「OBS にありません」 is the one of before
 assert.match(settings,/<small \?hidden=\$\{s\.scenes\.length&&\(!value\|\|s\.scenes\.some\(x=>x\.name===value\)\)\}>\$\{t\(s\.scenes\.length\?'settings_scene_missing':'settings_disconnected'\)\}<\/small>/);
 assert.equal(tja('settings_scene_missing'),'OBS にありません');
 assert.ok(tja('settings_scene_choose')&&ten('settings_scene_choose'));
 // while OBS is not connected the name is typed; the note still says so
 assert.ok(tja('settings_disconnected').includes('直接入力'));
});
test('the fields of a row of the fallbacks are drawn: the table of the server is read by the path without the number',()=>{
 const settings=read('app/settings.js');
 assert.match(settings,/field_locations\?\.\[path\.replace\(\/\\\[\(\?:\\d\+\|cam\[1-8\]\)\\\]\/g,'\[\]'\)\]\?\.page!==page/);
});

// ---- 5. the destination of a camera ----
test('the destination of a card: one field a row with its copy button at the right; no 「URL をコピーする（パスワード入り）」; the secrets stay hidden until 「表示」',()=>{
 const main=read('app/main.js');
 assert.ok(!main.includes('sender_copy_all')&&!main.includes("c.id+'-all'"));
 assert.match(main,/<td><div class="sender-row"><span class=\$\{secret\?'password-control':'sender-input'\}><input name=\$\{id\} readonly \.value=\$\{value\|\|''\} type=\$\{secret&&!s\.visible\[id\]\?'password':'text'\}/);
 assert.match(main,/<\/span><button type="button" class="copy" aria-label=\$\{t\('sender_copy_of'\)\.replace\('\{field\}',\(\)=>label\)\} @click=\$\{e=>copy\(id,value\|\|'',e\.currentTarget\.parentElement\.querySelector\('input'\)\)\}>/);
 // the value that is copied is the real one (value), the hidden one is only the type of the input
 assert.match(main,/copy\(id,value\|\|''/);
 assert.equal(main.split("senderField(s,").length-1,4,'the definition, url, the fields of the protocol, the OBS url');
 assert.equal(tja('sender_copy_of').replace('{field}','全体の URL'),'全体の URLをコピーする');
 const css=read('style.css').replace(/\s+/g,' ');
 assert.match(css,/\.sender-row\{display:flex;flex-wrap:wrap;/);
 assert.match(css,/\.sender-table \.sender-row \.copy\{[^}]*min-height:var\(--h-tap\);min-width:var\(--h-tap\)/);
 assert.match(css,/\.sender-row>\.password-control,\.sender-row>\.sender-input\{flex:1 1 10em;min-width:0;width:auto\}/);
});

// ---- 6. the bar after a save ----
const dirtyState=over=>({notice:'',quietNotice:'',applyNotice:'',closingNotice:'',data:{values:{}},values:{a:1},baseline:'{"a":1}',...over});
test('the bar after a save: 「保存して反映しました。」 sticks for a few seconds and then stops sticking; a failure never closes',()=>{
 assert.equal(tja('settings_applied'),'保存して反映しました。');assert.equal(ten('settings_applied'),'Saved and applied.');
 assert.equal(barSticky({dirty:false,notice:'保存して反映しました。'}),true);
 assert.equal(barSticky({dirty:false,notice:'保存して反映しました。',closing:true}),false);
 // a draft, a failed apply, and a notice that is not the closing one keep it
 assert.equal(barSticky({dirty:true,notice:'x',closing:true}),true);
 assert.equal(barSticky({dirty:false,notice:'',applyNotice:'反映できませんでした',closing:true}),true);
 assert.equal(barClosing({notice:'a',closingNotice:'a'}),true);
 assert.equal(barClosing({notice:'b',closingNotice:'a'}),false);
 assert.equal(barClosing({notice:'',closingNotice:''}),false);
 assert.equal(SAVED_BAR_MS,3000);
});
test('the save row: 「変更を捨てる」 only while there is a draft; the closing bar has its class, and no 「変更を捨てる」',()=>{
 const f=fakeHTML(),base={page:'settings',busy:false,t:tja,onSave(){},onReload(){}};
 const clean=f.text(saveBar(f.html,{...base,dirty:false,notice:'保存して反映しました。'}));
 assert.ok(clean.includes('保存して反映しました。')&&clean.includes('sticky')&&!clean.includes('変更を捨てる')&&!clean.includes('settings-reload'));
 assert.ok(clean.includes('>保存する<'));
 const closing=f.text(saveBar(f.html,{...base,dirty:false,notice:'保存して反映しました。',closing:true}));
 assert.ok(closing.includes('closing')&&!closing.includes('sticky')&&!closing.includes('変更を捨てる'));
 const draft=f.text(saveBar(f.html,{...base,page:'cameras',dirty:true}));
 assert.ok(draft.includes('変更を捨てる')&&draft.includes('cameras-reload')&&draft.includes('保存していない変更があります'));
});
test('the closing: after 3 seconds it stops sticking, after the fade the notice is gone; an edit, a new notice or a second save leave the old timers with nothing to do',()=>{
 let state=dirtyState({notice:'保存して反映しました。'});
 const timers=[];
 const get=()=>state,update=fn=>{state=structuredClone(state);fn(state);};
 const closer=createBarCloser({get,update,setTimer:(fn,ms)=>{timers.push({fn,ms});return timers.length;}});
 closer.schedule('保存して反映しました。');
 assert.deepEqual(timers.map(x=>x.ms),[3000]);assert.equal(barClosing(state),false);
 timers.shift().fn();
 assert.equal(barClosing(state),true);assert.equal(state.notice,'保存して反映しました。');
 assert.deepEqual(timers.map(x=>x.ms),[BAR_FADE_MS]);
 timers.shift().fn();
 assert.equal(state.notice,'');assert.equal(barClosing(state),false);
 // the user edits meanwhile: the notice is gone (clearNotice), the timer does nothing
 state=dirtyState({notice:'保存して反映しました。'});
 closer.schedule('保存して反映しました。');
 state={...state,notice:''};
 timers.shift().fn();
 assert.equal(barClosing(state),false);assert.equal(timers.length,0);
 // a failure arrives while the first timer waits: it is not closed
 state=dirtyState({notice:'保存して反映しました。'});
 closer.schedule('保存して反映しました。');
 state={...state,notice:'保存していません。本体につながっていません'};
 timers.shift().fn();
 assert.equal(state.notice,'保存していません。本体につながっていません');assert.equal(barClosing(state),false);
 // a second save: the first timer is dropped
 state=dirtyState({notice:'保存して反映しました。'});
 closer.schedule('保存して反映しました。');
 const first=timers.shift();
 closer.schedule('保存して反映しました。');
 first.fn();
 assert.equal(barClosing(state),false,'the old timer does nothing');
 timers.shift().fn();
 assert.equal(barClosing(state),true);
});
test('a save that is applied (immediate or after the restart) ends with 「保存して反映しました。」 and closes the bar; the failure keeps its notice',async()=>{
 const log=[];
 let s=dirtyState({notice:''});
 const update=fn=>{s=structuredClone(s);fn(s);};
 const result=await finishAccept({action:'save',result:{apply:'immediate'},values:{a:1},preview:{},updateOBS:false,t:tja,update,dispatch:(n,d)=>log.push([n,d]),load:async()=>true,closeDialog(){},page:'settings',done:text=>log.push(['done',text])});
 assert.equal(result,'applied');assert.equal(s.notice,'保存して反映しました。');
 assert.deepEqual(log.at(-1),['done','保存して反映しました。']);
 // the restart: nothing is closed until the status says applied
 log.length=0;s=dirtyState({notice:''});
 assert.equal(await finishAccept({action:'save',result:{apply:'restart'},values:{a:1},preview:{},updateOBS:false,t:tja,update,dispatch:(n,d)=>log.push([n,d]),load:async()=>true,closeDialog(){},page:'settings',done:text=>log.push(['done',text])}),'restart');
 assert.equal(s.notice,'保存を受け付けました。');assert.ok(!log.some(x=>x[0]==='done'));
 const applying=restartSaveDone(s,{apply:{state:'applying'}},tja);assert.equal(applying,false);assert.equal(s.notice,'保存を受け付けました。');
 assert.equal(restartSaveDone(s,{apply:{state:'applied'}},tja),true);assert.equal(s.notice,'保存して反映しました。');
 // not the notice of a save: nothing changes
 s.notice='保存していません。';
 assert.equal(restartSaveDone(s,{apply:{state:'applied'}},tja),false);assert.equal(s.notice,'保存していません。');
 const settings=read('app/settings.js');
 assert.match(settings,/done:text=>closer\.schedule\(text\)/);
 assert.match(settings,/closing:barClosing\(s\)/);
 assert.match(settings,/load\(true\)\.then\(\(\)=>\{let finished=false;update\(s=>\{finished=restartSaveDone\(s,status,t\);\}\);if\(finished\)closer\.schedule\(store\.get\(\)\.notice\);\}\)/);
});
test('the fade of the closing bar is a CSS transition, and there is none under prefers-reduced-motion',()=>{
 const css=read('style.css').replace(/\s+/g,' ');
 assert.match(css,/\.save-bar\.closing \.notice\{opacity:0;transition:opacity \.4s ease\}/);
 assert.match(css,/@media \(prefers-reduced-motion: reduce\)\{\.save-bar\.closing \.notice\{transition:none\}\}/);
});

// ---- 7. the test of a source ----
test('the words of the test of a source: 現在値, 通常, 待機中, 停止中 (and 配信中); the values that are sent are the same',()=>{
 assert.deepEqual(['src_actual','src_standby_none','src_standby_auto','src_stream_streaming','src_stream_offline'].map(tja),['現在値','通常','待機中','配信中','停止中']);
 assert.deepEqual(['src_actual','src_standby_none','src_standby_auto','src_stream_streaming','src_stream_offline'].map(ten),['Current','Normal','In standby','Streaming','Stopped']);
 assert.equal(testChoiceKey('standby','none'),'src_standby_none');assert.equal(testChoiceKey('standby','auto'),'src_standby_auto');
 assert.equal(testChoiceKey('stream','offline'),'src_stream_offline');assert.equal(testChoiceKey('stream','streaming'),'src_stream_streaming');
 assert.equal(testChoiceKey('line','actual'),'src_actual');
});
