import {setCompletionRules} from './template-lexer.js';
import {mountEditor} from './editor.js';
import {newSourceBody} from './source-body.js';
import {updateRendered} from './reconcile.js';
import {html,render,nothing} from '../vendor/lit-html-3.3.3/lit-html.js';
import {live} from '../vendor/lit-html-3.3.3/directives/live.js';
import {repeat} from '../vendor/lit-html-3.3.3/directives/repeat.js';
import {createStore} from './store.js';
import {sourceField,titleField,saveFailed,clearFieldError} from './source-field.js';
import {askConfirm} from './confirm.js';
import {confirmSpec} from './confirm-dialog.js';
import {askRename} from './rename.js';
import {copyValue} from './clipboard.js';
import {loadRules} from './rules.js';
import {focusHeading} from './navigation.js';
import {openStream} from './events.js';
import {isLockedError} from './collection-gate.js';
import {savePath,saveFinished,createFilesRefresher,layout,remember,dirty,previewRequest,sourceURL,valueText,conditionExamples,exampleInsertion,applyPreview,applySourceEvent,deleteTitle,clearEditor,visibleLayout,templateDiagnostics,applyCollection,openEditor,testAxes,cameraChoices,cameraTestModel,selectCamera,stopCameraTest,chooseCamera,setCameraKbps,pruneCameras,testInitial,testChoiceKey,simulateOf,testActive,testSignature,brokenError,sourceValueGroups,streamingChanged,testNoticeFor,obsSwitchState,previewRatio} from './sources-state.js';
export function mountSources(t,request,lang){
 const root=document.querySelector('#sources-panel');
 const mobile=window.matchMedia('(max-width:700px)');
 let storage;try{storage=window.localStorage;}catch(_){}
 const store=createStore({list:[],broken:{},diagnostics:[],names:[],defaults:null,draft:null,base:null,fresh:false,mobile:mobile.matches,layout:layout(storage),...testInitial(),texts:{},preview:null,files:[],notice:'',failNetwork:false,editorNotice:'',editorError:'',fieldErrors:{},previewError:'',warnings:[],testNotice:'',testReason:'',busy:false,streaming:false,test:false,active:false,valueGroups:[],valuesOpen:false,valuesError:'',settings:null,testCamera:''});
 const update=f=>store.update(f);let editor=null,editorHost=null,mounting=null,generation=0,previewVersion=0,timer,events,polling=false,valuesPolling=false,valuesVersion=0;
 // A refusal of the shut gate (collection.locked) is no error to write: the page is closed by the gate (collection-gate.js).
 const fail=e=>{if(isLockedError(e))return;update(s=>{if(s.draft)s.editorError=e.message;else s.notice=e.message;s.failNetwork=!!e.network;});};
 const refreshFiles=createFilesRefresher({request,update,fail});
 const sim=s=>simulateOf(s);
 const frames=new WeakMap(), activeFrames=new Set();
 function cleanupFrames(){for(const c of activeFrames)if(!c.host.isConnected){c.observer.disconnect();activeFrames.delete(c);}}
 const rulesPromise=loadRules().then(r=>{setCompletionRules(r);return r;});
 function previewFrame(host,text='',name,width=1920,height=1080){
  let c=frames.get(host);
  if(!c){
   const frame=document.createElement('iframe');
   frame.setAttribute('sandbox','allow-same-origin');frame.src='/api/sources/frame';frame.title=t('src_preview_frame');
   c={host,frame,box:null,text,name,width,height};frames.set(host,c);activeFrames.add(c);
   const paint=()=>{
    const scale=Math.min(host.clientWidth/c.width,host.clientHeight/c.height,1);
    frame.style.width=c.width+'px';frame.style.height=c.height+'px';frame.style.transform='scale('+scale+')';
   };
   c.paint=paint;
   frame.addEventListener('load',()=>{c.box=frame.contentDocument.querySelector('.irl-source');refresh();});
   const observer=new ResizeObserver(paint);observer.observe(host);c.observer=observer;
   host.append(frame);
  }
  Object.assign(c,{text,name,width,height});c.paint();
  function refresh(){rulesPromise.then(rules=>{
   if(!host.isConnected){c.observer.disconnect();return;}
   if(c.box&&(c.lastName!==c.name||c.lastText!==c.text)){c.box.className='irl-source irl-source-'+c.name;if(updateRendered(c.box,c.text,rules,new DOMParser())){c.lastName=c.name;c.lastText=c.text;}}
  }).catch(console.error);}
  refresh();
 }
 async function load(){try{const d=await request('sources');const f=await request('source-files');const settings=await request('settings');update(s=>{applyCollection(s,d);s.files=f.files;s.settings=settings.values;pruneCameras(s,s.settings?.cameras);});await preview();}catch(e){fail(e);}}
 async function preview(){
  const version=++previewVersion,s=store.get();
  try{
   const data=await request('sources/preview',previewRequest(s.draft,s.list.map(x=>x.name),sim(s)));
   if(version!==previewVersion)return;
   update(x=>applyPreview(x,data));
  }catch(e){
   if(version!==previewVersion)return;
   if(s.draft)update(x=>{x.previewError=e.message;});
   // A name that is gone (renamed or deleted here or in another tab): read the list again, and do not tell it as a notice.
   else if(e.status===404)relist();
   else fail(e);
  }
 }
 // One re-read of the list at a time.
 let relisting=false;
 async function relist(){if(relisting)return;relisting=true;try{await load();}finally{relisting=false;}}
 // The cameras of the settings changed (the status has another set of ids): read the settings again, and drop the chosen cameras that are gone.
 let syncing=false;
 async function syncCameras(cameras){
  const s=store.get(),have=(s.settings?.cameras||[]).map(c=>c.id).sort().join(),now=cameras.map(c=>c.id).sort().join();
  if(!s.settings||have===now||syncing)return;
  syncing=true;
  try{const d=await request('settings'),before=testSignature(store.get());update(x=>{x.settings=d.values;pruneCameras(x,x.settings?.cameras);});if(before!==testSignature(store.get()))retest();}
  catch(e){console.error(e);}
  finally{syncing=false;}
 }
 async function refreshValues(){
  const s=store.get();
  if(!s.active||!s.draft||!s.valuesOpen||valuesPolling)return;
  const version=valuesVersion;valuesPolling=true;
  try{
   const data=await request('source-values',testActive(s)?{simulate:sim(s)}:undefined);
   if(version!==valuesVersion)return;
   update(x=>{x.valueGroups=data.groups;x.valuesError='';});
  }catch(e){if(version===valuesVersion)update(x=>{x.valuesError=e.message;});}
  finally{valuesPolling=false;if(version!==valuesVersion)refreshValues();}
 }
 function toggleValues(e){
  const open=e.currentTarget.open;
  if(store.get().valuesOpen===open)return;
  ++valuesVersion;update(s=>{s.valuesOpen=open;});
  if(open)refreshValues();
 }
 function change(fn){const before=store.get();++previewVersion;update(s=>{s.diagnostics=[];s.previewError='';s.editorNotice='';s.editorError='';fn(s);});const next=store.get();if(testSignature(before)!==testSignature(next)){++valuesVersion;refreshValues();}clearTimeout(timer);timer=setTimeout(()=>{timer=null;preview();},300);}
 const draftChanged=()=>{const s=store.get();return !!(s.draft&&dirty(s.draft,s.base));};
 function leaveEditor(){++generation;++previewVersion;++valuesVersion;editor?.destroy();editor=null;editorHost=null;clearTimeout(timer);timer=null;update(clearEditor);}
 // Closes the editor; with unsaved changes it asks first (「保存していない変更を捨てますか？」) and resolves to false when the answer is no.
 async function close(){if(draftChanged()&&!await askConfirm(confirmSpec(t,{title:t('src_discard'),lines:[t('confirm_discard_note')],danger:true})))return false;leaveEditor();queueMicrotask(()=>focusHeading(root));return true;}
 async function open(src){if(!await close())return;update(s=>{s.notice='';openEditor(s,src);if(!src){s.draft.body=newSourceBody(s.settings?.cameras);s.base=structuredClone(s.draft);}});queueMicrotask(()=>focusHeading(root));preview();refreshFiles();}
 async function save(){const s=store.get(),snapshot=structuredClone(s.draft),started=generation;update(x=>{x.busy=true;x.editorError='';x.fieldErrors={};x.editorNotice='';});try{const answer=await request(savePath(s.fresh,snapshot.name),snapshot,s.fresh?'POST':'PUT');update(x=>saveFinished(x,started,generation,snapshot,answer,t('src_saved')));await load();}catch(e){if(started!==generation)return;let key='';update(x=>{key=saveFailed(x,e);});if(key)setTimeout(()=>root.querySelector('[name="source-'+key+'"]')?.focus(),0);}finally{if(started===generation)update(x=>{x.busy=false;});}}
 async function remove(src,opener){if(!await askConfirm(confirmSpec(t,{title:deleteTitle(src,t),danger:true}),opener))return;update(s=>{s.notice='';});try{await request('sources/'+encodeURIComponent(src.name),undefined,'DELETE');await load();}catch(e){fail(e);}}
 // A choice that the server has not got yet (a request on its way, a kbps that waits to be sent): an event that comes meanwhile does not overwrite the choices.
 let sending=0,kbpsTimer;
 async function obs(enabled){update(x=>{x.testNotice='';});sending++;let d;try{d=await request('sources/test-obs',enabled?sim(store.get()):undefined,enabled?'PUT':'DELETE');}catch(e){fail(e);return;}finally{sending--;}receive(d);}
 function receive(d){
  let reset=false,before;update(s=>{before=testSignature(s);reset=applySourceEvent(s,d,t('src_stopped'),!sending&&!kbpsTimer);});
  // The choices changed by what the server says (another tab): the values and the preview are asked again.
  if(!reset&&before!==testSignature(store.get())){++valuesVersion;refreshValues();++previewVersion;clearTimeout(timer);timer=null;preview();}
  if(reset){++valuesVersion;refreshValues();++previewVersion;clearTimeout(timer);timer=null;if(store.get().draft)preview();}
 }
 // Renames the URL name of a source (spec v0.62). The window asks for the new name and shows a refusal of the server as the error of its field; what is
 // shown afterwards is what the server answered (the list is read again).
 async function rename(src,opener){
  update(s=>{s.notice='';});
  // The answer is taken in at once, whatever happens to the window: the notice and the list are read again as soon as the server has said the name.
  const spec={...confirmSpec(t,{title:t('src_rename_title'),lines:[t('src_rename_warning'),t('src_rename_chars')]}),yesLabel:t('src_rename_yes'),noLabel:t('src_rename_no'),label:t('src_rename_label'),value:src.name,
   submit:async value=>{
    const name=(await request('sources/'+encodeURIComponent(src.name)+'/rename',{name:value})).name;
    update(s=>{s.notice=t('src_renamed').replace('{name}',()=>name);});
    await load();
    return name;
   }};
  const name=await askRename(spec,opener);
  // The opener is gone with the old card: the focus goes to the same button of the new card.
  if(name)setTimeout(()=>{const b=root.querySelector('[data-rename="'+CSS.escape(name)+'"]');const d=b?.closest('details');if(d)d.open=true;b?.focus();},0);
 }
 function insertBody(text,cursor){editor?.insert(text,false,cursor);}
 function insertExample(condition){const {text,cursor}=exampleInsertion(condition);insertBody(text,cursor);}
 async function uploadFiles(files){
  const version=generation;
  for(const file of files)try{
   const body=new FormData();body.append('file',file,file.name.normalize('NFC'));
   const d=await request('source-files',body);
   await load();
   if(version===generation)editor?.insertAsset(d.name);
  }catch(e){fail(e);}
 }
 function dragover(e){if(e.dataTransfer?.types.includes('Files'))e.preventDefault();}
 function drop(e){if(!e.dataTransfer?.files.length)return;e.preventDefault();e.stopPropagation();uploadFiles([...e.dataTransfer.files]);}
 async function syncEditor(s){
  const host=root.querySelector('#source-body');
  if(!host)return;
  if(editorHost!==host){
   if(mounting===host)return;
   mounting=host;const version=generation;
   try{
    const instance=await mountEditor(host,{value:s.draft.body,names:s.names,onFiles:uploadFiles,files:()=>store.get().files,label:t('src_body'),t,onChange:value=>change(x=>{if(x.draft)x.draft.body=value;})});
    if(version!==generation||!host.isConnected){instance.destroy();return;}
    editor=instance;editorHost=host;
   }catch(e){fail(e);}finally{if(mounting===host)mounting=null;}
  }
  editor?.setErrors(store.get().diagnostics);
 }

 mobile.addEventListener('change',e=>update(s=>{s.mobile=e.matches;}));
 const field=(s,key,type='text')=>sourceField({html,live,nothing},{s,key,type,t,onInput:(k,v)=>change(x=>{x.draft[k]=v;clearFieldError(x,k);})});
 const segments=(label,values,current,select,name=v=>t('src_'+v),aria=label)=>html`<div class="source-control"><span class="hint">${label}</span><div class="seg" role="group" aria-label=${aria}>${values.map(v=>html`<button type="button" aria-pressed=${String(current===v)} @click=${()=>select(v)}>${name(v)}</button>`)}</div></div>`;
 // 状況を変えたとき、OBS に反映中なら、新しい状況を送る（すべて「現在値」に戻っても止めない）。
 const retest=()=>{if(store.get().test)queueMicrotask(()=>obs(true));};
 const choose=(axis,value)=>{change(x=>{x[axis]=value;x.testNotice='';});retest();};
 // A row is for one camera or, for 「すべて」 (spec v0.79), for every camera (ids).
 const chooseCam=(ids,value)=>{change(x=>{for(const id of ids)chooseCamera(x,id,value);x.testNotice='';});retest();};
 // The kbps is typed: it is sent once the typing stops, not at each key.
 const typeKbps=(ids,raw)=>{change(x=>{for(const id of ids)setCameraKbps(x,id,raw);x.testNotice='';});clearTimeout(kbpsTimer);kbpsTimer=setTimeout(()=>{kbpsTimer=null;retest();},400);};
 const pickCam=id=>change(x=>{selectCamera(x,id);});
 const stopCam=id=>{change(x=>{stopCameraTest(x,id);x.testNotice='';});retest();};
 const cameraTest=m=>{const row=m.row;if(!row)return '';return html`<div class="source-camera-test"><div class="source-control"><span class="hint">${t('src_camera')}</span>${m.single?html`<span class="source-camera-name">${row.label}</span>`:html`<select name="source-test-camera" aria-label=${t('src_camera')} .value=${live(m.selected)} @change=${e=>pickCam(e.target.value)}>${m.options.map(o=>html`<option value=${o.id} ?selected=${o.id===m.selected}>${o.label}</option>`)}</select>`}</div>${segments(t('src_camera_state'),cameraChoices,row.state,value=>chooseCam(row.ids||[row.id],value),value=>t(testChoiceKey('line',value)),row.label+' '+t('src_camera_state'))}<label class="source-kbps"><input name=${'source-test-kbps-'+row.id} type="number" min="0" step="any" inputmode="decimal" aria-label=${row.label+' kbps'} placeholder=${row.placeholder} .value=${live(row.kbps)} ?disabled=${row.kbpsDisabled} @input=${e=>typeKbps(row.ids||[row.id],e.target.value)}><span class="hint">kbps</span></label></div>${html`<div class="source-chips"><span class="hint">${t('src_testing')}</span>${m.chips.length?m.chips.map(c=>html`<span class=${'source-chip'+(c.id===m.selected?' selected':'')}><button type="button" class="source-chip-pick" aria-pressed=${String(c.id===m.selected)} @click=${()=>pickCam(c.id)}>${c.text}</button><button type="button" class="source-chip-stop" aria-label=${t('src_stop_test').replace('{name}',()=>c.name)} @click=${()=>stopCam(c.id)}>×</button></span>`):html`<span class="hint source-chips-none">${t('src_testing_none')}</span>`}</div>`}`;};
 const testBar=s=>{const state=obsSwitchState(s);return html`<div class="source-test" role="group" aria-label=${t('src_test')}><span class="hint source-test-title">${t('src_test')}</span>${cameraTest(cameraTestModel(s,s.settings?.cameras,t))}${Object.entries(testAxes).map(([axis,values])=>segments(t('src_'+axis),values,s[axis],value=>choose(axis,value),value=>t(testChoiceKey(axis,value))))}<div class="settings-field source-obs"><label><input name="source-test-obs" type="checkbox" role="switch" .checked=${s.test} ?disabled=${state.disabled} aria-describedby=${state.reason?'source-obs-reason':nothing} @change=${e=>obs(e.target.checked)}>${t('src_obs')}</label></div>${state.reason?html`<p id="source-obs-reason" class="hint source-test-reason">${t(state.reason)}</p>`:''}</div>`;};
 // The one URL for OBS with its copy button (spec v0.65), and the note when the admin page is not open to the LAN.
 const urlField=(src,s)=>{
  const {url,hint}=sourceURL(s.settings,src.name);
  return html`<label class="source-field">${t('src_url')}<span class="source-url"><input name=${'source-url-'+src.name} readonly .value=${url} aria-label=${t('src_url')}><button class="btn" @click=${async()=>{if(!await copyValue(url))fail(Error(t('sender_manual')));}}>${t('sender_copy')}</button></span></label>${hint?html`<p class="hint">${t('src_lan_hint')}</p>`:''}`;
 };
 const cardMore=(src,s)=>html`<details class="source-section source-more"><summary>${t('src_more')}</summary>${urlField(src,s)}<p class="hint">${t('src_size')}: ${src.obs_width} × ${src.obs_height}</p><div class="source-actions"><button class="btn" data-rename=${src.name} aria-label=${t('src_rename_of').replace('{name}',()=>src.title||src.name)} @click=${e=>rename(src,e.currentTarget)}>${t('src_rename')}</button><button class="btn stop" aria-label=${t('src_delete_of').replace('{name}',()=>src.title||src.name)} @click=${e=>remove(src,e.currentTarget)}>${t('src_delete')}</button></div></details>`;
 const valuesList=s=>{
  const groups=sourceValueGroups(s.valueGroups,t),examples=conditionExamples(s.settings?.cameras,t);
  return html`<details class="source-section source-values" .open=${s.valuesOpen} @toggle=${toggleValues}>
   <summary>${t('src_values')}${testActive(s)?html` <span class="source-values-test">${t('src_values_test')}</span>`:''}</summary>
   <p role="alert">${s.valuesError}</p>
   <div class="source-values-scroll">${examples?html`<section class="source-value-group"><h3>${examples.title}</h3>${examples.rows.map(v=>html`<button type="button" class="source-value-row source-example-row" aria-label=${v.name+': '+v.condition} @click=${()=>insertExample(v.condition)}><span>${v.name}</span><span class="source-value-name">${v.condition}</span><span></span></button>`)}</section>`:''}${repeat(groups,g=>g.key,g=>html`<section class="source-value-group"><h3>${g.title}</h3>${repeat(g.values,v=>v.name,v=>html`<button type="button" class="source-value-row" aria-label=${v.label} @click=${()=>insertBody(valueText(v.name))}><span class="source-value-name">${v.name}</span><span>${v.meaning}</span><span class="source-value-text">${v.text}</span></button>`)}</section>`)}${!groups.length&&!examples?html`<p class="hint">${t('src_values_empty')}</p>`:''}</div>
  </details>`;
 };
 function view(s){const {axis,showAxis}=visibleLayout(s.layout,s.mobile);return html`<div class="source-page-head"><h2>${t('sources')}</h2>${s.draft?'':html`<button class="btn primary" @click=${()=>open()}>${t('src_new')}</button>`}</div>${s.draft?html`
 <div class="source-header">${titleField({html,live,nothing},{s,t,unsaved:dirty(s.draft,s.base),onInput:(k,v)=>change(x=>{x.draft[k]=v;clearFieldError(x,k);}),actions:html`<div class="source-actions"><button class="btn primary" ?disabled=${s.busy} @click=${save}>${t('src_save')}</button><button class="btn" ?disabled=${s.busy} @click=${close}>${t('src_close')}</button></div>`})}</div>
 <p class="source-editor-notice" role="status">${s.editorNotice}</p>${s.warnings.map(w=>html`<p class="source-warning" role="status">${w.message}</p>`)}
 ${showAxis?html`<div class="source-toolbar">${segments(t('src_split_axis'),['horizontal','vertical'],axis,axis=>setLayout({axis}))}</div>`:''}
 <div class=${'source-workspace '+axis}><div class="source-side">${testBar(s)}<div class="source-preview" data-preview="editor" style=${'aspect-ratio:'+previewRatio(s.draft)} aria-label=${t('src_preview_frame')}></div></div><div class="source-edit" @dragover=${dragover} @drop=${drop}>${valuesList(s)}<span class="source-editor-label" id="source-body-label">${t('src_body')}</span><p class="warn source-edit-error" role="alert">${s.editorError||s.previewError}</p><div id="source-body" class="source-body" role="group" aria-labelledby="source-body-label"></div><p class="hint source-drop-note">${t('src_drop_note')}</p></div></div>
 <details class="source-section"><summary>${t('src_obs_import')}</summary><div class="source-fields">${field(s,'obs_width','number')}${field(s,'obs_height','number')}</div>${s.fresh?html`<p class="hint">${t('src_save_url')}</p>${sourceURL(s.settings,'').hint?html`<p class="hint">${t('src_lan_hint')}</p>`:''}`:urlField(s.draft,s)}</details>`:html`
 <div class="source-toolbar">${testBar(s)}</div><div class="source-cards">${repeat(s.list,src=>src.name,src=>html`<article><h3>${src.title||src.name}</h3>${brokenError(s.broken,src.name)?html`<div class="source-repair"><span class="source-repair-badge">${t('src_needs_repair')}</span><p>${brokenError(s.broken,src.name).error}</p></div>`:''}<div class="source-preview" data-preview=${src.name} style=${'aspect-ratio:'+previewRatio(src)}></div><div class="source-actions"><button class="btn" aria-label=${t('src_edit_of').replace('{name}',()=>src.title||src.name)} @click=${()=>open(src)}>${t('src_edit')}</button></div>${cardMore(src,s)}</article>`)}</div>`}<p class="hint">${t('src_font_hint')}</p><p role="status">${testNoticeFor(s)}</p>${s.draft?'':html`<p role="status">${s.notice}</p>`}`;}
 function setLayout(v){if(v.axis==='horizontal'&&store.get().mobile)return;const next={...store.get().layout,...v};remember(storage,next);update(s=>{s.layout=next;});}
 store.subscribe(s=>{try{render(view(s),root);syncEditor(s);cleanupFrames();for(const host of root.querySelectorAll('[data-preview]')){const key=host.dataset.preview;if(s.draft){previewFrame(host,s.preview?.text||'',s.draft.name,s.draft.obs_width,s.draft.obs_height);}else {const src=s.list.find(x=>x.name===key);previewFrame(host,brokenError(s.broken,key)?'':s.texts[key],key,src.obs_width,src.obs_height);};}}catch(e){console.error(e);render(html`<p role="alert">${t('failed')}</p>`,root);cleanupFrames();}});
 // The page change is vetoed at once when the draft has changes; after 「はい」 the editor closes and the change is made again.
 window.addEventListener('keeper-before-page',e=>{if(e.detail==='sources')return;if(!draftChanged()){leaveEditor();return;}e.preventDefault();close().then(left=>{if(left)window.dispatchEvent(new CustomEvent('keeper-navigate',{detail:e.detail}));});});
 // The gate of the scene collection closed this page: the draft goes without asking.
 window.addEventListener('keeper-collection-closed',e=>{if(e.detail.from==='sources')leaveEditor();});
 window.addEventListener('beforeunload',e=>{const s=store.get();if(s.draft&&dirty(s.draft,s.base)){e.preventDefault();e.returnValue='';}});
 window.addEventListener('keeper-status',e=>{update(s=>streamingChanged(s,e.detail.obs.streaming));if(Array.isArray(e.detail.cameras))syncCameras(e.detail.cameras);});window.addEventListener('keeper-reconnected',()=>update(s=>{if(s.failNetwork){s.notice='';s.editorError='';s.failNetwork=false;}}));
 window.addEventListener('keeper-page',e=>{const active=e.detail==='sources';++valuesVersion;update(s=>{s.active=active;if(!active){s.notice='';s.editorNotice='';s.testNotice='';}});events?.();events=null;if(active){load();events=openStream(()=>{const source=new EventSource('/api/events?topics=sources&lang='+lang);source.addEventListener('sources',e=>{try{receive(JSON.parse(e.data));}catch(err){console.error(err);}});return source;},{probe:()=>request('status')});}});
 setInterval(()=>{refreshValues();},1000);
 setInterval(async()=>{const s=store.get();if(!s.active||polling||timer)return;polling=true;try{if(testActive(s)||s.draft)await preview();}finally{polling=false;}},1000);
 setInterval(()=>{if(store.get().test)request('sources/test-obs/alive',{}).then(receive).catch(fail);},15000);
}
