import {test} from 'node:test';
import assert from 'node:assert/strict';
import {layout,remember,dirty,valueText,conditionText,previewRequest,sourceURL} from '../assets/app/sources-state.js';
test('layout survives storage failure and rejects invalid values; a remembered edit-only / preview-only is read as the split of its direction',()=>{assert.deepEqual(layout({getItem(){throw Error();}}),{axis:'horizontal'});assert.deepEqual(layout({getItem:()=>'{"mode":"bad","axis":"vertical"}'}),{axis:'vertical'});remember({setItem(){throw Error();}},{});let saved;remember({setItem(k,v){saved=v;}},{axis:'vertical'});assert.deepEqual(layout({getItem:()=>saved}),{axis:'vertical'});for(const mode of ['editonly','previewonly'])assert.deepEqual(layout({getItem:()=>JSON.stringify({mode,axis:'vertical'})}),{axis:'vertical'},mode);assert.deepEqual(layout({getItem:()=>'{"mode":"previewonly"}'}),{axis:'horizontal'});assert.deepEqual(layout({getItem:()=>null}),{axis:'horizontal'});});
test('insertions and unsaved changes',()=>{assert.equal(valueText('cam1.kbps'),'{cam1.kbps}');assert.equal(conditionText('cam1.online','x'),'{if cam1.online}x{end}');assert.equal(dirty({body:'a'},{body:'a'}),false);assert.equal(dirty({body:'b'},{body:'a'}),true);});
test('preview payload distinguishes draft and names',()=>{assert.deepEqual(previewRequest(null,['a'],{}),{names:['a'],simulate:{}});assert.deepEqual(previewRequest({body:'x'},[],{cameras:{cam1:{state:'LOW'}}}),{source:{body:'x'},simulate:{cameras:{cam1:{state:'LOW'}}}});});

import * as state from '../assets/app/sources-state.js';
test('source URL (v0.65): one URL from stream.obs_read_host; loopback or empty is 127.0.0.1; the LAN hint only for a remote host while admin.lan is off',()=>{
 const u=(host,admin={})=>sourceURL({admin:{port:9000,...admin},stream:{obs_read_host:host}},'a b');
 for(const host of ['','127.0.0.5','localhost','LOCALHOST','::1','[::1]']){const r=u(host);assert.equal(r.url,'http://127.0.0.1:9000/source/a%20b',host);assert.equal(r.hint,false,host);}
 assert.equal(u('192.168.1.7',{lan:true}).url,'http://192.168.1.7:9000/source/a%20b');
 assert.equal(u('relay.local').url,'http://relay.local:9000/source/a%20b');
 assert.equal(u('2001:db8::1').url,'http://[2001:db8::1]:9000/source/a%20b');
 assert.equal(u('[2001:db8::1]').url,'http://[2001:db8::1]:9000/source/a%20b');
 assert.equal(u('192.168.1.7',{lan:false}).hint,true);
 assert.equal(u('192.168.1.7',{lan:true}).hint,false);
 assert.equal(u('',{lan:false}).hint,false);
 assert.equal(sourceURL({stream:{}},'x').url,'http://127.0.0.1:8787/source/x');
 assert.deepEqual(Object.keys(u('')).sort(),['hint','url']);
});
test('insertions append until the cursor was placed, and replace the selection after',()=>{
 assert.deepEqual(state.editorInsertion('abc',{from:0,to:0},false,'X'),{from:3,to:3,insert:'X'});
 assert.deepEqual(state.editorInsertion('abc',{from:1,to:2},true,'X'),{from:1,to:2,insert:'X'});
 assert.deepEqual(state.editorInsertion('abc',{from:1,to:3},true,'日本'),{from:1,to:3,insert:'日本'});
 const apply=(value,r)=>value.slice(0,r.from)+r.insert+value.slice(r.to);
 assert.equal(apply('a<b>c',state.editorInsertion('a<b>c',{from:2,to:2},true,state.valueText('now'))),'a<{now}b>c');
});
test('a new source starts with an empty body and the wire shape is exactly name, title, body and OBS size',()=>{
 const s={defaults:{name:'',title:'',body:'',obs_width:800,obs_height:200},broken:{},texts:{}};
 state.openEditor(s,null);
 assert.equal(s.fresh,true);assert.equal(s.draft.body,'');
 assert.deepEqual(Object.keys(s.draft).sort(),['body','name','obs_height','obs_width','title']);
 assert.equal(dirty(s.draft,s.base),false);
 s.draft.name='demo';s.draft.body='<p>{cam1.kbps}</p>';
 assert.equal(dirty(s.draft,s.base),true);
 // Save posts the draft as is; the preview request carries the same body.
 assert.deepEqual(JSON.parse(JSON.stringify(s.draft)),{name:'demo',title:'',body:'<p>{cam1.kbps}</p>',obs_width:800,obs_height:200});
 assert.deepEqual(previewRequest(s.draft,[],{}).source.body,'<p>{cam1.kbps}</p>');
 assert.equal('template' in s.draft||'css' in s.draft||'style' in s.draft,false);
});
test('preview errors belong to editor and clear on success',()=>{
 const s={draft:{},notice:'kept',editorNotice:'saved',preview:null,previewError:''};
 state.applyPreview(s,{template_error:{error:'bad',line:1,column:2,code:'bad'}});
 assert.equal(s.previewError,'bad');assert.equal(s.notice,'kept');assert.equal(s.preview,null);
 state.applyPreview(s,{text:'ok'});assert.equal(s.previewError,'');assert.equal(s.preview.text,'ok');assert.equal(s.editorNotice,'saved');
});
test('stream start resets every camera and axis without overwriting operation notice; timeout and disabled do not',()=>{
 for(const reason of ['stream_started','timeout','disabled']){
  const reset=reason==='stream_started';
  const s={test:true,cameras:{cam1:{state:'OK',kbps:'300'},cam2:{state:'LOW',kbps:''}},standby:'auto',stream:'offline',texts:{a:'fake'},notice:'kept',testNotice:'',testReason:''};
  const got=state.applySourceEvent(s,{sources:{a:'real'},test_obs:{enabled:false,reason}},'stopped');
  assert.equal(got,reset);
  assert.deepEqual(s.cameras,reset?{}:{cam1:{state:'OK',kbps:'300'},cam2:{state:'LOW',kbps:''}});
  for(const [axis,value] of [['standby','auto'],['stream','offline']])assert.equal(s[axis],reset?'actual':value);
  assert.equal(state.testActive(s),!reset);
  assert.equal(s.texts.a,reset?'real':'fake');assert.equal(s.notice,'kept');
  assert.equal(s.testNotice,reset?'stopped':'');
  state.chooseCamera(s,'cam1','LOW');assert.equal(state.applySourceEvent(s,{sources:{a:'real'},test_obs:{enabled:false,reason}},'stopped'),false);assert.equal(s.cameras.cam1.state,'LOW');
 }
});
test('the test is a state and a kbps for each camera, and a standby and a stream axis; each has a current value',()=>{
 assert.deepEqual(state.testAxes,{standby:['actual','none','auto'],stream:['actual','streaming','offline']});
 assert.deepEqual(state.cameraChoices,['actual','OK','LOW','DOWN']);
 assert.deepEqual(state.testInitial(),{cameras:{},standby:'actual',stream:'actual'});
 assert.equal(state.testChoiceKey('line','actual'),'src_actual');assert.equal(state.testChoiceKey('line','LOW'),'src_line_LOW');assert.equal(state.testChoiceKey('standby','auto'),'src_standby_auto');assert.equal(state.testChoiceKey('stream','offline'),'src_stream_offline');
 const s=state.testInitial();
 assert.deepEqual(state.simulateOf(s),{});assert.equal(state.testActive(s),false);
 // a camera at the current value is not written; an empty kbps is not written; a number is
 state.chooseCamera(s,'cam1','DOWN');
 assert.deepEqual(state.simulateOf(s),{cameras:{cam1:{state:'DOWN'}}});assert.equal(state.testActive(s),true);
 state.setCameraKbps(s,'cam1','250');state.chooseCamera(s,'cam2','OK');state.setCameraKbps(s,'cam2','0');state.chooseCamera(s,'cam3','LOW');state.chooseCamera(s,'cam3','actual');
 assert.deepEqual(state.simulateOf(s),{cameras:{cam1:{state:'DOWN',kbps:250},cam2:{state:'OK',kbps:0}}});
 // a kbps that is not a number of 0 or more is not sent (the state's value is used)
 for(const raw of ['','  ','-1','abc'])assert.deepEqual(state.simulateOf({cameras:{cam1:{state:'OK',kbps:raw}}}),{cameras:{cam1:{state:'OK'}}},JSON.stringify(raw));
 s.standby='none';s.stream='streaming';assert.deepEqual(state.simulateOf(s),{cameras:{cam1:{state:'DOWN',kbps:250},cam2:{state:'OK',kbps:0}},standby:'none',stream:'streaming'});
 assert.equal('line' in state.simulateOf(s),false);assert.equal('mode' in state.simulateOf(s),false);
 // 「値を自分で書く」はない。古い状態の入れ物に free や custom が残っていても、送らず、テスト中にも数えない。
 const idle={cameras:{},standby:'actual',stream:'actual',free:true,custom:'{"cam1.kbps":300}'};
 assert.equal(state.testActive(idle),false);assert.deepEqual(state.simulateOf(idle),{});
 assert.equal('free' in s,false);assert.equal('custom' in s,false);assert.equal('freeValues' in state,false);
 // 未設定は現在値として扱う（古い状態の入れ物でも壊れない）。
 assert.equal(state.testActive({}),false);assert.deepEqual(state.simulateOf({}),{});
});
test('a camera that is a current value has no kbps: choosing it empties the text; testReset sets every camera and axis back',()=>{
 const s=state.testInitial();
 state.chooseCamera(s,'cam1','OK');state.setCameraKbps(s,'cam1','300');state.chooseCamera(s,'cam1','actual');
 assert.equal(s.cameras.cam1.kbps,'');
 state.chooseCamera(s,'cam1','LOW');s.standby='auto';s.stream='streaming';
 const before=state.testSignature(s);
 state.setCameraKbps(s,'cam1','50');assert.notEqual(state.testSignature(s),before);
 state.testReset(s);
 assert.deepEqual(s,{cameras:{},standby:'actual',stream:'actual'});
 assert.equal(state.testSignature(s)===state.testSignature({...s,cameras:{cam1:{state:'OK',kbps:''}}}),false);
});
test('the rows of the camera test: the name and the id, the state, a kbps that is disabled at the current value and hints the value of the state',()=>{
 const t=key=>({settings_camera:'カメラ'})[key];
 const cameras=[{id:'cam1',name:'正面'},{id:'cam2',name:''},{id:'cam3',name:'横'}];
 const s=state.testInitial();
 state.chooseCamera(s,'cam1','LOW');state.chooseCamera(s,'cam3','DOWN');state.setCameraKbps(s,'cam3','12');
 assert.deepEqual(state.cameraRows(s,cameras,t),[
  {id:'cam1',label:'正面（cam1）',state:'LOW',kbps:'',placeholder:'600',kbpsDisabled:false},
  {id:'cam2',label:'カメラ2（cam2）',state:'actual',kbps:'',placeholder:'',kbpsDisabled:true},
  {id:'cam3',label:'横（cam3）',state:'DOWN',kbps:'12',placeholder:'0',kbpsDisabled:false},
 ]);
 assert.deepEqual(state.cameraRows(s,undefined,t),[]);
 assert.deepEqual({OK:4200,LOW:600,DOWN:0},state.stateKbps);
 // a camera taken out of the settings while its row was chosen is dropped, and the test ends if nothing else is chosen
 state.pruneCameras(s,[{id:'cam1'}]);
 assert.deepEqual(Object.keys(s.cameras),['cam1']);
 assert.deepEqual(state.simulateOf(s),{cameras:{cam1:{state:'LOW'}}});
 state.pruneCameras(s,[]);assert.equal(state.testActive(s),false);assert.deepEqual(state.simulateOf(s),{});
});

test('the title of the delete window names the source by its display name, or by its name when it has none',()=>{
 const t=key=>({src_confirmdelete:'「{name}」を削除しますか？'})[key];
 assert.equal(state.deleteTitle({name:'a',title:'回線の表示'},t),'「回線の表示」を削除しますか？');
 assert.equal(state.deleteTitle({name:'b',title:''},t),'「b」を削除しますか？');
 // a name with $& in it is put in as it is
 assert.equal(state.deleteTitle({name:'x',title:'$&'},t),'「$&」を削除しますか？');
});
test('an edited source drops the camera ids of the list row, and warnings follow the preview',()=>{
 const row={name:'a',title:'t',body:'{cam1.kbps}',obs_width:800,obs_height:200,cameras:['cam1']};
 assert.deepEqual(state.sourceDraft(row),{name:'a',title:'t',body:'{cam1.kbps}',obs_width:800,obs_height:200});
 const s={broken:{},defaults:{obs_width:800,obs_height:200}};
 state.openEditor(s,row);
 assert.equal('cameras' in s.draft,false);
 assert.equal(JSON.stringify(s.draft),JSON.stringify(s.base));
 state.applyPreview(s,{text:'x',warnings:[{code:'template.asset_missing',message:'missing: a.png'}]});
 assert.deepEqual(s.warnings.map(w=>w.message),['missing: a.png']);
 state.applyPreview(s,{template_error:{error:'bad',line:1,column:1}});
 assert.deepEqual(s.warnings,[]);
 state.applyPreview(s,{text:'y',warnings:[{message:'w'}]});
 state.clearEditor(s);
 assert.deepEqual(s.warnings,[]);
});
test('closing editor clears errors, preview and feedback without touching list notice',()=>{
 const s={draft:{},base:{},preview:{text:'x'},previewError:'bad',editorError:'error',editorNotice:'saved',notice:'kept'};
 state.clearEditor(s);
 for(const key of ['draft','base','preview'])assert.equal(s[key],null);
 for(const key of ['previewError','editorError','editorNotice'])assert.equal(s[key],'');
 assert.equal(s.notice,'kept');
});
test('incomplete template retains last preview until stream reset',()=>{
 const s={draft:{},preview:{text:'last'},previewError:''};
 state.applyPreview(s,{template_error:{error:'bad'}});
 assert.deepEqual(s.preview,{text:'last'});
 state.applySourceEvent(s,{sources:{},test_obs:{enabled:false,reason:'stream_started'}},'stopped');
 assert.equal(s.preview.text,'');
});
test('mobile split hides axis choice and preserves desktop preference; the editor is always split',()=>{
 const saved={axis:'horizontal'};
 assert.deepEqual(state.visibleLayout(saved,true),{axis:'vertical',showAxis:false});
 assert.deepEqual(saved,{axis:'horizontal'});
 assert.deepEqual(state.visibleLayout(saved,false),{axis:'horizontal',showAxis:true});
 assert.deepEqual(state.visibleLayout({axis:'vertical'},false),{axis:'vertical',showAxis:true});
});
test('saved broken sources expose the same positioned error as draft previews',()=>{
 const error={code:'template.unknown',error:'1 行 2 文字目: 知らない値の名前です',line:1,column:2};
 assert.deepEqual(state.templateDiagnostics(error),[{line:1,column:2,message:error.error}]);
 assert.deepEqual(state.templateDiagnostics(null),[]);
 const s={defaults:{obs_width:800},broken:{bad:error},notice:'kept',texts:{bad:'stale'}};
 const src={name:'bad',body:'{link.kbps}'};
 state.openEditor(s,src);
 assert.equal(s.previewError,error.error);assert.equal(s.preview,null);
 assert.deepEqual(s.diagnostics,state.templateDiagnostics(error));
 assert.deepEqual(s.draft,src);assert.equal(dirty(s.draft,s.base),false);
 s.draft.body='fixed';assert.equal(s.base.body,'{link.kbps}');
 assert.equal(s.notice,'kept');
 state.applyPreview(s,{text:'fixed'});
 assert.equal(s.previewError,'');assert.deepEqual(s.diagnostics,[]);
 state.applyPreview(s,{template_error:error});
 assert.equal(s.previewError,'1 行 2 文字目: 知らない値の名前です');
 assert.deepEqual(s.diagnostics,state.templateDiagnostics(error));
 state.clearEditor(s);assert.deepEqual(s.diagnostics,[]);
 state.openEditor(s,{name:'good',body:'hello'});
 assert.equal(s.previewError,'');assert.deepEqual(s.diagnostics,[]);
});
test('collection loads preserve source JSON, refresh broken markers and clear stale preview text',()=>{
 const source={name:'bad',body:'{link.kbps}'};
 const data={sources:[source],broken:{bad:{code:'template.unknown',error:'unknown',line:1,column:2}},names:['now'],default:{obs_width:800}};
 const s={texts:{bad:'stale'},notice:'kept'};
 state.applyCollection(s,data);
 assert.deepEqual(s.list,[source]);assert.deepEqual(s.broken,data.broken);
 assert.equal(s.texts.bad,'');assert.deepEqual(s.names,['now']);assert.equal(s.defaults.obs_width,800);
 assert.equal('broken' in s.list[0],false);assert.equal(s.notice,'kept');
 state.applyCollection(s,{...data,broken:{}});assert.deepEqual(s.broken,{});
});
test('valid source names that match Object properties do not need repair',()=>{
 for(const name of ['constructor','toString','__proto__']){
  const s={defaults:{},broken:{},texts:{}};
  state.openEditor(s,{name,body:'hello'});
  assert.equal(s.previewError,'');assert.deepEqual(s.diagnostics,[]);
 }
});
