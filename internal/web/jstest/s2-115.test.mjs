// S2-115: the review of the source page 3 (spec v0.64): the test bar over the preview in the editor, and 「OBS にも反映」 without a chosen situation.
import {test} from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import * as state from '../assets/app/sources-state.js';

const read=name=>readFileSync(new URL('../assets/'+name,import.meta.url),'utf8');
const sources=read('app/sources.js'),css=read('style.css');
const flat=css.replace(/\s+/g,' ');
const body=selector=>[...flat.matchAll(/([^{}]+)\{([^{}]*)\}/g)].filter(m=>m[1].trim()===selector).map(m=>m[2]).join(';');

test('the editor puts the test bar and the preview in one side column that comes first in the page order',()=>{
 const editor=sources.slice(sources.indexOf('<div class="source-header">'),sources.indexOf('<details class="source-section"><summary>${t(\'src_obs_import\')'));
 const side=editor.indexOf('<div class="source-side">'),edit=editor.indexOf('<div class="source-edit"');
 assert.ok(side>0&&edit>side);
 const sideHTML=editor.slice(side,edit);
 // the test bar is directly over the preview, in the same column; the split control stays in the toolbar under the title row
 assert.ok(sideHTML.indexOf('${testBar(s)}')>0&&sideHTML.indexOf('${testBar(s)}')<sideHTML.indexOf('data-preview="editor"'));
 assert.ok(!editor.slice(0,side).includes('${testBar(s)}'));
 assert.ok(editor.slice(0,side).includes("segments(t('src_split_axis')"));
 // the preview host is a part of the template, so a render does not create it again
 assert.equal([...sources.matchAll(/data-preview="editor"/g)].length,1);
 // the list page keeps its own bar
 assert.match(sources,/<div class="source-toolbar">\$\{testBar\(s\)\}<\/div><div class="source-cards">/);
});

test('side by side: the left column is the values and the body, the right column stays in the view and scrolls in itself; the vertical split and the phone follow the page order',()=>{
 const side=body('.source-workspace.horizontal > .source-side');
 assert.match(side,/grid-column:2/);
 assert.match(side,/position:sticky; top:calc\(var\(--top-h\) \+ 12px\)/);
 assert.match(side,/max-height:calc\(100vh - var\(--top-h\) - 24px\)/);
 assert.match(side,/overflow:auto/);
 assert.match(body('.source-workspace.horizontal > .source-edit'),/grid-column:1/);
 // under 900px the columns are one: the placement and the sticky are undone
 const media=flat.slice(flat.indexOf('@media(max-width:899px) { .source-workspace.horizontal'));
 assert.match(media,/\.source-workspace\.horizontal > \.source-side, \.source-workspace\.horizontal > \.source-edit \{[^}]*grid-column:auto[^}]*position:static[^}]*max-height:none/);
 // the preview is not squeezed by the column
 assert.match(body('.source-side > .source-preview'),/flex:none/);
});

test('the switch 「OBS にも反映」 follows the stream only; every choice at the current value is a choice too',()=>{
 const actual={test:false,...state.testInitial(),streaming:false};
 assert.equal(state.testActive(actual),false);
 assert.deepEqual(state.obsSwitchState(actual),{disabled:false,reason:'src_obs_hint'});
 assert.deepEqual(state.obsSwitchState({...actual,streaming:true}),{disabled:true,reason:'src_obs_streaming'});
 // the answer of the server for an all-current simulation keeps the switch on and does not end the test
 const s={...actual,texts:{},testNotice:'',testReason:''};
 state.applySourceEvent(s,{sources:{a:'x'},test_obs:{enabled:true,reason:''}},'stopped');
 assert.equal(s.test,true);
 assert.deepEqual(s.texts,{a:'x'});
 // a stream start still stops it and returns the choices to the current value
 const c={...state.testInitial(),test:true,testNotice:'',testReason:'',texts:{},preview:null};
 state.chooseCamera(c,'cam1','LOW');
 assert.equal(state.applySourceEvent(c,{sources:{},test_obs:{enabled:false,reason:'stream_started'}},'stopped'),true);
 assert.equal(c.test,false);assert.equal(state.testActive(c),false);
});

test('changing the test while on sends the new situation; going back to the current value does not turn it off',()=>{
 assert.match(sources,/const retest=\(\)=>\{if\(store\.get\(\)\.test\)queueMicrotask\(\(\)=>obs\(true\)\);\};/);
 assert.ok(!sources.includes('obs(testActive('));
 // the 15 second ping follows the switch, not the choices
 assert.match(sources,/setInterval\(\(\)=>\{if\(store\.get\(\)\.test\)request\('sources\/test-obs\/alive'/);
 // the badge on the list of values is for a chosen situation, not for the switch
 assert.match(sources,/\$\{testActive\(s\)\?html`/);
});
