import {test} from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {runInNewContext} from 'node:vm';
const source=readFileSync(new URL('../assets/app/sources.js',import.meta.url),'utf8');
// Execute the actual screen handlers with their surrounding UI dependencies supplied.
function handler(name,next,context){
 const start=source.indexOf(' async function '+name+'('),end=source.indexOf(next,start);
 assert.ok(start>=0&&end>start);
 return runInNewContext('('+source.slice(start,end).trim()+')',context);
}
test('upload handler sends NFD filename as NFC in FormData, through request',async()=>{
 let sent;
 const upload=handler('uploadFiles',' function dragover(',{
 generation:1,FormData,request:async(path,body)=>{sent={path,body};return {name:'が.svg'};},
 load:async()=>{},editor:null,fail:e=>{throw e;},t:x=>x,
 });
 const file=new Blob(['<svg/>'],{type:'image/svg+xml'});Object.defineProperty(file,'name',{value:'か\u3099.svg'});
 await upload([file]);assert.equal(sent.path,'source-files');assert.equal(sent.body.get('file').name,'が.svg');assert.equal(await sent.body.get('file').text(),'<svg/>');
});
