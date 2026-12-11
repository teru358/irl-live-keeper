// The bell on the page (spec v1.07, 6.3): joins the controller of bell.js to the store, the window and the document of the shell. No lit-html: the window,
// the document, the request, the store and the move to a page are handed in, so Node can run it with fakes.
// The balloon and the phone menu are one at a time in both directions: opening the bell closes the menu (the shell draws the menu first, then afterDraw puts the focus),
// and opening the menu closes the bell.
import {noticesOf,createBell} from './bell.js';
export function createBellHost({doc,win,request,get,change,navigate}){
 const bell=createBell({getNotices:()=>get().notices,send:upto=>request('notices/seen',{upto}),changed:()=>change(s=>{s.bell=bell.state;})});
 // The notices come with every status. A new notice changes the number only.
 win.addEventListener('keeper-status',e=>{change(s=>{s.notices=noticesOf(e.detail);});bell.observe();});
 doc.addEventListener('keydown',e=>{if(bell.onKey(e))e.stopPropagation();},true);
 doc.addEventListener('pointerdown',e=>bell.onOutside(!!e.target?.closest?.('.bell')),true);
 return {
  bell,
  toggle(){
   if(!bell.state.open&&get().menu)change(s=>{s.menu=false;});
   bell.toggle();
  },
  // A link of an item: the page moves and the balloon closes; the focus is left to the page when it moved.
  link(page,e){e.preventDefault();const moved=navigate(page);bell.close({focus:!moved});},
  // The menu button was pressed: the balloon goes (the menu takes the focus).
  closeForMenu(){bell.close({focus:false});},
  // After the draw (and after the menu was synced): the focus of the balloon.
  afterDraw(){
   const place=bell.takeFocus();
   if(place==='panel')doc.querySelector('#bell-panel')?.focus();
   else if(place==='button')doc.querySelector('#bell-button')?.focus();
  },
 };
}
