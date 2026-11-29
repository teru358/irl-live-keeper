// S2-104: the login page looks at /api/status first and goes in when the person is already logged in.
import {test} from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {enterIfLoggedIn} from '../assets/app/login-check.js';

test('200 of /api/status: go to /',async()=>{
 const moved=[];
 assert.equal(await enterIfLoggedIn({fetcher:async()=>({status:200}),redirect:u=>moved.push(u)}),true);
 assert.deepEqual(moved,['/']);
});
test('401, other statuses and a network error: stay on the login',async()=>{
 for(const fetcher of [async()=>({status:401}),async()=>({status:403}),async()=>({status:500}),async()=>{throw new TypeError('x');}]){
  const moved=[];
  assert.equal(await enterIfLoggedIn({fetcher,redirect:u=>moved.push(u)}),false);
  assert.deepEqual(moved,[]);
 }
});
test('main.js asks only on the login page (not the setup)',()=>{
 const main=readFileSync(new URL('../assets/app/main.js',import.meta.url),'utf8');
 assert.match(main,/login-check\.js/);
 assert.match(main,/boot\.login&&!boot\.setup\)enterIfLoggedIn/);
});
