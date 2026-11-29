// S2-101b: the one button of the manual standby (「待機へ切替」 / 「復帰」), the banner of the scene tab (no button, the name of the scene to return to),
// the notice of a refusal while a switch is running, and the purple of the button (the ratio of its letters).
import {test} from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {standbyControl,standbyBanner,standbyNotice} from '../assets/app/standby-control.js';
import {apiError} from '../assets/app/api.js';

const dir=new URL('../assets/',import.meta.url);
const read=name=>readFileSync(new URL(name,dir),'utf8');
const locale=lang=>JSON.parse(readFileSync(new URL('../../i18n/locales/'+lang+'.json',import.meta.url),'utf8')).ui;
const ui={ja:locale('ja'),en:locale('en')};
const tja=key=>ui.ja[key],ten=key=>ui.en[key];

const status=({owner='none',connected=true,streaming=true,cls='monitored',ret=null}={})=>({obs:{connected,streaming,scene_class:cls,standby:{owner,return_scene:ret,stack:[]}}});

// ---- the table of the button ----
test('the button: the owner, the stream, OBS and the class of the scene decide the name, whether it can be pressed, the reason and the API',()=>{
 let count=0;
 for(const owner of ['none','auto','manual'])for(const streaming of [true,false])for(const connected of [true,false])for(const cls of ['monitored','standby','other','unknown']){
  const c=standbyControl(status({owner,streaming,connected,cls,ret:owner==='none'?null:'シーン2'}),tja);
  const name=owner==='manual'?'復帰':'待機へ切替',path=owner==='manual'?'standby/off':'standby/on';
  // S2-103a: OBS not connected and the stream off make the button grey and say nothing; only the scene that is not monitored says why
  let reason='',blocked=!connected||!streaming;
  if(!blocked&&owner==='none'&&cls!=='monitored'){reason='今のシーンはカメラのシーンでないため、待機にできません。';blocked=true;}
  assert.equal(c.label,name,`${owner} ${streaming} ${connected} ${cls}`);
  assert.equal(c.path,path);
  assert.equal(c.disabled,blocked,`${owner} ${streaming} ${connected} ${cls}`);
  assert.equal(c.reason,reason,`${owner} ${streaming} ${connected} ${cls}`);
  count++;
 }
 assert.equal(count,48);
});
test('auto can be pressed whatever the class of the current scene is (the escape scene of an automatic switch); manual can too',()=>{
 for(const cls of ['monitored','standby','other','unknown']){
  assert.equal(standbyControl(status({owner:'auto',cls,ret:'シーン1'}),tja).disabled,false,cls);
  assert.equal(standbyControl(status({owner:'manual',cls,ret:'シーン1'}),tja).disabled,false,cls);
 }
});
test('none and a monitored scene can be pressed; the English table gives the same shape',()=>{
 const c=standbyControl(status(),ten);
 assert.equal(c.label,'Switch to standby');assert.equal(c.disabled,false);assert.equal(c.reason,'');
 assert.equal(standbyControl(status({owner:'manual',ret:'Scene 2'}),ten).label,'Return');
 assert.equal(standbyControl(status({streaming:false}),ten).reason,'');
 assert.equal(standbyControl(status({cls:'other'}),ten).reason,'The current scene is not a camera scene, so it cannot enter standby.');
});
test('OBS not connected, or the stream off: the button is grey and no reason is written (S2-103a)',()=>{
 for(const over of [{connected:false,streaming:false},{connected:false},{streaming:false}]){
  const c=standbyControl(status(over),tja);
  assert.equal(c.reason,'');assert.equal(c.disabled,true);assert.equal(c.hint,'');
 }
});
test('the lines under the button: what pressing does; 「復帰」 names the scene it returns to',()=>{
 assert.match(standbyControl(status(),tja).hint,/戻り先として覚えて待機/);
 assert.match(standbyControl(status({owner:'auto'}),tja).hint,/最後にいたカメラのシーンを戻り先として覚えて、待機のまま止めます/);
 assert.ok(!standbyControl(status(),tja).hint.includes('最後にいた'));
 assert.match(standbyControl(status(),tja).hint,/回線が戻っても自動では戻りません/);
 assert.equal(standbyControl(status({owner:'manual',ret:'シーン2'}),tja).hint,'「シーン2」に戻ります。');
 assert.equal(standbyControl(status({owner:'manual',ret:'Scene 2'}),ten).hint,'Returns to "Scene 2".');
 assert.equal(standbyControl(status({owner:'manual',ret:null}),tja).hint,'');
 // a name that has $& in it is written as it is
 assert.equal(standbyControl(status({owner:'manual',ret:'a$&b'}),tja).hint,'「a$&b」に戻ります。');
});

// ---- after a press: the button follows the status ----
test('the button follows the status: none -> manual (after a press) -> none (back, or a human switch); auto -> manual',()=>{
 const seq=[status({ret:null}),status({owner:'manual',ret:'シーン1'}),status({owner:'none',cls:'monitored'})];
 assert.deepEqual(seq.map(s=>standbyControl(s,tja).label),['待機へ切替','復帰','待機へ切替']);
 assert.deepEqual(seq.map(s=>standbyControl(s,tja).path),['standby/on','standby/off','standby/on']);
 const auto=standbyControl(status({owner:'auto',cls:'standby',ret:'シーン1'}),tja),manual=standbyControl(status({owner:'manual',cls:'standby',ret:'シーン2'}),tja);
 assert.equal(auto.label,'待機へ切替');assert.equal(manual.label,'復帰');
 // a human switch to a scene that is not monitored: none again, and the button cannot be pressed
 const human=standbyControl(status({owner:'none',cls:'other'}),tja);
 assert.equal(human.label,'待機へ切替');assert.equal(human.disabled,true);
});

// ---- the banner ----
test('the banner has the state and the name of the scene to return to, and no button',()=>{
 assert.deepEqual(standbyBanner(status({owner:'manual',ret:'シーン2'}),tja),{state:'待機中（手動）',returnText:'戻り先: シーン2'});
 assert.deepEqual(standbyBanner(status({owner:'auto',ret:'シーン1'}),tja),{state:'待機中（自動）',returnText:'戻り先: シーン1'});
 assert.deepEqual(standbyBanner(status({owner:'manual',ret:null}),tja),{state:'待機中（手動）',returnText:''});
 assert.deepEqual(standbyBanner(status({owner:'auto',ret:'S1'}),ten),{state:'In standby (auto)',returnText:'Return scene: S1'});
 const main=read('app/main.js');
 assert.ok(!main.includes('return-button'));
 const banner=main.slice(main.indexOf('id="standby-banner"'),main.indexOf('id="scenes"'));
 assert.ok(banner.length>0);assert.ok(!/button\(|<button|command\(/.test(banner),banner);
 assert.ok(!('return_to' in ui.ja)&&!('return_to' in ui.en));
});

// ---- the refusal while a switch is running ----
test('the reason of a refusal reaches the page, and a running switch gets the notice that asks to wait',()=>{
 const e=apiError({error:'受け付けられません: 切替の実行中',code:'api.invalid',reason:'api.reason_switch_in_process'},409,'x');
 assert.equal(e.reason,'api.reason_switch_in_process');
 assert.equal(standbyNotice(e,tja),'切替の途中です。少し待ってからもう一度押してください。');
 assert.equal(standbyNotice(e,ten),'A switch is in progress. Wait a moment and press again.');
 const other=apiError({error:'受け付けられません: 配信中',code:'api.invalid',reason:'api.reason_streaming'},409,'x');
 assert.equal(standbyNotice(other,tja),null);
 assert.equal(standbyNotice(apiError({error:'x',code:'api.invalid'},409,'x'),tja),null);
});
test('the standby commands show that notice in the controls; the error of OFF is shown there too (the scene list has no button)',()=>{
 const main=read('app/main.js');
 assert.match(main,/standbyNotice\(/);
 assert.ok(!main.includes("path==='standby/off'?'scenes'"));
});

// ---- texts ----
test('the sentences: both tables have the same keys, the old ones are gone',()=>{
 assert.deepEqual(Object.keys(ui.ja).sort(),Object.keys(ui.en).sort());
 for(const lang of ['ja','en'])for(const key of ['manual_save','manual_hold','manual_save_hint','manual_hold_hint','return_to'])assert.ok(!(key in ui[lang]),lang+' '+key);
 for(const lang of ['ja','en'])for(const key of ['manual_on','manual_off','manual_on_hint','manual_on_auto_hint','manual_off_hint','standby_need_monitored','banner_return','switch_busy'])assert.ok(ui[lang][key],lang+' '+key);
});

// ---- the purple ----
const css=read('style.css'),bare=css.replace(/\/\*[^]*?\*\//g,'');
const rules=[...bare.matchAll(/([^{}]+)\{([^{}]*)\}/g)].map(m=>({selector:m[1].replace(/\s+/g,' ').trim(),body:m[2].replace(/\s+/g,' ').trim()}));
const variables=selectors=>{const out={};for(const r of rules)if(selectors.includes(r.selector))for(const m of r.body.matchAll(/(--[a-z-]+)\s*:\s*(#[0-9a-fA-F]{6})\b/g))out[m[1]]=m[2];return out;};
const themes={light:variables([':root']),dark:variables([':root[data-theme="dark"]'])};
const auto=variables([':root:not([data-theme="light"])']);
const lum=hex=>{const [r,g,b]=[1,3,5].map(i=>parseInt(hex.slice(i,i+2),16)/255).map(c=>c<=0.03928?c/12.92:((c+0.055)/1.055)**2.4);return 0.2126*r+0.7152*g+0.0722*b;};
const ratio=(a,b)=>{const [x,y]=[lum(a),lum(b)].sort((p,q)=>q-p);return (x+0.05)/(y+0.05);};
for(const [theme,v] of Object.entries(themes)){
 test(`${theme}: the letters of the purple button (--standby-ink on --k-standby) are 4.5 or more`,()=>{
  assert.ok(v['--standby-ink'],'--standby-ink');
  assert.ok(ratio(v['--standby-ink'],v['--k-standby'])>=4.5,theme+' '+ratio(v['--standby-ink'],v['--k-standby']).toFixed(2));
 });
 test(`${theme}: the grey of a button that cannot be pressed has letters of 4.5 or more`,()=>{
  assert.ok(ratio(v['--muted'],v['--track'])>=4.5,theme+' '+ratio(v['--muted'],v['--track']).toFixed(2));
 });
}
test('the dark rule that follows the system gives the same purple and letters as the chosen dark',()=>{
 assert.equal(auto['--standby-ink'],themes.dark['--standby-ink']);
});
test('the button is a filled purple, and its grey is drawn only when it cannot be pressed by its state (not while busy)',()=>{
 const body=sel=>rules.filter(r=>r.selector===sel).map(r=>r.body).join(';');
 assert.match(body('.btn.standby'),/background: var\(--k-standby\); border-color: var\(--k-standby\); color: var\(--standby-ink\)/);
 assert.match(body('.btn.standby[data-unavailable]:disabled'),/var\(--track\)/);
 const main=read('app/main.js');
 assert.match(main,/id="manual-button"/);assert.match(main,/aria-describedby=\$\{[^}]*manual-reason/);
});

// When the button cannot be pressed, only the reason is written under it (not also what a press would do).
test('a button that cannot be pressed has no line about pressing, and says why only for a scene that is not a camera scene (S2-103a)',()=>{
 for(const s of [status({streaming:false}),status({connected:false}),status({cls:'other'}),status({owner:'manual',ret:'シーン2',streaming:false})]){
  const c=standbyControl(s,tja);assert.ok(c.disabled);assert.equal(c.hint,'');
 }
 assert.ok(standbyControl(status({cls:'other'}),tja).reason);
});
