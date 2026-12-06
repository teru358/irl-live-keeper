import {test} from 'node:test';
import assert from 'node:assert/strict';
import {templateCompletion,bodyCompletion,styleStart} from '../assets/app/template-lexer.js';
import {tokenizeTemplate} from './tokens.mjs';
const insideStyle=prefix=>styleStart(prefix)>=0;
import {newSourceBody,bodyAssetInsertion} from '../assets/app/source-body.js';
test('HTML attributes and template precedence',()=>{
 const ts=tokenizeTemplate('<span class="{if cam1.kbps < 8}low{end}">文字</span>');
 assert.ok(ts.some(t=>t.text==='span'&&t.style==='tagName'));
 assert.ok(ts.some(t=>t.text==='class'&&t.style==='attributeName'));
 assert.ok(ts.some(t=>t.text==='cam1.kbps'&&t.style==='variableName'));
});
test('raw style and comments suppress substitutions and completion',()=>{
 for(const text of ['<!-- {cam1.kbps} -->','<STYLE>.x { color:red; content:"{cam1.name}"; }</STYLE >']){
  assert.ok(!tokenizeTemplate(text).some(t=>t.style==='variableName'));
 }
 for(const prefix of ['<!-- {cam','<style>{cam'])assert.equal(templateCompletion(prefix),null);
 assert.equal(insideStyle('<style>/* </stylesheet> */'),true);
 assert.equal(insideStyle('<style>"</STYLE >"'),false);
 assert.equal(insideStyle('<!-- <style> -->'),false);
});
test('completion values and usable nested paths',()=>{
 const files=[{name:'a/b.png',usable:true},{name:'bad.png',usable:false}];
 assert.deepEqual(bodyCompletion('{cam',['cam1.kbps'],files).options.map(x=>x.label),['cam1.kbps']);
 assert.deepEqual(bodyCompletion('<img src="/source/files/a/',[],files).options.map(x=>x.label),['a/b.png']);
});
test('the body of a new source is a <style> and the text line, with the lowest numeric camera id or cam1',()=>{
 const style='<style>\n.text {\n  font-family: "BIZ UDPGothic", "Yu Gothic UI", "Meiryo", sans-serif;\n  font-size: 40px;\n  font-weight: bold;\n  color: white;\n  text-shadow: 2px 2px 4px black, 0 0 6px black;\n}\n</style>\n';
 assert.equal(newSourceBody([{id:'cam8'},{id:'cam2'}]),style+'<span class="text">{cam2.kbps} kbps</span>');
 assert.equal(newSourceBody([]),style+'<span class="text">{cam1.kbps} kbps</span>');
 assert.equal(newSourceBody(),style+'<span class="text">{cam1.kbps} kbps</span>');
});
test('asset insertion uses cursor context and preserves nested paths',()=>{
 assert.equal(bodyAssetInsertion('<style>.x { background: ',{from:25,to:25},true,'a/b.png').insert,'url("/source/files/a/b.png")');
 assert.equal(bodyAssetInsertion('<style>',{from:7,to:7},true,'a/b.png').insert,'.image { background: url("/source/files/a/b.png") no-repeat; }');
 assert.equal(bodyAssetInsertion('abc',{from:0,to:0},false,'a/b.png').from,3);
 assert.equal(bodyAssetInsertion('abc',{from:0,to:1},true,'x.svg').insert,'<img src="/source/files/x.svg">');
});
import {diagnosticRange} from '../assets/app/source-body.js';
import {applyPreview} from '../assets/app/sources-state.js';
test('diagnostics use Unicode columns and style warnings follow preview',()=>{
 assert.deepEqual(diagnosticRange('😀あx',2),{from:2,to:3});
 const state={draft:{body:''}};
 applyPreview(state,{text:'x',warnings:[{code:'template.style_literal',message:'literal'}]});
 assert.equal(state.warnings[0].code,'template.style_literal');
 applyPreview(state,{template_error:{line:2,column:3,error:'bad'}});
 assert.deepEqual(state.diagnostics,[{line:2,column:3,message:'bad'}]);
 assert.deepEqual(state.warnings,[]);
});
test('Japanese raw insertion and completion',()=>{
 const name='画像/夕焼け.png';
 assert.equal(bodyAssetInsertion('',{from:0,to:0},true,name).insert,`<img src="/source/files/${name}">`);
 assert.ok(bodyAssetInsertion('<style>',{from:7,to:7},true,name).insert.includes(name));
 const result=bodyCompletion('<img src="/source/files/画像/夕',[],[{name,usable:true}]);
 assert.equal(result.options[0].label,name);
 assert.ok(result.validFor('画像/夕'));
});
