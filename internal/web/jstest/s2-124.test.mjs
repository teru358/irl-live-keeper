// S2-124 (spec v0.74, v0.75): the thresholds of the line as a bar (DOWN 1, LOW 1, Keep 0.5 + OK 1 in green, named OK once) and the 5 fields under it
// (the speeds under the borders, the seconds in the middle of the bands); one state per line under 600px.
import {test} from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {THRESHOLD_KEYS,THRESHOLD_CELLS,isThresholdPath,cellClass,cellWords,thresholdBar} from '../assets/app/threshold-bar.js';

const css=readFileSync(new URL('../assets/style.css',import.meta.url),'utf8');
const settings=readFileSync(new URL('../assets/app/settings.js',import.meta.url),'utf8');
const loc=l=>JSON.parse(readFileSync(new URL('../../i18n/locales/'+l+'.json',import.meta.url),'utf8')).ui;
const ui={ja:loc('ja'),en:loc('en')};
const rules=[...css.replace(/\/\*[^]*?\*\//g,'').matchAll(/([^{}]+)\{([^{}]*)\}/g)].map(m=>({selector:m[1].replace(/\s+/g,' ').trim(),body:m[2]}));
const body=sel=>rules.filter(r=>r.selector===sel).map(r=>r.body).join(';');
const html=(parts,...values)=>({parts:[...parts],values});
const text=v=>Array.isArray(v)?v.map(text).join(''):v&&typeof v==='object'?v.parts.map((p,i)=>p+(i<v.values.length?text(v.values[i]):'')).join(''):v===undefined||v===null||v===false?'':String(v);
const cells=Object.fromEntries(THRESHOLD_KEYS.map(k=>[k,html`<div class=${cellClass(k)}>${k}</div>`]));

test('the bar: the names DOWN, LOW, OK and four strips (Keep and OK both green), hidden from the screen reader, then the fields in the order of the spec',()=>{
 for(const lang of ['ja','en']){
  const t=k=>ui[lang][k],out=text(thresholdBar(html,{t,cells}));
  assert.match(out,/<div class="tb-bar" aria-hidden="true">/);
  const names=[...out.matchAll(/<span class=tb-name tb-name-(\w+)>([^<]*)<\/span>/g)].map(m=>[m[1],m[2]]);
  assert.deepEqual(names,[['down','DOWN'],['low','LOW'],['ok','OK']]);
  assert.deepEqual([...out.matchAll(/<i class=tb-strip tb-strip-(\w+)><\/i>/g)].map(m=>m[1]),['down','low','keep','ok']);
  assert.ok(out.indexOf('tb-bar')<out.indexOf('tb-recv'));
  assert.deepEqual(['fail_kbps','recover_kbps','down_sec','low_sec','recover_sec'].map(k=>out.indexOf('>'+k+'<')).every((n,i,a)=>n>0&&(!i||n>a[i-1])),true);
 }
 assert.equal(ui.ja.threshold_recv0,'受信 0 kbps');assert.equal(ui.en.threshold_recv0,'0 kbps received');
});

test('the places: 7 half columns; the strips DOWN 1-2, LOW 3-4, Keep 5, OK 6-7, the name OK over 5-7; the speeds under the borders, the seconds in the middle',()=>{
 const place=Object.fromEntries(THRESHOLD_KEYS.map(k=>[k,THRESHOLD_CELLS[k].col+'/'+THRESHOLD_CELLS[k].row]));
 assert.deepEqual(place,{fail_kbps:'low/speed',low_sec:'low/sec',down_sec:'down/sec',recover_kbps:'ok/speed',recover_sec:'ok/sec'});
 for(const k of THRESHOLD_KEYS)assert.match(cellClass(k),new RegExp('tb-'+THRESHOLD_CELLS[k].col+' tb-'+THRESHOLD_CELLS[k].row+' tb-k-'+k));
 assert.match(body('.threshold-bar'),/grid-template-columns:repeat\(7,minmax\(0,1fr\)\)/);
 assert.match(body('.tb-bar'),/grid-template-columns:repeat\(7,minmax\(0,1fr\)\)/);
 assert.equal(body('.threshold-bar').match(/column-gap:([^;]+)/)[1],body('.tb-bar').match(/column-gap:([^;]+)/)[1]);
 assert.match(body('.tb-strip-down'),/grid-column:1\/3/);assert.match(body('.tb-strip-low'),/grid-column:3\/5/);
 assert.match(body('.tb-strip-keep'),/grid-column:5\/6/);assert.match(body('.tb-strip-ok'),/grid-column:6\/8/);
 assert.match(css,/\.tb-name-down \{ grid-column:1\/3; \} \.tb-name-low \{ grid-column:3\/5; \} \.tb-name-ok \{ grid-column:5\/8; \}/);
 const wide=css.match(/@media \(min-width:600px\) \{\s*\/\*[^*]*\*\/\s*\.threshold-bar \.settings-field\.tb-k-fail_kbps[^]*?\n\}\n/)[0];
 assert.match(wide,/\.threshold-bar \.settings-field\.tb-k-fail_kbps, \.threshold-bar \.settings-field\.tb-k-recover_kbps \{ display:contents; \}/);
 assert.match(wide,/\.tb-k-fail_kbps>\.tb-line \{ grid-column:4\/6; \}/);
 assert.match(wide,/\.tb-k-recover_kbps>\.tb-line \{ grid-column:5\/7; \}/);
 assert.match(wide,/\.tb-k-fail_kbps>\.tb-line, \.tb-k-recover_kbps>\.tb-line \{[^}]*justify-self:center; flex-direction:column/);
 assert.match(wide,/\.tb-k-fail_kbps>\.field-error \{ grid-column:1\/-1; grid-row:3;/);
 assert.match(wide,/\.tb-k-recover_kbps>\.field-error \{ grid-column:1\/-1; grid-row:4;/);
 // v0.76: the seconds sit straight under the speeds (LOW under 800, OK under 1500, DOWN under 受信 0 kbps), half of the two columns at most, the unit under the input
 assert.match(wide,/\.tb-k-down_sec \{ grid-column:1\/3; \} \.tb-k-low_sec \{ grid-column:4\/6; \} \.tb-k-recover_sec \{ grid-column:5\/7; \}/);
 assert.match(wide,/\.threshold-bar \.settings-field\.tb-k-low_sec, \.threshold-bar \.settings-field\.tb-k-recover_sec, \.tb-k-fail_kbps>\.tb-line, \.tb-k-recover_kbps>\.tb-line \{ max-width:50%; \}/);
 assert.match(wide,/\.threshold-bar \.tb-sec \.tb-line \{ flex-direction:column; gap:var\(--s1\); \}/);
 assert.match(wide,/\.tb-recv \{ justify-self:center; align-self:start; display:flex; align-items:center; min-height:var\(--h-tap\);/);
 assert.match(wide,/\.threshold-bar \.tb-sec \.tb-note \{ word-break:keep-all; \}/);
 assert.match(body('.threshold-bar .settings-field.threshold-field .tb-line>input:not([type=checkbox])'),/height:var\(--h-tap\)/);
 assert.match(wide,/tb-k-recover_sec \{ grid-row:5; justify-self:center;/);
 // the common settings and the fold of a card both draw the same bar; the other keys (auto_enabled) go on as before
 assert.match(settings,/if\(path==='switch'&&page==='cameras'&&value&&typeof value==='object'\)return switchBody\(\)/);
 assert.match(settings,/<div class="fold-fields">\$\{switchBody\(\)\}<\/div>/);
 assert.match(settings,/thresholdBar\(html,\{t,cells\}\)\}\$\{keys\.filter\(k=>!THRESHOLD_KEYS\.includes\(k\)\)/);
 assert.ok(!Object.values(THRESHOLD_CELLS).some(c=>c.col==='keep'));
 assert.ok(isThresholdPath('switch.low_sec')&&isThresholdPath('cameras[cam2].switch.recover_kbps')&&!isThresholdPath('switch.auto_enabled'));
});

test('the words of the cells: the short words of the spec, and the phone words in the order of one state per line',()=>{
 const t=k=>ui.ja[k],w=Object.fromEntries(THRESHOLD_KEYS.map(k=>[k,cellWords(t,k)]));
 assert.equal(w.fail_kbps.post,'kbps 未満');assert.equal(w.recover_kbps.post,'kbps 以上');
 assert.deepEqual(['down_sec','low_sec','recover_sec'].map(k=>[w[k].post,w[k].note]),[['秒','途切れが続くと\u200b待機'],['秒','LOW が続くと\u200b待機'],['秒','待機から\u200b復帰する秒数']]);
 const line=keys=>keys.map(k=>[w[k].prefix,w[k].pre,'[n]',w[k].postM].filter(Boolean).join(' ')).join(' ');
 assert.equal(line(['down_sec']),'DOWN: 途切れが [n] 秒続くと待機');
 assert.equal(line(['fail_kbps','low_sec']),'LOW: [n] kbps 未満、 [n] 秒続くと待機');
 assert.equal(line(['recover_kbps','recover_sec']),'OK: [n] kbps 以上が [n] 秒続くと戻る');
 const e=Object.fromEntries(THRESHOLD_KEYS.map(k=>[k,cellWords(k2=>ui.en[k2],k)]));
 assert.equal(e.fail_kbps.post,'kbps below');assert.ok(e.down_sec.prefix.startsWith('DOWN'));
 for(const k of Object.keys(ui.ja).filter(k=>k.startsWith('threshold_')))assert.ok(k in ui.en,k);
 for(const k of Object.keys(ui.en).filter(k=>k.startsWith('threshold_')))assert.ok(k in ui.ja,k);
 // the v0.73 names stay (the accessible names) and so do their help keys
 assert.deepEqual(['setting_fail_kbps','setting_low_sec','setting_down_sec','setting_recover_kbps','setting_recover_sec'].map(k=>ui.ja[k]),['LOW の速度（kbps）','DOWN まで（LOW）','DOWN まで（途切れ）','OK の速度（kbps）','OK までの秒数']);
 assert.ok(ui.ja.setting_fail_kbps_help&&ui.en.setting_fail_kbps_help);
});

test('settings.js: a field of the bar keeps its id, path, describedby, hidden name, error right under it, placeholder, restart badge; the help text is not drawn',()=>{
 const i=settings.indexOf("if(page==='cameras'&&isThresholdPath(path))");
 assert.ok(i>0);
 const cell=settings.slice(i,settings.indexOf('const regenerate',i));
 assert.match(cell,/<label for=\$\{id\} class="sr-only">\$\{settingText\(t,path,key\)\}<small class="settings-badge">\$\{settingsMode\(s,path\)==='restart'\?t\('settings_restart_mark'\):''\}<\/small><\/label>/);
 assert.match(cell,/\$\{control\}/);
 assert.match(cell,/<p id=\$\{id\+'-error'\} class="warn field-error" role="alert">\$\{errorText\}<\/p><\/div>/);
 assert.ok(cell.indexOf('${control}')<cell.indexOf("id=${id+'-error'}"));
 assert.doesNotMatch(cell,/_help/);
 assert.equal(cell.includes('opacity'),false);
 // the input is the same one as the other fields: id, data-setting-path, aria-describedby, the placeholder of a camera that is empty
 assert.match(settings,/html`<input id=\$\{id\} data-setting-path=\$\{path\}[^`]*placeholder=\$\{placeholder\}[^`]*aria-describedby=\$\{id\+'-error'\}/);
 assert.match(settings,/if\(value===null&&path\.includes\('\.switch\.'\)\)placeholder=String\(s\.values\.switch\[key\]\)/);
 // the common settings and the fold of a card both draw the same bar; the other keys (auto_enabled) go on as before
 assert.match(settings,/if\(path==='switch'&&page==='cameras'&&value&&typeof value==='object'\)return switchBody\(\)/);
 assert.match(settings,/<div class="fold-fields">\$\{switchBody\(\)\}<\/div>/);
 assert.match(settings,/thresholdBar\(html,\{t,cells\}\)\}\$\{keys\.filter\(k=>!THRESHOLD_KEYS\.includes\(k\)\)/);
});

test('the colours: DOWN red, LOW amber, Keep and OK green; the names are --ink text over the strips; 受信 0 kbps is --ink; no opacity',()=>{
 assert.match(body('.tb-strip-down'),/background:var\(--down\)/);
 assert.match(body('.tb-strip-low'),/background:var\(--low\)/);
 assert.match(body('.tb-strip-keep'),/background:var\(--ok\)/);
 assert.match(body('.tb-strip-ok'),/background:var\(--ok\)/);
 assert.match(body('.tb-name'),/color:var\(--ink\)/);
 const mine=rules.filter(r=>/\.tb-|\.threshold-bar|\.threshold-field/.test(r.selector));
 assert.ok(mine.length>=15);
 for(const r of mine)assert.doesNotMatch(r.body,/opacity/,r.selector);
 assert.match(body('.tb-recv'),/color:var\(--ink\)/);
 assert.match(body('.threshold-bar .settings-field .tb-note'),/color:var\(--muted\)/);
});

test('599px and under: the bar stays, the fields go one state per line in the order DOWN, LOW, OK; the wide words are hidden and the phone words shown',()=>{
 const m=css.match(/@media \(max-width:599px\) \{\s*\.threshold-bar \{[^}]*\}[^]*?\n\}\n/);
 assert.ok(m);
 const block=m[0];
 assert.doesNotMatch(block,/\.tb-bar \{[^}]*display:none/);
 assert.match(block,/\.tb-recv, \.threshold-bar \.settings-field \.tb-d \{ display:none; \}/);
 assert.match(block,/\.threshold-bar \.settings-field \.tb-m \{ display:inline; \}/);
 const order=[...block.matchAll(/\.(tb-k-\w+|tb-break-\d) \{ order:(\d)/g)].sort((a,b)=>a[2]-b[2]).map(x=>x[1]);
 assert.deepEqual(order,['tb-k-down_sec','tb-break-1','tb-k-fail_kbps','tb-k-low_sec','tb-break-2','tb-k-recover_kbps','tb-k-recover_sec']);
 assert.match(body('.threshold-bar .settings-field .tb-m, .tb-break'),/display:none/);
});

test('no horizontal overflow, and 4 or 5 digits are not hidden: the input is 6ch wide plus its padding, without the spinner',()=>{
 const input=body('.threshold-bar .settings-field.threshold-field .tb-line>input:not([type=checkbox])');
 assert.match(input,/min-width:0/);assert.match(input,/max-width:100%/);
 assert.match(input,/width:calc\(6ch \+ 2 \* var\(--s2\) \+ 2px\); height:var\(--h-tap\); padding:var\(--s2\)/);
 assert.match(input,/appearance:textfield/);
 assert.match(body('.threshold-bar input[type=number]::-webkit-inner-spin-button, .threshold-bar input[type=number]::-webkit-outer-spin-button'),/-webkit-appearance:none/);
 assert.match(body('.threshold-bar .tb-line'),/flex-wrap:wrap/);
 assert.match(body('.threshold-bar'),/min-width:0/);
 assert.match(body('.threshold-bar'),/grid-column:1\/-1/);
 assert.doesNotMatch(css,/settings-field\.threshold\b[^-]/);
});

test('a hidden label in a settings field stays 1px wide (the width 100% of the labels of the fields made a horizontal scroll bar)',()=>{
 const css=readFileSync(new URL('../assets/style.css',import.meta.url),'utf8');
 assert.match(css,/\.settings-field label\.sr-only \{ width: 1px; \}/);
 const i=css.indexOf('.settings-field label{width:100%'),j=css.indexOf('.settings-field label.sr-only { width: 1px; }');
 assert.ok(i>=0&&j>=0);
});
