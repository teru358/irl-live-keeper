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
// An error whose notice_id is not newer than the seen of the body was read in the bell (in any browser): it is not shown (spec v1.07, 6.1). Opening the bell is the only
// thing that moves the seen. An error with no notice_id (an older body), or a status with no notices, is shown as before.
export function visibleError(status,dismissed){
 const error=status?.last_error,key=errorKey(error);
 if(!key||key===dismissed)return null;
 const id=Number(error.notice_id)||0,seen=status?.notices?Number(status.notices.seen):NaN;
 if(id>0&&id<=seen)return null;
 return {key,time:noticeTime(error.at),message:error.message};
}
// The key to close when the stream has ended between two statuses (was on, is off), or null.
export function streamEndDismissal(before,after){
 return before?.obs?.streaming&&after&&!after.obs?.streaming?errorKey(after.last_error)||null:null;
}
export function loadDismissed(storage){try{return storage.getItem(storageKey)||'';}catch(_){return '';}}
export function saveDismissed(storage,key){try{storage.setItem(storageKey,key);}catch(_){}}
// After 「閉じる」 of the notice the button is gone, and the focus would fall to the top of the page (S2-107). The focus goes to the heading
// of 「注意」 (tabindex -1) while that part is still there (other warnings or a notice are left), otherwise to the button of the stream just above it
// (or, when that button cannot be pressed, the heading of the stream). root is the document; nothing is focused when neither is found.
export function focusAfterDismiss(root){
 const heading=root.querySelector('#warning-panel h2');
 if(heading){heading.setAttribute('tabindex','-1');heading.focus();return heading;}
 const button=root.querySelector('#stream-button');
 if(button&&!button.disabled){button.focus();return button;}
 const stream=root.querySelector('.stream-zone h2');
 if(stream){stream.setAttribute('tabindex','-1');stream.focus();return stream;}
 return null;
}
