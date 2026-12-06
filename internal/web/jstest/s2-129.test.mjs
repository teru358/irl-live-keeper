// S2-129 (spec v0.79): 「すべて」 in the camera select of the line test: a state or a kbps goes to every camera; the row shows what they share.
import {test} from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import * as state from '../assets/app/sources-state.js';

const sources=readFileSync(new URL('../assets/app/sources.js',import.meta.url),'utf8');
const loc=l=>JSON.parse(readFileSync(new URL('../../i18n/locales/'+l+'.json',import.meta.url),'utf8')).ui;
const t=key=>({settings_camera:'カメラ',src_camera_all:'すべて'})[key];
const cameras=[{id:'cam1',name:'正面'},{id:'cam2',name:''},{id:'cam3',name:'横'}];
const fresh=()=>({...state.testInitial(),testCamera:''});
// what the screen does with a row: every id of the row gets the choice
const choose=(s,row,value)=>{for(const id of row.ids||[row.id])state.chooseCamera(s,id,value);};
const type=(s,row,raw)=>{for(const id of row.ids||[row.id])state.setCameraKbps(s,id,raw);};

test('すべて is first in the select only with 2 cameras or more, and is not chosen by default',()=>{
 const m=state.cameraTestModel(fresh(),cameras,t);
 assert.deepEqual(m.options[0],{id:'*',label:'すべて'});assert.equal(m.selected,'cam1');
 const one=state.cameraTestModel({...fresh(),testCamera:'*'},[cameras[0]],t);
 assert.equal(one.options.length,1);assert.equal(one.selected,'cam1');assert.equal(one.single,true);
 assert.equal(loc('ja').src_camera_all,'すべて');assert.equal(loc('en').src_camera_all,'All');
});

test('a state chosen on すべて goes to every camera; the current value empties every kbps',()=>{
 const s=fresh();state.selectCamera(s,'*');
 let m=state.cameraTestModel(s,cameras,t);
 assert.equal(m.row.id,'*');assert.deepEqual(m.row.ids,['cam1','cam2','cam3']);assert.equal(m.row.state,'actual');assert.equal(m.row.kbpsDisabled,true);
 choose(s,m.row,'LOW');
 m=state.cameraTestModel(s,cameras,t);
 assert.equal(m.row.state,'LOW');assert.equal(m.row.kbpsDisabled,false);assert.equal(m.row.placeholder,'600');
 assert.deepEqual(m.chips.map(c=>c.text),['正面 LOW 600','カメラ2 LOW 600','横 LOW 600']);
 type(s,m.row,'900');
 m=state.cameraTestModel(s,cameras,t);
 assert.equal(m.row.kbps,'900');
 assert.deepEqual(state.simulateOf(s).cameras,{cam1:{state:'LOW',kbps:900},cam2:{state:'LOW',kbps:900},cam3:{state:'LOW',kbps:900}});
 choose(s,m.row,'actual');
 assert.equal(state.testActive(s),false);assert.deepEqual(state.cameraTestModel(s,cameras,t).chips,[]);
});

test('when the cameras differ, no state is pressed and the kbps is empty; the kbps is written only when no camera is at the current value',()=>{
 const s=fresh();state.chooseCamera(s,'cam1','DOWN');state.chooseCamera(s,'cam2','LOW');state.selectCamera(s,'*');
 let m=state.cameraTestModel(s,cameras,t);
 assert.equal(m.row.state,'');assert.equal(m.row.kbps,'');assert.equal(m.row.kbpsDisabled,true);assert.equal(m.row.placeholder,'');
 state.chooseCamera(s,'cam3','OK');state.setCameraKbps(s,'cam1','10');
 m=state.cameraTestModel(s,cameras,t);
 assert.equal(m.row.state,'');assert.equal(m.row.kbpsDisabled,false);assert.equal(m.row.kbps,'');assert.equal(m.row.placeholder,'');
});

test('すべて stays chosen when the settings are read again; a chip picks its own camera; the screen sends every id of the row',()=>{
 const s=fresh();state.selectCamera(s,'*');
 state.pruneCameras(s,cameras);
 assert.equal(s.testCamera,'*');
 state.pruneCameras(s,[cameras[0]]);
 assert.equal(state.cameraTestModel(s,[cameras[0]],t).selected,'cam1');
 assert.match(sources,/const chooseCam=\(ids,value\)=>\{change\(x=>\{for\(const id of ids\)chooseCamera\(x,id,value\);/);
 assert.match(sources,/value=>chooseCam\(row\.ids\|\|\[row\.id\],value\)/);
 assert.match(sources,/@input=\$\{e=>typeKbps\(row\.ids\|\|\[row\.id\],e\.target\.value\)\}/);
 assert.match(sources,/@click=\$\{\(\)=>pickCam\(c\.id\)\}/);
});
