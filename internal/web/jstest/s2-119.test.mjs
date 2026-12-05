// S2-119 (spec v0.69): the row of the fallbacks of a scene: from -> to, with an arrow, and the new words.
import {test} from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
const src=readFileSync(new URL('../assets/app/settings.js',import.meta.url),'utf8');
const css=readFileSync(new URL('../assets/style.css',import.meta.url),'utf8');
const loc=l=>JSON.parse(readFileSync(new URL('../../i18n/locales/'+l+'.json',import.meta.url),'utf8'));
const ja=loc('ja').ui,en=loc('en').ui,jaMsg=loc('ja').messages;
test('the row of scene_fallbacks draws scene, a decorative arrow, then fallback',()=>{
 const m=src.match(/<div class="fallback-pair">(.*?)<\/div>/);
 assert.ok(m);
 const row=m[1];
 const a=row.indexOf("'scene',path+'.scene'"),b=row.indexOf('class="fallback-arrow"'),c=row.indexOf("'fallback',path+'.fallback'");
 assert.ok(a>=0&&a<b&&b<c);
 assert.match(row,/class="fallback-arrow" aria-hidden="true"/);
});
test('the labels and the help of the two fields, in both languages',()=>{
 assert.equal(ja.setting_scene,'配信中のシーン');assert.equal(ja.setting_fallback,'待機先のシーン');
 assert.equal(en.setting_scene,'Scene on air');assert.equal(en.setting_fallback,'Standby scene for it');
 assert.equal(ja.setting_scene_help,'このシーンで配信中に回線が悪くなったら、待機先のシーンへ切り替えます。');
 assert.equal(ja.setting_fallback_help,'配信中のシーンで回線が悪くなったときに切り替えるシーンです。');
 assert.ok(en.setting_scene_help&&en.setting_fallback_help);
 for(const k of ['fallback.target','config.validation_29','config.validation_32','config.validation_33'])assert.ok(!jaMsg[k].includes('待機先シーン'),k);
 assert.match(jaMsg['config.validation_32'],/配信中のシーンと待機先のシーンが同じです/);
});
test('the pair is a row when wide and a column with a down arrow at the phone width',()=>{
 assert.match(css,/\.fallback-pair\s*\{[^}]*grid-template-columns:\s*minmax\(0,\s*1fr\)\s+auto\s+minmax\(0,\s*1fr\)/);
 assert.match(css,/\.fallback-arrow::before\s*\{\s*content:\s*"\\2192"/);
 assert.match(css,/@media \(max-width: 599px\)\s*\{\s*\.fallback-pair\s*\{[^}]*grid-template-columns:\s*minmax\(0,\s*1fr\);[^}]*\}[^@]*\.fallback-arrow::before\s*\{\s*content:\s*"\\2193"/);
});
