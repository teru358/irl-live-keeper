// The IME in the fields of the admin password while the password is shown (ime-guard.js; the request of the user on 2026-12-12).
import {test} from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {halfWidth,isPlain,afterComposition,compositionStart,compositionEnd} from '../assets/app/ime-guard.js';

const read=name=>readFileSync(new URL('../assets/'+name,import.meta.url),'utf8');
const ui=lang=>JSON.parse(readFileSync(new URL('../../i18n/locales/'+lang+'.json',import.meta.url),'utf8')).ui;
// A field with a value and a selection; commit(data) does what the browser does between the start and the end of a composition.
function field(value,start=value.length,end=start){
 const log={set:[],blocked:0},el={value,selectionStart:start,selectionEnd:end,setSelectionRange(a,b){this.selectionStart=a;this.selectionEnd=b;}};
 return {el,log,commit(data){
  compositionStart({target:el});
  el.value=el.value.slice(0,el.selectionStart)+data+el.value.slice(el.selectionEnd);
  compositionEnd({target:el,data},{set:v=>log.set.push(v),blocked:()=>{log.blocked++;},later:fn=>fn()});
 }};
}
test('full-width letters, numbers, symbols and the space become half-width; kana and kanji are not plain',()=>{
 assert.equal(halfWidth('ＡＢｃ１２３！＠～　'),'ABc123!@~ ');
 assert.ok(isPlain('abc 123!~'));
 for(const word of ['あ','ア','ｱ','漢','。','ー','￥'])assert.ok(!isPlain(halfWidth(word)),word);
});
test('kana and kanji are taken out again, where the caret was, and the person is told once',()=>{
 const f=field('abcdef',3);f.commit('にほん');
 assert.equal(f.el.value,'abcdef');assert.equal(f.el.selectionStart,3);assert.deepEqual(f.log,{set:['abcdef'],blocked:1});
 const mixed=field('ab');mixed.commit('パス123');
 assert.equal(mixed.el.value,'ab');assert.equal(mixed.log.blocked,1);
});
test('a selection that the composition replaced comes back when the text is refused',()=>{
 const f=field('abcdef',1,4);f.commit('あ');
 assert.equal(f.el.value,'abcdef');
});
test('full-width text stays as half-width text, and nothing is said',()=>{
 const f=field('abcd',2);f.commit('Ｘ９');
 assert.equal(f.el.value,'abX9cd');assert.equal(f.el.selectionStart,4);assert.deepEqual(f.log,{set:['abX9cd'],blocked:0});
});
test('plain text that a keyboard composes (phones) and a cancelled composition are left alone',()=>{
 const f=field('ab');f.commit('cd');
 assert.equal(f.el.value,'abcd');assert.deepEqual(f.log,{set:[],blocked:0});
 f.commit('');
 assert.deepEqual(f.log,{set:[],blocked:0});
 assert.equal(afterComposition({value:'',start:0,end:0},'abc'),null);
});
test('an end without a start does nothing',()=>{
 const el={value:'あ'};
 assert.doesNotThrow(()=>compositionEnd({target:el,data:'あ'},{set:()=>assert.fail('set'),blocked:()=>assert.fail('blocked')}));
 assert.equal(el.value,'あ');
});
test('the login, the first password and the admin password of the settings use it; the other passwords do not',()=>{
 const shell=read('app/shell.js'),settings=read('app/settings.js');
 assert.equal(shell.match(/@compositionstart=\$\{compositionStart\}/g)?.length,2);
 assert.match(shell,/imeEnd\('password'\)/);assert.match(shell,/imeEnd\('confirmation'\)/);
 assert.equal(shell.match(/id="password-note"/g)?.length,1);
 assert.equal(shell.match(/aria-describedby="password-note login-error"/g)?.length,2);
 assert.equal(shell.match(/autocapitalize="none" spellcheck="false"/g)?.length,2);
 assert.match(settings,/guarded=path==='admin\.password'/);
 assert.match(settings,/@compositionstart=\$\{guarded\?compositionStart:nothing\}/);
});
test('the sentence exists in both languages, and the README tells the module',()=>{
 assert.match(ui('ja').password_ime,/半角/);assert.match(ui('en').password_ime,/half-width/);
 assert.ok(read('app/README.md').includes('ime-guard.js'));
});
