// S2-105: the standby colour is the calm purple the user chose (spec v0.43, 2026-11-29), and every pair it is used in reads at 4.5:1 or more.
import test from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';

const css=readFileSync(new URL('../assets/style.css',import.meta.url),'utf8');
const lum=h=>{const c=[1,3,5].map(i=>parseInt(h.slice(i,i+2),16)/255).map(x=>x<=0.03928?x/12.92:((x+0.055)/1.055)**2.4);return 0.2126*c[0]+0.7152*c[1]+0.0722*c[2];};
const ratio=(a,b)=>{const x=lum(a),y=lum(b);return (Math.max(x,y)+0.05)/(Math.min(x,y)+0.05);};
const value=(block,name)=>block.match(new RegExp(name+': (#[0-9A-Fa-f]{6})'))?.[1];

test('the standby colour is calm-purple: #6A57A8 in light, #B3A5E0 in dark (the automatic dark and the chosen dark alike)',()=>{
 const all=[...css.matchAll(/--k-standby: (#[0-9A-Fa-f]{6})/g)].map(m=>m[1].toUpperCase());
 assert.deepEqual(all,['#6A57A8','#B3A5E0','#B3A5E0']);
});

test('the button letters, the 待機用 letters and the band line read at 4.5:1 or more on the page and the card, light and dark',()=>{
 const blocks=[...css.matchAll(/--bg: (#[0-9A-F]{6}); --surface: (#[0-9A-F]{6});/g)].map(m=>({bg:m[1],surface:m[2]}));
 const inks=[...css.matchAll(/--standby-ink: (#[0-9A-Fa-f]{6})/g)].map(m=>m[1]);
 const colours=[...css.matchAll(/--k-standby: (#[0-9A-Fa-f]{6})/g)].map(m=>m[1]);
 // light: the first block of each; dark: the second
 for(const [i,k] of [[0,0],[1,1]]){
  const {bg,surface}=blocks[i],ink=inks[i],colour=colours[k];
  assert.ok(ratio(ink,colour)>=4.5,'button '+ink+' on '+colour);
  assert.ok(ratio(colour,surface)>=4.5,'待機用 '+colour+' on '+surface);
  assert.ok(ratio(colour,bg)>=4.5,'line '+colour+' on '+bg);
 }
});
