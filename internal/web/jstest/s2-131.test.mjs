// S2-131 (spec v0.80): a new source starts with a <style> that shows the font list, and the samples use the same list.
import {test} from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {newSourceBody,FONT_STACK} from '../assets/app/source-body.js';

const readme=l=>readFileSync(new URL('../../../samples/README'+l+'.md',import.meta.url),'utf8');

test('the starter body has a <style> with the font list, size, color and shadow, and uses its class',()=>{
 const body=newSourceBody([{id:'cam2'}]);
 assert.match(body,/^<style>\n\.text \{\n/);
 assert.ok(body.includes('font-family: '+FONT_STACK+';'));
 for(const p of ['font-size: 40px;','color: white;','text-shadow:'])assert.ok(body.includes(p),p);
 assert.ok(body.endsWith('</style>\n<span class="text">{cam2.kbps} kbps</span>'));
 assert.equal(FONT_STACK,'"BIZ UDPGothic", "Yu Gothic UI", "Meiryo", sans-serif');
});

test('every sample uses the same font list as the starter body, and the notes say how to write a font name',()=>{
 for(const l of ['','.en']){
  const s=readme(l);
  assert.ok(!s.includes('font-family: sans-serif'),l);
  assert.equal(s.split('font-family: '+FONT_STACK+';').length-1,5,l);
 }
 assert.match(readme(''),/「設定」→「個人用設定」→「フォント」/);
 assert.match(readme('.en'),/Settings → Personalization → Fonts/);
});
