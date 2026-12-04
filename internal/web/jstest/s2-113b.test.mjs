// S2-113 fix: a new source takes the name the server decided (the answer of the POST), so the URL and the next save are right.
import {test} from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import * as state from '../assets/app/sources-state.js';

const sources=readFileSync(new URL('../assets/app/sources.js',import.meta.url),'utf8');

test('after the first save of a new source, the name of the answer is in the draft and in the base, the URL ends with it, and the next save is a PUT under it',()=>{
 const s={defaults:{obs_width:800,obs_height:200},broken:{}};
 state.openEditor(s,null);
 s.draft.title='回線';s.draft.body='x';
 assert.equal(state.savePath(s.fresh,s.draft.name),'sources');
 const snapshot=structuredClone(s.draft);
 // the draft is edited while the answer is awaited
 s.draft.title='回線2';
 state.applySaved(s,snapshot,{ok:true,name:'src-u2ly74'},'saved');
 assert.equal(s.fresh,false);assert.equal(s.draft.name,'src-u2ly74');assert.equal(s.base.name,'src-u2ly74');
 assert.equal(s.base.title,'回線');assert.equal(s.draft.title,'回線2');assert.equal(s.editorNotice,'saved');
 assert.equal(state.dirty(s.draft,s.base),true);
 const url=state.sourceURL({admin:{port:8787},stream:{}},'','src-u2ly74'.length?s.draft.name:'');
 assert.ok(url.url.endsWith('/source/src-u2ly74'));
 assert.equal(state.savePath(s.fresh,s.draft.name),'sources/src-u2ly74');
 // a saved source keeps its own name
 const saved={draft:{name:'demo',title:'t'},fresh:false};
 state.applySaved(saved,{name:'demo',title:'t'},{ok:true,name:'other'},'saved');
 assert.equal(saved.draft.name,'demo');assert.equal(saved.base.name,'demo');
 assert.equal(state.savePath(false,'a b'),'sources/a%20b');
});

test('sources.js saves through savePath and applySaved with the answer of the request',()=>{
 assert.match(sources,/const answer=await request\(savePath\(s\.fresh,snapshot\.name\),snapshot,s\.fresh\?'POST':'PUT'\);update\(x=>applySaved\(x,snapshot,answer,t\('src_saved'\)\)\);/);
});
