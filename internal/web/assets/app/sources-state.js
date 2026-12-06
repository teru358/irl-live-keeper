import {cameraHeading,cameraName} from './camera-name.js';
import {firstCameraID} from './source-body.js';
// The editor is always split; only the direction is kept. A layout stored before with a view mode is read as its direction.
export function layout(storage){try{const v=JSON.parse(storage.getItem('source-layout'));return {axis:v?.axis==='vertical'?'vertical':'horizontal'};}catch(_){return {axis:'horizontal'};}}
export function remember(storage,value){try{storage.setItem('source-layout',JSON.stringify(value));}catch(_){}}
// The path of the save: a new source is POSTed to the collection, a saved one is PUT under its name.
export const savePath=(fresh,name)=>'sources'+(fresh?'':'/'+encodeURIComponent(name));
// After a save: what was sent becomes the saved base. A new source gets the name the server decided (the answer of the POST); the name cannot be
// edited, so it goes into the draft too, even if the draft changed while the answer was awaited.
export function applySaved(state,snapshot,answer,notice){
 const name=snapshot.name||answer?.name||'';
 state.base={...snapshot,name};
 if(state.draft)state.draft.name=name;
 state.fresh=false;state.editorNotice=notice;
}
// The answer of a save belongs to the editor that sent it. When the editor was closed and another one opened meanwhile (the generation changed),
// the answer must not touch the draft, the base or fresh of the new editor. Returns whether it was applied.
export function saveFinished(state,started,current,snapshot,answer,notice){
 if(started!==current)return false;
 applySaved(state,snapshot,answer,notice);
 return true;
}
export const dirty=(draft,base)=>JSON.stringify(draft)!==JSON.stringify(base);
export const previewRequest=(draft,names,simulate)=>({...draft?{source:draft}:{names},simulate});
export const valueText=name=>'{'+name+'}';
export const conditionText=(condition,body='')=>'{if '+condition+'}'+body+'{end}';
// 条件の例（v0.62）: the first group of the list of values. cam1 is the lowest-numbered camera; with no camera there is no group.
export function conditionExamples(cameras,t){
 const cam=firstCameraID(cameras);
 if(!cam)return null;
 const conditions={poor:cam+'.state == "LOW" or '+cam+'.state == "DOWN"',offline:'not '+cam+'.online',standby:'standby.owner != "none"',streaming:'obs.streaming'};
 return {key:'examples',title:t('src_examples'),rows:Object.entries(conditions).map(([key,condition])=>({key,name:t('src_example_'+key),condition}))};
}
// What a click on an example puts in: the empty {if}…{end}, with the cursor between the } and the {end}.
export function exampleInsertion(condition){
 const text=conditionText(condition);
 return {text,cursor:text.length-'{end}'.length};
}

// The one URL of a source for OBS (spec v0.65): the host is the answer of the media source URL (stream.obs_read_host; loopback or empty is 127.0.0.1).
// The hint is for a host that other PCs would use while the admin page is not open to the LAN.
export function sourceURL(settings,name){
 const admin=settings?.admin||{},raw=(settings?.stream?.obs_read_host||'').trim().replace(/^\[|\]$/g,'');
 const loop=!raw||/^127\./.test(raw)||['localhost','::1'].includes(raw.toLowerCase());
 const host=loop?'127.0.0.1':raw;
 return {url:'http://'+(host.includes(':')?'['+host+']':host)+':'+(admin.port||8787)+'/source/'+encodeURIComponent(name),hint:!loop&&!admin.lan};
}
// The cursor rule: with no cursor placed yet the text goes to the end; a selection is replaced.
export function editorInsertion(doc,selection,hasCursor,text){
 const from=hasCursor?selection.from:doc.length,to=hasCursor?selection.to:doc.length;
 return {from,to,insert:text};
}
// Where the cursor goes after an insertion: the end of what was put in, or (cursor) that many characters into it.
export const insertionCursor=(change,cursor)=>change.from+(cursor??change.insert.length);
// 回線の状況のテスト: カメラごとの状態（現在値 / OK / LOW / DOWN と kbps）と、待機・配信の軸（どれも現在値を持つ）。
// state.cameras は {<id>: {state, kbps}}（現在値のカメラは持たなくてよい）。kbps は入力欄の文字（空なら状態の決まった値）。
export const cameraChoices=['actual','OK','LOW','DOWN'];
export const stateKbps={OK:4200,LOW:600,DOWN:0};
export const testAxes={standby:['actual','none','auto'],stream:['actual','streaming','offline']};
export const testInitial=()=>({cameras:{},standby:'actual',stream:'actual'});
// The key of the text of a choice: the choices of a camera read src_line_<state>.
export const testChoiceKey=(axis,value)=>value==='actual'?'src_actual':'src_'+axis+'_'+value;
const axisOf=(state,axis)=>state[axis]||'actual';
const cameraOf=(state,id)=>({state:'actual',kbps:'',...state.cameras?.[id]});
const cameraActive=c=>!!c&&!!c.state&&c.state!=='actual';
// A kbps that is empty, or that is not a number of 0 or more, is not sent (the state's own value is used).
export function kbpsOf(raw){
 if(raw===undefined||raw===null||String(raw).trim()==='')return null;
 const n=Number(raw);
 return Number.isFinite(n)&&n>=0?n:null;
}
// サーバーの simulate の形。現在値のカメラと軸は省く。
export function simulateOf(state){
 const sim={},cameras={};
 for(const [id,c] of Object.entries(state.cameras||{})){
  if(!cameraActive(c))continue;
  const kbps=kbpsOf(c.kbps);
  cameras[id]=kbps===null?{state:c.state}:{state:c.state,kbps};
 }
 if(Object.keys(cameras).length)sim.cameras=cameras;
 for(const axis of Object.keys(testAxes))if(axisOf(state,axis)!=='actual')sim[axis]=state[axis];
 return sim;
}
// テスト中か（どれかのカメラが現在値でないか、待機か配信の軸が現在値でないか）。値の一覧の「テストの値」の札と、プレビューの問い合わせに使う。
export const testActive=state=>Object.values(state.cameras||{}).some(cameraActive)||Object.keys(testAxes).some(axis=>axisOf(state,axis)!=='actual');
export const testSignature=state=>JSON.stringify([state.cameras||{},state.standby,state.stream]);
// 配信の開始で、すべてのカメラと軸を現在値に戻す。
export function testReset(state){state.cameras={};state.standby='actual';state.stream='actual';}
// A camera row's choice. At the current value the kbps is emptied.
export function chooseCamera(state,id,value){state.cameras={...state.cameras,[id]:{state:value,kbps:value==='actual'?'':cameraOf(state,id).kbps}};}
export function setCameraKbps(state,id,raw){state.cameras={...state.cameras,[id]:{...cameraOf(state,id),kbps:raw}};}
// A camera taken out of the settings while its row was chosen is dropped from the test.
export function pruneCameras(state,cameras){
 const ids=new Set((cameras||[]).map(c=>c.id));
 state.cameras=Object.fromEntries(Object.entries(state.cameras||{}).filter(([id])=>ids.has(id)));
 if(state.testCamera&&state.testCamera!==ALL_CAMERAS&&!ids.has(state.testCamera))state.testCamera='';
}
// The camera the one row of the test is for (spec v0.66): the chosen one while it is in the settings, else the first. A state of the screen, not saved.
// 「すべて」 (spec v0.79) is a choice only with 2 cameras or more.
export const ALL_CAMERAS='*';
export const selectedCamera=(state,cameras)=>{
 const list=cameras||[];
 if(state.testCamera===ALL_CAMERAS&&list.length>1)return ALL_CAMERAS;
 return list.some(c=>c.id===state.testCamera)?state.testCamera:(list[0]?.id||'');
};
// The cameras a row of the test is for: every camera for 「すべて」, else the one.
export const rowCameraIDs=(id,cameras)=>id===ALL_CAMERAS?(cameras||[]).map(c=>c.id):[id];
export function selectCamera(state,id){state.testCamera=id;}
// 「×」 of a chip: the camera goes back to the current value and its kbps is emptied.
export function stopCameraTest(state,id){chooseCamera(state,id,'actual');}
// The model of the test of the cameras: the choices of the select, the row of the chosen camera, and the chips of the cameras under test (id order).
// A chip reads «<name> <state> <kbps>»: the kbps typed, else the state's own value (0 for DOWN).
export function cameraTestModel(state,cameras,t){
 const list=cameras||[],selected=selectedCamera(state,list);
 const rows=cameraRows(state,list,t);
 const chips=list.filter(c=>cameraActive(cameraOf(state,c.id))).map(c=>{
  const cam=cameraOf(state,c.id),typed=kbpsOf(cam.kbps),kbps=typed===null?stateKbps[cam.state]:typed,name=cameraName(c,t);
  return {id:c.id,name,state:cam.state,kbps,text:name+' '+cam.state+' '+kbps};
 });
 const all=list.length>1?allRow(state,list,t):null;
 const options=[...(all?[{id:all.id,label:all.label}]:[]),...rows.map(r=>({id:r.id,label:r.label}))];
 const row=selected===ALL_CAMERAS?all:rows.find(r=>r.id===selected)||null;
 return {options,selected,single:list.length===1,row,chips};
}
// The row of 「すべて」: the state when every camera has the same one (else none, ''), the kbps when every camera has the same one (else empty);
// the kbps can be written while no camera is at the current value.
function allRow(state,list,t){
 const cams=list.map(c=>cameraOf(state,c.id)),states=cams.map(c=>cameraActive(c)?c.state:'actual'),kbps=cams.map(c=>cameraActive(c)?String(c.kbps??''):'');
 const same=a=>a.every(v=>v===a[0]),st=same(states)?states[0]:'',active=states.every(s=>s!=='actual');
 return {id:ALL_CAMERAS,label:t('src_camera_all'),state:st,kbps:active&&same(kbps)?kbps[0]:'',placeholder:active&&st?String(stateKbps[st]):'',kbpsDisabled:!active,ids:list.map(c=>c.id)};
}
// The rows of the test: «<name>（<id>）», the choice, the kbps text, the value of the state as its hint, and whether the kbps can be written.
export function cameraRows(state,cameras,t){
 return (cameras||[]).map(camera=>{
  const c=cameraOf(state,camera.id),active=cameraActive(c);
  return {id:camera.id,label:cameraHeading(camera,t),state:active?c.state:'actual',kbps:active?String(c.kbps??''):'',placeholder:active?String(stateKbps[c.state]):'',kbpsDisabled:!active};
 });
}
// The switch 「OBS にも反映」 (spec v0.64): it cannot be pressed only while streaming (even with every choice at the current value). The sentence under it
// (the key) is the reason while streaming, and what the switch does otherwise.
export const obsSwitchState=s=>s.streaming?{disabled:true,reason:'src_obs_streaming'}:{disabled:false,reason:'src_obs_hint'};
// The notice that the OBS test was released stays only while the stream runs (the reason the server keeps outlives the stream).
export const testNoticeFor=s=>s.streaming?s.testNotice:'';
export function streamingChanged(state,streaming){state.streaming=streaming;if(!streaming)state.testNotice='';}
export function applyPreview(state,data){
 state.previewError=data.template_error?.error||'';
 state.warnings=data.template_error?[]:(data.warnings||[]);
 state.diagnostics=templateDiagnostics(data.template_error);
 if(state.draft){if(!data.template_error)state.preview=data;}
 else if(!data.template_error)state.texts=data.sources;
}
// The situation that the server keeps for 「OBS にも反映」 (test_obs.simulate: the cameras with state and kbps, standby, stream) is taken into the
// choices of this page, so that another tab or a reload shows what OBS shows. The same content as the choices (what this tab sent) changes nothing, so a
// kbps that is being typed stays as typed.
export function adoptSimulation(state,sim){
 sim=sim||{};
 const norm=v=>JSON.stringify(simulateOf(v));
 const cameras={};
 for(const [id,c] of Object.entries(sim.cameras||{}))cameras[id]={state:c.state,kbps:c.kbps===undefined||c.kbps===null?'':String(c.kbps)};
 const next={cameras,standby:sim.standby||'actual',stream:sim.stream||'actual'};
 if(norm(next)===norm(state))return false;
 state.cameras=cameras;state.standby=next.standby;state.stream=next.stream;
 return true;
}
// `adopt` is false while this tab has a choice that is not sent yet (a kbps being typed, a request on its way): the event is older than the choice.
export function applySourceEvent(state,data,stopped,adopt=true){
 const test=data.test_obs;
 const reset=!test.enabled&&test.reason==='stream_started'&&(state.test||state.testReason!=='stream_started');
 if(reset){testReset(state);state.testNotice=stopped;if(state.preview)state.preview={...state.preview,text:''};}
 if(test.enabled&&adopt)adoptSimulation(state,test.simulate);
 if(!testActive(state))state.texts=data.sources;
 state.test=test.enabled;state.testReason=test.reason;
 return reset;
}

// Deleting a source: the title of the confirmation window (「〜を削除しますか？」).
export const deleteTitle=(item,t)=>t('src_confirmdelete').replace('{name}',()=>item.title||item.name);
// The list rows carry the camera ids of the body; a saved source does not, so the draft drops them.
export const sourceDraft=source=>{const {cameras,...draft}=source;return structuredClone(draft);};
export function clearEditor(state){
 state.draft=null;state.base=null;state.busy=false;state.preview=null;state.warnings=[];
 state.valueGroups=[];state.valuesOpen=false;state.valuesError='';
 state.previewError='';state.editorError='';state.fieldErrors={};state.editorNotice='';state.diagnostics=[];
}
export const visibleLayout=(saved,mobile)=>({axis:mobile?'vertical':saved.axis,showAxis:!mobile});

export const brokenError=(broken,name)=>Object.hasOwn(broken,name)?broken[name]:null;
export const templateDiagnostics=error=>error?[{line:error.line,column:error.column,message:error.error}]:[];
export function applyCollection(state,data){
 state.list=data.sources;state.broken=data.broken||{};
 state.names=data.names;state.defaults=data.default;
 for(const name of Object.keys(state.broken))state.texts[name]='';
 if(data.error)state.notice=data.error;
}
export function openEditor(state,source){
 state.draft=source?sourceDraft(source):structuredClone({...state.defaults,name:'',title:'',body:''});
 state.warnings=[];
 state.base=structuredClone(state.draft);state.fresh=!source;
 state.preview=null;state.editorNotice='';state.editorError='';state.fieldErrors={};
 const error=source?brokenError(state.broken,source.name):null;
 state.previewError=error?.error||'';state.diagnostics=templateDiagnostics(error);
}

// Reads the list of the uploaded files again (the folder may have changed outside the page): the completion after /source/files/ uses it. A read that is running is shared.
export function createFilesRefresher({request,update,fail}){
 let running=null;
 return ()=>running||(running=(async()=>{
  try{const f=await request('source-files');update(s=>{s.files=f.files;});}
  catch(e){fail(e);}
  finally{running=null;}
 })());
}

// Labels use src_value_<definition name>; camera IDs share cam<n>.* labels.
export function sourceValueGroups(groups,t){
 return groups.map(group=>{
  const camera=group.kind==='camera'?group.camera:null;
  const key=camera?'camera:'+camera.id:group.kind;
  const title=camera?cameraHeading(camera,t):t('src_values_'+group.kind);
  const values=group.values.map(value=>{
   const name=camera?'cam<n>.'+value.name.slice((camera.id+'.').length):value.name;
   const meaning=t('src_value_'+name);
   const text=value.text??'—';
   return {...value,meaning,label:value.name+': '+meaning+': '+text,text};
  });
  return {key,title,values};
 }).filter(group=>group.values.length);
}

// The box of the preview has the shape of the recommended size (the width and the height of the browser source), so that the picture is as large
// as the box allows and the box does not grow with the column beside it (B-9). A width or a height that is not a positive number is 16:9.
export function previewRatio(source){
 const w=Number(source?.obs_width),h=Number(source?.obs_height);
 return w>0&&h>0&&Number.isFinite(w)&&Number.isFinite(h)?w+' / '+h:'16 / 9';
}
