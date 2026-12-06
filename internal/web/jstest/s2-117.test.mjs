// S2-117: the test of the line for the chosen camera, and the chips of the cameras under test (spec v0.66).
import {test} from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import * as state from '../assets/app/sources-state.js';

const read=name=>readFileSync(new URL('../assets/'+name,import.meta.url),'utf8');
const sources=read('app/sources.js'),css=read('style.css');
const loc=l=>JSON.parse(readFileSync(new URL('../../i18n/locales/'+l+'.json',import.meta.url),'utf8')).ui;
const t=key=>({settings_camera:'カメラ',src_camera_all:'すべて'})[key];
const cameras=[{id:'cam1',name:'正面'},{id:'cam2',name:''},{id:'cam3',name:'横'},{id:'cam4',name:''}];
const fresh=()=>({...state.testInitial(),testCamera:''});

test('the select lists すべて (v0.79) then every camera in order, and the first camera is chosen by default',()=>{
 const m=state.cameraTestModel(fresh(),cameras,t);
 assert.deepEqual(m.options,[{id:'*',label:'すべて'},{id:'cam1',label:'正面（cam1）'},{id:'cam2',label:'カメラ2（cam2）'},{id:'cam3',label:'横（cam3）'},{id:'cam4',label:'カメラ4（cam4）'}]);
 assert.equal(m.selected,'cam1');assert.equal(m.single,false);
 assert.equal(m.row.label,'正面（cam1）');assert.equal(m.row.state,'actual');assert.equal(m.row.kbpsDisabled,true);
 assert.deepEqual(m.chips,[]);
});

test('selecting a camera shows its state; a camera that left the settings falls back to the first',()=>{
 const s=fresh();
 state.chooseCamera(s,'cam3','LOW');
 state.selectCamera(s,'cam3');
 const m=state.cameraTestModel(s,cameras,t);
 assert.equal(m.selected,'cam3');assert.equal(m.row.state,'LOW');assert.equal(m.row.placeholder,'600');
 state.selectCamera(s,'cam4');
 state.pruneCameras(s,cameras.slice(0,3));
 assert.equal(s.testCamera,'');
 assert.equal(state.cameraTestModel(s,cameras.slice(0,3),t).selected,'cam1');
 state.selectCamera(s,'cam9');
 assert.equal(state.selectedCamera(s,cameras),'cam1');
 assert.equal(state.selectedCamera(s,[]),'');
 assert.equal(state.cameraTestModel(s,[],t).row,null);
});

test('the chips: cameras not at the current value, in id order, with the kbps typed or the value of the state',()=>{
 const s=fresh();
 state.chooseCamera(s,'cam4','DOWN');
 state.chooseCamera(s,'cam3','LOW');
 state.chooseCamera(s,'cam1','OK');state.setCameraKbps(s,'cam1','3000');
 state.chooseCamera(s,'cam2','OK');state.chooseCamera(s,'cam2','actual');
 const chips=state.cameraTestModel(s,cameras,t).chips;
 assert.deepEqual(chips.map(c=>c.id),['cam1','cam3','cam4']);
 assert.deepEqual(chips.map(c=>c.text),['正面 OK 3000','横 LOW 600','カメラ4 DOWN 0']);
 state.setCameraKbps(s,'cam3','abc');
 assert.equal(state.cameraTestModel(s,cameras,t).chips[1].text,'横 LOW 600');
 assert.equal(state.cameraTestModel(s,[{id:'cam3',name:''}],t).chips[0].text,'カメラ3 LOW 600');
});

test('the x of a chip puts the camera back to the current value and empties its kbps; nothing is sent for it',()=>{
 const s=fresh();
 state.chooseCamera(s,'cam1','LOW');state.setCameraKbps(s,'cam1','250');
 state.chooseCamera(s,'cam2','DOWN');
 state.selectCamera(s,'cam1');
 state.stopCameraTest(s,'cam1');
 assert.deepEqual(s.cameras.cam1,{state:'actual',kbps:''});
 assert.deepEqual(state.simulateOf(s),{cameras:{cam2:{state:'DOWN'}}});
 const m=state.cameraTestModel(s,cameras,t);
 assert.deepEqual(m.chips.map(c=>c.id),['cam2']);
 assert.equal(m.selected,'cam1');assert.equal(m.row.kbps,'');
 state.stopCameraTest(s,'cam2');
 assert.deepEqual(state.cameraTestModel(s,cameras,t).chips,[]);
 assert.equal(state.testActive(s),false);
});

test('with one camera the model says single, and adopting a simulation changes the chips but not the chosen camera',()=>{
 assert.equal(state.cameraTestModel(fresh(),[{id:'cam1',name:''}],t).single,true);
 const s=fresh();state.selectCamera(s,'cam2');
 assert.equal(state.adoptSimulation(s,{cameras:{cam3:{state:'LOW',kbps:90}}}),true);
 assert.equal(s.testCamera,'cam2');
 assert.deepEqual(state.cameraTestModel(s,cameras,t).chips.map(c=>c.text),['横 LOW 90']);
});

test('the bar renders the select (a label for one camera), the chips with a stop button, and the texts are in both tables',()=>{
 const bar=sources.slice(sources.indexOf('const cameraTest='),sources.indexOf('const copy='));
 assert.match(bar,/m\.single\?html`<span class="source-camera-name">/);
 assert.match(bar,/<select name="source-test-camera"/);
 assert.match(bar,/class="source-chip-stop"/);
 assert.match(bar,/m\.chips\.length\?/);
 assert.match(sources,/testCamera:''/);
 const ja=loc('ja'),en=loc('en');
 for(const k of ['src_camera','src_testing','src_stop_test']){assert.ok(ja[k],k);assert.ok(en[k],k);}
 assert.ok(ja.src_stop_test.includes('{name}')&&en.src_stop_test.includes('{name}'));
 assert.match(css,/\.source-chips\s*\{[^}]*flex-wrap:\s*wrap/);
});
