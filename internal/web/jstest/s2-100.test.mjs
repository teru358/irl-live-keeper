// S2-100: the camera page folds. The heading of a folded card and of the common settings, the way they open (the start, kept while the pages are changed,
// and by themselves for 「送り先 ›」, a wrong field and 「追加」), the order of a card, and the columns of the number fields.
import {test} from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {emptyFold,initFold,setFold,openCard,openFieldFolds,cardOpen,switchOpen,commonOpen,commonUnsaved,cameraUnsaved,cardProtocol,cardSummary,cardKeys,cardHeading,pendingCard,cameraCardView,commonView} from '../assets/app/camera-fold.js';
import {cameraHeading,focusSettingError} from '../assets/app/settings-state.js';
import {failureState,receiveErrors} from '../assets/app/settings-flow.js';

const dir=new URL('../assets/',import.meta.url);
const read=name=>readFileSync(new URL(name,dir),'utf8');
const locale=lang=>JSON.parse(readFileSync(new URL('../../i18n/locales/'+lang+'.json',import.meta.url),'utf8')).ui;
const ui={ja:locale('ja'),en:locale('en')};
const tja=key=>ui.ja[key];
// A html tag that keeps its parts and values, and a text of it (a function is written as <fn>, nothing and false as an empty string).
const html=(parts,...values)=>({parts:[...parts],values});
const text=v=>Array.isArray(v)?v.map(text).join(''):v&&typeof v==='object'?v.parts.map((p,i)=>p+(i<v.values.length?text(v.values[i]):'')).join(''):typeof v==='function'?'<fn>':v===undefined||v===null||v===false?'':String(v);

const cam=(id,name='',extra={})=>({id,name,on_bad:'standby',switch:{fail_kbps:null,low_sec:null,recover_kbps:null,recover_sec:null,down_sec:null},...extra});
// The state of the page: saved cameras are the baseline; values are the draft.
const page=(saved,draft=saved,extra={})=>({data:{values:{cameras:saved}},baseline:JSON.stringify({cameras:saved,switch:{down_sec:2},mediamtx:{rtmp_enabled:true,srt_enabled:true},stream:{app:'live'}}),values:{cameras:draft,switch:{down_sec:2},mediamtx:{rtmp_enabled:true,srt_enabled:true},stream:{app:'live'}},cameraStatus:{},errors:{},fold:emptyFold(),...extra});

// ---- what the folded heading shows ----
test('the heading of a card: the name and the id in brackets (no small ID), the state, the way of sending, and 「未保存」 only for a changed card',()=>{
 const saved=[cam('cam1','メイン'),cam('cam2','')];
 const s=page(saved,[cam('cam1','メイン'),cam('cam2','裏'),cam('cam3','')],{cameraStatus:{cam1:{state:'LOW',protocol:'srt'},cam2:{state:'OK',protocol:'rtmp'}}});
 const info=id=>cardSummary(s,s.values.cameras.find(c=>c.id===id),tja,cameraHeading);
 assert.deepEqual(info('cam1'),{title:cameraHeading(saved[0],tja),id:'cam1',state:'LOW',protocol:'SRT',unsaved:false});
 assert.equal(info('cam2').title,cameraHeading({id:'cam2',name:'裏'},tja));
 assert.equal(info('cam2').unsaved,true);
 // a card that is added is unsaved too; a camera that has no status (not saved yet) shows no state
 assert.equal(info('cam3').unsaved,true);assert.equal(info('cam3').state,'');
 const heading=text(cardHeading(html,info('cam2'),tja));
 assert.match(heading,/^<summary>/);
 assert.match(heading,/<h4 class="card-title">裏（cam2）<\/h4><span class="card-state" data-state=OK><span class="state">OK<\/span><\/span><span class="card-proto">RTMP<\/span><small class="mark-unsaved">未保存<\/small>/);
 assert.ok(!text(cardHeading(html,info('cam1'),tja)).includes('未保存'));
 // no button is in a summary (it is the button that folds)
 assert.ok(!/<button|<a /.test(heading));
});
test('the way of sending is only what the status says it receives now; a camera that is not in the status (added, not saved) shows no state and no way',()=>{
 assert.equal(cardProtocol({protocol:'srt'}),'SRT');
 assert.equal(cardProtocol({protocol:'RTMP'}),'RTMP');
 assert.equal(cardProtocol({state:'DOWN'}),'');
 assert.equal(cardProtocol(undefined),'');
 const s={values:{cameras:[{id:'cam1',name:''},{id:'cam3',name:''}]},saved:{cameras:[{id:'cam1',name:''}]},cameraStatus:{cam1:{state:'DOWN'}},fold:emptyFold()};
 const fresh=cardSummary(s,s.values.cameras[1],tja,cameraHeading);
 assert.deepEqual([fresh.state,fresh.protocol],['','']);
 assert.ok(!text(cardHeading(html,fresh,tja)).includes('DOWN'));
 assert.equal(cardSummary(s,s.values.cameras[0],tja,cameraHeading).state,'DOWN');
});
test('a card that is deleted shows 「保存すると削除します」 and 「取り消す」 with no fold',()=>{
 const out=text(pendingCard(html,{id:'cam1',title:'カメラ1（メイン）',note:tja('settings_remove_pending'),undo(){},undoLabel:'x',undoText:tja('settings_remove_undo')}));
 assert.match(out,/<section class="settings-card removing" id=camera-cam1>/);
 assert.ok(out.includes('保存すると削除します'));assert.ok(out.includes('>取り消す</button>'));
 assert.ok(!out.includes('<details')&&!out.includes('<summary'));
 assert.ok(!out.includes('card-id'));
});

// ---- the unsaved mark of the common settings ----
test('the common settings are unsaved when a value of their groups differs from the saved one (a camera does not count)',()=>{
 const s=page([cam('cam1')]);
 assert.equal(commonUnsaved(s),false);
 s.values.cameras=[cam('cam1','x')];assert.equal(commonUnsaved(s),false);
 s.values.switch.down_sec=3;assert.equal(commonUnsaved(s),true);
 s.values.switch.down_sec=2;assert.equal(commonUnsaved(s),false);
 // since v0.52 nothing but the thresholds of the line is in the common settings: the receiving switches and the app name are on the settings page
 assert.equal(commonUnsaved({data:null}),false);
 const view=text(commonView(html,{open:false,onToggle(){},unsaved:true,parts:[],t:tja}));
 assert.match(view,/<summary><span class="sum-row"><h3 class="card-title">共通の設定<\/h3><small class="mark-unsaved">未保存<\/small><\/span><\/summary>/);
 assert.ok(!text(commonView(html,{open:false,onToggle(){},unsaved:false,parts:[],t:tja})).includes('未保存'));
 assert.equal(cameraUnsaved({data:null},'cam1'),false);
});
test('the common settings (v0.52) hold the thresholds only: one part, with no small heading; a part that has a title still gets one',()=>{
 const one=text(commonView(html,{open:false,onToggle(){},unsaved:false,t:tja,parts:[{key:'switch',title:'',body:'A'}]}));
 assert.ok(!one.includes('<h4>')&&one.includes('data-part=switch'));
 const two=text(commonView(html,{open:false,onToggle(){},unsaved:false,t:tja,parts:[{key:'switch',title:'切替',body:'A'},{key:'x',title:'別',body:'B'}]}));
 assert.ok(two.indexOf('<h4>切替</h4>')>0&&two.indexOf('<h4>別</h4>')>two.indexOf('<h4>切替</h4>'));
 for(const key of ['settings_common_mediamtx','settings_common_publish'])assert.ok(!(key in ui.ja)&&!(key in ui.en),key);
 assert.ok(ui.ja.settings_common&&ui.en.settings_common);
 // the source says so too: the page draws the switch block only
 assert.match(read('app/settings.js'),/common:\['switch'\],camera:\['cameras'\]/);
 assert.match(read('app/settings.js'),/const commonParts=\{switch:''\};/);
});

// ---- how it opens ----
test('at the start everything is folded; the card of the only camera is open; a later read keeps what was opened',()=>{
 const two=page([cam('cam1'),cam('cam2')]);
 initFold(two);
 assert.equal(commonOpen(two),false);assert.equal(cardOpen(two,'cam1'),false);assert.equal(cardOpen(two,'cam2'),false);
 const one=page([cam('cam1')]);
 initFold(one);
 assert.equal(cardOpen(one,'cam1'),true);assert.equal(commonOpen(one),false);assert.equal(switchOpen(one,'cam1'),false);
 // closed by hand, and read again: it stays closed (the start is only the first read)
 setFold(one,'cards','cam1',false);initFold(one);
 assert.equal(cardOpen(one,'cam1'),false);
 // nothing is read yet: nothing is decided
 const empty=page([cam('cam1')]);empty.data=null;initFold(empty);assert.equal(empty.fold.init,false);
});
test('what the user opens is written to the state (so it stays when the pages are changed), and an element that is already so changes nothing',()=>{
 const s=page([cam('cam1'),cam('cam2')]);
 assert.equal(setFold(s,'common','',true),true);assert.equal(setFold(s,'common','',true),false);
 assert.equal(setFold(s,'cards','cam2',true),true);assert.equal(setFold(s,'cards','cam2',true),false);assert.equal(setFold(s,'cards','cam1',false),false);
 assert.equal(setFold(s,'sw','cam2',true),true);
 assert.equal(commonOpen(s),true);assert.equal(cardOpen(s,'cam2'),true);assert.equal(switchOpen(s,'cam2'),true);assert.equal(cardOpen(s,'cam1'),false);
 // the state is a part of the page's draft store, which is made once and kept for the session; a reload makes a new one that is folded
 const settings=read('app/settings.js')+read('app/settings-session.js');
 assert.match(settings,/fold:emptyFold\(\)\}\);/);
 assert.match(settings,/\?open=\$\{cardOpen\(s,v\.id\)\}|open:cardOpen\(s,v\.id\)/);
 assert.match(read('app/camera-fold.js'),/<details class="card-fold" \?open=\$\{open\} @toggle=\$\{onToggle\}>/);
 assert.match(settings,/onToggle:e=>toggleFold\('cards',v\.id,e\)/);
 assert.match(settings,/initFold\(s\)/);
 assert.deepEqual(emptyFold(),{init:false,common:false,cards:{},sw:{}});
});
test('「送り先 ›」 opens the card (the page does it on keeper-camera-open) and main.js opens its destination and scrolls to the card',()=>{
 const s=page([cam('cam1'),cam('cam2')]);
 openCard(s,'cam2');
 assert.equal(cardOpen(s,'cam2'),true);assert.equal(cardOpen(s,'cam1'),false);
 const settings=read('app/settings.js'),main=read('app/main.js');
 assert.match(settings,/'keeper-camera-open',e=>\{if\(page==='cameras'\)update\(s=>\{openCard\(s,e\.detail\);\}\);\}\)/);
 assert.match(main,/function goSender\(id\)\{update\(s=>\{s\.camera=id;s\.openSender=id;\}\);document\.querySelector\('\[data-page="cameras"\]'\)\.click\(\);window\.dispatchEvent\(new CustomEvent\('keeper-camera-open',\{detail:id\}\)\);\}/);
 // the destination is opened once it is drawn; the card is scrolled to
 assert.match(main,/wanted\.open=true;update\(x=>\{x\.openSender='';\}\)/);
 assert.ok(main.includes("selected.scrollIntoView({block:'start'});update(x=>{x.camera='';});"));
 assert.match(main,/<details class="fold send-cam" data-camera=/);
});
test('a card that is added opens (the add button opens it before the draft gets the row)',()=>{
 const settings=read('app/settings.js');
 assert.match(settings,/if\(cameras\)update\(x=>\{openCard\(x,id\);\}\);\s*set\(path,rows\);/);
});
test('the fields that are wrong open the folds that hold them: a card, the switch of a card, the common settings',()=>{
 const s=page([cam('cam1'),cam('cam2')]);
 openFieldFolds(s,{'cameras[cam2].name':'x'});
 assert.equal(cardOpen(s,'cam2'),true);assert.equal(switchOpen(s,'cam2'),false);assert.equal(commonOpen(s),false);
 openFieldFolds(s,{'cameras[cam1].switch.low_sec':'x'});
 assert.equal(cardOpen(s,'cam1'),true);assert.equal(switchOpen(s,'cam1'),true);
 openFieldFolds(s,{'switch.down_sec':'x'});assert.equal(commonOpen(s),true);
 const d=page([cam('cam1')]);openFieldFolds(d,{'switch.fail_kbps':'x'});assert.equal(commonOpen(d),true);assert.equal(cardOpen(d,'cam1'),false);
 // the receiving switches and the ports are not on this page any more: their errors do not open the common settings
 const e=page([cam('cam1')]);openFieldFolds(e,{'mediamtx.rtmp_port':'x','stream.app':'x'});assert.equal(commonOpen(e),false);
 // a state with no fold yet gets one (and an error with no path changes nothing)
 const bare={};openFieldFolds(bare,{'cameras[cam3].switch':'x'});assert.equal(cardOpen(bare,'cam3'),true);assert.equal(switchOpen(bare,'cam3'),true);
 openFieldFolds(page([cam('cam1')]),undefined);
});
test('a failed save, and the errors that another page sends, open the fold of the first wrong field',()=>{
 const s=page([cam('cam1'),cam('cam2')]);
 const target=failureState(s,{message:'m',fields:{'cameras[cam2].switch.low_sec':'1 以上'}},tja,'cameras');
 assert.equal(target,'');
 assert.equal(cardOpen(s,'cam2'),true);assert.equal(switchOpen(s,'cam2'),true);
 const r=page([cam('cam1')]);
 receiveErrors(r,{errors:{'switch.fail_kbps':'x'},message:'m'});
 assert.equal(commonOpen(r),true);
 // the failure that has no field leaves the folds as they are
 const q=page([cam('cam1')]);failureState(q,{message:'m'},tja,'cameras');assert.equal(commonOpen(q),false);
});
test('the focus goes into the wrong field after the folds around it are opened',()=>{
 const log=[];
 const fold=name=>({name,open:false,parentElement:null,closest:()=>null});
 const outer=fold('card'),inner=fold('switch');
 inner.parentElement={closest:()=>outer};
 const input={closest:()=>inner,focus(){log.push(['focus',outer.open,inner.open]);},scrollIntoView(){log.push('scroll');}};
 const doc={getElementById:id=>{log.push(id);return input;}};
 focusSettingError({'cameras[cam1].switch.low_sec':'x'},doc);
 assert.deepEqual(log,['setting-cameras[cam1].switch.low_sec',['focus',true,true],'scroll']);
 // no wrong field: nothing happens
 focusSettingError({},doc);focusSettingError(undefined,doc);assert.equal(log.length,3);
});

// ---- the order in a card ----
test('the order of the fields in a card: name, what happens when the connection is bad, the switch; the ID is not a field',()=>{
 assert.deepEqual(cardKeys({id:'cam1',switch:{},on_bad:'hide',name:'x'}),['name','on_bad','switch']);
 assert.deepEqual(cardKeys({id:'cam1',extra:1,name:'x',on_bad:'hide'}),['name','on_bad','extra']);
 assert.deepEqual(cardKeys({id:'cam1',name:''}),['name']);
});
test('the card is the heading, then the fields, then the destination, then a line and the delete button at the bottom right',()=>{
 const info={title:'カメラ 1',id:'cam1',state:'OK',protocol:'SRT',unsaved:false};
 const out=text(cameraCardView(html,{info,open:true,onToggle(){},fields:'<FIELDS>',destination:true,remove(){},removeLabel:'x',removeText:'削除する',t:tja}));
 const at=s=>out.indexOf(s);
 assert.ok(at('<summary>')>0&&at('<FIELDS>')>at('</summary>')&&at('data-camera-sender=cam1')>at('<FIELDS>')&&at('class="card-foot"')>at('data-camera-sender=cam1')&&at('data-card-action="remove"')>at('class="card-foot"'));
 assert.match(out,/<details class="card-fold" \?open=true @toggle=<fn>>/);
 // a card that is not saved has no destination yet
 assert.ok(!text(cameraCardView(html,{info,open:false,onToggle(){},fields:'',destination:false,remove(){},removeLabel:'x',removeText:'削除する',t:tja})).includes('data-camera-sender'));
 // the delete button is not in the summary
 assert.ok(!out.slice(at('<summary>'),at('</summary>')).includes('<button'));
 // the switch of a card and the destination are the same make: a fold with the same class
 const settings=read('app/settings.js'),main=read('app/main.js');
 assert.match(settings,/<details class="fold" \?open=\$\{switchOpen\(s,switchMatch\[1\]\)\}/);
 assert.match(main,/<details class="fold send-cam"/);
 assert.match(settings,/cardKeys\(value\)/);
});
test('the cards are keyed by their ID, so that the state of an element does not move to the next card when a card is taken away',()=>{
 assert.match(read('app/settings.js'),/repeat\(cameraCards\([^)]*\),card=>card\.id,/);
});

// ---- the columns ----
test('from 600px the number fields and the switches go in columns (2, and 3 from 900px); under 600px there is one column',()=>{
 const css=read('style.css'),flat=css.replace(/\s+/g,' ');
 const block=flat.slice(flat.indexOf('@media (min-width:600px) { .common-part'));
 assert.match(block,/^@media \(min-width:600px\) \{ \.common-part, \.fold-fields \{ display:grid; grid-template-columns:repeat\(2,minmax\(0,1fr\)\)/);
 assert.match(block,/\.settings-field:not\(\.compact\)[^}]*grid-column:1\/-1/);
 assert.match(flat,/@media \(min-width:900px\) \{ \.common-part, \.fold-fields \{ grid-template-columns:repeat\(3,minmax\(0,1fr\)\)/);
 // nothing makes a grid outside the media query
 assert.ok(!/(^|\})\s*\.common-part[^{]*\{[^}]*display:\s*grid/.test(flat.slice(0,flat.indexOf('@media (min-width:600px) { .common-part'))));
 // the number fields and the switches are the compact ones; a text field is not
 assert.match(read('app/settings.js'),/'settings-field'\+\(number\|\|bool\?' compact':''\)/);
 assert.match(read('app/settings.js'),/<div class="fold-fields">/);
 // the parts are not <section> (the wide page makes every section a block)
 assert.match(read('app/camera-fold.js'),/<div class="common-part" data-part=/);
});
test('the colours, the radius and the padding of the new parts are the variables of S2-99',()=>{
 const css=read('style.css'),block=css.slice(css.indexOf('/* S2-100'));
 assert.doesNotMatch(block,/#[0-9a-fA-F]{3,8}\b/);
 assert.match(block,/\.mark-unsaved \{ color:var\(--low\)/);
 assert.match(block,/border-radius:var\(--r-sm\)/);
 assert.match(css,/\.settings-card, \.common-fold, /);
});
