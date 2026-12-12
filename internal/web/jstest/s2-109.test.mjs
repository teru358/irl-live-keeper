// S2-109 (spec v0.52, chapter 14, 「v0.52 の決め」): the page 「シーン切替」, the common settings of the cameras, the four groups of the settings,
// the values that left the screen, the bar after a save, and the first password.
import {test} from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {pages,panelSelector,pageFromHash} from '../assets/app/navigation.js';
import {groups,fieldGroup,leafGroup,dirty,PAGES,CONFIG_FILE_PAGE,restartMarked} from '../assets/app/settings-state.js';
import {projectPage,rebaseDraft,normalize} from '../assets/app/settings-pages.js';
import {commonUnsaved,commonView} from '../assets/app/camera-fold.js';
import {saveBar,barSticky} from '../assets/app/save-bar.js';
import {failureState,receiveErrors,applyLoaded} from '../assets/app/settings-flow.js';
import {confirmationTitle} from '../assets/app/settings-state.js';
import {setupProblem,typed,MIN_PASSWORD} from '../assets/app/login-state.js';

const dir=new URL('../assets/',import.meta.url);
const read=name=>readFileSync(new URL(name,dir),'utf8');
const locale=lang=>JSON.parse(readFileSync(new URL('../../i18n/locales/'+lang+'.json',import.meta.url),'utf8')).ui;
const ui={ja:locale('ja'),en:locale('en')};
const tja=key=>ui.ja[key],ten=key=>ui.en[key];
const html=(parts,...values)=>({parts:[...parts],values});
const text=v=>Array.isArray(v)?v.map(text).join(''):v&&typeof v==='object'?v.parts.map((p,i)=>p+(i<v.values.length?text(v.values[i]):'')).join(''):typeof v==='function'?'<fn>':v===undefined||v===null||v===false?'':String(v);

// The table of the server (internal/settings/pages.go) after S2-109, and a reply of GET /api/settings.
const S='switching';
const locations={
 'language':{page:'settings',group:'other'},'admin.port':{page:'settings',group:'admin'},'admin.password':{page:'settings',group:'admin'},
 'mediamtx.binary':{page:'settings',group:'mediamtx'},'mediamtx.rtmp_port':{page:'settings',group:'mediamtx'},'mediamtx.srt_port':{page:'settings',group:'mediamtx'},
 'mediamtx.rtmp_enabled':{page:'settings',group:'mediamtx'},'mediamtx.srt_enabled':{page:'settings',group:'mediamtx'},'stream.app':{page:'settings',group:'mediamtx'},
 'stream.read_user':{page:'settings',group:'obs'},'stream.read_pass':{page:'settings',group:'obs'},'stream.obs_read_host':{page:'settings',group:'obs'},
 'stream.publish_host':{page:'config',group:'config'},'stream.publish_rtmp_port':{page:'config',group:'config'},'stream.publish_srt_port':{page:'config',group:'config'},
 'obs.host':{page:'settings',group:'obs'},'obs.port':{page:'settings',group:'obs'},'obs.password':{page:'settings',group:'obs'},
 'obs.standby_scene':{page:S,group:S},'obs.scene_fallbacks[].scene':{page:S,group:S},'obs.scene_fallbacks[].fallback':{page:S,group:S},'obs.studio_mode_hide':{page:S,group:S},
 'on_stream_start.enabled':{page:S,group:S},'on_stream_start.scene':{page:S,group:S},'switch.auto_enabled':{page:S,group:S},
 'switch.fail_kbps':{page:'cameras',group:'common'},'switch.low_sec':{page:'cameras',group:'common'},'switch.down_sec':{page:'cameras',group:'common'},
 'switch.recover_kbps':{page:'cameras',group:'common'},'switch.recover_sec':{page:'cameras',group:'common'},
 'cameras[].id':{page:'cameras',group:'camera'},'cameras[].name':{page:'cameras',group:'camera'},'cameras[].publish_pass':{page:'cameras',group:'camera'},
 'log.dir':{page:'settings',group:'other'},'gui.close_action':{page:'settings',group:'other'},
};
const values=()=>({
 language:'auto',admin:{port:8787},mediamtx:{binary:'',rtmp_enabled:true,rtmp_port:1935,srt_enabled:true,srt_port:8890},
 stream:{app:'live',obs_read_host:'',read_user:'obs',read_pass:'x',publish_host:'keeper.example.net',publish_rtmp_port:11935,publish_srt_port:18890},
 obs:{host:'127.0.0.1',port:4455,password:'',standby_scene:'待機',scene_fallbacks:[{scene:'a',fallback:'b'}],studio_mode_hide:'standby'},
 on_stream_start:{enabled:true,scene:'a'},switch:{auto_enabled:true,fail_kbps:800,low_sec:3,down_sec:2,recover_kbps:2000,recover_sec:5},
 cameras:[{id:'cam1',name:'',publish_pass:'p'}],log:{dir:'',keep_days:14},gui:{close_action:'minimize'},
});

// ---- 1. the page and the menu ----
test('the third page: #switching, between the cameras and the sources; the menu has the five pages in order',()=>{
 assert.deepEqual(pages,['status','cameras','switching','sources','settings']);
 assert.equal(pageFromHash('#switching'),'switching');
 assert.equal(panelSelector.switching,'#switching-panel');
 assert.deepEqual(PAGES,['cameras','switching','settings']);
 const shell=read('app/shell.js');
 const order=[...shell.matchAll(/data-page="status"|draftPage\("(cameras|switching|settings)"|data-page="sources"/g)].map(m=>m[1]||(m[0].includes('status')?'status':'sources'));
 assert.deepEqual(order,['status','cameras','switching','sources','settings']);
 assert.match(shell,/<section id="switching-panel" \?hidden=\$\{s\.page!=="switching"\}><\/section>/);
 assert.match(shell,/<dialog id="switching-confirm" class="confirm-dialog" aria-labelledby="switching-confirm-title"><\/dialog>/);
 assert.match(read('app/main.js'),/mountSettings\(t,request,'switching'\)/);
});
test('the menu name is 「シーン切替」, the icon is a line drawing of its own, and the title of the confirmation is its own',()=>{
 assert.equal(tja('settings_switching'),'シーン切替');assert.equal(ten('settings_switching'),'Scene switching');
 assert.equal(tja('confirm_save_switching'),'シーン切替の設定を保存しますか？');assert.ok(ten('confirm_save_switching'));
 assert.ok([...read('app/icons.js').matchAll(/^ (\w+):svg`/gm)].some(m=>m[1]==='switching'));
 assert.match(read('app/icons.js'),/^ switching:svg`[^`]*`,$/m);
 assert.deepEqual(Object.keys(ui.ja).sort(),Object.keys(ui.en).sort());
});
test('the title of the confirmation of a save names the page',()=>{
 assert.equal(confirmationTitle('save',{},tja,'switching'),'シーン切替の設定を保存しますか？');
 assert.equal(confirmationTitle('save',{},tja,'cameras'),'カメラの設定を保存しますか？');
 assert.equal(confirmationTitle('save',{},tja,'settings'),'設定を保存しますか？');
});
test('the switching page is drawn by settings.js: its own heading, no group buttons, the fields in the order of the spec',()=>{
 const src=read('app/settings.js');
 assert.match(src,/page==='switching'\?\{switching:\['switch','obs','on_stream_start'\]\}/);
 assert.match(src,/const switchingLeaves=\[\['switch','auto_enabled'\],\['obs','standby_scene'\],\['obs','scene_fallbacks'\],\['on_stream_start','enabled'\],\['on_stream_start','scene'\],\['obs','studio_mode_hide'\]\];/);
 assert.match(src,/<nav \?hidden=\$\{page!=='settings'\} id=/);
 assert.match(src,/const pageTitle=\{cameras:'settings_cameras',switching:'settings_switching',settings:'settings'\}\[page\]/);
 assert.match(src,/group:page==='cameras'\?'common':page==='switching'\?'switching':'admin'/);
 // the scene fields (S2-110): a select while OBS is connected, an empty disabled one with a note while it is not (no typed name)
 assert.match(src,/\$\{offline\?sceneOffline:listed\?sceneSelect:''\}\$\{scene\?'':html`<span class=/);
 // the three pages are the same in what they keep: the draft mark, the save bar, the confirmation window, beforeunload
 assert.match(src,/new CustomEvent\('keeper-draft',\{detail:\{page,dirty:dirty\(s\)\}\}\)/);
 assert.match(src,/title:page\+'-confirm-title'/);
 assert.match(src,/window\.addEventListener\('beforeunload'/);
});
test('the words of the fields of the page: 「配信中のシーン」「待機先のシーン」 and the explanation of the fallbacks',()=>{
 assert.equal(tja('setting_scene'),'配信中のシーン');assert.equal(tja('setting_fallback'),'待機先のシーン');
 assert.equal(tja('setting_scene_fallbacks_help'),'回線が悪いときの切り替え先を、シーンごとに決めることができます。');
 for(const key of ['setting_auto_enabled','setting_standby_scene','setting_scene_fallbacks','setting_studio_mode_hide','setting_on_stream_start.enabled']){assert.ok(ui.ja[key]&&ui.en[key],key);}
});
test('the values of the page: projected from the reply by the table of the server, and only those',()=>{
 const v=values();
 const page=projectPage(v,S,locations);
 assert.deepEqual(Object.keys(page).sort(),['obs','on_stream_start','switch']);
 assert.deepEqual(page.switch,{auto_enabled:true});
 assert.deepEqual(Object.keys(page.obs).sort(),['scene_fallbacks','standby_scene','studio_mode_hide']);
 assert.deepEqual(page.on_stream_start,{enabled:true,scene:'a'});
 const cameras=projectPage(v,'cameras',locations);
 assert.deepEqual(Object.keys(cameras).sort(),['cameras','switch']);
 assert.deepEqual(cameras.switch,{fail_kbps:800,low_sec:3,down_sec:2,recover_kbps:2000,recover_sec:5},'the thresholds only');
 const settings=projectPage(v,'settings',locations);
 assert.deepEqual(Object.keys(settings.stream).sort(),['app','obs_read_host','read_pass','read_user']);
 assert.deepEqual(Object.keys(settings.mediamtx).sort(),['binary','rtmp_enabled','rtmp_port','srt_enabled','srt_port']);
 assert.deepEqual(Object.keys(settings.obs).sort(),['host','password','port']);
 // no page sends a value of config.yaml only
 for(const p of PAGES)assert.ok(!JSON.stringify(projectPage(v,p,locations)).includes('publish_host'),p);
 for(const p of PAGES)assert.ok(!JSON.stringify(projectPage(v,p,locations)).includes('publish_rtmp_port'),p);
});
test('a draft of the switching page: the unsaved mark, a rebase of a read in the background, the first wrong field',()=>{
 const v=values(),fresh=normalize(projectPage(v,S,locations));
 const s={data:{values:v,field_locations:locations},values:structuredClone(fresh),baseline:JSON.stringify(fresh),errors:{}};
 assert.equal(dirty(s),false);
 s.values.obs.studio_mode_hide='ignore';assert.equal(dirty(s),true);
 s.values.obs.studio_mode_hide='standby';s.values.obs.scene_fallbacks.push({scene:'c',fallback:'d'});assert.equal(dirty(s),true);
 // another page saved a value: the read in the background keeps the draft and takes the other value
 const next=structuredClone(fresh);next.switch.auto_enabled=false;
 const r=rebaseDraft(fresh,{...structuredClone(fresh),obs:{...fresh.obs,studio_mode_hide:'hide'}},next);
 assert.deepEqual(r.conflicts,[]);assert.equal(r.values.obs.studio_mode_hide,'hide');assert.equal(r.values.switch.auto_enabled,false);
 // the wrong field of this page is selected in its own group, and a wrong field of another page goes to that page
 const t=key=>key;
 const state={data:{field_locations:locations},errors:{},fold:{init:true,common:false,cards:{},sw:{}}};
 const target=failureState(state,{message:'x',fields:{'obs.standby_scene':'bad'}},t,S);
 assert.equal(target,'');assert.equal(state.group,S);
 assert.equal(failureState({data:{field_locations:locations},errors:{},fold:{init:true,common:false,cards:{},sw:{}}},{message:'x',fields:{'switch.fail_kbps':'bad'}},t,S),'cameras');
 assert.equal(failureState({data:{field_locations:locations},errors:{},fold:{init:true,common:false,cards:{},sw:{}}},{message:'x',fields:{'mediamtx.rtmp_port':'bad'}},t,S),'settings');
 assert.equal(failureState({data:{field_locations:locations},errors:{},fold:{init:true,common:false,cards:{},sw:{}}},{message:'x',fields:{'stream.publish_host':'bad'}},t,S),'','a value of config.yaml only stays in the notice of the page that sent it');
 assert.equal(CONFIG_FILE_PAGE,'config');
});
test('what each page restarts: the note is for the page whose fields have the restart mark',()=>{
 const modes={'obs.standby_scene':'immediate','obs.scene_fallbacks[].scene':'immediate','obs.scene_fallbacks[].fallback':'immediate','obs.studio_mode_hide':'immediate','on_stream_start.enabled':'immediate','on_stream_start.scene':'immediate','switch.auto_enabled':'immediate'};
 const page=projectPage(values(),S,locations);
 assert.equal(restartMarked(page,locations,modes,S),false);
 assert.equal(restartMarked(page,locations,{},S),true);
});

// ---- 2. the common settings of the cameras, the groups of the settings ----
test('the common settings of the cameras are the thresholds of the line, in the order of S2-103b',()=>{
 const src=read('app/settings.js');
 assert.match(src,/page==='cameras'\?\{common:\['switch'\],camera:\['cameras'\]\}/);
 assert.deepEqual(Object.keys(projectPage(values(),'cameras',locations).switch),['fail_kbps','low_sec','down_sec','recover_kbps','recover_sec']);
 const s={data:{values:{}},baseline:JSON.stringify({switch:{fail_kbps:1}}),values:{switch:{fail_kbps:2}}};
 assert.equal(commonUnsaved(s),true);s.values.switch.fail_kbps=1;assert.equal(commonUnsaved(s),false);
 // one part: no small heading under 「共通の設定」
 const view=text(commonView(html,{open:true,onToggle(){},unsaved:false,t:tja,parts:[{key:'switch',title:'',body:'A'}]}));
 assert.ok(!view.includes('<h4>'));
});
test('the settings page: 管理ページ, OBS, MediaMTX, その他 (in this order); the receiving switches and the app name are in MediaMTX',()=>{
 assert.deepEqual(Object.keys(groups),['admin','obs','mediamtx','other']);
 assert.deepEqual(Object.keys(groups).map(g=>tja('settings_group_'+g)),['管理ページ','OBS','MediaMTX','その他']);
 assert.ok(!('settings_group_standby' in ui.ja)&&!('settings_group_standby' in ui.en));
 for(const path of ['mediamtx.rtmp_enabled','mediamtx.srt_enabled','stream.app','mediamtx.rtmp_port','mediamtx.srt_port']){
  assert.equal(leafGroup(path,locations),'mediamtx',path);assert.equal(fieldGroup(path,{}),'mediamtx',path+' (no table)');
 }
 assert.deepEqual(groups.mediamtx,['mediamtx','stream']);
 // the heading 「OBS の読み取り」 is not drawn over the app name
 assert.match(read('app/settings.js'),/const headingOf=\(g,k\)=>g==='mediamtx'&&k==='stream'\|\|k==='language'\?'':t\('setting_'\+k\);/);
 assert.match(read('app/settings.js'),/mediamtx:\['binary','rtmp_enabled','rtmp_port','srt_enabled','srt_port','rtsp_port','api_port'\]/);
 assert.equal(tja('setting_rtmp_port'),'RTMP 受付ポート');assert.equal(tja('setting_srt_port'),'SRT 受付ポート');
 assert.ok(ten('setting_rtmp_port')&&ten('setting_srt_port'));
});
test('the values that left the screen: no label, no help, no field, no draft; config.yaml keeps them',()=>{
 for(const lang of ['ja','en'])for(const key of ['setting_publish_host','setting_publish_host_help','setting_publish_rtmp_port','setting_publish_rtmp_port_help','setting_publish_srt_port','setting_publish_srt_port_help','settings_default_publish_host'])assert.ok(!(key in ui[lang]),lang+' '+key);
 const src=read('app/settings.js')+read('app/settings-session.js');
 assert.ok(!src.includes('publish_host')&&!src.includes('publish_rtmp_port')&&!src.includes('ports.js'));
 assert.equal(fieldGroup('stream.publish_host',locations),'config');
 assert.equal(fieldGroup('stream.publish_srt_port',{}),'config');
 // a draft is a comparison of what the page holds, so a value of config.yaml is never in it
 const v=values(),fresh=normalize(projectPage(v,'settings',locations));
 assert.ok(!('publish_host' in fresh.stream));
 // the check of a value that is not a draft: a save sends the page's values only
 assert.match(src,/payload=payload\|\|\{values:structuredClone\(s\.values\),page,hash:s\.data\.page_hashes\[page\]\};/);
});

// ---- 3. the bar after a save ----
test('the bar after a save: with no draft there is neither 「保存する」 nor 「変更を捨てる」 (all three pages); the notice is larger',()=>{
 for(const page of PAGES){
  const out=text(saveBar(html,{page,dirty:false,busy:false,notice:'保存して反映しました。',t:tja,onSave(){},onReload(){}}));
  assert.ok(out.includes('保存して反映しました。'),page);
  assert.ok(!out.includes('保存する')&&!out.includes('変更を捨てる')&&!out.includes(page+'-save')&&!out.includes(page+'-reload'),page);
  const accepted=text(saveBar(html,{page,dirty:false,busy:false,notice:'保存しています。',t:tja,onSave(){},onReload(){}}));
  assert.ok(!accepted.includes('保存する')&&!accepted.includes('変更を捨てる'),page);
  const draft=text(saveBar(html,{page,dirty:true,busy:false,notice:'',t:tja,onSave(){},onReload(){}}));
  assert.ok(draft.includes('>保存する<')&&draft.includes('>変更を捨てる<')&&draft.includes(page+'-save')&&draft.includes(page+'-reload'),page);
 }
 // the order of the buttons and the sticking are as before
 const draft=text(saveBar(html,{page:S,dirty:true,busy:false,notice:'',t:tja,onSave(){},onReload(){}}));
 assert.ok(draft.indexOf('>保存する<')<draft.indexOf('>変更を捨てる<'));
 assert.equal(barSticky({dirty:true}),true);
 const css=read('style.css').replace(/\s+/g,' ');
 assert.match(css,/\.save-bar \.notice\{font-size:var\(--fs-4\)/);
 assert.match(css,/--fs-4: 18px/);
});
test('the three pages have the same layout rules: the panel, the update label, the group buttons only on the settings page',()=>{
 const css=read('style.css').replace(/\s+/g,' ');
 assert.match(css,/#cameras-panel,#switching-panel\{grid-column:1\/-1;min-width:0\}/);
 assert.match(css,/#cameras-panel \.settings-layout,#switching-panel \.settings-layout\{grid-template-columns:minmax\(0,1fr\)\}/);
 assert.match(css,/#settings-update-label,#cameras-update-label,#switching-update-label\{/);
});

// ---- 4. the first password ----
test('the first password: 8 characters (code points) and the same twice; the first fault in the order of the fields',()=>{
 assert.equal(MIN_PASSWORD,8);
 assert.equal(setupProblem({password:'',confirmation:''}),'setup_short');
 assert.equal(setupProblem({password:'1234567',confirmation:'1234567'}),'setup_short');
 assert.equal(setupProblem({password:'12345678',confirmation:'1234567'}),'setup_mismatch');
 assert.equal(setupProblem({password:'12345678',confirmation:'12345678'}),'');
 assert.equal(setupProblem({password:'パスワードです！！',confirmation:'パスワードです！！'}),'','8 characters of Japanese');
 assert.equal(setupProblem({password:'😀😀😀😀😀😀😀',confirmation:'😀😀😀😀😀😀😀'}),'setup_short','7 code points (the body counts them as the browser does not)');
 assert.equal(tja('setup_short'),'8文字以上にしてください。');assert.equal(ten('setup_short'),'Use at least 8 characters.');
 assert.equal(tja('setup_mismatch'),'入力が一致しません。');
});
test('the answer of the first password follows the problem: the same problem leaves the text alone, another one replaces it, none clears it once',()=>{
 // The state of the form after 「パスワードを決める」 was pressed with a wrong form: the answer is written once.
 const s={password:'abcdefgh',confirmation:'abcdefgx',error:tja('setup_mismatch')};
 const seen=[];
 const type=(key,value)=>{typed(s,key,value,true,tja);seen.push(s.error);};
 // the same problem (mismatch) while typing: the text is the same each time
 type('confirmation','abcdefgy');type('confirmation','abcdefgz');
 assert.ok(seen.every(x=>x===tja('setup_mismatch')));
 // the problem changes to 「8文字以上」: the text is replaced, once, and stays while the person keeps typing short ones
 seen.length=0;
 type('password','abcdefg');type('password','abc');type('password','');
 assert.ok(seen.every(x=>x===tja('setup_short')),JSON.stringify(seen));
 // and back to 「一致しない」
 type('password','abcdefgh');assert.equal(s.error,tja('setup_mismatch'));
 // no problem: cleared once; typing more (still right) does not bring it back
 type('confirmation','abcdefgh');assert.equal(s.error,'');
 type('confirmation','abcdefghi');type('confirmation','abcdefgh');assert.equal(s.error,'');
 // nothing is shown by typing before the button was pressed
 const fresh={password:'',confirmation:'',error:''};
 typed(fresh,'password','a',true,tja);assert.equal(fresh.error,'');
 // the login page (not the first password) keeps its answer until the next press
 const login={password:'x',confirmation:'',error:'パスワードが違います'};
 typed(login,'password','xy',false,tja);assert.equal(login.error,'パスワードが違います');
});
test('while the problem stays the same, a typed key does not touch the DOM of the answer (the value assigned is the same string)',()=>{
 const s={password:'abcdefgh',confirmation:'x',error:tja('setup_mismatch')};
 const before=s.error;
 for(const v of ['xy','xyz','abcdefg'])typed(s,'confirmation',v,true,tja);
 assert.equal(s.error,before);
 assert.ok(!read('app/shell.js').includes("document.querySelector('#login-error').textContent"),'no writing into the element by hand');
});
test('the form of the first password has no validation of the browser, and the answer is one place that is read as an alert',()=>{
 const shell=read('app/shell.js');
 assert.match(shell,/<form id="login" novalidate @submit=\$\{login\}>/);
 assert.ok(!shell.includes('minlength'),'the bubble of minlength is the browser\'s, and comes and goes with the keys');
 assert.match(shell,/<p id="login-error" class="warn" role="alert">\$\{s\.error\}<\/p>/);
 assert.match(shell,/typed\(x,key,value,boot\.setup,t\)/);assert.match(shell,/@input=\$\{e=>type\('password',e\.target\.value\)\}/);
 assert.match(shell,/@input=\$\{e=>type\('confirmation',e\.target\.value\)\}/);
 // the check is made on the press (login()), before the request; the field that is wrong takes the focus
 assert.match(shell,/if\(boot\.setup\)\{const problem=setupProblem\(s\);if\(problem\)\{change\(x=>\{x\.error=t\(problem\);\}\);/);
 assert.match(shell,/problem==='setup_short'\?'#password':'#password-confirm'/);
});

test('after a save the focus goes to the heading of the page (the save button is gone), on all three pages',()=>{
 const src=read('app/settings.js');
 assert.match(src,/import \{focusHeading\} from '\.\/navigation\.js';/);
 assert.match(src,/afterSave:\(\)=>setTimeout\(\(\)=>focusHeading\(root\),50\)/);
 // the heading is the h2 of the panel of the page; it stays when the bar closes after 3 seconds
 assert.match(src,/<h2 id=\$\{page\+'-heading'\}>/);
 assert.match(read('app/navigation.js'),/heading\.setAttribute\('tabindex','-1'\);\s*heading\.focus\(\);/);
});
