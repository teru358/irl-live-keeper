// S2-112a: the wording fixes of the audit of 2026-11-29 (spec v0.60): the words of the table, and the places in the page that make words from keys.
import {test} from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {conflictNames} from '../assets/app/settings-flow.js';
import {confirmationLines,cameraHeading} from '../assets/app/settings-state.js';

const dir=new URL('../assets/app/',import.meta.url);
const read=name=>readFileSync(new URL(name,dir),'utf8');
const locale=lang=>JSON.parse(readFileSync(new URL('../../i18n/locales/'+lang+'.json',import.meta.url),'utf8'));
const ui={ja:locale('ja').ui,en:locale('en').ui};
const tja=key=>ui.ja[key],ten=key=>ui.en[key];

test('the rules of the writing hold for every Japanese and English word of the screen',()=>{
 for(const [key,v] of Object.entries(ui.ja)){
  assert.ok(!/送信用|逃が|フォルダー|管理 API|読み直|持ち主|シーン別/.test(v),key+': '+v);
  assert.ok(!/[0-9}]\s+(文字|回|秒|台|行|件|段|日)/.test(v),key+' has a space between a number and its counter: '+v);
  assert.ok(!/[ぁ-んァ-ヶ一-龠ー]\s?[()]/.test(v),key+' has a half-width bracket: '+v);
  if(key!=='sender_hide')assert.ok(!v.includes('隠'),key+': '+v);
  assert.ok(!/アプリ/.test(v.replace(/配信アプリ|アプリ名/g,'')),key+': '+v);
 }
 for(const [key,v] of Object.entries(ui.en)){
  assert.ok(!/[‘’“”]/.test(v),key+' has a curly quote: '+v);
  assert.ok(!/Publish|publishing|management page|Standby target/.test(v),key+': '+v);
 }
});
test('the keys that nothing draws are gone, and the password of a camera is the one 「送信先のパスワード」',()=>{
 for(const lang of ['ja','en'])for(const key of ['scene','setting_publish_user','setting_publish_user_help','connected','src_width','src_height'])assert.ok(!(key in ui[lang]),lang+' '+key);
 assert.equal(tja('setting_publish_pass'),'送信先のパスワード');
 assert.equal(tja('settings_regenerate_publish'),'このカメラの送信先のパスワードを作り直す');
 assert.equal(ten('settings_regenerate_publish'),"Regenerate this camera's destination password");
 assert.equal(tja('settings_regenerate_admin'),'管理ページのパスワードを作り直す');
 const messages=lang=>locale(lang).messages;
 for(const lang of ['ja','en'])for(const key of ['sources.test_stream_started','sources.test_timeout','console.port_check'])assert.ok(!(key in messages(lang)),lang+' '+key);
});
test('a camera without a name is 「カメラ1（cam1）」 / "Camera1 (cam1)", with no space (decision F)',()=>{
 assert.equal(cameraHeading({id:'cam1',name:''},tja),'カメラ1（cam1）');
 assert.equal(cameraHeading({id:'cam2'},ten),'Camera2 (cam2)');
 assert.equal(tja('settings_camera_no_id').includes('下書き'),false);
});
test('the confirmation of a camera password names the camera by its name, not only by its id (audit 2-6)',()=>{
 const lines=confirmationLines('regenerate',{target:'publish',camera:'cam2'},{apply:'restart'},false,tja,{cameras:[{id:'cam1',name:''},{id:'cam2',name:'サブ'}]});
 assert.equal(lines[0],'サブ（cam2）');
 assert.equal(confirmationLines('regenerate',{target:'publish',camera:'cam1'},{apply:'restart'},false,tja,{cameras:[{id:'cam1',name:''}]})[0],'カメラ1（cam1）');
});
test('the drafts that another save dropped are named by the words of the fields, not by their keys (audit 2-18)',()=>{
 const cameras=[{id:'cam1',name:'メイン'}];
 assert.deepEqual(conflictNames(['switch.fail_kbps','cameras[cam1].name','admin.port'],cameras,tja),['LOW にするしきい値（kbps）','メイン（cam1） — 名前','管理ページを開くポート']);
 assert.deepEqual(conflictNames(['cameras[cam2].name'],cameras,tja),['カメラ2（cam2） — 名前']);
 assert.equal(tja('list_separator'),'、');
 assert.match(read('settings-flow.js'),/t\('settings_conflicts'\)\+' '\+conflictNames\(rebased\.conflicts,data\.values\?\.cameras,t\)\.join\(t\('list_separator'\)\)/);
});
test('the short note under 「LAN から開く」, the long one only in the confirmation window (audit 3-8)',()=>{
 assert.ok(tja('settings_lan_notice_short').length<tja('settings_lan_notice').length/2);
 const settings=read('settings.js');
 assert.ok(settings.includes("<p class=\"warn\">${t('settings_lan_notice_short')}</p>"));
 assert.ok(settings.includes("lines:[t('settings_lan_notice')]"));
});
test('the heading of the status page says 「Camera links」, the tab and the small window say 「Links」 (audit 4-7)',()=>{
 assert.equal(ten('links_title'),'Camera links');assert.equal(ten('links'),'Links');
 assert.ok(read('main.js').includes("<h2>${t('links_title')}</h2>"));
 assert.ok(read('sources.js').includes("${t('src_size')}: ${src.obs_width} × ${src.obs_height}"));
});
test('the version at the end of the page is written 「IRL Live Keeper」, the name that people see (audit 1-13)',()=>{
 assert.ok(read('shell.js').includes('class="app-version">IRL Live Keeper ${boot.version'));
});
