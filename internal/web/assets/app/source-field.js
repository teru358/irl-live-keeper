import {isLockedError} from './collection-gate.js';
// A text or number field of the source edit (S2-97). The wrong value of the display name is told right under the field it belongs to, and the
// field says so (aria-invalid, aria-describedby), the way the login does. No DOM here: lit-html's html, live and nothing are handed in, so Node can run it.

// Which field a refusal of the save belongs to: the server's code of the display name (empty, long). The URL name is not a field; the server decides it.
export const errorField=code=>code==='sources.title_empty'||code==='sources.title_long'?'title':'';
export const fieldErrorID=key=>'source-'+key+'-error';

// A failed save: a wrong display name goes to its field; anything else is the error of the edit.
// Returns the field that has to take the focus ('' when there is none).
export function saveFailed(state,error){
 if(isLockedError(error))return '';
 const field=errorField(error.code);
 if(field)state.fieldErrors={...state.fieldErrors,[field]:error.message};
 else state.editorError=error.message;
 state.failNetwork=!!error.network;
 return field;
}
// Typing in a field takes back the error of that field only.
export const clearFieldError=(state,key)=>{if(state.fieldErrors?.[key])state.fieldErrors={...state.fieldErrors,[key]:''};};

// The number fields (the recommended size of the browser source).
export function sourceField({html,live,nothing},{s,key,type='text',t,onInput}){
 const value=s.draft[key]??'';
 const input=html`<input name=${'source-'+key} aria-label=${t('src_'+key)} type=${type} step="any" .value=${live(String(value))} ?disabled=${s.busy} @input=${e=>{
  const raw=e.target.value;
  onInput(key,type==='number'?(raw===''?0:Number(raw)):raw);
 }}>`;
 const unit=['obs_width','obs_height'].includes(key)?'px':'';
 return html`<label class="source-field">${t('src_'+key)}<span class="source-input">${input}${unit?html`<span class="hint">${unit}</span>`:''}</span></label>`;
}

// The display name, on the top row of the editor (v0.62): the label with the mark of unsaved changes beside it, then the input with the buttons
// (actions) at its right, level with the bottom of the input; the error of the name is under the row. The buttons are not inside the label.
export function titleField({html,live,nothing},{s,t,onInput,unsaved=false,actions=''}){
 const error=s.fieldErrors?.title||'';
 return html`<div class="source-field source-title"><div class="source-label"><label for="source-title">${t('src_title')}</label>${unsaved?html`<span class="source-dirty">${t('src_unsaved')}</span>`:''}</div><div class="source-input source-title-row"><input id="source-title" name="source-title" type="text" aria-describedby=${error?fieldErrorID('title'):nothing} aria-invalid=${error?'true':nothing} .value=${live(String(s.draft.title??''))} ?disabled=${s.busy} @input=${e=>onInput('title',e.target.value)}>${actions}</div><small id=${fieldErrorID('title')} class="warn source-field-error" role="alert">${error}</small></div>`;
}
