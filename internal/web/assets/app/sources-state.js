import {cameraHeading} from './camera-name.js';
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

export function sourceURL(settings,auto,name){
 const admin=settings?.admin||{},host=(settings?.stream?.obs_read_host||'').replace(/^\[|\]$/g,'');
 const loop=/^127\./.test(host)||['localhost','::1'].includes(host.toLowerCase());
 const remote=host&&!loop?host:auto;
 const url=h=>'http://'+(h.includes(':')?'['+h.replace(/^\[|\]$/g,'')+']':h)+':'+(admin.port||8787)+'/source/'+encodeURIComponent(name);
 return {url:url('127.0.0.1'),remoteURL:admin.lan&&remote?url(remote):null,hint:!admin.lan&&!!host&&!loop};
}
// The cursor rule: with no cursor placed yet the text goes to the end; a selection is replaced.
export function editorInsertion(doc,selection,hasCursor,text){
 const from=hasCursor?selection.from:doc.length,to=hasCursor?selection.to:doc.length;
 return {from,to,insert:text};
}
// 回線の状況のテスト: 3つの軸（回線・待機・配信。どれも実際を持つ）。
export const testAxes={line:['actual','OK','LOW','DOWN'],standby:['actual','none','auto'],stream:['actual','streaming','offline']};
export const testInitial=()=>({line:'actual',standby:'actual',stream:'actual'});
export const testChoiceKey=(axis,value)=>value==='actual'?'src_actual':'src_'+axis+'_'+value;
const axisOf=(state,axis)=>state[axis]||'actual';
// サーバーの simulate の形。実際の軸は省く。
export function simulateOf(state){
 const sim={};
 for(const axis of Object.keys(testAxes))if(axisOf(state,axis)!=='actual')sim[axis]=state[axis];
 return sim;
}
// テスト中か（どれかの軸が実際でないか）。「OBS にも反映」を使える条件も同じ。
export const testActive=state=>Object.keys(testAxes).some(axis=>axisOf(state,axis)!=='actual');
export const testSignature=state=>JSON.stringify([state.line,state.standby,state.stream]);
// 配信の開始で、すべての軸を実際に戻す。
export function testReset(state){state.line='actual';state.standby='actual';state.stream='actual';}
// The switch 「OBS にも反映」: it cannot be pressed while streaming, nor before a situation of the test is chosen (unless it is on, to turn it off). The reason is the key of the sentence under it.
export const obsSwitchState=s=>s.streaming?{disabled:true,reason:'src_obs_streaming'}:(!s.test&&!testActive(s))?{disabled:true,reason:'src_obs_need_test'}:{disabled:false,reason:''};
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
export function applySourceEvent(state,data,stopped){
 const test=data.test_obs;
 const reset=!test.enabled&&test.reason==='stream_started'&&(state.test||state.testReason!=='stream_started');
 if(reset){testReset(state);state.testNotice=stopped;if(state.preview)state.preview={...state.preview,text:''};}
 if(!testActive(state))state.texts=data.sources;
 state.test=test.enabled;state.testReason=test.reason;
 return reset;
}

// Deleting a source or an asset: the title of the confirmation window (「〜を削除しますか？」), and when sources use the asset, the titles of the
// sources and that they will need repair.
export function deleteParts(item,list,t){
 const label=source=>source.title||source.name;
 const title=t('src_confirmdelete').replace('{name}',()=>label(item));
 const used=item.used_by?.map(name=>label(list.find(src=>src.name===name)||{name}));
 return {title,lines:used?.length?[t('src_used').replace('{sources}',()=>used.join(', ')),t('src_file_used_note')]:[]};
}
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

// Reads the uploaded files again (the folder may have changed outside the page). A read that is running is shared.
export function createFilesRefresher({request,update,fail}){
 let running=null;
 return ()=>running||(running=(async()=>{
  try{const f=await request('source-files');update(s=>{s.files=f.files;s.fileNotices=f.notices||[];});}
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
