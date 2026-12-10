// S2-110 (spec v0.54, chapter 14, 「v0.54 の決め」): the guide of the OBS connection, the scene fields while OBS is not connected, the menu,
// the help of the fallbacks, the words of 「回線が悪いときの動き」 and the place of the show-all button.
import {test} from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {obsGuideVisible} from '../assets/app/obs-guide.js';
import {sceneFieldMode,sceneOfflineNote} from '../assets/app/scene-field.js';

const dir=new URL('../assets/',import.meta.url);
const read=name=>readFileSync(new URL(name,dir),'utf8');
const locale=lang=>JSON.parse(readFileSync(new URL('../../i18n/locales/'+lang+'.json',import.meta.url),'utf8')).ui;
const ui={ja:locale('ja'),en:locale('en')};
const main=read('app/main.js'),shell=read('app/shell.js'),settings=read('app/settings.js'),css=read('style.css');
const rules=[...css.replace(/\/\*[^]*?\*\//g,'').matchAll(/([^{}]+)\{([^{}]*)\}/g)].map(m=>({selectors:m[1].replace(/\s+/g,' ').trim().split(',').map(x=>x.trim()),body:m[2]}));
const rule=selector=>rules.filter(r=>r.selectors.includes(selector)).map(r=>r.body).join(';');

// ---- 1. the guide of the OBS connection ----
test('the guide is shown only when OBS is not connected and no password is set (the flag is obs.password_set)',()=>{
 assert.equal(obsGuideVisible({obs:{connected:false,password_set:false}}),true);
 assert.equal(obsGuideVisible({obs:{connected:false,password_set:true}}),false,'a password is set');
 assert.equal(obsGuideVisible({obs:{connected:true,password_set:false}}),false,'connected');
 assert.equal(obsGuideVisible({obs:{connected:true,password_set:true}}),false);
 assert.equal(obsGuideVisible({obs:{connected:false}}),false,'a body that does not send the flag shows nothing');
 assert.equal(obsGuideVisible(null),false);
 assert.equal(obsGuideVisible({}),false);
});
test('the guide is drawn on top of the status page (outside the tabs of a narrow screen), with the button that opens the OBS settings',()=>{
 assert.match(shell,/<div id="obs-guide" \?hidden=\$\{s\.page!=="status"\}><\/div><div id="status" /);
 // SI-8: the guide is drawn by collection-guide.js (the old form of the password stays: a paragraph and the button, without the notice of the collection)
 assert.match(main,/\['obs-guide',s=>guideRoot\(s\)\],\['status',statusView\]/);
 const guide=read('app/collection-guide.js');
 assert.match(guide,/<button type="button" class="btn" @click=\$\{h\.onSettings\}>\$\{model\.settingsLabel\}<\/button>/);
 assert.match(guide,/model\.text=t\('obs_guide'\);model\.settingsButton=true;model\.settingsLabel=t\('scenes_open_settings'\)/);
 assert.ok(!/data-tab/.test(guide),'no data-tab: the tabs of a narrow screen do not hide it');
 assert.match(rule('.obs-guide'),/display: flex/);
});
test('the words of the guide: ja and en, with the names of the menu of OBS in ja; the password is not named by a value',()=>{
 assert.equal(ui.ja.obs_guide,'OBS につながっていません。OBS の「ツール」→「WebSocket サーバー設定」で WebSocket を有効にし、そのパスワードを設定の「OBS」に入れてください。');
 assert.match(ui.en.obs_guide,/^Not connected to OBS\. In OBS, open Tools > WebSocket Server Settings/);
 assert.equal(ui.ja.scenes_open_settings,'OBS の設定を開く');
});
test('the Go side sends only the flag: obs.password_set, merged into the obs of the status (app.go, web.go)',()=>{
 const app=readFileSync(new URL('../../app/app.go',import.meta.url),'utf8'),web=readFileSync(new URL('../web.go',import.meta.url),'utf8');
 assert.match(app,/"obs": map\[string\]any\{"password_set": obsPassword\}/);
 assert.ok(!/"password_set": [a-z.]*Password,/.test(app),'a bool only');
 assert.match(web,/base\[name\] = value/);
});

// ---- 2. the scene fields while OBS is not connected ----
test('scene field: disabled while OBS is not connected, a select while it is; the note has the value, and no parentheses for an empty value',()=>{
 assert.equal(sceneFieldMode(false),'disabled');
 assert.equal(sceneFieldMode(true),'select');
 const t=key=>ui.ja[key];
 assert.equal(sceneOfflineNote(t,'待機'),'OBS につなぐと選べます（現在値: 待機）');
 assert.equal(sceneOfflineNote(t,''),'OBS につなぐと選べます');
 assert.equal(sceneOfflineNote(key=>ui.en[key],'Standby'),'You can choose once OBS is connected (current value: Standby)');
 assert.equal(sceneOfflineNote(t,'$&名'),'OBS につなぐと選べます（現在値: $&名）','a value with $ is not a replacement pattern');
});
test('scene field: an empty disabled select with the note under it; the value of the draft is not touched; no typed input any more',()=>{
 assert.match(settings,/offline=scene&&sceneFieldMode\(s\.obs\)==='disabled',listed=scene&&!offline/);
 assert.match(settings,/const sceneOffline=html`<select id=\$\{id\} data-setting-path=\$\{path\} aria-describedby=\$\{id\+'-note '\+id\+'-error'\} disabled><option value="" selected><\/option><\/select>`/);
 assert.ok(!/sceneOffline=[^;]*\.value=/.test(settings),'the disabled select does not write the value');
 assert.match(settings,/\$\{offline\?sceneOffline:listed\?sceneSelect:''\}\$\{scene\?'':html`<span class=/,'the typed input is for the other fields only');
 assert.match(settings,/<small class="settings-help scene-offline" id=\$\{id\+'-note'\}>\$\{sceneOfflineNote\(t,value\)\}<\/small>/);
 assert.ok(!settings.includes('settings_disconnected'));
 assert.ok(!('settings_disconnected' in ui.ja)&&!('settings_disconnected' in ui.en),'the key that is not used is deleted');
 assert.equal(ui.ja.settings_scene_offline_value,'OBS につなぐと選べます（現在値: {value}）');
 assert.ok(ui.en.settings_scene_offline&&ui.en.settings_scene_offline_value.includes('{value}'));
});
test('scene field: the add button of the fallbacks is off while OBS is not connected (a row could not be filled)',()=>{
 assert.match(settings,/\?disabled=\$\{!!reason\|\|\(!cameras&&sceneFieldMode\(s\.obs\)==='disabled'\)\}/);
});

// ---- 3. the menu ----
test('menu: 「スマホで開く」 is the last row (under the settings, above the logout) in both menus',()=>{
 const buttons=[...shell.matchAll(/\$\{navItems\(s\)\}<button type="button" data-phone data-ui="phone_open"/g)];
 assert.equal(buttons.length,2,'the wide menu and the menu of a narrow screen');
 assert.ok(!/<nav>\<button type="button" data-phone/.test(shell)&&!/<nav class="sheet-nav"><button type="button" data-phone/.test(shell));
 // the logout is appended after the nav by draw (parent.append), so it stays under the phone row
 assert.match(shell,/parent\.append\(out\)/);
 assert.ok(shell.indexOf('${navItems(s)}<button type="button" data-phone')<shell.indexOf('id="logout"'));
});
test('menu: the mark of an unsaved page is a dot (one line), the words are in the aria-label of the row; both languages',()=>{
 assert.match(shell,/<small class="unsaved-mark" aria-hidden="true" title=\$\{t\("settings_unsaved"\)\}><\/small>/);
 assert.match(shell,/aria-label=\$\{s\.drafts\[page\]\?t\("settings_unsaved_aria"\)\.replace\("\{page\}",\(\)=>t\(label\)\):nothing\}/);
 assert.equal(ui.ja.settings_unsaved_aria,'{page}（保存していない変更あり）');
 assert.ok(ui.en.settings_unsaved_aria.includes('{page}')&&ui.en.settings_unsaved_aria.includes('unsaved'));
 const dot=rule('.sheet-nav button small.unsaved-mark')+rule('#menu button small.unsaved-mark');
 assert.match(dot,/width: 10px/);assert.match(dot,/border-radius: var\(--r-pill\)/);assert.match(dot,/position: absolute/,'the dot takes no room of the row, so the name never wraps');
 assert.match(rule('#menu button'),/white-space: nowrap/);
 assert.match(css,/@media\(min-width:900px\)\{#admin\{display:grid;grid-template-columns:220px 1fr\}/);
});

// ---- 4. the help of the fallbacks ----
test('the help of the fallbacks is a small help like the others (settings-help), not a plain paragraph',()=>{
 assert.match(settings,/key==='scene_fallbacks'\?html`<h4>\$\{t\('setting_'\+key\)\}<\/h4><small class="settings-help settings-help-block">\$\{t\('setting_'\+key\+'_help'\)\}<\/small>`/);
 assert.ok(!/<h4>\$\{t\('setting_'\+key\)\}<\/h4><p>/.test(settings));
 assert.match(rule('.settings-help-block'),/display: block/);
 assert.equal(ui.ja.setting_scene_fallbacks_help,'回線が悪いときの切り替え先を、シーンごとに決めることができます。');
});

// ---- 5. what to do when the line is bad (the card of a camera) ----
test('on_bad: the words of the help, the order 「待機」「非表示」, the values do not change',()=>{
 assert.equal(ui.ja.setting_on_bad_help,'回線が悪くなったときに、待機シーンへ切り替えるかカメラのソースを非表示にします。');
 assert.match(ui.en.setting_on_bad_help,/standby scene.*hide the camera source/);
 assert.match(settings,/on_bad:\['standby','hide'\]/);
 assert.equal(ui.ja.setting_option_standby,'待機');
 assert.equal(ui.ja.setting_option_hide,'非表示');
 assert.ok(ui.en.setting_option_hide&&ui.en.setting_option_standby);
 assert.match(settings,/on_bad:'standby'/,'the default of a new card is the same');
});

// ---- 6. the button that shows all hidden cameras ----
test('show all: out of the operations, a small text button under the 「状態」 facts; the confirmation and the command stay',()=>{
 assert.ok(!main.includes('display-panel')&&!main.includes("t('camera_display')"));
 assert.match(main,/<dd id="mediamtx">\$\{facts\.mediamtx\}<\/dd><\/dl>\$\{button\('cameras\/show-all',t\('show_all'\),'btn-text'\)\}/);
 assert.match(main,/if\(path==='cameras\/show-all'&&!await askConfirm\(confirmSpec\(t,\{title:t\('show_all_confirm'\),lines:\[t\('confirm_show'\)\]\}\),opener\)\)return;/);
 const body=rule('.btn-text');
 assert.match(body,/min-height: var\(--h-tap\)/,'44px is kept');
 assert.match(body,/border: 0/);assert.match(body,/background: transparent/);
 assert.equal(ui.ja.show_all,'非表示にしたカメラの映像をすべて戻す');
 // the error of it is told under the button (the operations are on another tab of a narrow screen)
 assert.match(main,/s\.noticePlace==='details'&&s\.notice\?html`<p class="warn" role="alert">\$\{s\.notice\}<\/p>`:''/);
 // the operations keep their order, so the buttons do not move when the notices come (S2-103a)
 assert.ok(main.indexOf('id="manual-button"')<main.indexOf('class="stream-zone"')&&main.indexOf('class="stream-zone"')<main.indexOf('id="warning-panel"'));
 assert.ok(!('camera_display' in ui.ja)&&!('camera_display' in ui.en));
});

// ---- 7. the tables ----
test('the two tables have the same keys',()=>{
 assert.deepEqual(Object.keys(ui.ja).sort(),Object.keys(ui.en).sort());
 for(const key of ['obs_guide','settings_scene_offline','settings_scene_offline_value'])assert.ok(ui.ja[key]&&ui.en[key],key);
});
