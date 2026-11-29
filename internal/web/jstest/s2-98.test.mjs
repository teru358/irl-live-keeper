// S2-98: the labels of the summary (number and state; the rate only for LOW; the name only for the reader), the shadow at the ends of the row that is scrolled,
// the breakpoints (600 / 900), the menu that does not split into columns, the empty paragraphs, the safe areas, and the viewport.
import {test} from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {summaryChips,chipText,chipLabel,edgeState} from '../assets/app/summary.js';

const dir=new URL('../assets/',import.meta.url);
const read=name=>readFileSync(new URL(name,dir),'utf8');
const locale=lang=>JSON.parse(readFileSync(new URL('../../i18n/locales/'+lang+'.json',import.meta.url),'utf8')).ui;
const ui={ja:locale('ja'),en:locale('en')};
const tja=key=>ui.ja[key],ten=key=>ui.en[key];
const cam=(id,state,kbps,name='')=>({id,state,kbps,name});

test('a label is the number and the state; the rate is added only for LOW; the name is not in it',()=>{
 assert.equal(chipText(cam('cam1','OK',3200,'前')),'1 OK');
 assert.equal(chipText(cam('cam2','LOW',620.4,'後ろ')),'2 LOW 620');
 assert.equal(chipText(cam('cam3','DOWN',0)),'3 DOWN');
 assert.equal(chipText(cam('cam8','LOW',12340)),'8 LOW '+(12340).toLocaleString());
 assert.ok(!chipText(cam('cam1','OK',3200,'前')).includes('前'));
});
test('the name that is read aloud is 「名前（id）」 and the state, in both languages; an empty name is 「カメラ N（id）」 (spec v0.43)',()=>{
 assert.equal(chipLabel(cam('cam1','OK',3200,'前'),tja),'前（cam1） OK');
 assert.equal(chipLabel(cam('cam2','LOW',620,'後ろ'),tja),'後ろ（cam2） LOW');
 assert.equal(chipLabel(cam('cam3','DOWN',0,''),tja),'カメラ 3（cam3） DOWN');
 assert.equal(chipLabel(cam('cam1','OK',3200,'Front'),ten),'Front (cam1) OK');
 assert.equal(chipLabel(cam('cam3','DOWN',0,''),ten),ui.en.settings_camera+' 3 (cam3) DOWN');
});
test('the standby label stays first; a camera label follows in the order of the cameras',()=>{
 const status=cameraList=>({obs:{standby:{owner:'auto'}},cameras:cameraList});
 const chips=summaryChips(status([cam('cam1','OK',3200),cam('cam2','LOW',620)]),tja);
 assert.deepEqual(chips.map(c=>c.text),['待機中（自動）','1 OK','2 LOW 620']);
 assert.equal(chips[0].standby,true);assert.equal(chips[1].state,'OK');
 assert.equal(summaryChips({obs:{standby:{owner:'manual'}},cameras:[]},tja)[0].text,'待機中（手動）');
 assert.equal(summaryChips({obs:{standby:{owner:'manual'}},cameras:[]},ten)[0].text,ui.en.standby_manual);
 assert.deepEqual(summaryChips({obs:{standby:{owner:'none'}},cameras:[cam('cam1','OK',1)]},tja).map(c=>c.text),['1 OK']);
 assert.deepEqual(summaryChips(null,tja),[]);
});
test('the ends of the row: a shadow is on the side that has more, and is off when the row is scrolled to that end',()=>{
 assert.deepEqual(edgeState({scrollLeft:0,clientWidth:300,scrollWidth:300}),{start:false,end:false});
 assert.deepEqual(edgeState({scrollLeft:0,clientWidth:300,scrollWidth:900}),{start:false,end:true});
 assert.deepEqual(edgeState({scrollLeft:200,clientWidth:300,scrollWidth:900}),{start:true,end:true});
 assert.deepEqual(edgeState({scrollLeft:600,clientWidth:300,scrollWidth:900}),{start:true,end:false});
 assert.deepEqual(edgeState({scrollLeft:599.6,clientWidth:300,scrollWidth:900}),{start:true,end:false});
});

const css=read('style.css').replace(/\/\*[^]*?\*\//g,'');
const flat=css.replace(/\s+/g,'');
test('the summary keeps one row that is scrolled, and shows the ends with a mask',()=>{
 assert.match(flat,/\.chips\{[^}]*overflow-x:auto/);
 assert.match(flat,/\.chips\{[^}]*mask-image:linear-gradient/);
 assert.match(flat,/\.chips\[data-edge~="start"\]\{[^}]*--fade-start:/);
 assert.match(flat,/\.chips\[data-edge~="end"\]\{[^}]*--fade-end:/);
 const main=read('app/main.js');
 assert.ok(main.includes('summaryChips(s.status,t)'));assert.ok(main.includes('watchEdges'));
});
test('the menu sheet does not split into columns; the empty paragraphs take no room',()=>{
 assert.match(flat,/\.sheet\{[^}]*flex-wrap:nowrap/);
 assert.match(flat,/#app-error:empty,#connection:empty\{display:none\}/);
});
test('two breakpoints, 600 and 900: nothing is left at 700, and the source split is 900 and over',()=>{
 assert.ok(!/700px/.test(flat));
 assert.match(flat,/@media\(max-width:899px\)\{\.source-workspace\.horizontal\{grid-template-columns:minmax\(0,1fr\);?\}/);
 const widths=new Set([...css.matchAll(/@media[^{]*\((?:max|min)-width:\s*(\d+)px/g)].map(m=>m[1]));
 assert.deepEqual([...widths].filter(w=>!['599','600','899','900'].includes(w)),[]);
});
test('the low screen (landscape phone) has a smaller header, summary and tab bar',()=>{
 assert.match(flat,/@media\(max-height:480px\)and\(orientation:landscape\)and\(max-width:899px\)\{/);
 const block=flat.slice(flat.indexOf('@media(max-height:480px)and(orientation:landscape)and(max-width:899px)'));
 assert.match(block,/--top-h:\d+px/);assert.match(block,/\.tabbarbutton\{[^}]*min-height:var\(--h-btn\)/);
});
test('the menu of the wide page sticks under the header',()=>{
 const block=flat.slice(flat.indexOf('@media(min-width:900px){#admin'));
 assert.match(block,/#menu\{[^}]*position:sticky;top:var\(--top-h\)/);
});
test('the save bar and the tab bar keep clear of the home bar; the header keeps clear of the notch',()=>{
 assert.match(flat,/\.save-bar\.sticky\{[^}]*padding-bottom:calc\(var\(--s3\)\+env\(safe-area-inset-bottom\)\)/);
 assert.match(flat,/\.tabbar\{[^}]*env\(safe-area-inset-bottom\)/);
 assert.match(flat,/body\{[^}]*padding-left:env\(safe-area-inset-left\)/);
 assert.match(flat,/\.top\{[^}]*env\(safe-area-inset-top\)/);
 assert.ok(read('page.html').includes('viewport-fit=cover'));
});
test('the state label of a camera row is not inside its name, so it cannot fall to the next line',()=>{
 const main=read('app/main.js');
 assert.ok(main.includes('<span class="cam-name">${cameraHeading(c,t)}</span><span class="state">${c.state}</span>'));
 assert.match(flat,/\.cam\{[^}]*grid-template-columns:minmax\(0,1fr\)auto;/);
});
