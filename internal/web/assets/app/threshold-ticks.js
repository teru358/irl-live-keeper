// The two lines on the strip of a camera (S2-120, spec v0.70): the LOW line and the recover line, each with its colour, a short name and
// the number. The name of the LOW line is on the left of the line and that of the recover line on the right, so the two do not meet; a LOW
// line near the left end (left of 15%) puts its name on the right, so it does not go out of the strip.
export const TICK_LEFT_LIMIT=15;
export function thresholdTicks(c,max,t){
 const at=v=>Math.min(100,Math.max(0,v/max*100));
 const low=at(c.fail_kbps),rec=at(c.recover_kbps);
 return [
  {kind:'low',left:low,side:low<TICK_LEFT_LIMIT?'right':'left',label:t('tick_low')+' '+c.fail_kbps},
  {kind:'recover',left:rec,side:'right',label:t('tick_recover')+' '+c.recover_kbps},
 ];
}
