// S2-123 (spec v0.73): the row of the cameras under test is always there (the previews do not move), and the short words of the thresholds line up.
import {test} from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
const css=readFileSync(new URL('../assets/style.css',import.meta.url),'utf8');
const sources=readFileSync(new URL('../assets/app/sources.js',import.meta.url),'utf8');
const settings=readFileSync(new URL('../assets/app/settings.js',import.meta.url),'utf8');
const loc=l=>JSON.parse(readFileSync(new URL('../../i18n/locales/'+l+'.json',import.meta.url),'utf8')).ui;
const ja=loc('ja'),en=loc('en');
const rules=[...css.replace(/\/\*[^]*?\*\//g,'').matchAll(/([^{}]+)\{([^{}]*)\}/g)].map(m=>({selector:m[1].replace(/\s+/g,' ').trim(),body:m[2]}));
const body=sel=>rules.filter(r=>r.selector===sel).map(r=>r.body).join(';');

test('the row of the chips is drawn with or without chips, says なし when empty, and keeps the height of a chip',()=>{
 assert.match(sources,/html`<div class="source-chips"><span class="hint">\$\{t\('src_testing'\)\}<\/span>\$\{m\.chips\.length\?/);
 assert.match(sources,/source-chips-none">\$\{t\('src_testing_none'\)\}/);
 assert.equal(ja.src_testing_none,'なし');assert.equal(en.src_testing_none,'none');
 assert.match(body('.source-chips'),/min-height:calc\(var\(--h-tap\) \+ 2px\)/);
});
test('the short words of the thresholds',()=>{
 assert.deepEqual(['setting_fail_kbps','setting_low_sec','setting_down_sec','setting_recover_kbps','setting_recover_sec'].map(k=>ja[k]),['LOW の速度（kbps）','DOWN まで（LOW）','DOWN まで（途切れ）','OK の速度（kbps）','OK までの秒数']);
 for(const k of ['setting_fail_kbps_help','setting_low_sec_help','setting_down_sec_help','setting_recover_kbps_help','setting_recover_sec_help'])assert.ok(ja[k].length<=25,k+' '+ja[k].length);
});
test('the threshold fields share the rows (subgrid) from 600px',()=>{
 assert.match(settings,/switch\\\.\(\?:fail_kbps\|low_sec\|down_sec\|recover_kbps\|recover_sec\)\$\/\.test\(path\)\?' threshold'/);
 assert.match(css,/@media \(min-width:600px\) \{\s*\.common-part>\.settings-field\.threshold, \.fold-fields>\.settings-field\.threshold \{[^}]*grid-row:span 4; grid-template-rows:subgrid/);
});
