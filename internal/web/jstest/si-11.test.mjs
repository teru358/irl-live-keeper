// SI-11 (spec scene-identity v1.07, 6.1-6.4, 9 and 10): the bell of the admin page.
// The count and 「9+」, the open and close of the balloon (Esc, outside, focus), the 「●」 of the moment of opening, the second send when it closes,
// 「動きを減らす」, the width of a phone, the error of the operations column (notice_id and seen), the move of the colour setting to the settings page, the languages.
// The decisions have no DOM (bell.js, display-pref.js take the renderer and the window); the wiring is read from the source, as the other tests of this folder do.
import {test} from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {createStore} from '../assets/app/store.js';
import {applyEvent} from '../assets/app/events.js';
import {errorKey,visibleError,streamEndDismissal} from '../assets/app/notices.js';
import {badgeText,noticesOf,maxId,bellLabel,bellItems,createBell,bellView,PAGE_LINKS} from '../assets/app/bell.js';
import {createBellHost} from '../assets/app/bell-host.js';
import {THEMES,themeOf,loadTheme,saveTheme,applyTheme,themeView,browserStorage} from '../assets/app/display-pref.js';
import {createRouter,createMenu} from '../assets/app/navigation.js';

const dir=new URL('../assets/',import.meta.url);
const read=name=>readFileSync(new URL(name,dir),'utf8');
const file=lang=>JSON.parse(readFileSync(new URL('../../i18n/locales/'+lang+'.json',import.meta.url),'utf8'));
const ui={ja:file('ja').ui,en:file('en').ui};
const tja=key=>ui.ja[key],ten=key=>ui.en[key];
const shell=read('app/shell.js'),main=read('app/main.js'),css=read('style.css'),settings=read('app/settings.js');

// A fake html: the template is drawn as text (lit-html attributes are not quoted: class=${...} is drawn as class=bell), a function is drawn as [fn].
const render=v=>Array.isArray(v)?v.map(render).join(''):typeof v==='function'?'[fn]':v===undefined||v===null||v===false?'':String(v);
const html=(strings,...values)=>strings.reduce((out,s,i)=>out+s+(i<values.length?render(values[i]):''),'');
const nothing='';

// The notices of a status, as /api/status sends them (the sentences are already in the language of the page).
const item=(id,{kind='event',message='文'+id,at='2026-12-10T12:34:00+09:00',page=''}={})=>({id,kind,at,message,page});
const notices=(items,{seen=0,unread,latest}={})=>({latest:latest??Math.max(0,...items.map(i=>i.id)),seen,unread:unread??items.filter(i=>i.id>seen).length,items});
const status=(n,extra={})=>({obs:{connected:true,streaming:false,collection_state:'match'},notices:n,...extra});

// ---- the words ----
test('the words: ja and en have every key of the bell, with the same placeholders',()=>{
 const keys=['bell','bell_unread','bell_empty','bell_new','bell_open_switching','bell_open_settings','display_title','display_help','display_color','window_notices'];
 for(const key of keys){
  assert.ok(ui.ja[key]&&ui.en[key],key);
  const names=text=>[...text.matchAll(/\{([a-z]+)\}/g)].map(m=>m[1]).sort().join();
  assert.equal(names(ui.ja[key]),names(ui.en[key]),key);
 }
 assert.equal(tja('bell_empty'),'お知らせはありません');
 assert.equal(tja('bell_unread').replace('{count}','2'),'お知らせ（新しいもの 2件）');
 assert.equal(tja('display_title'),'このブラウザの表示');
 assert.equal(tja('bell_open_switching'),'シーン切替を開く');
 assert.deepEqual(Object.keys(ui.ja).sort(),Object.keys(ui.en).sort());
});

// ---- the count and 「9+」 ----
test('the badge: nothing for 0, the number up to 9, 「9+」 from 10',()=>{
 assert.equal(badgeText(0),'');
 assert.equal(badgeText(-1),'');
 assert.equal(badgeText(undefined),'');
 assert.equal(badgeText(1),'1');
 assert.equal(badgeText(9),'9');
 assert.equal(badgeText(10),'9+');
 assert.equal(badgeText(250),'9+');
});
test('the name of the bell has the count of the new ones (the real count, not 「9+」), in both languages',()=>{
 assert.equal(bellLabel(tja,0),'お知らせ');
 assert.equal(bellLabel(tja,2),'お知らせ（新しいもの 2件）');
 assert.equal(bellLabel(tja,12),'お知らせ（新しいもの 12件）');
 assert.equal(bellLabel(ten,0),'Notices');
 assert.equal(bellLabel(ten,3),'Notices (3 new)');
});
test('the notices of a status: a body that sends none (or a bad one) is empty; the count is the unread of the body, not latest minus seen',()=>{
 for(const bad of [null,undefined,{},{notices:null},{notices:5}])assert.deepEqual(noticesOf(bad),{latest:0,seen:0,unread:0,items:[]});
 const n=noticesOf(status(notices([item(7),item(5)],{seen:3,latest:9,unread:2})));
 assert.equal(n.unread,2);assert.equal(n.latest,9);assert.equal(n.seen,3);
 assert.deepEqual(n.items.map(i=>i.id),[7,5]);
 assert.equal(maxId(n.items),7);
 assert.equal(maxId([]),0);
});

// ---- what the balloon lists ----
test('the items keep the order of the body (conditions first, then the events), with 「●」 for the ones newer than the number of the moment of opening',()=>{
 const n=notices([item(9,{kind:'condition',page:'settings'}),item(8),item(6),item(4)],{seen:6});
 const rows=bellItems(n,{baseline:6,collection:{state:'match'},t:tja});
 assert.deepEqual(rows.map(r=>r.id),[9,8,6,4]);
 assert.deepEqual(rows.map(r=>r.mark),[true,true,false,false]);
 // the mark follows the baseline (seen at the moment of opening), not the seen of the body that moved by sending
 const later=bellItems(notices([item(9),item(8),item(6)],{seen:9}),{baseline:6,collection:null,t:tja});
 assert.deepEqual(later.map(r=>r.mark),[true,true,false]);
 assert.equal(rows[0].message,'文9');
 assert.match(rows[0].time,/^\d\d:\d\d$/);
 assert.equal(bellItems(notices([item(1,{at:'broken'})]),{baseline:0,collection:null,t:tja})[0].time,'');
});
test('the link to the page: the settings and switching pages only; none for the others and for a page that is closed by the gate',()=>{
 assert.deepEqual(PAGE_LINKS,{settings:'bell_open_settings',switching:'bell_open_switching'});
 const n=notices([item(4,{page:'switching'}),item(3,{page:'settings'}),item(2,{page:''}),item(1,{page:'sources'})]);
 const open=bellItems(n,{baseline:0,collection:{state:'match',setting:'A'},t:tja});
 assert.deepEqual(open.map(r=>r.link&&r.link.page),['switching','settings',null,null]);
 assert.equal(open[0].link.label,'シーン切替を開く');
 assert.equal(open[1].link.label,'設定を開く');
 // the scene switching page is grey while the gate of the collection is shut: no link; the settings page is never grey
 for(const state of ['unset','mismatch']){
  const shut=bellItems(n,{baseline:0,collection:{state},t:tja});
  assert.deepEqual(shut.map(r=>r.link&&r.link.page),[null,'settings',null,null],state);
 }
 // a gate that the server refused (provisional) is shut too
 assert.equal(bellItems(n,{baseline:0,collection:{state:'match',provisional:true},t:tja})[0].link,null);
 // no status yet: the pages are not grey
 assert.equal(bellItems(n,{baseline:0,collection:null,t:tja})[0].link.page,'switching');
 assert.equal(bellItems(n,{baseline:0,collection:null,t:ten})[0].link.label,'Open Scene switching');
});

// ---- the controller: open, close, the send of the seen ----
// A fake of the body: send records the numbers and answers (or fails) when told.
function fakeBell(initial){
 const log={sent:[],changes:0};
 let current=initial,fail=false;
 const bell=createBell({getNotices:()=>current,send:async upto=>{log.sent.push(upto);if(fail)throw new Error('x');return {ok:true};},changed:()=>{log.changes++;}});
 return {bell,log,set:n=>{current=n;},failing:v=>{fail=v;}};
}
const tick=()=>new Promise(r=>setTimeout(r,0));

test('opening sends the biggest number that is shown, and remembers the seen of that moment for the 「●」',()=>{
 const f=fakeBell(notices([item(5),item(4),item(3)],{seen:3}));
 assert.deepEqual(f.bell.state,{open:false,baseline:0});
 f.bell.toggle();
 assert.deepEqual(f.bell.state,{open:true,baseline:3});
 assert.deepEqual(f.log.sent,[5]);
});
test('opening sends nothing when everything shown is already seen, and nothing for an empty list',()=>{
 const f=fakeBell(notices([item(3),item(2)],{seen:3}));
 f.bell.toggle();assert.deepEqual(f.log.sent,[]);
 f.bell.toggle();assert.deepEqual(f.log.sent,[]);
 const empty=fakeBell(notices([]));
 empty.bell.toggle();empty.bell.toggle();assert.deepEqual(empty.log.sent,[]);
});
test('a notice that comes while the balloon is open is sent once more when it closes; the first one is not sent twice (seen=3: show 4, send 4, show 5, send 5)',()=>{
 const f=fakeBell(notices([item(4),item(2)],{seen:3}));
 f.bell.toggle();
 assert.deepEqual(f.log.sent,[4]);
 // the body answered (seen=4) and a new one came: the balloon does not open or close by itself, and the mark is still measured from 3
 f.set(notices([item(5),item(4),item(2)],{seen:4}));
 assert.deepEqual(f.bell.state,{open:true,baseline:3});
 f.bell.toggle();
 assert.deepEqual(f.log.sent,[4,5]);
 assert.equal(f.bell.state.open,false);
 // the next time the mark starts from what the body says now
 f.set(notices([item(5),item(4),item(2)],{seen:5}));
 f.bell.toggle();
 assert.equal(f.bell.state.baseline,5);
 assert.deepEqual(f.log.sent,[4,5]);
});
test('a close while the answer of the open has not come yet does not send the same number again, and the mark of the next open uses the number that was sent',()=>{
 const f=fakeBell(notices([item(6),item(5)],{seen:2}));
 f.bell.toggle();f.bell.toggle();
 assert.deepEqual(f.log.sent,[6],'the status still says seen=2');
 f.bell.toggle();
 assert.equal(f.bell.state.baseline,6,'not 2: what was just read does not come back as new');
});
test('a send that fails is tried again on the next close (the number is not counted as sent)',async()=>{
 const f=fakeBell(notices([item(5)],{seen:0}));
 f.failing(true);
 f.bell.toggle();
 await tick();
 assert.deepEqual(f.log.sent,[5]);
 f.failing(false);
 f.bell.toggle();
 assert.deepEqual(f.log.sent,[5,5],'sent again when it closes');
});
test('a send that throws at once does not break the balloon',()=>{
 const bell=createBell({getNotices:()=>notices([item(2)]),send:()=>{throw new Error('boom');},changed:()=>{}});
 bell.toggle();
 assert.equal(bell.state.open,true);
 bell.toggle();
 assert.equal(bell.state.open,false);
});
test('a new notice does not open the balloon, and the status does not move the state (the number only changes)',()=>{
 const f=fakeBell(notices([item(1)],{seen:1}));
 f.set(notices([item(2),item(1)],{seen:1}));
 assert.deepEqual(f.bell.state,{open:false,baseline:0});
 assert.deepEqual(f.log.sent,[]);
});
test('Esc closes an open balloon (and is taken); it does nothing while it is shut',()=>{
 const f=fakeBell(notices([item(1)],{seen:1}));
 const key={key:'Escape',prevented:false,preventDefault(){this.prevented=true;}};
 assert.equal(f.bell.onKey(key),false);assert.equal(key.prevented,false);
 f.bell.toggle();
 assert.equal(f.bell.onKey({key:'a',preventDefault(){}}),false);
 assert.equal(f.bell.state.open,true);
 assert.equal(f.bell.onKey(key),true);
 assert.equal(key.prevented,true);
 assert.equal(f.bell.state.open,false);
});
test('a press outside closes it; a press inside (the button or the balloon) does not',()=>{
 const f=fakeBell(notices([item(1)],{seen:1}));
 f.bell.onOutside(false);assert.equal(f.bell.state.open,false);
 f.bell.toggle();
 f.bell.onOutside(true);assert.equal(f.bell.state.open,true);
 f.bell.onOutside(false);assert.equal(f.bell.state.open,false);
});
test('the focus: the balloon takes it when it opens, the bell takes it back when it closes (Esc, the bell again, outside); a link that moves the page leaves it to the page',()=>{
 const f=fakeBell(notices([item(1)],{seen:1}));
 assert.equal(f.bell.takeFocus(),'');
 f.bell.toggle();
 assert.equal(f.bell.takeFocus(),'panel');
 assert.equal(f.bell.takeFocus(),'','taken once');
 f.bell.onKey({key:'Escape',preventDefault(){}});
 assert.equal(f.bell.takeFocus(),'button');
 f.bell.toggle();f.bell.takeFocus();
 f.bell.toggle();
 assert.equal(f.bell.takeFocus(),'button');
 f.bell.toggle();f.bell.takeFocus();
 f.bell.onOutside(false);
 assert.equal(f.bell.takeFocus(),'button');
 f.bell.toggle();f.bell.takeFocus();
 f.bell.close({focus:false});
 assert.equal(f.bell.takeFocus(),'');
 assert.equal(f.bell.state.open,false);
 // closing a shut balloon asks for nothing
 f.bell.close();
 assert.equal(f.bell.takeFocus(),'');
});

// ---- the view ----
const view=(n,{open=false,baseline=0,collection=null,t=tja}={})=>bellView(html,{t,notices:n,open,baseline,collection,icon:'<svg bell>',onToggle(){},onLink(){}});

test('the view: the button has aria-expanded and a name with the count; the badge is the number or 「9+」 and is not read twice',()=>{
 const none=view(notices([item(1)],{seen:1}));
 assert.match(none,/id="bell-button"/);
 assert.match(none,/aria-expanded=false/);
 assert.match(none,/aria-label=お知らせ /,'the name has no count while there are no new ones');
 assert.ok(!none.includes('bell-badge'),'no circle');
 const two=view(notices([item(3),item(2),item(1)],{seen:1}));
 assert.match(two,/aria-label=お知らせ（新しいもの 2件） /);
 assert.match(two,/<span class="bell-badge" aria-hidden="true">2<\/span>/);
 const many=view(notices(Array.from({length:12},(_,i)=>item(12-i)),{seen:0}));
 assert.match(many,/<span class="bell-badge" aria-hidden="true">9\+<\/span>/);
 assert.match(many,/aria-label=お知らせ（新しいもの 12件） /);
 const edge=view(notices(Array.from({length:10},(_,i)=>item(10-i)),{seen:0}));
 assert.match(edge,/>9\+<\/span>/);
 const nine=view(notices(Array.from({length:9},(_,i)=>item(9-i)),{seen:0}));
 assert.match(nine,/>9<\/span>/);
 assert.match(view(notices([item(2),item(1)],{seen:0}),{open:true}),/aria-expanded=true/);
});
test('the view: the balloon is there but hidden while shut; it is named, it takes the focus (tabindex -1) and it lists the items',()=>{
 const n=notices([item(2,{message:'シーン『A』を改名に合わせました。',page:'switching'}),item(1)],{seen:1});
 const shut=view(n);
 assert.match(shut,/id="bell-panel"[^>]*\?hidden=true/);
 const open=view(n,{open:true,baseline:1});
 assert.match(open,/id="bell-panel"[^>]*\?hidden=>/);
 assert.match(open,/role="dialog"/);
 assert.match(open,/aria-label=お知らせ /);
 assert.match(open,/tabindex="-1"/);
 assert.match(open,/シーン『A』を改名に合わせました。/);
 assert.match(open,/<time[^>]*>12:34<\/time>/);
 assert.match(open,/>シーン切替を開く<\/a>/);
});
test('the view: 「●」 only on the new ones (read aloud as 「新しいお知らせ」); none on the old ones',()=>{
 const n=notices([item(3),item(2),item(1)],{seen:1});
 const open=view(n,{open:true,baseline:1});
 assert.equal(open.split('class="bell-dot"').length-1,2);
 assert.equal(open.split('新しいお知らせ').length-1,2);
 assert.match(open,/<span class="bell-dot" aria-hidden="true">●<\/span>/);
 const read=view(notices([item(3),item(2),item(1)],{seen:3}),{open:true,baseline:3});
 assert.ok(!read.includes('bell-dot'));
});
test('the view: an empty list says 「お知らせはありません」 (and in English)',()=>{
 const empty=view(notices([]),{open:true});
 assert.match(empty,/お知らせはありません/);
 assert.ok(!empty.includes('<li'));
 assert.match(view(notices([]),{open:true,t:ten}),/No notices/);
 assert.ok(!view(notices([item(1)],{seen:1}),{open:true}).includes('お知らせはありません'));
});
test('the view: no link for a page that is closed by the gate, a link for the open one',()=>{
 const n=notices([item(2,{page:'switching'}),item(1,{page:'settings'})]);
 const shut=view(n,{open:true,collection:{state:'mismatch'}});
 assert.ok(!shut.includes('シーン切替を開く'));
 assert.match(shut,/設定を開く/);
 assert.match(view(n,{open:true,collection:{state:'match'}}),/シーン切替を開く/);
});
test('the language: the same body is named in English with the English keys, and the sentences are the ones the body sent',()=>{
 const n=notices([item(2,{message:'Renamed scene "A".'}),item(1)],{seen:0});
 const open=view(n,{open:true,t:ten});
 assert.match(open,/aria-label=Notices \(2 new\) /);
 assert.match(open,/Renamed scene "A"\./);
 assert.ok(!open.includes('お知らせ'));
});

// ---- the error of the operations column ----
const error=(id,{message='失敗しました',at='2026-12-10T21:40:00+09:00'}={})=>({notice_id:id,at,source:'switcher',message});
test('the error of the operations column is hidden when its notice_id is not newer than the seen of the body (the bell was opened, in any browser)',()=>{
 const s=(id,seen)=>status(notices([item(id)],{seen}),{last_error:error(id)});
 assert.equal(visibleError(s(5,4),'').message,'失敗しました');
 assert.equal(visibleError(s(5,5),''),null,'equal is read');
 assert.equal(visibleError(s(5,9),''),null);
 assert.equal(visibleError({...s(5,9),last_error:error(10)},'').message,'失敗しました','a newer error shows again');
});
test('an error with no notice_id (an older body), or a body with no notices, is shown as before; the sign of 「閉じる」 still works',()=>{
 const err={at:'2026-12-10T21:40:00+09:00',message:'T-B'};
 assert.equal(visibleError({last_error:err},'').message,'T-B');
 assert.equal(visibleError({last_error:{...err,notice_id:0},notices:notices([],{seen:0})},'').message,'T-B');
 assert.equal(visibleError({last_error:{...err,notice_id:3}},'').message,'T-B','no notices to compare');
 assert.equal(visibleError({last_error:err},errorKey(err)),null);
 assert.equal(visibleError({last_error:null},''),null);
 assert.equal(visibleError(null,''),null);
});
test('closing the error in the operations column does not change the count of the bell, and the bell does not touch the sign of the browser',()=>{
 const body=status(notices([item(5),item(4)],{seen:3}),{last_error:error(5)});
 const store=createStore({status:null,statusVersion:0,readings:{},flashes:{},cameraStates:{},pendingScene:'',disconnected:false,dismissedError:''});
 applyEvent(store,'status',{...body,cameras:[]});
 const before=noticesOf(store.get().status);
 // 「閉じる」 of the operations column: the key of the browser is written, the notices are not
 store.update(s=>{s.dismissedError=errorKey(body.last_error);});
 assert.equal(visibleError(store.get().status,store.get().dismissedError),null);
 assert.deepEqual(noticesOf(store.get().status),before);
 assert.equal(badgeText(noticesOf(store.get().status).unread),'2');
 // the end of the stream closes the error of the browser too, and it does not change the count either
 applyEvent(store,'status',{...body,cameras:[],obs:{connected:true,streaming:true}});
 applyEvent(store,'status',{...body,cameras:[],obs:{connected:true,streaming:false}});
 assert.equal(store.get().dismissedError,errorKey(body.last_error));
 assert.equal(noticesOf(store.get().status).unread,2);
 assert.equal(streamEndDismissal({obs:{streaming:true}},{obs:{streaming:false},last_error:body.last_error}),errorKey(body.last_error));
});
test('opening the bell removes the error of the operations column: the number is sent, the body answers with the seen, and the error is gone in every browser',async()=>{
 const err=error(5);
 let live=status(notices([item(5),item(4)],{seen:3}),{last_error:err});
 assert.equal(visibleError(live,'').message,'失敗しました');
 const sent=[];
 const bell=createBell({getNotices:()=>noticesOf(live),send:async upto=>{sent.push(upto);live=status(notices(live.notices.items,{seen:upto}),{last_error:err});},changed:()=>{}});
 bell.toggle();
 await tick();
 assert.deepEqual(sent,[5]);
 assert.equal(visibleError(live,''),null);
 assert.equal(noticesOf(live).unread,0,'and the number of the bell is 0');
});

// ---- the wiring of the shell ----
test('the shell draws the bell in the top bar: right of the sign of the stream, left of the menu button, not on the login',()=>{
 const header=/<header class="top">[\s\S]*?<\/header>/.exec(shell)[0];
 const tally=header.indexOf('id="tally"'),bell=header.indexOf('bellView('),menu=header.indexOf('class="menu-btn"');
 assert.ok(tally>0&&bell>tally&&menu>bell,'order: tally, bell, menu');
 assert.match(header,/boot\.login\?'':[^`]*bellView\(/,'not on the login');
 assert.ok(!header.includes('desktop-prefs'));
 assert.match(shell,/from '\.\/bell\.js'/);
});
test('the shell makes the host of the bell (bell-host.js) and calls it: the toggle, the link, the menu button and the focus after the draw (after the menu is synced)',()=>{
 assert.match(shell,/createBellHost\(\{doc:document,win:window,request,get:store\.get,change,navigate\}\)/);
 assert.match(shell,/onToggle:\(\)=>bellHost\.toggle\(\),onLink:\(page,e\)=>bellHost\.link\(page,e\)/);
 assert.match(shell,/bellHost\.closeForMenu\(\);change\(x=>\{x\.menu=!x\.menu;\}\)/);
 assert.match(shell,/phoneMenu\(\)\.sync\(s\.menu&&!s\.desktop\);[^]*?bellHost\.afterDraw\(\);/);
 assert.ok(!shell.includes('dismissedError'),'the count does not read the operations column');
});

// ---- the host of the bell with a small fake of the DOM: events are fired and the focus, the state and the sent numbers are read ----
function fakeDom(){
 const listeners=new Map();
 const add=(type,f)=>{if(!listeners.has(type))listeners.set(type,[]);listeners.get(type).push(f);};
 const remove=(type,f)=>{const list=listeners.get(type)||[];const i=list.indexOf(f);if(i>=0)list.splice(i,1);};
 const doc={activeElement:null,addEventListener:add,removeEventListener:remove,elements:{},querySelector(sel){return this.elements[sel]??null;}};
 const win={addEventListener:add};
 const element=id=>({id,inert:false,focus(){doc.activeElement=this;}});
 doc.elements['#bell-button']=element('bell-button');
 doc.elements['#bell-panel']=element('bell-panel');
 const fire=(type,e={})=>{const ev={stopped:false,prevented:false,preventDefault(){this.prevented=true;},stopPropagation(){this.stopped=true;},...e};for(const f of listeners.get(type)||[])f(ev);return ev;};
 return {doc,win,fire,element};
}
function setup(initialStatus,{moved=true}={}){
 const dom=fakeDom(),sent=[],moves=[],state={fail:false,moved,heading:false,menuCloses:0};
 const heading=dom.element('page-heading');
 const store=createStore({menu:false,notices:noticesOf(initialStatus),bell:{open:false,baseline:0}});
 const request=async(path,body)=>{sent.push([path,body]);if(state.fail)throw new Error('down');return {ok:true};};
 const host=createBellHost({doc:dom.doc,win:dom.win,request,get:store.get,change:fn=>store.update(fn),navigate:page=>{moves.push(page);if(state.moved)state.heading=true;return state.moved;}});
 // the phone menu, the real controller with fakes, and the draw of the shell: the menu is synced first, then the focus of the balloon
 const menuButton=dom.element('menu-btn'),background=dom.element('admin'),menuItem=Object.assign(dom.element('menu-item'),{hidden:false,disabled:false}),sheet={shows:0,closes:0,show(){this.shows++;},close(){this.closes++;},querySelectorAll:()=>[menuItem],querySelector:()=>null};
 const menu=createMenu({sheet,button:menuButton,background:()=>[background],close:()=>{state.menuCloses++;store.update(s=>{s.menu=false;});},doc:dom.doc});
 // the draw of the shell: the menu, the focus of the balloon, and last the heading of the page that was opened
 store.subscribe(s=>{menu.sync(s.menu);host.afterDraw();if(state.heading){state.heading=false;heading.focus();}});
 const open=()=>host.toggle();
 return {dom,store,host,sent,moves,state,menu,menuButton,background,sheet,menuItem,open};
}
const inside={closest:sel=>sel==='.bell'?{}:null},outside={closest:()=>null};

test('the host: opening puts the focus in the balloon and sends {upto} to notices/seen; Esc closes it and the focus is back on the bell',async()=>{
 const t=setup(status(notices([item(5),item(4)],{seen:3})));
 t.open();await tick();
 assert.equal(t.store.get().bell.open,true);
 assert.equal(t.dom.doc.activeElement.id,'bell-panel');
 assert.deepEqual(t.sent,[['notices/seen',{upto:5}]]);
 const other=t.dom.fire('keydown',{key:'a'});
 assert.equal(other.stopped,false);assert.equal(t.store.get().bell.open,true);
 const esc=t.dom.fire('keydown',{key:'Escape'});
 await tick();
 assert.equal(esc.prevented,true);assert.equal(esc.stopped,true);
 assert.equal(t.store.get().bell.open,false);
 assert.equal(t.dom.doc.activeElement.id,'bell-button');
 assert.equal(t.sent.length,1,'nothing new: no second send');
});
test('the host: a press outside closes it (and the focus goes to the bell), a press on the bell or in the balloon does not',async()=>{
 const t=setup(status(notices([item(2)],{seen:2})));
 t.open();await tick();
 t.dom.fire('pointerdown',{target:inside});await tick();
 assert.equal(t.store.get().bell.open,true);
 t.dom.fire('pointerdown',{target:outside});await tick();
 assert.equal(t.store.get().bell.open,false);
 assert.equal(t.dom.doc.activeElement.id,'bell-button');
 t.dom.fire('pointerdown',{target:{}});await tick();
 assert.equal(t.store.get().bell.open,false,'a target with no closest is outside, and a shut balloon stays shut');
});
test('the host: a status updates the notices of the store and the count only; the balloon does not open and nothing is sent',async()=>{
 const t=setup(status(notices([item(1)],{seen:1})));
 t.dom.fire('keeper-status',{detail:status(notices([item(3),item(2),item(1)],{seen:1}))});
 await tick();
 assert.equal(t.store.get().notices.unread,2);
 assert.deepEqual(t.store.get().bell,{open:false,baseline:0});
 assert.deepEqual(t.sent,[]);
 assert.equal(t.dom.doc.activeElement,null);
});
test('the host: a link that moved the page leaves the focus to the page; a refused move puts it back on the bell; both close the balloon and send',async()=>{
 const t=setup(status(notices([item(4,{page:'switching'})],{seen:0})));
 t.open();await tick();
 const e={prevented:false,preventDefault(){this.prevented=true;}};
 t.host.link('switching',e);await tick();
 assert.equal(e.prevented,true);assert.deepEqual(t.moves,['switching']);
 assert.equal(t.store.get().bell.open,false);
 assert.equal(t.dom.doc.activeElement.id,'page-heading','the focus is on the heading of the page that was opened, not on the balloon or the bell');
 assert.deepEqual(t.sent,[['notices/seen',{upto:4}]]);
 const refused=setup(status(notices([item(4,{page:'switching'})],{seen:4})),{moved:false});
 refused.open();await tick();
 refused.host.link('switching',{preventDefault(){}});await tick();
 assert.equal(refused.store.get().bell.open,false);
 assert.equal(refused.dom.doc.activeElement.id,'bell-button');
});
test('the menu and the balloon are one at a time, in both directions (the menu is closed with its inert and its focus when the bell opens)',async()=>{
 const t=setup(status(notices([item(3)],{seen:0})));
 // the menu is open
 t.store.update(s=>{s.menu=true;});await tick();
 assert.equal(t.menu.open,true);assert.equal(t.background.inert,true);
 // the bell is pressed: the menu goes away (inert off, the sheet closed) and the balloon has the focus
 t.open();await tick();
 assert.equal(t.store.get().menu,false);
 assert.equal(t.menu.open,false);assert.equal(t.background.inert,false);assert.equal(t.sheet.closes,1);
 assert.equal(t.store.get().bell.open,true);
 assert.equal(t.dom.doc.activeElement.id,'bell-panel');
 // the menu button is pressed while the balloon is open: the balloon goes away and the menu opens (the focus is the menu's)
 t.host.closeForMenu();
 t.store.update(s=>{s.menu=!s.menu;});await tick();
 assert.equal(t.store.get().bell.open,false);
 assert.equal(t.store.get().menu,true);assert.equal(t.menu.open,true);assert.equal(t.background.inert,true);
 assert.equal(t.dom.doc.activeElement.id,'menu-item','the menu takes the focus, not the balloon');
 // the balloon is not drawn open any more
 assert.equal(t.host.bell.state.open,false);
});
test('the Esc of the menu is taken off when the menu closes (it does not close the menu twice), and the Esc of the balloon is the balloon\'s only',async()=>{
 const t=setup(status(notices([item(3)],{seen:3})));
 t.store.update(s=>{s.menu=true;});await tick();
 t.dom.fire('keydown',{key:'Escape'});await tick();
 assert.equal(t.state.menuCloses,1);assert.equal(t.store.get().menu,false);
 t.dom.fire('keydown',{key:'Escape'});await tick();
 assert.equal(t.state.menuCloses,1,'the listener of the closed menu is gone');
 // the menu is open, the bell opens (the menu goes, with its listener): Esc closes the balloon and does not reach the menu
 t.store.update(s=>{s.menu=true;});await tick();
 t.open();await tick();
 const before=t.state.menuCloses;
 t.dom.fire('keydown',{key:'Escape'});await tick();
 assert.equal(t.store.get().bell.open,false);
 assert.equal(t.state.menuCloses,before);
});
test('the numbers of the body went back (a restart): the host sends the new small number and the 「●」 start from the seen of the body',async()=>{
 const t=setup(status(notices([item(100)],{seen:50})));
 t.open();await tick();t.host.toggle();await tick();
 assert.deepEqual(t.sent,[['notices/seen',{upto:100}]]);
 t.dom.fire('keeper-status',{detail:status(notices([item(1)],{seen:0}))});await tick();
 t.open();await tick();
 assert.deepEqual(t.sent.at(-1),['notices/seen',{upto:1}]);
 assert.equal(t.store.get().bell.baseline,0);
});

// ---- the controller: the numbers of the body go back, and sends that fail one after the other ----
test('the numbers of the body go back (latest is smaller than what was sent): the record of sends and the 「●」 start again from the body, also while it is open',()=>{
 const f=fakeBell(notices([item(100)],{seen:60}));
 f.bell.toggle();
 assert.deepEqual(f.log.sent,[100]);
 f.bell.toggle();
 f.set(notices([item(1)],{seen:0,latest:1}));
 f.bell.toggle();
 assert.deepEqual(f.log.sent,[100,1],'1 is sent although 100 was');
 assert.equal(f.bell.state.baseline,0,'the 「●」 are measured from the new seen, not from 100');
 // while it is open: the body goes back again
 f.bell.toggle();
 f.set(notices([item(200)],{seen:150,latest:200}));
 f.bell.toggle();f.bell.toggle();f.bell.toggle();
 assert.equal(f.bell.state.baseline,200);
 f.set(notices([item(2),item(1)],{seen:0,latest:2}));
 f.bell.observe();
 assert.equal(f.bell.state.baseline,0);
 assert.ok(f.log.changes>0);
});
// The body as the real one keeps it: seen = max(seen, min(upto, latest)); a status is made from it, and a late status is an older copy.
function fakeBody(items,seen){
 const body={items,seen,latest:Math.max(0,...items.map(i=>i.id))};
 body.status=(copy=body)=>notices(copy.items.map(i=>({...i})),{seen:copy.seen,latest:copy.latest});
 body.markSeen=upto=>{body.seen=Math.max(body.seen,Math.min(upto,body.latest));};
 return body;
}
function bodyBell(body,{shown}){
 const sent=[];
 const bell=createBell({getNotices:()=>shown.n,send:async upto=>{sent.push(upto);body.markSeen(upto);},changed:()=>{}});
 const marks=()=>bellItems(shown.n,{baseline:bell.state.baseline,collection:null,t:tja}).map(r=>r.mark);
 return {bell,sent,marks};
}
test('a late status (a smaller latest) makes the same number be sent once more and shows the old ones as new for that moment only; the seen of the body never goes down',async()=>{
 const body=fakeBody([item(6),item(5),item(4)],2);
 const shown={n:body.status()};
 const f=bodyBell(body,{shown});
 f.bell.toggle();
 assert.deepEqual(f.sent,[6]);assert.deepEqual(f.marks(),[true,true,true]);
 await tick();
 f.bell.toggle();
 assert.equal(body.seen,6);
 // the status that was made before the answer (latest 4, seen 2) comes late
 const late={items:[item(4)],seen:2,latest:4};
 shown.n=body.status(late);
 f.bell.toggle();
 assert.deepEqual(f.sent,[6,4],'the smaller number is sent; it is a late status, so the same read is told again');
 assert.deepEqual(f.marks(),[true],'the old 4 is marked as new while the late status is on the screen');
 await tick();
 assert.equal(body.seen,6,'the body keeps max(seen, min(upto, latest)): it did not go down');
 // the right status comes: nothing is new, and the next opening starts from the seen of the body
 shown.n=body.status();
 f.bell.toggle();f.bell.toggle();
 assert.deepEqual(f.sent,[6,4]);
 f.bell.toggle();
 assert.equal(f.bell.state.baseline,6);
 assert.deepEqual(f.marks(),[false,false,false]);
});
test('the numbers go back with a balloon that is open (latest 100, seen 50, then latest 60, seen 0, items 60, 30, 1): all three are new again',async()=>{
 const body=fakeBody([item(100)],50);
 const shown={n:body.status()};
 const f=bodyBell(body,{shown});
 f.bell.toggle();
 assert.deepEqual(f.sent,[100]);
 assert.equal(f.bell.state.baseline,50);
 await tick();
 shown.n=notices([item(60),item(30),item(1)],{seen:0,latest:60});
 f.bell.observe();
 assert.equal(f.bell.state.baseline,0);
 assert.deepEqual(f.marks(),[true,true,true]);
});
test('another browser reads (the seen of the body goes up by itself): a balloon that is opened afterwards has no 「●」 and sends nothing',()=>{
 const body=fakeBody([item(8),item(7)],0);
 const shown={n:body.status()};
 const f=bodyBell(body,{shown});
 assert.equal(shown.n.unread,2);
 body.markSeen(8);
 shown.n=body.status();
 assert.equal(shown.n.unread,0);
 f.bell.toggle();
 assert.deepEqual(f.sent,[]);
 assert.deepEqual(f.marks(),[false,false]);
 assert.equal(f.bell.state.baseline,8);
});
// A bell whose sends are answered by the test (to make them fail in the order that was wanted).
function slowBell(initial){
 const calls=[];let current=initial;
 const bell=createBell({getNotices:()=>current,send:upto=>new Promise((resolve,reject)=>calls.push({upto,resolve,reject})),changed:()=>{}});
 return {bell,calls,set:n=>{current=n;}};
}
test('two sends that are on the way and both fail (5, then 6): the failure of 6 does not bring back 5 as sent; 5 is sent again',async()=>{
 const f=slowBell(notices([item(5)],{seen:0}));
 f.bell.toggle();
 f.set(notices([item(6,{kind:'condition'}),item(5)],{seen:0}));
 f.bell.toggle();
 assert.deepEqual(f.calls.map(c=>c.upto),[5,6]);
 f.calls[0].reject(new Error('x'));f.calls[1].reject(new Error('x'));
 await tick();
 // the condition 6 is gone: 5 is the biggest shown
 f.set(notices([item(5)],{seen:0,latest:6}));
 f.bell.toggle();
 assert.deepEqual(f.calls.map(c=>c.upto),[5,6,5],'5 is sent again');
 assert.equal(f.bell.state.baseline,0,'the body did not take 5, so it is still new there');
 f.bell.toggle();
});
test('a send that succeeds is not sent again; the failure of an older one does not undo it',async()=>{
 const f=slowBell(notices([item(5)],{seen:0}));
 f.bell.toggle();
 f.set(notices([item(6),item(5)],{seen:0}));
 f.bell.toggle();
 f.calls[1].resolve();f.calls[0].reject(new Error('x'));
 await tick();
 f.bell.toggle();f.bell.toggle();
 assert.deepEqual(f.calls.map(c=>c.upto),[5,6],'6 was accepted, and it is the biggest');
});
test('an answer that comes after the numbers went back is ignored (it belongs to the old numbers)',async()=>{
 const f=slowBell(notices([item(9)],{seen:0}));
 f.bell.toggle();f.bell.toggle();
 f.set(notices([item(1)],{seen:0,latest:1}));
 f.bell.toggle();f.bell.toggle();
 assert.deepEqual(f.calls.map(c=>c.upto),[9,1]);
 f.calls[0].resolve();
 await tick();
 f.calls[1].reject(new Error('x'));
 await tick();
 f.bell.toggle();f.bell.toggle();
 assert.deepEqual(f.calls.map(c=>c.upto),[9,1,1],'the old 9 did not count as sent for the new numbers');
});

// ---- the storage of the browser may refuse even to be asked ----
test('storage that throws when it is asked for (forbidden): the colour is read and written without it, the page is drawn with the automatic colour',()=>{
 const had=Object.getOwnPropertyDescriptor(globalThis,'localStorage');
 Object.defineProperty(globalThis,'localStorage',{configurable:true,get(){throw new Error('SecurityError');}});
 try{
  assert.equal(browserStorage(),null);
  assert.equal(loadTheme(browserStorage()),'system');
  assert.doesNotThrow(()=>saveTheme(browserStorage(),'dark'));
  const root={dataset:{theme:'dark'}};
  applyTheme(root,loadTheme(browserStorage()));
  assert.ok(!('theme' in root.dataset));
 }finally{
  if(had)Object.defineProperty(globalThis,'localStorage',had);else delete globalThis.localStorage;
 }
 assert.equal(loadTheme(null),'system');
 assert.doesNotThrow(()=>saveTheme(null,'light'));
});
test('navigate returns whether the page moved (the router answers false for a refused move)',()=>{
 const win={addEventListener(){},history:{pushState(){}},location:{hash:''}};
 let page='status';
 const router=createRouter({win,current:()=>page,before:p=>p!=='sources',show:p=>{page=p;}});
 assert.equal(router.go('cameras'),true);
 assert.equal(router.go('sources'),false);
 assert.equal(router.go('nope'),false);
});

// ---- the style ----
test('the style: the badge is one colour (the blue of the live tally, with its letters), the bell is the colour of the letters, the balloon fades 0.15s',()=>{
 assert.match(css,/\.bell-badge\s*\{[^}]*background:\s*var\(--live\)[^}]*color:\s*var\(--live-ink\)/);
 assert.match(css,/\.bell-btn\s*\{[^}]*color:\s*var\(--ink\)/);
 assert.match(css,/\.bell-panel:not\(\[hidden\]\)\s*\{[^}]*animation:\s*bell-fade 0\.15s/);
 assert.match(css,/@keyframes bell-fade/);
 assert.ok(!/bell-btn[^{]*\{[^}]*animation/.test(css),'the bell does not shake');
});
test('the style: 「動きを減らす」 takes the fade away',()=>{
 const block=/@media \(prefers-reduced-motion: reduce\)\s*\{[^@]*\.bell-panel[^}]*animation:\s*none/.exec(css);
 assert.ok(block);
});
test('the style: on a phone the balloon is the whole width of the screen under the bar, and it scrolls when it is long',()=>{
 const phone=/@media \(max-width: ?899px\)\s*\{[^@]*\.bell-panel\s*\{([^}]*)\}/.exec(css);
 assert.ok(phone,'a rule for the phone width');
 assert.match(phone[1],/position:\s*fixed/);
 assert.match(phone[1],/left:\s*0/);
 assert.match(phone[1],/right:\s*0/);
 assert.match(phone[1],/top:\s*var\(--top-h\)/);
 assert.match(css,/\.bell-panel\s*\{[^}]*overflow-y:\s*auto/);
});
test('the style: the bell is a tap target of 44px, and the badge sits on its corner',()=>{
 assert.match(css,/\.bell-btn\s*\{[^}]*min-height:\s*var\(--h-tap\)/);
 assert.match(css,/\.bell-btn\s*\{[^}]*min-width:\s*44px/);
 assert.match(css,/\.bell-badge\s*\{[^}]*position:\s*absolute/);
 assert.match(css,/\.bell-dot\s*\{/);
});
test('the icon: the bell is a line drawing like the others',()=>{
 assert.match(read('app/icons.js'),/^ bell:svg`[^`]*`,$/m);
 assert.ok(!/stroke-width/.test(/bell:svg`([^`]*)`/.exec(read('app/icons.js'))[1]));
});

// ---- the colour setting moves to the settings page ----
test('the theme: three values, an unknown one is the automatic one; it is kept in this browser only',()=>{
 assert.deepEqual(THEMES,['system','light','dark']);
 assert.equal(themeOf('dark'),'dark');assert.equal(themeOf('x'),'system');assert.equal(themeOf(null),'system');
 const memory=new Map();const storage={getItem:k=>memory.has(k)?memory.get(k):null,setItem:(k,v)=>memory.set(k,v)};
 assert.equal(loadTheme(storage),'system');
 saveTheme(storage,'light');
 assert.equal(memory.get('theme'),'light');
 assert.equal(loadTheme(storage),'light');
 memory.set('theme','weird');assert.equal(loadTheme(storage),'system');
 assert.equal(loadTheme({getItem(){throw new Error('denied');}}),'system');
 assert.doesNotThrow(()=>saveTheme({setItem(){throw new Error('denied');}},'dark'));
});
test('the theme is put on the page at once: data-theme for light and dark, none for the automatic one',()=>{
 const root={dataset:{}};
 applyTheme(root,'dark');assert.equal(root.dataset.theme,'dark');
 applyTheme(root,'light');assert.equal(root.dataset.theme,'light');
 applyTheme(root,'system');assert.ok(!('theme' in root.dataset));
 applyTheme(root,'weird');assert.ok(!('theme' in root.dataset));
});
test('the view of the theme: a titled field with the note, three buttons with aria-pressed, the id the page has always had',()=>{
 const out=themeView(html,{theme:'light',t:tja,onSet:()=>()=>{}});
 assert.match(out,/id="display-pref"/);
 assert.match(out,/このブラウザの表示/);
 assert.match(out,/この表示はこのブラウザにだけ保存します。/);
 assert.match(out,/id="theme-switch"/);
 for(const [value,text,pressed] of [['system','自動','false'],['light','ライト','true'],['dark','ダーク','false']])
  assert.match(out,new RegExp('data-theme-set='+value+' aria-pressed='+pressed+'[^>]*>'+text+'<'),value);
 assert.match(themeView(html,{theme:'dark',t:ten,onSet:()=>()=>{}}),/Display in this browser/);
});
test('the shell no longer has the colour setting (the menu, the bar); it only puts the saved theme on the page at the start',()=>{
 for(const word of ['theme-switch','data-theme-set','sheet-prefs','desktop-prefs','theme_auto','theme_light','theme_dark','preference("theme"'])assert.ok(!shell.includes(word),word);
 assert.match(shell,/applyTheme\(document\.documentElement,loadTheme\(browserStorage\(\)\)\)/);
 assert.ok(!/loadTheme\(localStorage\)/.test(shell+settings),'the storage is asked for inside a try (browserStorage)');
 assert.ok(!css.includes('.sheet-prefs')&&!css.includes('.prefs '),'the rules of the old place are gone');
});
test('the settings page draws the theme in its own field, outside of the draft and the save bar; pressing it saves in this browser and acts at once',()=>{
 assert.match(settings,/from '\.\/display-pref\.js'/);
 assert.match(settings,/themeView\(html,/);
 assert.match(settings,/saveTheme\(browserStorage\(\),value\)/);
 assert.match(settings,/applyTheme\(document\.documentElement,value\)/);
 // it is on the settings page only, in the group of the admin page, and it is not a value of the draft
 assert.match(settings,/page==='settings'\?themeView/);
 const draw=/function draw\(s\)\{[^]*?\n/.exec(settings)[0];
 assert.ok(draw.indexOf('themeView')<draw.indexOf('saveBar('),'above the save bar');
 assert.ok(!/values\.theme|values\['theme'\]/.test(settings));
});

// ---- the small window and the docs ----
test('the README of the admin page tells the bell and the display of the browser',()=>{
 const readme=read('app/README.md');
 for(const word of ['bell.js','bell-host.js','display-pref.js'])assert.ok(readme.includes(word),word);
});
test('the bell and the display modules have no DOM and no lit-html of their own (the renderer and the window are handed in)',()=>{
 for(const name of ['app/bell.js','app/bell-host.js','app/display-pref.js'])assert.ok(!/from '\.\.\/vendor/.test(read(name)),name);
});
test('index.js imports this file (a test that is not imported is not counted)',()=>{
 const index=readFileSync(new URL('./index.js',import.meta.url),'utf8');
 assert.ok(index.includes("import './si-11.test.mjs';"));
});
