// The window that renames the URL name of a source (spec v0.62). It is the confirmation window (confirm-dialog.js) with one input in it:
// the warning is its lines, the name is typed in the input, 「変える」 sends it. A refusal of the server (a name taken, a name of a wrong shape)
// is shown under the input, as the error of that field, and the window stays open. Cancel, Escape and an unchanged name leave everything as it is.
// No DOM of its own: the document, lit-html's html, render, live and nothing are handed in, so Node can run it with fakes.
import {confirmContent,confirmIds,showConfirm} from './confirm-dialog.js';

// spec: the spec of a confirmation window (confirmSpec) with yesLabel / noLabel set for the form, and
//   label (the label of the input), value (the name now), submit(value) -> Promise of the name the server answered (rejects with an Error whose message is shown).
// ask(spec, opener) resolves to the new name, or to null when nothing was changed.
export function createRename({document:doc,html,render,live=v=>v,nothing='',defer}){
 let count=0;
 return function ask(spec,opener=doc.activeElement){
  return new Promise(resolve=>{
   const prefix='rename-'+(++count),dialog=doc.createElement('dialog'),inputID=prefix+'-input',errorID=prefix+'-error';
   const st={value:spec.value,busy:false,error:''};
   let answer=null,closed=false;
   dialog.className='confirm-dialog rename-dialog';
   dialog.setAttribute('aria-labelledby',prefix+'-title');
   const focusInput=()=>dialog.querySelector('[data-rename-input]')?.focus();
   const submit=async()=>{
    if(st.busy)return;
    if(st.value===spec.value){dialog.close();return;}
    st.busy=true;st.error='';draw();
    try{answer=await spec.submit(st.value);if(!closed)dialog.close();}
    catch(e){if(closed)return;st.busy=false;st.error=e?.message||String(e);draw();focusInput();}
   };
   const field=()=>html`<div class="source-field rename-field"><label for=${inputID}>${spec.label}</label><input id=${inputID} name="source-rename" data-rename-input type="text" autocomplete="off" spellcheck="false" .value=${live(st.value)} aria-describedby=${st.error?errorID:nothing} aria-invalid=${st.error?'true':nothing} ?disabled=${st.busy} @input=${e=>{st.value=e.target.value;if(st.error){st.error='';draw();}}} @keydown=${e=>{if(e.key==='Enter'&&!e.isComposing&&e.keyCode!==229){e.preventDefault();submit();}}}><small id=${errorID} class="warn source-field-error" role="alert">${st.error}</small></div>`;
   const draw=()=>render(confirmContent(html,spec,{ids:confirmIds(prefix),onYes:submit,onNo:()=>dialog.close(),disabled:st.busy,extra:field()}),dialog);
   draw();
   // Escape does not close the window while the name is on its way (the answer would belong to nobody).
   dialog.addEventListener('cancel',e=>{if(st.busy)e.preventDefault();});
   dialog.addEventListener('close',()=>{closed=true;dialog.remove();resolve(answer);});
   doc.body.append(dialog);
   showConfirm(dialog,spec,opener,{doc,defer});
   focusInput();
  });
 };
}
