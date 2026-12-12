// S2-111 (spec v0.55, chapter 14, 「v0.55 の決め」): the standby scene starts empty, and the one button that opens the OBS settings.
import {test} from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {obsGuideVisible} from '../assets/app/obs-guide.js';
import {sceneFieldMode,sceneOfflineNote} from '../assets/app/scene-field.js';

const dir=new URL('../assets/',import.meta.url);
const read=name=>readFileSync(new URL(name,dir),'utf8');
const locale=lang=>JSON.parse(readFileSync(new URL('../../i18n/locales/'+lang+'.json',import.meta.url),'utf8'));
const ui={ja:locale('ja').ui,en:locale('en').ui};
const main=read('app/main.js'),settings=read('app/settings.js');

test('the button that opens the OBS settings is not drawn in the scenes section while the guide of the OBS connection is shown',()=>{
 assert.match(main,/\$\{!o\.connected\?html`<p>\$\{t\('scenes_disconnected'\)\}<\/p>\$\{obsGuideVisible\(s\.status\)\?'':html`<button type="button" class="btn" @click=\$\{openObsSettings\}>\$\{t\('scenes_open_settings'\)\}<\/button>`\}`:s\.scenes\.map/);
});
test('the guide keeps its own button, and the words of the section stay',()=>{
 // SI-8: the guide is drawn by collection-guide.js; its one button is the label of the model
 const guide=readFileSync(new URL('../assets/app/collection-guide.js',import.meta.url),'utf8');
 assert.equal((guide.match(/scenes_open_settings/g)||[]).length,1,'one button in the guide');
 assert.equal((main.match(/scenes_open_settings/g)||[]).length,1,'the section (shown only when there is no guide)');
 assert.equal(ui.ja.scenes_disconnected,'OBS につながると、シーンがここに並びます。');
 assert.ok(ui.en.scenes_disconnected);
});
test('exactly one place draws the button for each state of a status',()=>{
 const places=data=>{
  const guide=obsGuideVisible(data);
  return {guide,section:!data.obs.connected&&!guide};
 };
 assert.deepEqual(places({obs:{connected:false,password_set:false}}),{guide:true,section:false},'the guide only');
 assert.deepEqual(places({obs:{connected:false,password_set:true}}),{guide:false,section:true},'the section only');
 assert.deepEqual(places({obs:{connected:false}}),{guide:false,section:true},'a body without the flag: the section keeps its button');
 assert.deepEqual(places({obs:{connected:true,password_set:false}}),{guide:false,section:false},'connected: none');
});

test('the select of a scene field shows "シーンを選んでください" while the value is empty, and the offline note has no parentheses',()=>{
 assert.match(settings,/o\.kind==='choose'\?html`<option value="" disabled selected>\$\{t\('settings_scene_choose'\)\}<\/option>`/);
 assert.equal(ui.ja.settings_scene_choose,'シーンを選んでください');
 assert.equal(ui.en.settings_scene_choose,'Choose a scene');
 assert.equal(sceneFieldMode(true),'select');
 assert.equal(sceneOfflineNote(key=>ui.ja[key],''),'OBS につなぐと選べます');
});

// v0.59: the scene of on_stream_start has no visible label nor help (its switch says what it is); the label stays for the reader.
test('the scene of on_stream_start: a label for the reader only, no help line',async()=>{
 const {quietLabel,settingText}=await import('../assets/app/settings-state.js');
 assert.equal(quietLabel('on_stream_start.scene'),true);
 assert.equal(quietLabel('obs.standby_scene'),false);
 const ja=JSON.parse(readFileSync(new URL('../../i18n/locales/ja.json',import.meta.url),'utf8'));const ui=ja.ui||ja;
 assert.equal(settingText(k=>ui[k]??k,'on_stream_start.scene','scene'),'配信開始時に切り替えるシーン');
 const src=readFileSync(new URL('../assets/app/settings.js',import.meta.url),'utf8');
 assert.match(src,/class=\$\{quietLabel\(path\)\?'sr-only':nothing\}/);
 assert.match(src,/\$\{quietLabel\(path\)\?'':html`<small class="settings-help">/);
});
