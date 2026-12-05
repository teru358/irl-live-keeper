// S2-120 (spec v0.70): the two lines on the strip of a camera have the colour of their state, a short name and the number, and their names go apart.
import {test} from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {thresholdTicks,TICK_LEFT_LIMIT} from '../assets/app/threshold-ticks.js';
const css=readFileSync(new URL('../assets/style.css',import.meta.url),'utf8');
const main=readFileSync(new URL('../assets/app/main.js',import.meta.url),'utf8');
const loc=l=>JSON.parse(readFileSync(new URL('../../i18n/locales/'+l+'.json',import.meta.url),'utf8')).ui;
const ja=loc('ja'),en=loc('en');
const t=k=>ja[k];
const rules=[...css.replace(/\/\*[^]*?\*\//g,'').matchAll(/([^{}]+)\{([^{}]*)\}/g)].map(m=>({selector:m[1].replace(/\s+/g,' ').trim(),body:m[2]}));
const body=sel=>rules.filter(r=>r.selector===sel).map(r=>r.body).join(';');

test('the LOW line and the recover line: the name and the number, the place, the side',()=>{
 const [low,rec]=thresholdTicks({fail_kbps:800,recover_kbps:1500},3750,t);
 assert.deepEqual([low.kind,low.label,low.side],['low','LOW 800','left']);
 assert.deepEqual([rec.kind,rec.label,rec.side],['recover','回復 1500','right']);
 assert.equal(Math.round(low.left*100)/100,21.33);
 assert.equal(rec.left,40);
});
test('a LOW line near the left end puts its name on the right, so it stays in the strip; the place is kept in 0..100',()=>{
 const max=10000;
 assert.equal(thresholdTicks({fail_kbps:TICK_LEFT_LIMIT*100-1,recover_kbps:4000},max,t)[0].side,'right');
 assert.equal(thresholdTicks({fail_kbps:TICK_LEFT_LIMIT*100,recover_kbps:4000},max,t)[0].side,'left');
 const [low,rec]=thresholdTicks({fail_kbps:900,recover_kbps:20000},max,t);
 assert.equal(rec.left,100);assert.ok(low.left>=0);
});
test('the words in both languages',()=>{
 assert.equal(ja.tick_low,'LOW');assert.equal(ja.tick_recover,'回復');
 assert.equal(en.tick_low,'LOW');assert.equal(en.tick_recover,'Recover');
});
test('the colours: LOW is --low and recover is --ok, the line and the name; the names go apart from the line',()=>{
 assert.match(body('.tick.tick-low'),/background: var\(--low\)/);
 assert.match(body('.tick.tick-recover'),/background: var\(--ok\)/);
 assert.match(body('.tick-low span'),/color: var\(--low\)/);
 assert.match(body('.tick-recover span'),/color: var\(--ok\)/);
 assert.match(body('.tick-left span'),/right: 4px/);
 assert.match(body('.tick-right span'),/left: 4px/);
 assert.ok(!/opacity/.test(body('.tick-low span')+body('.tick-recover span')));
});
test('the strip draws the lines from thresholdTicks and is still not read',()=>{
 assert.match(main,/import \{thresholdTicks\} from '\.\/threshold-ticks\.js'/);
 assert.match(main,/<div class="strip" aria-hidden="true">/);
 assert.match(main,/thresholdTicks\(c,max,t\)\.map\(k=>html`<div class=\$\{'tick tick-'\+k\.kind\+' tick-'\+k\.side\}/);
});
