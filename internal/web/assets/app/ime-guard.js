// The password of the admin page is typed in half-width letters, numbers and symbols. A hidden password field has no IME (the browser turns it off), but a password that is
// shown is an ordinary text field, and no standard way turns the IME off there. So what an IME puts in is looked at when the composition ends: full-width letters, numbers and
// symbols become half-width, plain half-width text stays (the keyboards of phones compose it too), and anything else (kana, kanji) is taken out again and the person is told.
// Only the IME is looked at. A paste is left as it is, so a password that was written in config.yaml with other letters can still be entered. No lit-html: the events are handed in.
export const halfWidth=text=>text.replace(/[！-～]/g,c=>String.fromCharCode(c.charCodeAt(0)-0xFEE0)).replace(/　/g,' ');
export const isPlain=text=>/^[\x20-\x7E]*$/.test(text);
// What a composition leaves in the field. before: the value and the selection when it began. null: what was typed is fine, nothing is changed.
export function afterComposition(before,data){
 if(isPlain(data))return null;
 const half=halfWidth(data);
 // Refused: the field is as it was, with the text that the composition had replaced.
 if(!isPlain(half))return {value:before.value,caret:before.end,blocked:true};
 return {value:before.value.slice(0,before.start)+half+before.value.slice(before.end),caret:before.start+half.length,blocked:false};
}
const held=new WeakMap();
export function compositionStart(e){const el=e.target;held.set(el,{value:el.value,start:el.selectionStart??el.value.length,end:el.selectionEnd??el.value.length});}
// set(value): the value goes to the state of the page. blocked(): say it. It is called a little later, because some browsers send one more input event after the end,
// and an input event clears the sentence.
export function compositionEnd(e,{set,blocked,later=fn=>setTimeout(fn,0)}){
 const el=e.target,before=held.get(el);
 held.delete(el);
 const after=before&&afterComposition(before,e.data||'');
 if(!after)return;
 el.value=after.value;
 el.setSelectionRange?.(after.caret,after.caret);
 set(after.value);
 if(after.blocked)later(blocked);
}
