// S2-99: the colours of the live tally, of the stream button, of the deleting button and of the plain button (the ratio is computed from the variables of
// style.css), the scales, what is pressed, the colour and the first focus of the 「はい」 of a window, and the icons of the tabs and of the menu.
import test from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {confirmSpec} from '../assets/app/confirm-dialog.js';
import {streamConfirm} from '../assets/app/stream-control.js';

const read=p=>readFileSync(new URL('../assets/'+p,import.meta.url),'utf8');
const css=read('style.css');
const bare=css.replace(/\/\*[^]*?\*\//g,'');
const rules=[...bare.matchAll(/([^{}]+)\{([^{}]*)\}/g)].map(m=>({selector:m[1].replace(/\s+/g,' ').trim(),body:m[2].replace(/\s+/g,' ').trim()}));
const body=selector=>rules.filter(r=>r.selector===selector).map(r=>r.body).join(';');
const variables=selectors=>{
 const out={};
 for(const r of rules)if(selectors.includes(r.selector))for(const m of r.body.matchAll(/(--[a-z-]+)\s*:\s*(#[0-9a-fA-F]{6})\b/g))out[m[1]]=m[2];
 return out;
};
const themes={light:variables([':root']),dark:variables([':root[data-theme="dark"]'])};
const lum=hex=>{const [r,g,b]=[1,3,5].map(i=>parseInt(hex.slice(i,i+2),16)/255).map(c=>c<=0.03928?c/12.92:((c+0.055)/1.055)**2.4);return 0.2126*r+0.7152*g+0.0722*b;};
const ratio=(a,b)=>{const [x,y]=[lum(a),lum(b)].sort((p,q)=>q-p);return (x+0.05)/(y+0.05);};
// --down-ink is set in its own rules (after the others)
const downInk={light:'#FFFFFF',dark:'#0E1622'};

for(const [theme,v] of Object.entries(themes)){
 test(`${theme}: the live tally and the stream button (white on blue) are 4.5 or more`,()=>{
  assert.equal(v['--live-ink'],'#FFFFFF');
  assert.ok(ratio(v['--live-ink'],v['--live'])>=4.5,'live '+ratio(v['--live-ink'],v['--live']).toFixed(2));
 });
 test(`${theme}: the filled blue can be told from the ground and the surface (3 or more)`,()=>{
  for(const ground of ['--bg','--surface'])assert.ok(ratio(v['--live'],v[ground])>=3,theme+' live on '+ground+' '+ratio(v['--live'],v[ground]).toFixed(2));
 });
 test(`${theme}: the red letters of a deleting button are 4.5 or more on the ground and on the surface`,()=>{
  for(const ground of ['--bg','--surface'])assert.ok(ratio(v['--down'],v[ground])>=4.5,theme+' down on '+ground+' '+ratio(v['--down'],v[ground]).toFixed(2));
  assert.ok(ratio(downInk[theme],v['--down'])>=4.5,'the red 「はい」');
 });
 test(`${theme}: the letters of a plain button (--ink) are 4.5 or more on the ground and on the surface`,()=>{
  for(const ground of ['--bg','--surface'])assert.ok(ratio(v['--ink'],v[ground])>=4.5,theme+' ink on '+ground+' '+ratio(v['--ink'],v[ground]).toFixed(2));
 });
 test(`${theme}: the filled blue of 「始める・決める」 (--act) is 4.5 or more`,()=>{
  assert.ok(ratio(v['--act-ink'],v['--act'])>=4.5);
 });
}
test('the two dark rules give the live blue the same value',()=>{
 const auto=variables([':root:not([data-theme="light"])']);
 assert.equal(auto['--live'],themes.dark['--live']);assert.equal(auto['--live-ink'],themes.dark['--live-ink']);
});
test('--tally is gone: the tally and the stream button are one blue (--live)',()=>{
 assert.ok(!/--tally/.test(css));
 assert.match(body('.tally'),/background: var\(--live\); color: var\(--live-ink\)/);
 assert.match(body('.btn.live'),/background: var\(--live\)/);assert.match(body('.btn.live'),/color: var\(--live-ink\)/);
});

test('the plain button is --ink on --btn-line (a border of 3:1); blue is only the fill of the buttons that start or decide; a deleting button has red letters and the plain line',()=>{
 assert.match(body('.btn'),/border: 2px solid var\(--btn-line\)/);assert.match(body('.btn'),/color: var\(--ink\)/);
 assert.doesNotMatch(body('.btn'),/var\(--act\)/);
 assert.match(body('.btn.primary'),/background: var\(--act\)/);
 assert.equal(body('.btn.stop'),'color: var(--down);');
 assert.match(body('.logout'),/border: 2px solid var\(--btn-line\)/);
 // the red 「はい」 is filled
 assert.match(body('.confirm-yes.stop'),/background:var\(--down\)/);
});

test('red is for DOWN, for the deleting operations and for an error: the list of the rules that use it',()=>{
 const users=rules.filter(r=>/var\(--down\)/.test(r.body)).map(r=>r.selector).sort();
 assert.deepEqual(users,[
  // DOWN
  '.cam[data-state="DOWN"] .fill','.cam[data-state="DOWN"] .state','.card-state[data-state="DOWN"] .state','.chip[data-state="DOWN"]',
  // OBS is not connected
  '#obs[data-connected="false"]',
  // deleting, discarding, restarting (the letters of the button; the filled 「はい」 of the window)
  '.btn.stop','.confirm-yes.stop','.tb-strip-down',
  // errors, and the warning of a window while streaming
  '#error,#connection','#sources-panel p[role=alert]','.danger','.source-repair','.field-error',
 ].sort());
});

test('the scales are variables, and the rules use them: no px for a font size, a z-index or the radius of a card',()=>{
 const root=body(':root');
 for(const n of ['--r-sm','--r-md','--r-pill','--fs-1','--fs-6','--s1','--s8','--z-summary','--z-sheet','--h-tap','--h-btn','--h-btn-lg','--card-pad'])assert.ok(root.includes(n+':'),n);
 const sizes=new Set([...root.matchAll(/--fs-\d:/g)].map(m=>m[0]));
 assert.equal(sizes.size,6,'six text sizes');
 const rest=rules.filter(r=>r.selector!==':root');
 for(const r of rest){
  assert.doesNotMatch(r.body,/font-size:\s*[\d.]+px/,r.selector);
  assert.doesNotMatch(r.body,/z-index:\s*\d/,r.selector);
 }
 assert.doesNotMatch(bare.replace(/:root\{[^}]*\}/g,''),/font-size:\s*[\d.]+px/);
});

test('the cards of the camera page, the source page, the login and the destination are one make',()=>{
 const card=rules.find(r=>/\.settings-card/.test(r.selector)&&/var\(--card-pad\)/.test(r.body));
 assert.ok(card,'one rule for the card');
 for(const s of ['.settings-card','.common-fold','.source-header','.source-section','.source-cards article','#login'])assert.ok(card.selector.split(',').map(x=>x.trim()).includes(s),s);
 assert.match(card.body,/background: var\(--surface\)/);assert.match(card.body,/border: 1px solid var\(--line\)/);assert.match(card.body,/border-radius: var\(--r-md\)/);
 // nobody else gives them a radius or a padding of their own
 for(const s of ['.settings-card','.common-fold','.source-header','.source-section','.source-cards article','#login']){
  for(const r of rules.filter(x=>x.selector===s))assert.doesNotMatch(r.body,/border-radius|padding:/,s);
 }
});

test('what is pressed: a hover (where a pointer hovers) and a press on every kind of button; a button that cannot be pressed is not-allowed, not wait',()=>{
 for(const sel of ['.btn','.seg button','.scene','.tabbar button','#menu button','.sheet-nav button'])assert.ok(css.includes(sel),sel);
 const hover=css.slice(css.indexOf('@media (hover: hover)'));
 assert.match(hover,/\.btn,[^{]*#menu button[^{]*\):not\(:disabled\):hover \{ background-image: linear-gradient\(var\(--veil-hover\)/);
 assert.match(css,/:not\(:disabled\):active \{ background-image: linear-gradient\(var\(--veil-press\)/);
 const active=css.match(/:is\(([^)]*)\):not\(:disabled\):active/)[1];
 for(const sel of ['.btn','.seg button','.scene','.tabbar button','#menu button','.sheet-nav button'])assert.ok(active.includes(sel),'active '+sel);
 assert.match(body(':root'),/--veil-hover: color-mix\(in srgb, var\(--ink\) 8%/);
 assert.ok(!/cursor:\s*wait/.test(css));
 assert.match(css,/button:disabled\{opacity:\.5;cursor:not-allowed\}/);
});

test('the ring of the focus is one, and nothing makes it thinner or another colour',()=>{
 assert.match(body(':focus-visible'),/outline: var\(--focus\)/);
 assert.match(body(':root'),/--focus: 3px solid var\(--act\)/);
 for(const r of rules)if(/:focus-visible/.test(r.selector)&&r.selector!==':focus-visible')assert.doesNotMatch(r.body,/outline:/,r.selector);
});

test('being selected: the tab, the menu, the settings group have the same line (--sel) in the ink; the segmented choice is the ink filled',()=>{
 for(const sel of ['.tabbar button[aria-pressed="true"]','.sheet-nav button[aria-current="page"]','#menu button[aria-current]','#settings-groups button[aria-pressed=true]']){
  const b=body(sel);
  assert.match(b,/var\(--sel\)/,sel);assert.match(b,/var\(--ink\)/,sel);assert.match(b,/font-weight:\s*700/,sel);
  assert.doesNotMatch(b,/var\(--act\)/,sel);
 }
 assert.match(body('.seg button[aria-pressed="true"]'),/background: var\(--ink\)/);
 assert.match(body('.scene[aria-pressed="true"]'),/border-color: var\(--ink\)/);
});

// ---- the 「はい」 of the window: the colour and the first focus are decided apart ----
const tja=k=>({confirm_yes:'はい',confirm_no:'いいえ'}[k]||k);
test('confirmSpec: the colour and the focus can be decided apart',()=>{
 const pick=(o)=>{const s=confirmSpec(tja,{title:'x',...o});return [s.yesClass,s.focus];};
 assert.deepEqual(pick({}),['btn primary','yes']);
 assert.deepEqual(pick({danger:true}),['btn stop','no']);
 assert.deepEqual(pick({tone:'primary',focus:'no'}),['btn primary','no']);
 assert.deepEqual(pick({danger:true,tone:'primary'}),['btn primary','no']);
 assert.deepEqual(pick({tone:'stop'}),['btn stop','yes']);
 assert.deepEqual(pick({danger:true,focus:'yes'}),['btn stop','yes']);
});
test('the window that ends the stream: a blue 「はい」 and the focus on 「いいえ」; the others keep their colour',()=>{
 const stop=streamConfirm('stream/stop',tja);
 assert.deepEqual([stop.yesClass,stop.focus],['btn primary','no']);
 const start=streamConfirm('stream/start',tja,'シーン');
 assert.deepEqual([start.yesClass,start.focus],['btn primary','yes']);
 // delete, discard and restart are red with the focus on 「いいえ」 (the callers say danger: true)
 const callers=['sources.js','settings.js'].map(f=>read('app/'+f)).join('\n');
 assert.ok((callers.match(/danger:true/g)||[]).length>=3);
 assert.match(read('app/settings-state.js'),/danger:confirmationDanger\(preview,action,streaming\)/);
 assert.match(read('app/stream-control.js'),/tone:'primary',focus:'no'/);
});

// ---- the icons ----
test('every icon is a line drawing like the eye, and is not read',()=>{
 const icons=read('app/icons.js'),eye=read('app/eye.js');
 assert.match(icons,/aria-hidden="true"/);assert.match(icons,/focusable="false"/);
 assert.match(icons,/viewBox="0 0 24 24"/);assert.match(eye,/viewBox="0 0 24 24"/);
 assert.match(icons,/fill="none" stroke="currentColor" stroke-width="2"/);assert.match(eye,/stroke="currentColor" stroke-width="2"/);
 assert.ok(!/https?:\/\//.test(icons.replace(/vendor\/[^']*/,'')));
 const names=[...icons.matchAll(/^ (\w+):svg`/gm)].map(m=>m[1]);
 assert.deepEqual(names.sort(),['bell','cameras','links','operations','phone','scenes','settings','sources','status','switching']);
});
test('the three bottom tabs and the four menu items (in the phone menu and in the wide menu) have an icon and keep their words',()=>{
 const shell=read('app/shell.js');
 for(const [name,cls,key] of [['links','ti','links'],['scenes','ti','scenes'],['operations','ti','operations']])assert.ok(shell.includes(`\${icon("${name}","${cls}")}\${t("${key}")}`),name);
 assert.equal(shell.split('${icon("phone","ni")}${t("phone_open")}').length-1,2,'phone in both menus');
 // the other rows are drawn once, by navItems, which both menus use
 for(const [name,key] of [['status','status'],['sources','sources']])assert.equal(shell.split(`\${icon("${name}","ni")}\${t("${key}")}`).length-1,1,name);
 for(const [page,key] of [['cameras','settings_cameras'],['switching','settings_switching'],['settings','settings']])assert.ok(shell.includes(`draftPage("${page}","${key}","${page}")`),page);
 assert.equal((shell.match(/\$\{navItems\(s\)\}/g)||[]).length,2);
 assert.ok(shell.includes('${icon(iconName,"ni")}${t(label)}'));
 assert.match(shell,/import \{icon\} from '\.\/icons\.js'/);
 // the .ti rule is used now
 assert.match(body('.tabbar .ti'),/width: 24px; height: 24px/);
});

// The plain buttons are drawn with a border that can be seen (3:1 with the page and the cards, both themes): --line is for dividers only.
test('the border of a plain button reaches 3:1 with the page and the card, light and dark',()=>{
 const css=readFileSync(new URL('../assets/style.css',import.meta.url),'utf8');
 assert.match(css,/\.btn \{[^}]*border: 2px solid var\(--btn-line\)/);
 const lum=h=>{const c=[1,3,5].map(i=>parseInt(h.slice(i,i+2),16)/255).map(x=>x<=0.03928?x/12.92:((x+0.055)/1.055)**2.4);return 0.2126*c[0]+0.7152*c[1]+0.0722*c[2];};
 const ratio=(a,b)=>{const x=lum(a),y=lum(b);return (Math.max(x,y)+0.05)/(Math.min(x,y)+0.05);};
 const blocks=[...css.matchAll(/--bg: (#[0-9A-F]{6}); --surface: (#[0-9A-F]{6});[^;]*;[^;]*;[^;]*; --btn-line: (#[0-9A-F]{6});/g)];
 assert.ok(blocks.length>=2);
 for(const [,bg,surface,line] of blocks){assert.ok(ratio(line,bg)>=3,line+' on '+bg);assert.ok(ratio(line,surface)>=3,line+' on '+surface);}
});
