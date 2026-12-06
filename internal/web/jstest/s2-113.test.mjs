// S2-113: the review of the source page after alpha 1 (spec v0.61): the display name only, no templates, no custom values, no edit-only / preview-only,
// no filter of the values, and the test bar in one row.
import {test} from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import * as state from '../assets/app/sources-state.js';
import {newSourceBody} from '../assets/app/source-body.js';

const read=name=>readFileSync(new URL('../assets/'+name,import.meta.url),'utf8');
const locale=lang=>JSON.parse(readFileSync(new URL('../../i18n/locales/'+lang+'.json',import.meta.url),'utf8')).ui;
const ui={ja:locale('ja'),en:locale('en')};
const sources=read('app/sources.js'),css=read('style.css');
const appSource=['sources.js','sources-state.js','source-field.js','source-body.js'].map(name=>read('app/'+name)).join('\n');

test('the editor asks only for the display name: no URL name field, no template select, nothing about them in the page',()=>{
 assert.ok(!sources.includes("field(s,'name')"));
 assert.match(sources,/titleField\(\{html,live,nothing\},\{s,t,unsaved/);
 assert.ok(!sources.includes("field(s,'title')"));
 assert.ok(!sources.includes('source-template')&&!sources.includes('sourceTemplates'));
 for(const word of ['src_name','src_template','source-name-help'])assert.ok(!appSource.includes(word),word);
 for(const lang of ['ja','en'])for(const key of Object.keys(ui[lang]))assert.ok(!/^src_(name|name_help|template.*)$/.test(key),lang+' '+key);
});

test('a new source starts with the text line of the lowest-numbered camera, and the draft has no name to send',()=>{
 assert.ok(newSourceBody([{id:'cam3'},{id:'cam1'}]).endsWith('<span class="text">{cam1.kbps} kbps</span>'));
 assert.ok(newSourceBody([{id:'cam12'},{id:'cam4'}]).endsWith('<span class="text">{cam4.kbps} kbps</span>'));
 assert.ok(newSourceBody([]).endsWith('<span class="text">{cam1.kbps} kbps</span>'));
 assert.match(sources,/s\.draft\.body=newSourceBody\(s\.settings\?\.cameras\)/);
 const s={defaults:{obs_width:800,obs_height:200},broken:{}};
 state.openEditor(s,null);
 assert.equal(s.draft.name,'');assert.equal(s.draft.title,'');assert.equal(s.fresh,true);
});

test('there is no way to write the values by hand: no switch, no textarea, no free state, no values in the simulate object',()=>{
 for(const word of ['source-test-free','source-test-custom','src_custom','source-free','freeValues','s.free','x.free'])assert.ok(!appSource.includes(word),word);
 for(const lang of ['ja','en'])for(const key of Object.keys(ui[lang]))assert.ok(!/^src_custom/.test(key),key);
 const s=state.testInitial();
 assert.deepEqual(Object.keys(s).sort(),['cameras','standby','stream']);
 state.chooseCamera(s,'cam1','LOW');assert.deepEqual(state.simulateOf(s),{cameras:{cam1:{state:'LOW'}}});
 assert.deepEqual(Object.keys(state.testAxes),['standby','stream']);
 // the badge on the list of values follows the cameras and two axes only
 assert.match(sources,/\$\{testActive\(s\)\?html`/);
 assert.ok(!/\bsim\.values\b|values:/.test(appSource.replace(/valuesOpen|valuesError/g,'')));
});

test('the editor is always split: only the direction is kept, an old edit-only / preview-only is read as the split',()=>{
 for(const mode of ['editonly','previewonly','split','bad',undefined]){
  const saved=state.layout({getItem:()=>JSON.stringify({mode,axis:'vertical'})});
  assert.deepEqual(saved,{axis:'vertical'},String(mode));
  assert.deepEqual(state.visibleLayout(saved,false),{axis:'vertical',showAxis:true});
 }
 assert.deepEqual(state.visibleLayout({axis:'horizontal'},true),{axis:'vertical',showAxis:false});
 let kept;state.remember({setItem(k,v){kept=v;}},{axis:'vertical'});assert.equal(kept,'{"axis":"vertical"}');
 for(const word of ['editonly','previewonly','src_view','src_editonly','src_previewonly','s.layout.mode'])assert.ok(!(appSource+css).includes(word),word);
 for(const lang of ['ja','en'])for(const key of ['src_view','src_editonly','src_previewonly','src_split'])assert.equal(ui[lang][key],undefined,key);
 assert.match(sources,/segments\(t\('src_split_axis'\),\['horizontal','vertical'\]/);
 assert.match(sources,/class=\$\{'source-workspace '\+axis\}/);
});

test('the list of values has the headings of its groups and no filter',()=>{
 const t=key=>key;
 const groups=[{kind:'obs',values:[{name:'obs.fps',text:'60'}]},{kind:'stream',values:[{name:'stream.kbps',text:null}]},{kind:'standby',values:[]}];
 const shown=state.sourceValueGroups(groups,t);
 assert.deepEqual(shown.map(g=>[g.key,g.title,g.values.length]),[['obs','src_values_obs',1],['stream','src_values_stream',1]]);
 assert.ok(!appSource.includes('valuesFilter')&&!sources.includes('source-values-filter'));
 const s={valuesOpen:true,valuesError:'',valueGroups:[]};state.clearEditor(s);assert.equal('valuesFilter' in s,false);
 for(const lang of ['ja','en'])for(const key of Object.keys(ui[lang]))assert.ok(!/^src_values_filter/.test(key),key);
});

test('the test bar is not tabs: the camera rows, the two axes and the switch are in one flex row with the title and the reason on lines of their own',()=>{
 assert.ok(!/role="tab/.test(sources));
 assert.match(sources,/Object\.entries\(testAxes\)\.map\(/);
 assert.match(css,/\.source-test-title\s*\{[^}]*flex:0 0 100%/);
 assert.match(css,/\.source-test-reason\s*\{[^}]*flex:0 0 100%/);
 assert.match(css,/\.source-test[^{]*\{[^}]*display:\s*flex[^}]*flex-wrap:\s*wrap/);
 // the reason of the switch is a line under the row, not inside the switch (it would stretch the row)
 const bar=sources.slice(sources.indexOf('const testBar='),sources.indexOf('const copy='));
 assert.ok(bar.indexOf('source-test-reason')>bar.indexOf('class="settings-field source-obs"')&&bar.indexOf('</label></div>${state.reason')>0);
});

test('every text key that the source page asks for is in both tables, and the server asks for the display name in both languages',()=>{
 for(const [,key] of sources.matchAll(/\bt\('([a-z0-9_]+)'\)/g)){assert.ok(ui.ja[key],'ja '+key);assert.ok(ui.en[key],'en '+key);}
 for(const key of ['src_title','src_split_axis','src_horizontal','src_vertical','src_values_test','src_obs'])assert.ok(ui.ja[key]&&ui.en[key],key);
 const codes=lang=>JSON.parse(readFileSync(new URL('../../i18n/locales/'+lang+'.json',import.meta.url),'utf8'));
 assert.equal(codes('ja').messages['sources.title_empty'],'表示名を入れてください。');
 assert.equal(codes('en').messages['sources.title_empty'],'Enter a display name.');
});
