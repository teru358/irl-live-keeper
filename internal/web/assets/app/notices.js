// The notices of the operations column (spec v0.43). The error of the body (status last_error) is written with its time and can be closed;
// what is closed is remembered in this browser (the key of the error: its time and its sentence), and a new error (another time or sentence) shows again.
// When the stream ends, the error that is there is closed too (what happened before the end is not shown). No DOM.
const pad=n=>String(n).padStart(2,'0');
const storageKey='dismissed-error';
// 「21:40」 in the time of this browser; '' when the time cannot be read.
export function noticeTime(at){
 const d=new Date(at);
 return at&&!Number.isNaN(d.getTime())?pad(d.getHours())+':'+pad(d.getMinutes()):'';
}
export const errorKey=error=>error?.message?(error.at||'')+'\n'+error.message:'';
// {key, time, message} of the error to show, or null (none, or closed).
export function visibleError(status,dismissed){
 const error=status?.last_error,key=errorKey(error);
 return key&&key!==dismissed?{key,time:noticeTime(error.at),message:error.message}:null;
}
// The key to close when the stream has ended between two statuses (was on, is off), or null.
export function streamEndDismissal(before,after){
 return before?.obs?.streaming&&after&&!after.obs?.streaming?errorKey(after.last_error)||null:null;
}
export function loadDismissed(storage){try{return storage.getItem(storageKey)||'';}catch(_){return '';}}
export function saveDismissed(storage,key){try{storage.setItem(storageKey,key);}catch(_){}}
