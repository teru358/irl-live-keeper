// S2-116: the card of the source list and the one OBS URL (spec v0.65).
import {test} from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';

const read=name=>readFileSync(new URL('../assets/'+name,import.meta.url),'utf8');
const sources=read('app/sources.js');
const locale=lang=>JSON.parse(readFileSync(new URL('../../i18n/locales/'+lang+'.json',import.meta.url),'utf8')).ui;

test('the visible part of a card has the title, the repair badge, the preview and 「編集」; the rest is in the folded details',()=>{
 const list=sources.slice(sources.indexOf('<div class="source-cards">'));
 const card=list.slice(list.indexOf('<article>'),list.indexOf('</article>'));
 const more=card.indexOf('${cardMore(src,s)}');
 assert.ok(more>0);
 const visible=card.slice(0,more);
 for(const word of ['src_edit_of','src_needs_repair','data-preview','<h3>'])assert.ok(visible.includes(word),word);
 for(const word of ['urlField','src_delete','src_rename','src_size','source-url','src_steps'])assert.ok(!visible.includes(word),word);
 const body=sources.slice(sources.indexOf('const cardMore='),sources.indexOf('const valuesList='));
 assert.match(body,/<details class="source-section source-more"><summary>\$\{t\('src_more'\)\}<\/summary>/);
 for(const word of ['urlField(src,s)','src_size','data-rename=${src.name}','src_rename_of','src_delete_of','src_delete'])assert.ok(body.includes(word),word);
 // the details is not opened by the template (folded by default)
 assert.ok(!/<details[^>]*open/.test(body));
});

test('the rename focus opens the details that holds the button before it focuses',()=>{
 assert.match(sources,/b\?\.closest\('details'\)[\s\S]*d\.open=true[\s\S]*b\?\.focus\(\)/);
});

test('src_steps and the two URL labels are gone; the editor section and the new texts exist in both languages',()=>{
 assert.ok(!sources.includes('src_steps')&&!sources.includes('autoHost')&&!sources.includes("request('sender')"));
 const ja=locale('ja'),en=locale('en');
 for(const key of ['src_steps','src_url_local','src_url_remote'])assert.ok(!(key in ja)&&!(key in en),key);
 assert.equal(ja.src_obs_import,'OBS 用 URL と大きさ');assert.equal(en.src_obs_import,'OBS URL and size');
 assert.equal(ja.src_more,'URL など');assert.equal(en.src_more,'URL and more');
 assert.equal(ja.src_url,'OBS 用 URL');assert.equal(en.src_url,'OBS URL');
});
