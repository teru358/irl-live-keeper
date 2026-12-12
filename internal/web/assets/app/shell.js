import {html,render,nothing} from '../vendor/lit-html-3.3.3/lit-html.js';
import {live} from '../vendor/lit-html-3.3.3/directives/live.js';
import {createStore} from './store.js';
import {passwordEye} from './eye.js';
import {icon} from './icons.js';
import {setupProblem,typed} from './login-state.js';
import {compositionStart,compositionEnd} from './ime-guard.js';
import {pageFromHash,panelSelector,createRouter,createMenu,focusHeading,menuLabel} from './navigation.js';
import {createGate,pageLocked,navReason} from './collection-gate.js';
import {noticesOf,bellView} from './bell.js';
import {createBellHost} from './bell-host.js';
import {applyTheme,loadTheme,browserStorage} from './display-pref.js';
export function mountShell(boot,{lang,t},request){
const saved=k=>{try{return localStorage.getItem(k);}catch(_){return null;}};
const desktop=matchMedia('(min-width:900px)');
const initialPage=pageFromHash(location.hash);
const store=createStore({menu:false,drafts:{},page:initialPage,collection:null,notices:noticesOf(null),bell:{open:false,baseline:0},tab:saved('tab')||'line',desktop:desktop.matches,password:'',confirmation:'',visible:{},error:'',note:''});
const change=fn=>store.update(fn);
// The colour setting lives on the settings page now (display-pref.js); the saved one is put on the page here, before the first draw.
applyTheme(document.documentElement,loadTheme(browserStorage()));
function preference(key,value){try{localStorage.setItem(key,value);}catch(_){}change(s=>{s[key]=value;});}
// The page is in the URL (#cameras ...). A move by the person pushes a history entry; Back, forward and an edited hash come back through the router, which asks
// keeper-before-page first (the sources page with a draft vetoes it, asks, and moves again with keeper-navigate). After the move the heading of the page takes the focus.
let focusPage='';
const router=createRouter({win:window,current:()=>store.get().page,before:page=>{if(pageLocked(page,store.get().collection))return false;return window.dispatchEvent(new CustomEvent('keeper-before-page',{detail:page,cancelable:true}));},show:page=>{change(s=>{s.page=page;s.menu=false;});focusPage=page;window.dispatchEvent(new CustomEvent('keeper-page',{detail:page}));}});
function navigate(page){return router.go(page);}
// The bell (bell.js, bell-host.js): the notices come with every status (keeper-status). Only opening the balloon sends what was read (POST notices/seen); a new notice changes the number and nothing else.
const bellHost=createBellHost({doc:document,win:window,request,get:store.get,change,navigate});
// The gate of the scene collection (collection-gate.js): while it is shut the three pages are grey, and a page that is open is closed (the status page is shown without asking).
createGate({win:window,getPage:()=>store.get().page,moveToStatus:()=>{router.go('status',{force:true});setTimeout(()=>window.scrollTo(0,0),0);},onChange:snap=>change(s=>{s.collection=snap;})});
// The pages load their data on keeper-page, so the page of the first URL is announced when all of them are mounted (main.js calls start).
function start(){if(!boot.login&&store.get().page!=='status')window.dispatchEvent(new CustomEvent('keeper-page',{detail:store.get().page}));}
// The phone menu is a window (navigation.js): the elements exist after the first draw.
let menu;
const phoneMenu=()=>menu??=createMenu({sheet:document.querySelector('#sheet'),button:document.querySelector('.menu-btn'),background:()=>['#summary','#admin','#tabs','#login-root'].map(id=>document.querySelector(id)).filter(Boolean),close:()=>change(s=>{s.menu=false;}),doc:document});
async function login(e){e.preventDefault();const s=store.get();
 if(boot.setup){const problem=setupProblem(s);if(problem){change(x=>{x.error=t(problem);});queueMicrotask(()=>document.querySelector(problem==='setup_short'?'#password':'#password-confirm')?.focus());return;}}
 try{await request(boot.setup?'setup':'login',{password:s.password});location.replace('/');}catch(e){change(s=>{s.error=e.message;});}}
async function logout(){try{await request('logout',{});location.replace('/?login');}catch(e){change(s=>{s.error=e.message;});}}
function openPhone(){window.dispatchEvent(new Event('keeper-phone'));}
// A password that is shown is an ordinary text field, so an IME can write in it: what it wrote is looked at when the composition ends (ime-guard.js).
const type=(key,value)=>change(x=>{x.note='';typed(x,key,value,boot.setup,t);});
const imeEnd=key=>e=>compositionEnd(e,{set:value=>type(key,value),blocked:()=>change(x=>{x.note=t('password_ime');})});
const eye=key=>passwordEye({label:t(store.get().visible[key]?'sender_hide':'sender_show'),pressed:store.get().visible[key],toggle:()=>change(s=>{s.visible[key]=!s.visible[key];})});
// The pages of the menu, in this order (spec v0.52): status, cameras, scene switching, sources, settings. A page that keeps a draft says 「未保存」.
function navItems(s){
 const reason=navReason(s.collection,t);
 // A page that is grey stays in the menu, is not pressable (aria-disabled, the move is refused by the router) and has the reason beside it.
 const draftPage=(page,label,iconName)=>{const locked=pageLocked(page,s.collection);return html`<button type="button" data-page=${page} class=${locked?'nav-locked':nothing} aria-disabled=${locked?'true':nothing} title=${locked?reason:nothing} aria-current=${s.page===page?"page":nothing} @click=${()=>navigate(page)} aria-label=${s.drafts[page]?t("settings_unsaved_aria").replace("{page}",()=>t(label)):nothing}>${icon(iconName,"ni")}${t(label)}${s.drafts[page]?html`<small class="unsaved-mark" aria-hidden="true" title=${t("settings_unsaved")}></small>`:''}</button>`;};
 const sourcesLocked=pageLocked("sources",s.collection);
 return html`<button type="button" data-page="status" aria-current=${s.page==="status"?"page":nothing} @click=${()=>navigate("status")}>${icon("status","ni")}${t("status")}</button>${draftPage("cameras","settings_cameras","cameras")}${draftPage("switching","settings_switching","switching")}<button type="button" data-page="sources" class=${sourcesLocked?'nav-locked':nothing} aria-disabled=${sourcesLocked?'true':nothing} title=${sourcesLocked?reason:nothing} aria-current=${s.page==="sources"?"page":nothing} @click=${()=>navigate("sources")}>${icon("sources","ni")}${t("sources")}</button>${draftPage("settings","settings","settings")}${reason?html`<p class="nav-reason">${reason}</p>`:''}`;
}
function draw(s){document.documentElement.lang=lang;document.title=t('title');document.body.dataset.tab=s.tab;document.body.dataset.page=s.page;
render(html`<header class="top"><h1 data-ui="title">${t("title")}</h1><span id="tally" ?hidden=${boot.login} class="tally off"></span>${boot.login?'':bellView(html,{t,notices:s.notices,open:s.bell.open,baseline:s.bell.baseline,collection:s.collection,icon:icon('bell','bell-icon'),onToggle:()=>bellHost.toggle(),onLink:(page,e)=>bellHost.link(page,e)})}<button class="menu-btn" aria-expanded=${String(s.menu)} @click=${()=>{bellHost.closeForMenu();change(x=>{x.menu=!x.menu;});}} aria-controls="sheet" data-ui="menu">${menuLabel(t,s.menu)}</button></header>
<div id="summary" ?hidden=${boot.login} class="summary" role="status"></div>
<p id="error" role="alert"></p><p id="app-error" role="alert"></p>
<dialog id="sheet" class="sheet" aria-label=${t("menu")}><nav class="sheet-nav">${navItems(s)}<button type="button" data-phone data-ui="phone_open" ?hidden=${!boot.local||boot.login} @click=${openPhone}>${icon("phone","ni")}${t("phone_open")}</button></nav><button id="logout" ?hidden=${boot.login} @click=${logout} class="logout" data-ui="logout">${t("logout")}</button></dialog>
<div id="login-root"></div>
<div id="admin" ?hidden=${boot.login}><aside id="menu"><nav>${navItems(s)}<button type="button" data-phone data-ui="phone_open" ?hidden=${!boot.local||boot.login} @click=${openPhone}>${icon("phone","ni")}${t("phone_open")}</button></nav></aside><main><p id="connection" role="status"></p><div id="obs-guide" ?hidden=${s.page!=="status"}></div><div id="status" ?hidden=${s.page!=="status"}></div>
<section id="sources-panel" ?hidden=${s.page!=="sources"}></section><section id="settings-panel" ?hidden=${s.page!=="settings"}></section><dialog id="settings-confirm" class="confirm-dialog" aria-labelledby="settings-confirm-title"></dialog><dialog id="cameras-confirm" class="confirm-dialog" aria-labelledby="cameras-confirm-title"></dialog><dialog id="switching-confirm" class="confirm-dialog" aria-labelledby="switching-confirm-title"></dialog><section id="cameras-panel" ?hidden=${s.page!=="cameras"}></section><section id="switching-panel" ?hidden=${s.page!=="switching"}></section><p id="app-version" class="app-version">IRL Live Keeper ${boot.version||"dev"}</p></main></div>
<dialog id="phone-dialog"></dialog><nav id="tabs" ?hidden=${boot.login}  class="tabbar"><button type="button" data-tab-set="line" aria-pressed=${String(s.tab==="line")} @click=${()=>preference("tab","line")} data-ui="links" class="">${icon("links","ti")}${t("links")}</button><button type="button" data-tab-set="scene" aria-pressed=${String(s.tab==="scene")} @click=${()=>preference("tab","scene")} data-ui="scenes" class="">${icon("scenes","ti")}${t("scenes")}</button><button type="button" data-tab-set="ops" aria-pressed=${String(s.tab==="ops")} @click=${()=>preference("tab","ops")} data-ui="operations" class="">${icon("operations","ti")}${t("operations")}</button></nav>`,document.querySelector('#shell'));
const out=document.querySelector('#logout'),parent=document.querySelector(s.desktop?'#menu':'#sheet');if(out.parentElement!==parent)parent.append(out);
render(html`${boot.login?html`<form id="login" novalidate @submit=${login}><h2 class="login-title">${t(boot.setup?'setup_title':'login')}</h2><label for="password">${t('password')}</label><span class="password-control"><input id="password" name="password" required autocomplete=${boot.setup?'new-password':'current-password'} type=${s.visible.password?'text':'password'} autocapitalize="none" spellcheck="false" aria-describedby="password-note login-error" aria-invalid=${s.error?'true':nothing} .value=${live(s.password)} @compositionstart=${compositionStart} @compositionend=${imeEnd('password')} @input=${e=>type('password',e.target.value)}>${eye('password')}</span>${boot.setup?html`<span id="setup-fields"><label for="password-confirm">${t('setup_confirm')}</label><span class="password-control"><input id="password-confirm" required autocomplete="new-password" type=${s.visible.confirmation?'text':'password'} autocapitalize="none" spellcheck="false" aria-describedby="password-note login-error" aria-invalid=${s.error?'true':nothing} .value=${live(s.confirmation)} @compositionstart=${compositionStart} @compositionend=${imeEnd('confirmation')} @input=${e=>type('confirmation',e.target.value)}>${eye('confirmation')}</span></span>`:''}<p id="password-note" class="warn" role="status">${s.note}</p><p id="login-error" class="warn" role="alert">${s.error}</p><button id="login-submit" class="btn primary">${t(boot.setup?'setup_title':'login')}</button></form>`:''}`,document.querySelector('#login-root'));
// The error of the login is in the card, above the button (login-error); the other one (a failed logout) is at the top.
render(html`${boot.login?'':s.error}`,document.querySelector('#error'));
phoneMenu().sync(s.menu&&!s.desktop);
// The focus of the balloon: into it when it opened, back to the bell when it closed (not when a link moved the page).
bellHost.afterDraw();
if(focusPage===s.page){focusPage='';focusHeading(document.querySelector(panelSelector[s.page]));}}
window.addEventListener('keeper-draft',e=>change(s=>{s.drafts[e.detail.page]=e.detail.dirty;}));window.addEventListener('keeper-navigate',e=>navigate(e.detail));
const safeDraw=s=>{try{draw(s);}catch(e){console.error(e);}};store.subscribe(safeDraw);safeDraw(store.get());desktop.addEventListener('change',()=>change(s=>{s.desktop=desktop.matches;if(s.desktop)s.menu=false;}));
// A window closed by itself (the browser closing it) is a closed menu.
document.querySelector('#sheet').addEventListener('close',()=>{if(store.get().menu)change(s=>{s.menu=false;});});
return {navigate,start};
}
