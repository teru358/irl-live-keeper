// S2-103b (spec v0.43, chapter 14): the error of a field (red, aria-invalid, the changed field first), the order of the switch fields,
// the card that is added, the port field, and the scene list that is read again.
import {test} from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {SWITCH_KEYS,switchKeys,emptySwitch,orderedErrorPaths,firstErrorPath,fieldInvalid,clearFieldError,focusSettingError} from '../assets/app/settings-state.js';
import {failureState,receiveErrors} from '../assets/app/settings-flow.js';
import {focusAddedCard,commonOpen,cardOpen,switchOpen,emptyFold} from '../assets/app/camera-fold.js';
import {normalize} from '../assets/app/settings-pages.js';
import {sceneReloadNeeded,sceneReloadDelay} from '../assets/app/scene-reload.js';

const read=p=>readFileSync(new URL('../assets/'+p,import.meta.url),'utf8');
const css=read('style.css'),bare=css.replace(/\/\*[^]*?\*\//g,'');
const rules=[...bare.matchAll(/([^{}]+)\{([^{}]*)\}/g)].map(m=>({selector:m[1].replace(/\s+/g,' ').trim(),body:m[2].replace(/\s+/g,' ').trim()}));
const body=selector=>rules.filter(r=>r.selector===selector).map(r=>r.body).join(';');
const variables=selectors=>{const out={};for(const r of rules)if(selectors.includes(r.selector))for(const m of r.body.matchAll(/(--[a-z-]+)\s*:\s*(#[0-9a-fA-F]{6})\b/g))out[m[1]]=m[2];return out;};
const themes={light:variables([':root']),dark:variables([':root[data-theme="dark"]'])};
const lum=hex=>{const [r,g,b]=[1,3,5].map(i=>parseInt(hex.slice(i,i+2),16)/255).map(c=>c<=0.03928?c/12.92:((c+0.055)/1.055)**2.4);return 0.2126*r+0.7152*g+0.0722*b;};
const ratio=(a,b)=>{const [x,y]=[lum(a),lum(b)].sort((p,q)=>q-p);return (x+0.05)/(y+0.05);};
const t=key=>key;

// ---- 1. the colour of an error ----
test('the error of a field is red (--down): the letters are 4.5 or more on the surface and on the ground, in light and dark',()=>{
 const rule=body('.field-error');
 assert.match(rule,/color:\s*var\(--down\)/);
 assert.match(rule,/border-left-color:\s*var\(--down\)/);
 for(const [theme,v] of Object.entries(themes))for(const ground of ['--surface','--bg'])
  assert.ok(ratio(v['--down'],v[ground])>=4.5,theme+' down on '+ground+' '+ratio(v['--down'],v[ground]).toFixed(2));
});
test('the field errors of the settings pages carry the red class (the other .warn notes stay as they were)',()=>{
 const src=read('app/settings.js');
 assert.equal((src.match(/class="warn field-error" role="alert"/g)||[]).length,4);
 assert.match(src,/id=\$\{id\+'-error'\} class="warn field-error" role="alert"/);
 assert.match(src,/<p class="warn">\$\{t\('settings_lan_notice_short'\)\}<\/p>/);
 assert.match(body('.warn'),/border-left:\s*4px solid var\(--low\)/);
});

// ---- 2. aria-invalid ----
test('aria-invalid: "true" while the field has an error; the user changing the field takes both away',()=>{
 const errors={'cameras[cam2].switch.low_sec':'x'};
 assert.equal(fieldInvalid(errors,'cameras[cam2].switch.low_sec'),'true');
 assert.equal(fieldInvalid(errors,'cameras[cam2].switch.down_sec'),'');
 assert.equal(fieldInvalid({},'a'),'');
 const s={errors:{'a':'x','b':'y'}};
 clearFieldError(s,'a');
 assert.deepEqual(Object.keys(s.errors),['b']);
 assert.equal(fieldInvalid(s.errors,'a'),'');
 clearFieldError({errors:undefined},'a');
});
test('aria-invalid is on the input and on the select, and set() takes the error of the changed field away',()=>{
 const src=read('app/settings.js');
 assert.equal((src.match(/aria-invalid=\$\{fieldInvalid\(s\.errors,path\)\|\|nothing\}/g)||[]).length,4);// SI-8: the select of the collection is the 4th (the input, the select of the choices, the select of the scenes, the select of the collection)
 assert.match(src,/<select id=\$\{id\}[^>]*aria-invalid=/);
 assert.match(src,/aria-describedby=\$\{id\+'-error'\} aria-invalid=\$\{fieldInvalid\(s\.errors,path\)\|\|nothing\} @input=/);
 assert.match(src,/function set\(path,value\)\{update\(s=>\{clearNotice\(s\);clearFieldError\(s,path\);/);
});

// ---- 3. the order of the switch fields ----
test('the switch fields: auto, threshold of LOW, seconds before LOW, seconds before DOWN, recovery threshold, recovery duration',()=>{
 assert.deepEqual(SWITCH_KEYS,['auto_enabled','fail_kbps','low_sec','down_sec','recover_kbps','recover_sec']);
 // the common settings come from the server in the order of the names
 assert.deepEqual(switchKeys({auto_enabled:true,down_sec:2,fail_kbps:800,low_sec:5,recover_kbps:1500,recover_sec:10}),SWITCH_KEYS);
 // a card has no auto switch, and an unknown key goes last
 assert.deepEqual(switchKeys({down_sec:null,fail_kbps:null,low_sec:null,recover_kbps:null,recover_sec:null,zzz:1}),['fail_kbps','low_sec','down_sec','recover_kbps','recover_sec','zzz']);
 assert.deepEqual(Object.keys(emptySwitch()),['fail_kbps','low_sec','down_sec','recover_kbps','recover_sec']);
 assert.ok(Object.values(emptySwitch()).every(v=>v===null));
 assert.deepEqual(Object.keys(normalize({switch:null}).switch),['fail_kbps','low_sec','down_sec','recover_kbps','recover_sec']);
});
test('one list orders the common fields, the fields of a card and the row of a new card',()=>{
 const src=read('app/settings.js');
 assert.match(src,/switch:SWITCH_KEYS/);
 assert.match(src,/for\(const k of THRESHOLD_KEYS\)if\(keys\.includes\(k\)\)cells\[k\]=field\(s,value\[k\],k,path\+'\.'\+k\)/);
 assert.match(src,/keys\.filter\(k=>!THRESHOLD_KEYS\.includes\(k\)\)\.map\(k=>field\(s,value\[k\],k,path\+'\.'\+k\)\)/);
 assert.match(src,/keys=switchKeys\(value\|\|\{\}\)/);
 assert.match(src,/switch:emptySwitch\(\)\}/);
 assert.doesNotMatch(src,/Object\.keys\(value\|\|\{\}\)\.map\(k=>field/);
});

// ---- 4. the focus goes to the first wrong field of the page ----
test('wrong fields come in the order of the page: low before down (the map of the server is in the order of the names)',()=>{
 const errors={'cameras[cam2].switch.down_sec':'a','cameras[cam2].switch.low_sec':'b','cameras[cam2].switch.recover_kbps':'c','cameras[cam2].switch.fail_kbps':'d'};
 assert.deepEqual(orderedErrorPaths(errors),['cameras[cam2].switch.fail_kbps','cameras[cam2].switch.low_sec','cameras[cam2].switch.down_sec','cameras[cam2].switch.recover_kbps']);
 assert.equal(firstErrorPath({'switch.down_sec':'a','switch.low_sec':'b'}),'switch.low_sec');
 // blocks keep the order they came in; other fields keep theirs
 assert.deepEqual(orderedErrorPaths({'cameras[cam1].name':'n','cameras[cam2].switch.down_sec':'a','cameras[cam2].switch.low_sec':'b','stream.app':'s'}),['cameras[cam1].name','cameras[cam2].switch.low_sec','cameras[cam2].switch.down_sec','stream.app']);
 assert.equal(firstErrorPath({}),undefined);
 assert.equal(firstErrorPath(undefined),undefined);
});
function fakeDoc(ids,{position=false}={}){
 const log=[],els={};
 ids.forEach((id,i)=>{
  const detail={open:false,parentElement:null,closest:()=>null};
  els['setting-'+id]={id,i,detail,focus(){log.push('focus '+id);},scrollIntoView(){log.push('scroll '+id);},closest:()=>detail,
   ...(position?{compareDocumentPosition:other=>other.i>i?4:2}:{})};
 });
 return {log,els,getElementById:id=>els[id]||null};
}
test('focus: the first wrong field of the page gets it (low, not the empty down field), and the fold around it opens',()=>{
 const doc=fakeDoc(['cameras[cam2].switch.down_sec','cameras[cam2].switch.low_sec']);
 focusSettingError({'cameras[cam2].switch.down_sec':'a','cameras[cam2].switch.low_sec':'b'},doc);
 assert.deepEqual(doc.log,['focus cameras[cam2].switch.low_sec','scroll cameras[cam2].switch.low_sec']);
 assert.equal(doc.els['setting-cameras[cam2].switch.low_sec'].detail.open,true);
});
test('focus: with elements in the page, the one that comes first in the page gets it (the common settings before the cards)',()=>{
 const doc=fakeDoc(['switch.low_sec','cameras[cam1].name'],{position:true});
 focusSettingError({'cameras[cam1].name':'a','switch.low_sec':'b'},doc);
 assert.equal(doc.log[0],'focus switch.low_sec');
 const none=fakeDoc([]);
 focusSettingError({'x.y':'a'},none);
 focusSettingError({},none);
 assert.deepEqual(none.log,[]);
});
test('the page and the group of a failed save come from the first wrong field in the page order',()=>{
 const s={data:{field_locations:{'cameras[].switch.low_sec':{page:'cameras',group:'camera'}}},errors:{},fold:emptyFold()};
 const target=failureState(s,{message:'m',fields:{'cameras[cam2].switch.down_sec':'a','cameras[cam2].switch.low_sec':'b'}},t,'cameras');
 assert.equal(target,'');
 assert.equal(s.group,'camera');
 assert.equal(cardOpen(s,'cam2'),true);
 assert.equal(switchOpen(s,'cam2'),true);
 const r={data:null,errors:{},fold:emptyFold()};
 receiveErrors(r,{errors:{'switch.down_sec':'a','switch.low_sec':'b'},message:'m'});
 assert.equal(commonOpen(r),true);
 assert.equal(r.carryErrors,true);
});

// ---- 5. the card that is added ----
function fakeCards(ids){
 const log=[],els={};
 for(const id of ids){
  els['camera-'+id]={scrollIntoView:o=>log.push('scroll '+id+' '+o.block)};
  els['setting-cameras['+id+'].name']={focus:o=>log.push('focus '+id+' '+JSON.stringify(o))};
 }
 return {log,getElementById:id=>els[id]||null};
}
test('add: the page is sent to the new card (start of the card), the name field has the focus and does not scroll by itself',()=>{
 const doc=fakeCards(['cam3']);
 assert.equal(focusAddedCard(doc,'cam3'),true);
 assert.deepEqual(doc.log,['focus cam3 {"preventScroll":true}','scroll cam3 start']);
 assert.equal(focusAddedCard(doc,'cam4'),false);
});
test('add: the new card is sent after it is drawn, and its scroll margin clears the header and the tab bar',()=>{
 const src=read('app/settings.js');
 assert.match(src,/set\(path,rows\);\s*\/\/[^\n]*\n\s*if\(cameras\)queueMicrotask\(\(\)=>focusAddedCard\(document,id\)\);/);
 const rule=body('.camera-card');
 assert.match(rule,/scroll-margin-top:\s*calc\(var\(--top-h\) \+ var\(--s4\)\)/);
 assert.match(rule,/scroll-margin-bottom:/);
});

// ---- 6. the port field ----
test('the port that is sent is not on the screen (v0.52): no inherited-port field, no rule of its own',()=>{
 const src=read('app/settings.js');
 assert.ok(!src.includes('inheritedPort')&&!src.includes('port-inherit'));
 assert.equal(body('.settings-field.port-inherit>span:not(.password-control)>input[type=number]'),'');
 assert.match(body('.settings-field>span:not(.password-control)>input[type=number]'),/max-width:\s*12em/);
});

// ---- 7. the scene list is read again ----
const status=(streaming,states,connected=true)=>({obs:{connected,streaming},cameras:states.map((state,i)=>({id:'cam'+(i+1),state}))});
test('scene list: read again when the stream starts or stops, or a camera changes its state; not for the rest',()=>{
 assert.equal(sceneReloadNeeded(status(false,['OK','OK']),status(true,['OK','OK'])),true);
 assert.equal(sceneReloadNeeded(status(true,['OK','OK']),status(false,['OK','OK'])),true);
 assert.equal(sceneReloadNeeded(status(true,['OK','OK']),status(true,['OK','DOWN'])),true);
 assert.equal(sceneReloadNeeded(status(true,['OK','OK']),status(true,['OK','OK'])),false);
 assert.equal(sceneReloadNeeded(undefined,status(true,['OK'])),false);
 assert.equal(sceneReloadNeeded(status(false,['OK']),status(true,['OK'],false)),false);
 assert.ok(sceneReloadDelay>=1000&&sceneReloadDelay<=5000);
 assert.match(read('app/main.js'),/if\(sceneReloadNeeded\(old,s\.status\)\)\{loadScenes\(\);setTimeout\(loadScenes,sceneReloadDelay\);\}/);
});
