// S2-113 fix: a new source takes the name the server decided (the answer of the POST), so the URL and the next save are right.
import {test} from 'node:test';
import assert from 'node:assert/strict';
import * as state from '../assets/app/sources-state.js';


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

test('the answer of a save of A that arrives after the editor was closed and B opened does not touch B',()=>{
 const s={defaults:{obs_width:800,obs_height:200},broken:{},busy:false};
 state.openEditor(s,{name:'a',title:'A',body:'a',obs_width:800,obs_height:200});
 const started=1,snapshot=structuredClone(s.draft);
 s.busy=true;
 state.clearEditor(s);assert.equal(s.busy,false);
 const current=2;
 state.openEditor(s,{name:'b',title:'B',body:'b',obs_width:800,obs_height:200});
 const before=structuredClone({draft:s.draft,base:s.base,fresh:s.fresh,editorNotice:s.editorNotice});
 assert.equal(state.saveFinished(s,started,current,snapshot,{ok:true,name:'a'},'saved'),false);
 assert.deepEqual({draft:s.draft,base:s.base,fresh:s.fresh,editorNotice:s.editorNotice},before);
 assert.equal(s.draft.name,'b');
 // a new source B (fresh) is not turned into a saved one by the answer of A either
 state.clearEditor(s);state.openEditor(s,null);
 assert.equal(state.saveFinished(s,2,3,snapshot,{ok:true,name:'src-x'},'saved'),false);
 assert.equal(s.fresh,true);assert.equal(s.draft.name,'');assert.equal(s.base.name,'');
 // the same editor takes it
 assert.equal(state.saveFinished(s,3,3,{...s.draft,title:'t'},{ok:true,name:'src-x'},'saved'),true);
 assert.equal(s.fresh,false);assert.equal(s.draft.name,'src-x');
});
