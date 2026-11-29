import {cameraHeading} from './camera-name.js';
// The labels of the summary under the header: the number and the state only (LOW adds the rate). The name is for the reader (chipLabel).
const rate=camera=>Math.round(camera.kbps).toLocaleString();
export const chipText=camera=>camera.id.slice(3)+' '+camera.state+(camera.state==='LOW'?' '+rate(camera):'');
// The rate is left out: the summary is a live region (role=status), and a rate that changes every second would keep it talking.
export const chipLabel=(camera,t)=>cameraHeading(camera,t)+' '+camera.state;
export function summaryChips(status,t){
 if(!status)return [];
 const owner=status.obs?.standby?.owner,chips=[];
 if(owner==='auto'||owner==='manual')chips.push({standby:true,text:t(owner==='auto'?'standby_auto':'standby_manual')});
 for(const camera of status.cameras||[])chips.push({state:camera.state,text:chipText(camera),label:chipLabel(camera,t)});
 return chips;
}
// Which ends of a row that is scrolled still have something beyond them (the mask is drawn on those sides only).
export const edgeState=({scrollLeft,clientWidth,scrollWidth})=>({start:scrollLeft>1,end:scrollLeft+clientWidth<scrollWidth-1});
export function watchEdges(row){
 const update=()=>{const e=edgeState(row);row.dataset.edge=[e.start&&'start',e.end&&'end'].filter(Boolean).join(' ');};
 row.addEventListener('scroll',update,{passive:true});addEventListener('resize',update);update();
 return update;
}
