// S2-107 (spec v0.48, chapter 14, 「v0.48 の決め」): the discard button, the window of the phone, the focus after 「閉じる」,
// the English words of the standby, and the screen after the language is changed.
import {test} from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {focusAfterDismiss} from '../assets/app/notices.js';
import {languageChanged,selectLanguage} from '../assets/app/i18n.js';
import {statusFacts} from '../assets/app/status-facts.js';
import {standbyBanner} from '../assets/app/standby-control.js';
import {sceneCard} from '../assets/app/scene-card.js';
import {summaryChips} from '../assets/app/summary.js';

const dir=new URL('../assets/',import.meta.url);
const read=name=>readFileSync(new URL(name,dir),'utf8');
const locale=lang=>JSON.parse(readFileSync(new URL('../../i18n/locales/'+lang+'.json',import.meta.url),'utf8')).ui;
const ui={ja:locale('ja'),en:locale('en')};
const tja=key=>ui.ja[key],ten=key=>ui.en[key];

// ---- 1. 「変更を捨てる」 ----
test('the button that throws the changes away is 「変更を捨てる」 (ja) / "Discard changes" (en), and its window asks 「変更を捨てますか？」',()=>{
 assert.equal(ui.ja.settings_reload,'変更を捨てる');
 assert.equal(ui.en.settings_reload,'Discard changes');
 assert.equal(ui.ja.settings_discard,'変更を捨てますか？');
 assert.equal(ui.ja.src_discard,'変更を捨てますか？');
 assert.equal(ui.en.settings_discard,'Discard the changes?');
 assert.equal(ui.en.src_discard,'Discard the changes?');
 assert.equal(ui.ja.settings_discarded,'変更を捨てました。');
 // The sentences that name the button follow it. A sentence that means reading the page again keeps 「読み直し」.
 for(const key of ['settings_regenerate_dirty','settings_restart_dirty'])assert.ok(ui.ja[key].includes('「変更を捨てる」')&&!ui.ja[key].includes('「読み直す」'),key);
 assert.ok(ui.en.settings_restart_dirty.includes('"Discard changes"'));
 assert.ok(!Object.values(ui.ja).some(v=>v.includes('「読み直す」')));
 assert.deepEqual(Object.keys(ui.ja).sort(),Object.keys(ui.en).sort());
});
test('with no draft the button still reads the saved values again, and says 「読み直しました。」; with a draft it says 「変更を捨てました。」',()=>{
 const settings=read('app/settings.js');
 assert.match(settings,/const hadDraft=dirty\(store\.get\(\)\);update\(clearNotice\);if\(await load\(\)\)update\(x=>\{x\.notice=t\(hadDraft\?'settings_discarded':'settings_reloaded'\)/);
});

// ---- 2. the window of the phone ----
test('the phone window has a gap between the button and the QR, and no URL letters under the QR',()=>{
 const phone=read('app/phone.js'),css=read('style.css');
 assert.ok(!phone.includes('phone-url')&&!phone.includes('s.url'));
 assert.ok(phone.includes('<div id="phone-qr">${svgNode(s.svg)}</div>'));
 assert.match(css,/#phone-qr:not\(:empty\)\{margin-top:var\(--s4\)\}/);
 assert.ok(!css.includes('#phone-url'));
});

// ---- 3. the focus after 「閉じる」 ----
const fakeRoot=parts=>({querySelector:sel=>parts[sel]||null});
const fakeNode=(name,log,extra={})=>({name,disabled:false,attrs:{},setAttribute(k,v){this.attrs[k]=v;},focus(){log.push(name);},...extra});
test('after 「閉じる」 the focus goes to the 「注意」 heading while that part is left, else to the stream button, else to the stream heading',()=>{
 let log=[];
 const heading=fakeNode('heading',log),button=fakeNode('button',log),streamHeading=fakeNode('streamHeading',log);
 assert.equal(focusAfterDismiss(fakeRoot({'#warning-panel h2':heading,'#stream-button':button,'.stream-zone h2':streamHeading})),heading);
 assert.equal(heading.attrs.tabindex,'-1');
 assert.equal(focusAfterDismiss(fakeRoot({'#stream-button':button,'.stream-zone h2':streamHeading})),button);
 button.disabled=true;
 assert.equal(focusAfterDismiss(fakeRoot({'#stream-button':button,'.stream-zone h2':streamHeading})),streamHeading);
 assert.equal(streamHeading.attrs.tabindex,'-1');
 assert.equal(focusAfterDismiss(fakeRoot({})),null);
 assert.deepEqual(log,['heading','button','streamHeading']);
});
test('the dismiss button calls it after the draw (not the top of the page)',()=>{
 assert.match(read('app/main.js'),/function dismissError\(key\)\{update\(s=>\{s\.dismissedError=key;\}\);setTimeout\(\(\)=>focusAfterDismiss\(document\),0\);\}/);
});

// ---- 5. the English words of the standby ----
test('English: the row, the value, the band, the chip and the small mark of a scene do not say the same 「Standby」',()=>{
 const data={obs:{connected:true,standby:{owner:'auto',return_scene:'Camera'}}};
 const row=ten('standby'),value=statusFacts(data,ten).standby,band=standbyBanner(data,ten).state,chip=summaryChips({obs:{connected:true,streaming:true,standby:{owner:'auto'}},cameras:[]},ten).find(c=>c.standby)?.text;
 const mark=sceneCard({name:'Wait',kind:'standby',uuid:'x'},data,ten,'en').kindText;
 assert.equal(row,'Standby');
 assert.equal(value,'Auto (return scene: Camera)');
 assert.equal(band,'In standby (auto)');
 assert.equal(chip,band);
 assert.equal(mark,'Standby scene');
 assert.equal(statusFacts({obs:{connected:true,standby:{owner:'none'}}},ten).standby,'None');
 assert.equal(new Set([row,value,band,mark]).size,4);
 assert.equal(ten('standby_manual'),'In standby (manual)');
 // Japanese is as it was.
 assert.equal(tja('standby'),'待機');assert.equal(tja('standby_auto'),'待機中（自動）');assert.equal(tja('kind_standby'),'待機用');
});

// ---- 7. the language ----
test('the language: a saved language that gives another screen language reads the page again; auto follows the browser',()=>{
 assert.equal(languageChanged('ja','en',['ja']),true);
 assert.equal(languageChanged('ja','ja',['en']),false);
 assert.equal(languageChanged('ja','auto',['ja-JP']),false);
 assert.equal(languageChanged('ja','auto',['en-US']),true);
 assert.equal(languageChanged('en','auto',['en-US']),false);
 assert.equal(languageChanged('en',undefined,['ja']),false);
 assert.equal(languageChanged('en','',['ja']),false);
 assert.equal(selectLanguage('en',['ja']),'en');
});
test('main.js checks the language when the body is reachable again, and reads the page again (the restart wait stays)',()=>{
 const main=read('app/main.js');
 assert.match(main,/update\(clearNetworkNotice\);window\.dispatchEvent\(new Event\('keeper-reconnected'\)\);checkLanguage\(\);/);
 assert.match(main,/function checkLanguage\(\)\{request\('settings'\)\.then\(d=>\{if\(languageChanged\(lang,d\?\.values\?\.language,navigator\.languages\)\)location\.reload\(\);\}\)\.catch\(\(\)=>\{\}\);\}/);
 assert.ok(main.includes("window.addEventListener('keeper-restarting'"));
});
