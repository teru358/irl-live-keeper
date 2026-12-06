// S2-114: the review of the source page 2 (spec v0.62): the top row, no insert button and no 素材 section, condition examples,
// the URL name (renaming), and the test of the line for each camera.
import {test} from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import * as state from '../assets/app/sources-state.js';
import {titleField} from '../assets/app/source-field.js';
import {editorInsertion} from '../assets/app/sources-state.js';
import {createRename} from '../assets/app/rename-dialog.js';
import {confirmSpec} from '../assets/app/confirm-dialog.js';

const read=name=>readFileSync(new URL('../assets/'+name,import.meta.url),'utf8');
const locale=lang=>JSON.parse(readFileSync(new URL('../../i18n/locales/'+lang+'.json',import.meta.url),'utf8')).ui;
const ui={ja:locale('ja'),en:locale('en')};
const sources=read('app/sources.js'),css=read('style.css');

// ---- fakes: a lit-like html that keeps the handlers, and a dialog that has no DOM ----
function fakeHTML(){
 const handlers=[];
 const text=v=>Array.isArray(v)?v.map(text).join(''):v&&typeof v==='object'?v.parts.map((p,i)=>p+(i<v.values.length?text(v.values[i]):'')).join(''):typeof v==='function'?'<fn#'+(handlers.push(v)-1)+'>':v===undefined||v===null||v===false?'':String(v);
 return {handlers,html:(parts,...values)=>({parts:[...parts],values}),text};
}

test('the top row: the unsaved mark is by the label, the buttons are not in the label and are level with the bottom of the input',()=>{
 const f=fakeHTML();
 const view=(unsaved)=>f.text(titleField({html:f.html,live:v=>v,nothing:''},{s:{draft:{title:'t'},busy:false,fieldErrors:{}},t:k=>k,onInput(){},unsaved,actions:f.html`<div class="source-actions">BUTTONS</div>`}));
 const saved=view(false),dirty=view(true);
 assert.ok(!saved.includes('source-dirty'));
 // the mark is in the row of the label, before the input; the buttons are after the input and outside of any label
 assert.match(dirty,/<div class="source-label"><label for="source-title">src_title<\/label><span class="source-dirty">src_unsaved<\/span><\/div>/);
 assert.ok(dirty.indexOf('src_unsaved')<dirty.indexOf('<input'));
 assert.ok(dirty.indexOf('<input')<dirty.indexOf('BUTTONS'));
 assert.ok(dirty.indexOf('BUTTONS')>dirty.indexOf('</label>'));
 assert.ok(!dirty.slice(dirty.indexOf('<label'),dirty.indexOf('</label>')).includes('BUTTONS'));
 // the unsaved mark is not in the buttons of the page
 assert.ok(!/source-actions[^`]*source-dirty/.test(sources));
 // the row of the input and the buttons is aligned at the bottom, and wraps; at a narrow width the buttons take a line of their own
 assert.match(css,/\.source-title-row\s*\{[^}]*align-items:\s*flex-end/);
 assert.match(css,/\.source-title-row\s*\{[^}]*flex-wrap:\s*wrap/);
 assert.match(css,/@media\(max-width:899px\)\s*\{[^@]*\.source-title-row > \.source-actions\s*\{\s*flex-basis:100%/);
});

test('no button that puts in a condition, no select of an image, no 素材 section: the editor has the drop note under the body',()=>{
 for(const word of ['source-insert','source-insert-file','source-upload','src_condition','src_files','src_upload','src_insert','removeFile','fileNotices','class="source-file','fileAccept'])assert.ok(!(sources+css+read('app/sources-state.js')).includes(word),word);
 for(const lang of ['ja','en'])for(const key of ['src_condition','src_files','src_upload','src_upload_names','src_insert','src_used','src_file_used_note','src_line'])assert.equal(ui[lang][key],undefined,lang+' '+key);
 assert.ok(!/\.source-insert|\.source-file/.test(css));
 // the drop still works: on the edit column, and on the body (the editor takes the files that are dropped on it)
 assert.match(sources,/class="source-edit" @dragover=\$\{dragover\} @drop=\$\{drop\}/);
 assert.match(sources,/onFiles:uploadFiles/);
 assert.match(sources,/<p class="hint source-drop-note">\$\{t\('src_drop_note'\)\}<\/p>/);
 assert.ok(sources.indexOf('id="source-body"')<sources.indexOf('source-drop-note'));
 assert.equal(ui.ja.src_drop_note,'画像をドロップすると、カーソルの位置に挿入されます');
 assert.ok(ui.en.src_drop_note);
 // the list of the files is still read: the completion of /source/files/ uses it
 assert.match(sources,/files:\(\)=>store\.get\(\)\.files/);
 assert.match(sources,/async function open\(src\)\{[^\n]*refreshFiles\(\)/);
});

test('the examples of conditions: four, the lowest-numbered camera, no group without a camera',()=>{
 const t=key=>key;
 assert.equal(state.conditionExamples([],t),null);assert.equal(state.conditionExamples(undefined,t),null);
 const group=state.conditionExamples([{id:'cam3'},{id:'cam2'},{id:'cam10'}],t);
 assert.equal(group.key,'examples');assert.equal(group.title,'src_examples');
 assert.deepEqual(group.rows.map(r=>[r.name,r.condition]),[
  ['src_example_poor','cam2.state == "LOW" or cam2.state == "DOWN"'],
  ['src_example_offline','not cam2.online'],
  ['src_example_standby','standby.owner != "none"'],
  ['src_example_streaming','obs.streaming'],
 ]);
 assert.deepEqual(ui.ja.src_example_poor+ui.ja.src_example_offline+ui.ja.src_example_standby+ui.ja.src_example_streaming,'回線が悪いとき受信していないとき待機中のとき配信中のとき');
 assert.equal(ui.ja.src_examples,'条件の例');
 for(const key of ['src_examples','src_example_poor','src_example_offline','src_example_standby','src_example_streaming'])assert.ok(ui.en[key],key);
 // the group is the first of the list of values, and the list is not "empty" because of it; a click puts the example in
 const list=sources.slice(sources.indexOf('const valuesList='),sources.indexOf('function view('));
 assert.ok(list.indexOf('examples.title')<list.indexOf('repeat(groups'));
 assert.match(list,/!groups\.length&&!examples\?html`<p class="hint">\$\{t\('src_values_empty'\)\}/);
 assert.match(list,/@click=\$\{\(\)=>insertExample\(v\.condition\)\}/);
});

test('a click on an example puts {if …}{end} at the cursor and the cursor goes between the } and the {end}',()=>{
 const {text,cursor}=state.exampleInsertion('obs.streaming');
 assert.equal(text,'{if obs.streaming}{end}');assert.equal(text.slice(0,cursor),'{if obs.streaming}');assert.equal(text.slice(cursor),'{end}');
 // with the cursor in the middle of a body, the example goes there, and the cursor is after the }
 const doc='<b>ab</b>';
 const change=editorInsertion(doc,{from:5,to:5},true,text);
 const next=doc.slice(0,change.from)+change.insert+doc.slice(change.to);
 assert.equal(next,'<b>ab{if obs.streaming}{end}</b>');
 assert.equal(state.insertionCursor(change,cursor),5+'{if obs.streaming}'.length);
 // a value goes with the cursor after it, as before
 assert.equal(state.insertionCursor(editorInsertion(doc,{from:3,to:3},true,'{x}')),6);
 // the editor takes the offset
 assert.match(read('app/editor-codemirror.js'),/const insert=\(text,asset=false,cursor\)=>/);
 assert.match(read('app/editor-codemirror.js'),/anchor:insertionCursor\(change,cursor\)/);
});

// ---- the window that renames ----
function fakeDialog(){
 const listeners={},input={name:'input',focused:0,focus(){this.focused++;}},yes={focused:0,focus(){this.focused++;}},no={focused:0,focus(){this.focused++;}};
 return {
  attributes:{},open:false,removed:false,input,
  setAttribute(k,v){this.attributes[k]=v;},
  showModal(){this.open=true;},
  querySelector(sel){return sel==='[data-rename-input]'?input:sel==='[data-confirm="yes"]'?yes:sel==='[data-confirm="no"]'?no:null;},
  addEventListener(type,f){(listeners[type]||=[]).push(f);},
  removeEventListener(type,f){listeners[type]=(listeners[type]||[]).filter(x=>x!==f);},
  contains:()=>false,
  close(){if(!this.open)return;this.open=false;for(const f of [...(listeners.close||[])])f();},
  cancel(){const e={prevented:false,preventDefault(){this.prevented=true;}};for(const f of listeners.cancel||[])f(e);if(!e.prevented)this.close();return e.prevented;},
  remove(){this.removed=true;},
 };
}
function setup(submit,value='source1'){
 const f=fakeHTML(),dialogs=[],doc={body:{append(){}},activeElement:null,createElement:()=>{const d=fakeDialog();dialogs.push(d);return d;}};
 const ask=createRename({document:doc,html:f.html,render:(template,el)=>{el.rendered=f.text(template);},live:v=>v,nothing:'',defer:fn=>fn()});
 const t=k=>k;
 const spec={...confirmSpec(t,{title:'title',lines:['warning']}),label:'label',value,submit};
 const opener={isConnected:true,disabled:false,focused:0,focus(){this.focused++;}};
 const answer=ask(spec,opener);
 const dialog=dialogs[0];
 // the handlers in the order they were drawn: yes, no, input @input, @keydown
 const handler=(re)=>{const m=[...dialog.rendered.matchAll(new RegExp(re.source,'g'))];return f.handlers[Number(m.at(-1)[1])];};
 const yes=()=>handler(/data-confirm="yes" [^>]*?@click=<fn#(\d+)>/);
 return {f,dialog,answer,opener,yes,type:v=>handler(/@input=<fn#(\d+)>/)({target:{value:v}}),key:k=>handler(/@keydown=<fn#(\d+)>/)({key:k,preventDefault(){}})};
}

test('the rename window: the warning is in it, the name is prefilled, the focus goes to the input, 「変える」 sends the name and the answer is what the server said',async()=>{
 const sent=[];
 const w=setup(async v=>{sent.push(v);return v;});
 assert.equal(w.dialog.attributes['aria-labelledby'],'rename-1-title');
 assert.match(w.dialog.rendered,/<h2 id=rename-1-title>title<\/h2>/);
 assert.match(w.dialog.rendered,/<p>warning<\/p>/);
 assert.match(w.dialog.rendered,/<label for=rename-1-input>label<\/label><input id=rename-1-input name="source-rename" data-rename-input/);
 assert.equal(w.dialog.open,true);assert.ok(w.dialog.input.focused>=1);
 assert.ok(!w.dialog.rendered.includes('aria-invalid=true'));
 w.type('main');
 w.key('Enter');
 assert.equal(await w.answer,'main');assert.deepEqual(sent,['main']);
 assert.equal(w.dialog.removed,true);
});

test('a refusal of the server is the error of the field and the window stays open; typing takes the error back; the next try can succeed',async()=>{
 let calls=0;
 const w=setup(async v=>{calls++;if(calls===1)throw Object.assign(Error('同じ名前があります'),{code:'sources.duplicate'});return v;});
 w.type('taken');
 w.yes()();
 await new Promise(r=>setImmediate(r));
 assert.equal(w.dialog.open,true);
 assert.match(w.dialog.rendered,/aria-invalid=true/);
 assert.match(w.dialog.rendered,/aria-describedby=rename-1-error/);
 assert.match(w.dialog.rendered,/<small id=rename-1-error class="warn source-field-error" role="alert">同じ名前があります<\/small>/);
 assert.ok(!/\?disabled=true/.test(w.dialog.rendered),'the buttons and the input can be used again');
 w.type('taken2');
 assert.ok(!w.dialog.rendered.includes('aria-invalid=true'));
 w.yes()();
 assert.equal(await w.answer,'taken2');assert.equal(calls,2);
});

test('cancel, Escape and an unchanged name leave everything as it is: no request, the answer is null, the focus goes back to the opener',async()=>{
 let calls=0;
 const submit=async()=>{calls++;return 'x';};
 // 「やめる」
 let w=setup(submit);
 w.type('other');
 w.f.handlers.find((h,i)=>new RegExp('data-confirm="no" [^>]*?@click=<fn#'+i+'>').test(w.dialog.rendered))();
 assert.equal(await w.answer,null);
 // Escape
 w=setup(submit);w.dialog.cancel();
 assert.equal(await w.answer,null);assert.ok(w.opener.focused>=1);
 // the same name: nothing to send
 w=setup(submit);w.yes()();
 assert.equal(await w.answer,null);
 w=setup(submit);w.type('source1');w.key('Enter');
 assert.equal(await w.answer,null);
 assert.equal(calls,0);
});

test('while the name is on its way the window cannot be closed by Escape and the buttons and the input are disabled',async()=>{
 let release;
 const w=setup(()=>new Promise(r=>{release=r;}));
 w.type('main');w.yes()();
 assert.match(w.dialog.rendered,/\?disabled=true/);
 assert.equal(w.dialog.cancel(),true);assert.equal(w.dialog.open,true);
 release('main');
 assert.equal(await w.answer,'main');
});

test('sources.js: the list card has the button, the window opens with the warning and the chars, the answer of the server is shown and the list is read again',()=>{
 assert.match(sources,/@click=\$\{e=>rename\(src,e\.currentTarget\)\}>\$\{t\('src_rename'\)\}/);
 // the rename button is in the folded part of the card (S2-116); the editor shows the URL but does not rename
 assert.match(sources,/\$\{cardMore\(src,s\)\}/);
 assert.ok(!/cardMore\(s\.draft/.test(sources));
 const fn=sources.slice(sources.indexOf('async function rename('),sources.indexOf('function insertBody('));
 assert.match(fn,/lines:\[t\('src_rename_warning'\),t\('src_rename_chars'\)\]/);
 assert.match(fn,/request\('sources\/'\+encodeURIComponent\(src\.name\)\+'\/rename',\{name:value\}\)/);
 assert.match(fn,/\.name;\n/);
 assert.match(fn,/data-rename=|\[data-rename=/);
 assert.match(fn,/await load\(\)/);
 assert.equal(ui.ja.src_rename_warning,'OBS のブラウザソースの URL も直す必要があります。直すまで OBS のソースは空になります。');
 for(const key of ['src_rename','src_rename_of','src_rename_title','src_rename_warning','src_rename_chars','src_rename_label','src_rename_yes','src_rename_no','src_renamed'])for(const lang of ['ja','en']){assert.ok(ui[lang][key],lang+' '+key);}
 assert.ok(ui.ja.src_rename_of.includes('{name}')&&ui.en.src_rename_of.includes('{name}')&&ui.ja.src_renamed.includes('{name}')&&ui.en.src_renamed.includes('{name}'));
});

// ---- the test of the line for each camera ----
test('the test bar has a row for each camera of the settings; the list page and the editor use the same bar',()=>{
 const bar=sources.slice(sources.indexOf('const cameraTest='),sources.indexOf('const copy='));
 assert.match(bar,/cameraTest\(cameraTestModel\(s,s\.settings\?\.cameras,t\)\)/);
 assert.match(bar,/segments\(t\('src_camera_state'\),cameraChoices,row\.state,value=>chooseCam\(row\.ids\|\|\[row\.id\],value\)/);
 assert.match(bar,/<input name=\$\{'source-test-kbps-'\+row\.id\} type="number" min="0"/);
 assert.match(bar,/\?disabled=\$\{row\.kbpsDisabled\}/);
 assert.equal([...sources.matchAll(/\$\{testBar\(s\)\}/g)].length,2);
 assert.ok(!sources.includes("t('src_line')"));
 // a camera taken out of the settings while selected is dropped when the settings are read
 assert.match(sources,/pruneCameras\(s,s\.settings\?\.cameras\)/);
 // typing a kbps sends the new situation to OBS when the typing stops, not at each key
 assert.match(sources,/typeKbps=\(ids,raw\)=>\{change\(x=>\{for\(const id of ids\)setCameraKbps\(x,id,raw\);x\.testNotice='';\}\);clearTimeout\(kbpsTimer\);kbpsTimer=setTimeout\(\(\)=>\{kbpsTimer=null;retest\(\);\},400\);\}/);
 assert.match(css,/\.source-camera-test\s*\{[^}]*display:\s*flex/);
});

test('the preview and the values of a source are asked with the cameras that are chosen: no line, no camera at the current value',()=>{
 const s=state.testInitial();
 state.chooseCamera(s,'cam2','LOW');state.setCameraKbps(s,'cam2','700');
 const request=state.previewRequest(null,['a'],state.simulateOf(s));
 assert.deepEqual(request,{names:['a'],simulate:{cameras:{cam2:{state:'LOW',kbps:700}}}});
 assert.equal(JSON.stringify(request).includes('"line"'),false);
 // the badge on the list of values follows the cameras too
 assert.match(sources,/\$\{testActive\(s\)\?html`/);
 assert.equal(state.testActive(s),true);
 // the switch 「OBS にも反映」 is usable when only a camera is chosen, and with everything at the current value too
 assert.deepEqual(state.obsSwitchState({streaming:false,test:false,...s}),{disabled:false,reason:'src_obs_hint'});
 assert.deepEqual(state.obsSwitchState({streaming:false,test:false,...state.testInitial()}),{disabled:false,reason:'src_obs_hint'});
});

test('the texts of the camera choices are in both languages',()=>{
 for(const lang of ['ja','en'])for(const key of ['src_actual','src_line_OK','src_line_LOW','src_line_DOWN','src_standby','src_stream','src_test'])assert.ok(ui[lang][key],lang+' '+key);
});

test('after a rename the focus goes to the button of the new card; a name that is gone (404) re-reads the list once and is not a notice; the cameras of the settings are followed',()=>{
 assert.match(sources,/data-rename=\$\{src\.name\}/);
 assert.match(sources,/if\(name\)setTimeout\(\(\)=>\{const b=root\.querySelector\('\[data-rename="'\+CSS\.escape\(name\)\+'"\]'\);const d=b\?\.closest\('details'\);if\(d\)d\.open=true;b\?\.focus\(\);\},0\);/);
 // the notice and the list are taken in when the server answers, even if the window was closed meanwhile
 const fn=sources.slice(sources.indexOf('async function rename('),sources.indexOf('function insertBody('));
 assert.ok(fn.indexOf('await load()')<fn.indexOf('await askRename'));
 assert.match(sources,/else if\(e\.status===404\)relist\(\);\n\s*else fail\(e\);/);
 assert.match(sources,/async function relist\(\)\{if\(relisting\)return;relisting=true;try\{await load\(\);\}finally\{relisting=false;\}\}/);
 assert.match(sources,/syncCameras\(e\.detail\.cameras\)/);
});

test('Enter that confirms an IME composition does not send the name',async()=>{
 let sent=0;
 const w=setup(async v=>{sent++;return v;});
 w.type('main');
 const key=(e)=>[...w.dialog.rendered.matchAll(/@keydown=<fn#(\d+)>/g)].map(m=>w.f.handlers[Number(m[1])]).at(-1)(e);
 key({key:'Enter',isComposing:true,preventDefault(){}});
 key({key:'Enter',keyCode:229,preventDefault(){}});
 assert.equal(sent,0);assert.equal(w.dialog.open,true);
 w.key('Enter');
 assert.equal(await w.answer,'main');assert.equal(sent,1);
});
