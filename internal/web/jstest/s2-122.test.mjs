// S2-122 (spec v0.72): 「回復」 is 「OK」, the rows of the fallback pair line up, the camera row of the line test is a row of its own.
import {test} from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
const css=readFileSync(new URL('../assets/style.css',import.meta.url),'utf8');
const loc=l=>JSON.parse(readFileSync(new URL('../../i18n/locales/'+l+'.json',import.meta.url),'utf8'));
const ja=loc('ja'),en=loc('en');
const rules=[...css.replace(/\/\*[^]*?\*\//g,'').matchAll(/([^{}]+)\{([^{}]*)\}/g)].map(m=>({selector:m[1].replace(/\s+/g,' ').trim(),body:m[2]}));
const body=sel=>rules.filter(r=>r.selector===sel).map(r=>r.body).join(';');

test('the words: OK in place of 回復 (Japanese and English), and no 回復 left in the threshold words',()=>{
 assert.equal(ja.ui.setting_recover_kbps,'OK に戻すしきい値（kbps）');
 assert.equal(ja.ui.setting_recover_sec,'OK に戻すまでの秒数');
 assert.equal(en.ui.setting_recover_kbps,'Threshold for OK (kbps)');
 assert.equal(en.ui.setting_recover_sec,'Seconds before OK');
 for(const k of ['setting_recover_kbps','setting_recover_sec','setting_recover_kbps_help','setting_recover_sec_help','tick_recover'])assert.ok(!ja.ui[k].includes('回復'),k);
 assert.ok(!ja.messages['config.validation_36'].includes('回復'));
 assert.ok(ja.messages['config.validation_36'].includes('OK に戻すしきい値'));
});
test('the fallback pair: the fields share the rows (subgrid), the arrow is on the row of the select, long names wrap',()=>{
 assert.match(body('.fallback-pair'),/grid-template-rows: repeat\(5, auto\)/);
 const f=body('.fallback-pair > .settings-field');
 assert.match(f,/grid-template-rows: subgrid/);assert.match(f,/grid-row: 1 \/ span 5/);assert.match(f,/overflow-wrap: anywhere/);
 assert.match(body('.fallback-arrow'),/grid-row: 3/);
 assert.match(body('.fallback-pair select'),/max-width: 100%/);
});
test('the line test: the camera row takes the whole width, so the standby and the stream stay on the row under it',()=>{
 assert.match(body('.source-camera-test'),/flex:0 0 100%/);
 assert.match(body('.source-chips'),/order:2/);assert.match(body('.source-test-reason'),/order:1/);
});
