// The thresholds of the line as a bar (spec v0.74): DOWN / LOW / Keep / OK in 4 equal bands (a picture, aria-hidden), and the 5 fields under it
// in the same 4 columns (the speeds, then the seconds). Under 600px the fields go one state per line: DOWN, LOW, OK.
export const THRESHOLD_KEYS=['fail_kbps','low_sec','down_sec','recover_kbps','recover_sec'];
export const isThresholdPath=path=>/(?:^|\.)switch\.(?:fail_kbps|low_sec|down_sec|recover_kbps|recover_sec)$/.test(path);
// col: the column of the bar; row: speed or sec. The words are the keys of ui (the threshold_m_ ones are the words of the phone layout, under 600px).
export const THRESHOLD_CELLS={
 fail_kbps:{col:'low',row:'speed',prefix:'threshold_m_low',pre:'',post:'threshold_kbps_under',postM:'threshold_m_kbps_under',note:''},
 recover_kbps:{col:'ok',row:'speed',prefix:'threshold_m_ok',pre:'',post:'threshold_kbps_over',postM:'threshold_m_kbps_over',note:''},
 down_sec:{col:'down',row:'sec',prefix:'threshold_m_down',pre:'threshold_m_cut',post:'threshold_sec',postM:'threshold_m_down_sec',note:'threshold_note_down'},
 low_sec:{col:'low',row:'sec',prefix:'',pre:'',post:'threshold_sec',postM:'threshold_m_low_sec',note:'threshold_note_low'},
 recover_sec:{col:'ok',row:'sec',prefix:'',pre:'',post:'threshold_sec',postM:'threshold_m_ok_sec',note:'threshold_note_ok'},
};
export const cellClass=key=>'threshold-field tb-'+THRESHOLD_CELLS[key].col+' tb-'+THRESHOLD_CELLS[key].row+' tb-k-'+key;
// The words of a field drawn in a cell: before and after the input (wide layout: post; phone layout: postM), and the note under it.
export function cellWords(t,key){
 const c=THRESHOLD_CELLS[key],w=k=>k?t(k):'';
 return {prefix:w(c.prefix),pre:w(c.pre),post:w(c.post),postM:w(c.postM),note:w(c.note)};
}
// cells: {key: the drawn field} for the five keys (a key that is not drawn is left out).
export function thresholdBar(html,{t,cells}){
 const seg=(cls,key)=>html`<div class=${'tb-seg tb-seg-'+cls}><span>${t(key)}</span></div>`;
 return html`<div class="threshold-bar"><div class="tb-bar" aria-hidden="true">${seg('down','threshold_bar_down')}${seg('low','threshold_bar_low')}${seg('keep','threshold_bar_keep')}${seg('ok','threshold_bar_ok')}</div><span class="tb-recv tb-down tb-speed">${t('threshold_recv0')}</span>${cells.fail_kbps||''}${cells.recover_kbps||''}<span class="tb-break tb-break-1" aria-hidden="true"></span>${cells.down_sec||''}${cells.low_sec||''}<span class="tb-break tb-break-2" aria-hidden="true"></span>${cells.recover_sec||''}</div>`;
}
