// S2-103a (spec v0.43, chapter 14): the name of a camera, the scene card, the facts of the status page, the manual standby, the notices,
// no switch of the language, the gear, and the menu of a narrow screen.
import {test} from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {cameraHeading} from '../assets/app/camera-name.js';
import {chipLabel} from '../assets/app/summary.js';
import {sceneCard} from '../assets/app/scene-card.js';
import {statusFacts} from '../assets/app/status-facts.js';
import {standbyControl} from '../assets/app/standby-control.js';
import {streamControl} from '../assets/app/stream-control.js';
import {selectLanguage,createI18n} from '../assets/app/i18n.js';
import {noticeTime,errorKey,visibleError,streamEndDismissal,loadDismissed,saveDismissed} from '../assets/app/notices.js';
import {cardHeading,pendingCard} from '../assets/app/camera-fold.js';

const dir=new URL('../assets/',import.meta.url);
const read=name=>readFileSync(new URL(name,dir),'utf8');
const locale=lang=>JSON.parse(readFileSync(new URL('../../i18n/locales/'+lang+'.json',import.meta.url),'utf8')).ui;
const ui={ja:locale('ja'),en:locale('en')};
const tja=key=>ui.ja[key],ten=key=>ui.en[key];

// ---- 1. the name of a camera ----
test('camera name: the name first, then the id in brackets; no name is 「カメラ N（id）」 (ja and en)',()=>{
 assert.equal(cameraHeading({id:'cam1',name:'メインカメラ'},tja),'メインカメラ（cam1）');
 assert.equal(cameraHeading({id:'cam3',name:''},tja),'カメラ3（cam3）');
 assert.equal(cameraHeading({id:'cam3'},tja),'カメラ3（cam3）');
 assert.equal(cameraHeading({id:'cam1',name:'Main'},ten),'Main (cam1)');
 assert.equal(cameraHeading({id:'cam8',name:''},ten),'Camera8 (cam8)');
});
test('camera name: the summary chip is read with the same name',()=>{
 assert.equal(chipLabel({id:'cam1',name:'Front',state:'OK'},ten),'Front (cam1) OK');
 assert.equal(chipLabel({id:'cam2',name:'',state:'DOWN'},tja),'カメラ2（cam2） DOWN');
});
test('camera name: the heading of a card has no small ID of its own (it is in the brackets)',()=>{
 const html=(strings,...values)=>strings.reduce((a,s,i)=>a+s+(i<values.length?(Array.isArray(values[i])?values[i].join(''):values[i]):''),'');
 const info={title:'裏（cam2）',id:'cam2',state:'OK',protocol:'SRT',unsaved:false};
 const heading=cardHeading(html,info,tja);
 assert.ok(!heading.includes('card-id'));
 assert.ok(heading.includes('裏（cam2）'));
 const removing=pendingCard(html,{id:'cam2',title:'裏（cam2）',note:'n',undo:()=>{},undoLabel:'l',undoText:'t'});
 assert.ok(!removing.includes('card-id'));
 assert.ok(!read('style.css').includes('.card-id'));
});
test('camera name: every screen builds the name with cameraHeading and nothing else',()=>{
 for(const file of ['main.js','settings.js','settings-state.js','sources-state.js','summary.js','scene-card.js']){
  const text=read('app/'+file);
  assert.ok(!/t\('settings_camera'\)\s*\+/.test(text.replace(/export function cameraHeading[^\n]*/,'')),file);
 }
});

// ---- 2. the scene card ----
const data={cameras:[{id:'cam1',name:'メイン'},{id:'cam2',name:''}],obs:{scene_uuid:'u1',standby:{owner:'manual',return_scene:'Camera'}}};
test('scene card: the name is first, no 「カメラなし」「カメラあり」, no 「現在」, the cameras are named like everywhere',()=>{
 const camera=sceneCard({uuid:'u1',name:'Camera',kind:'camera',cameras:['cam1','cam2'],fallback_of:[]},data,tja,'ja');
 assert.equal(camera.name,'Camera');
 assert.equal(camera.kindText,'');
 assert.equal(camera.current,true);
 assert.equal(camera.currentText,undefined);
 assert.equal(camera.cameras,'メイン（cam1）＋カメラ2（cam2）');
 assert.equal(camera.returnText,'戻り先');
 const none=sceneCard({uuid:'u9',name:'Intro',kind:'none',cameras:[],fallback_of:[]},data,tja,'ja');
 assert.equal(none.kindText,'');
 assert.equal(none.cameras,'');
 assert.equal(none.current,false);
 assert.equal(none.returnText,'');
});
test('scene card: a standby scene keeps its 「待機用」 mark, and says 「待機先」 (not 「逃がし先」)',()=>{
 const standby=sceneCard({uuid:'u2',name:'BRB',kind:'standby',cameras:[],fallback_of:['Camera','Dual']},data,tja,'ja');
 assert.equal(standby.kindText,'待機用');
 assert.equal(standby.fallback,'Camera、Dual の待機先');
 const en=sceneCard({uuid:'u2',name:'BRB',kind:'standby',cameras:[],fallback_of:['Camera','Dual']},data,ten,'en');
 assert.equal(en.kindText,'Standby scene');
 assert.equal(en.fallback,'Fallback for Camera, Dual');
 assert.equal(sceneCard({uuid:'u3',name:'X',kind:'camera',cameras:['cam1'],fallback_of:[]},data,tja,'ja').fallback,'');
});
test('scene card: the word 「逃がし先」 is gone from the sentences of the screen',()=>{
 for(const [key,text] of Object.entries(ui.ja))assert.ok(!text.includes('逃がし先'),key);
 const messages=JSON.parse(readFileSync(new URL('../../i18n/locales/ja.json',import.meta.url),'utf8')).messages;
 for(const [key,text] of Object.entries(messages))assert.ok(!text.includes('逃がし先'),key);
 for(const key of ['kind_camera','kind_none','current_scene'])for(const lang of ['ja','en'])assert.ok(!(key in ui[lang]),key);
});

// ---- 3. the facts of the status page ----
const facts=(over={})=>({mediamtx:'running',obs:{connected:true,studio_mode:false,standby:{owner:'none',return_scene:null},...over.obs},...over.top});
test('facts: OBS is 「接続中」 / 「未接続」; the studio mode is written only while it is on',()=>{
 let f=statusFacts(facts(),tja);
 assert.equal(f.obs,'接続中');assert.equal(f.studio,'');
 f=statusFacts(facts({obs:{studio_mode:true}}),tja);
 assert.equal(f.studio,'スタジオモード中');
 f=statusFacts(facts({obs:{connected:false}}),tja);
 assert.equal(f.obs,'未接続');assert.equal(f.studio,'');
 assert.equal(statusFacts(facts({obs:{connected:false}}),ten).obs,'Not connected');
 assert.equal(statusFacts(facts(),ten).obs,'Connected');
 assert.equal(statusFacts(facts({obs:{studio_mode:true}}),ten).studio,'Studio Mode');
});
test('facts: the standby is 「なし」, or 「自動（戻り先: …）」 / 「手動（戻り先: …）」, with no brackets when there is no scene',()=>{
 assert.equal(statusFacts(facts(),tja).standby,'なし');
 assert.equal(statusFacts(facts(),ten).standby,'None');
 const on=(owner,ret)=>facts({obs:{standby:{owner,return_scene:ret}}});
 assert.equal(statusFacts(on('auto','シーン2'),tja).standby,'自動（戻り先: シーン2）');
 assert.equal(statusFacts(on('manual','シーン2'),tja).standby,'手動（戻り先: シーン2）');
 assert.equal(statusFacts(on('manual',''),tja).standby,'手動');
 assert.equal(statusFacts(on('auto',null),tja).standby,'自動');
 assert.equal(statusFacts(on('auto','Camera'),ten).standby,'Auto (return scene: Camera)');
 assert.equal(statusFacts(on('manual','Camera'),ten).standby,'Manual (return scene: Camera)');
 assert.equal(statusFacts(on('manual',null),ten).standby,'Manual');
});
test('facts: MediaMTX is 「接続中」 when it runs, and 「未接続」 in every other state',()=>{
 assert.equal(statusFacts(facts(),tja).mediamtx,'接続中');
 for(const state of ['starting','stopped','restarting','failed','down',undefined])assert.equal(statusFacts(facts({top:{mediamtx:state}}),tja).mediamtx,'未接続',String(state));
 assert.equal(statusFacts(facts({top:{mediamtx:'failed'}}),ten).mediamtx,'Not connected');
});
test('facts: the heading is 「状態」 and the old sentences are gone',()=>{
 assert.equal(ui.ja.details,'状態');assert.equal(ui.en.details,'Status');
 for(const lang of ['ja','en'])for(const key of ['studio_off','return_scene_is','stream_need_obs','standby_need_stream','language_ja','language_en','mediamtx_running','mediamtx_starting','mediamtx_stopped','mediamtx_restarting','mediamtx_failed','mediamtx_down'])assert.ok(!(key in ui[lang]),lang+' '+key);
 assert.ok(!read('app/main.js').includes("t('details')")||read('app/main.js').includes("<h2>${t('details')}</h2>"));
});

// ---- 4. the manual standby ----
const st=({owner='none',connected=true,streaming=true,cls='monitored',ret=null}={})=>({obs:{connected,streaming,scene_class:cls,standby:{owner,return_scene:ret,stack:[]}}});
test('manual standby: the heading is 「手動待機」; no reason for OBS or the stream, but the button stays grey',()=>{
 assert.equal(ui.ja.manual_standby,'手動待機');
 for(const [over,blocked] of [[{connected:false},true],[{streaming:false},true],[{connected:false,streaming:false},true],[{},false]]){
  const c=standbyControl(st(over),tja);
  assert.equal(c.reason,'');
  assert.equal(c.disabled,blocked,JSON.stringify(over));
 }
});
test('manual standby: the scene that is not a camera scene still says why',()=>{
 const c=standbyControl(st({cls:'other'}),tja);
 assert.equal(c.disabled,true);
 assert.equal(c.reason,'今のシーンはカメラのシーンでないため、待機にできません。');
 assert.equal(standbyControl(st({cls:'other',owner:'auto',ret:'A'}),tja).disabled,false);
});
test('the stream button: no reason when OBS is not connected (it cannot be pressed)',()=>{
 const c=streamControl({obs:{connected:false,streaming:false}},tja);
 assert.equal(c.disabled,true);
 assert.equal(c.reason,undefined);
 assert.equal(streamControl({obs:{connected:true,streaming:false}},tja).disabled,false);
});

// ---- 5. no switch of the language ----
test('language: the config decides (ja / en), auto follows the browser; nothing remembered in the browser is read',()=>{
 assert.equal(selectLanguage('ja',['en']),'ja');
 assert.equal(selectLanguage('en',['ja']),'en');
 assert.equal(selectLanguage('auto',['ja-JP']),'ja');
 assert.equal(selectLanguage('auto',['en-US']),'en');
 assert.equal(selectLanguage('auto',[]),'en');
 const storage={getItem(){throw Error('must not be read');},setItem(){throw Error('must not be written');},removeItem(){}};
 const boot={language:'auto',catalogs:{ja:{a:'あ'},en:{a:'a'}}};
 const i18n=createI18n(boot,['ja'],storage);
 assert.equal(i18n.lang,'ja');assert.equal(i18n.t('a'),'あ');
 assert.equal(i18n.setLanguage,undefined);
});
test('language: the top bar and the menu have no 「日本語 / English」, the theme switch stays (on the settings page since SI-11)',()=>{
 const shell=read('app/shell.js');
 for(const word of ['language-switch','data-language','language_ja','language_en','setLanguage']){assert.ok(!shell.includes(word),word);}
 assert.ok(!read('app/main.js').includes('setLanguage'));
 assert.ok(read('app/display-pref.js').includes('id="theme-switch"'));
 assert.ok(!read('style.css').includes('#language-switch'));
});

// ---- 6. the gear ----
test('icons: the settings icon is a gear drawn like the eye (24 box, line of 2, no fill)',()=>{
 const src=read('app/icons.js');
 const gear=/settings:svg`([^`]*)`/.exec(src)[1];
 assert.ok(!/<line|stroke-width/.test(gear),'the line is set on the svg');
 assert.ok(/<circle cx="12" cy="12" r="3"\/>/.test(gear),'the hub');
 const paths=[...gear.matchAll(/ d="([^"]+)"/g)].map(m=>m[1]);
 assert.ok(paths.some(d=>d.length>80),'a gear outline of teeth (long path), not the spokes of the sun');
 assert.ok(!gear.includes('M12 2v3M12 19v3'),'the old sun is gone');
});

// ---- 6b. the status of the stream, in the store ----
test('applyEvent: the end of the stream closes the error that is there, in the same update',async()=>{
 const {applyEvent}=await import('../assets/app/events.js');
 const {createStore}=await import('../assets/app/store.js');
 const err={at:'2026-11-29T21:40:00+09:00',message:'T-B'};
 const store=createStore({status:null,statusVersion:0,readings:{},flashes:{},cameraStates:{},pendingScene:'',disconnected:false,dismissedError:''});
 applyEvent(store,'status',{cameras:[],obs:{connected:true,streaming:true},last_error:err});
 assert.equal(store.get().dismissedError,'');
 applyEvent(store,'status',{cameras:[],obs:{connected:true,streaming:false},last_error:err});
 assert.equal(store.get().dismissedError,errorKey(err));
 assert.equal(visibleError(store.get().status,store.get().dismissedError),null);
});

// ---- 7. the notices ----
test('notice: the time is hour:minute of the local time, two digits',()=>{
 const at=new Date(2026,10,29,7,5,9).toISOString();
 assert.equal(noticeTime(at),'07:05');
 assert.equal(noticeTime('bad'),'');
 assert.equal(noticeTime(undefined),'');
});
test('notice: last_error shows with its time until it is closed; a new one (another time or text) shows again',()=>{
 const at=new Date(2026,10,29,21,40).toISOString();
 const status={last_error:{at,source:'switcher',message:'T-B の回線が…'}};
 const shown=visibleError(status,'');
 assert.equal(shown.time,'21:40');assert.equal(shown.message,'T-B の回線が…');
 assert.equal(visibleError(status,shown.key),null);
 const later=new Date(2026,10,29,21,41).toISOString();
 assert.ok(visibleError({last_error:{at:later,message:'T-B の回線が…'}},shown.key));
 assert.ok(visibleError({last_error:{at,message:'別の文'}},shown.key));
 assert.equal(visibleError({last_error:null},''),null);
 assert.equal(visibleError(null,''),null);
 assert.equal(visibleError({last_error:{at,message:''}},''),null);
 assert.equal(errorKey(null),'');
});
test('notice: closing is remembered in the browser (it survives a reload) and a broken storage is harmless',()=>{
 const map=new Map(),storage={getItem:k=>map.has(k)?map.get(k):null,setItem:(k,v)=>map.set(k,v)};
 assert.equal(loadDismissed(storage),'');
 saveDismissed(storage,'a\nb');
 assert.equal(loadDismissed(storage),'a\nb');
 const broken={getItem(){throw Error('x');},setItem(){throw Error('x');}};
 assert.equal(loadDismissed(broken),'');
 assert.doesNotThrow(()=>saveDismissed(broken,'k'));
});
test('notice: when the stream ends, the errors before it are not shown (the key of the error then is closed)',()=>{
 const err={at:'2026-11-29T21:40:00+09:00',message:'T-B'};
 const on={obs:{streaming:true},last_error:err},off={obs:{streaming:false},last_error:err};
 assert.equal(streamEndDismissal(on,off),errorKey(err));
 assert.equal(streamEndDismissal(off,off),null);
 assert.equal(streamEndDismissal(off,on),null);
 assert.equal(streamEndDismissal(null,off),null);
 assert.equal(streamEndDismissal(on,{obs:{streaming:false},last_error:null}),null);
 assert.equal(visibleError(off,streamEndDismissal(on,off)),null);
 const newer={...off,last_error:{at:'2026-11-29T22:00:00+09:00',message:'T-B'}};
 assert.ok(visibleError(newer,streamEndDismissal(on,off)));
});
test('notice: the place is the bottom of the operations (under the stream button), and last_error has its own close button',()=>{
 const main=read('app/main.js');
 const stream=main.indexOf('class="stream-zone"'),warning=main.indexOf('id="warning-panel"'),manual=main.indexOf("id=\"manual-button\"");
 assert.ok(manual>0&&stream>manual&&warning>stream,'manual standby, the stream, then the notices (S2-110: show all left the operations)');
 assert.ok(main.includes('notice-close'));
 assert.ok(main.includes('dismissError'));
 assert.ok(!main.includes('data.last_error?.message'),'last_error is not one of the plain warnings');
 assert.ok(ui.ja.notice_close&&ui.en.notice_close);
});

// ---- 8. the menu of a narrow screen ----
test('menu: the phone button is in the menu of a narrow screen with the same condition as the left menu (same PC, not at the login)',()=>{
 const shell=read('app/shell.js');
 const buttons=[...shell.matchAll(/<button type="button" data-phone[^>]*>/g)].map(m=>m[0]);
 assert.equal(buttons.length,2);
 assert.equal(new Set(buttons).size,1,'both buttons are the same');
 assert.ok(buttons[0].includes('?hidden=${!boot.local||boot.login}'));
 assert.ok(!buttons[0].includes('s.desktop'));
});

// ---- 9. the tables ----
test('the tables: the same keys in ja and en',()=>{
 assert.deepEqual(Object.keys(ui.ja).sort(),Object.keys(ui.en).sort());
});
