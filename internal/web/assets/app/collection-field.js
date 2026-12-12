import {optionKeys} from './scene-field.js';
// The collection field of the settings page and the lines of its confirmation window (scene-identity spec v1.04, sections 4.6 and 7). No DOM.

// While OBS is connected and its list is read, the name is chosen from the list; otherwise it is typed.
export const collectionFieldMode=(connected,list)=>connected&&list.length>0?'select':'input';

// The options: 未指定 first (an empty name stops the automatic switching), then the collections of OBS in its order. A name that OBS does not have is kept
// (the draft is not touched) and marked missing.
export function collectionOptions(value,list,t){
 const missing=!!value&&!list.includes(value),names=missing?[...list,value]:list;
 return {options:[{value:'',label:t('settings_collection_unset'),selected:!value},...names.map(name=>({value:name,label:name,selected:name===value}))],missing};
}

// The options (collectionOptions) with a key each, for a `repeat` (see optionKeys in scene-field.js): 未指定, the collections of OBS, and the missing name (the last one) are three kinds.
export function keyedCollectionOptions({options,missing}){
 return optionKeys(options.map((o,i)=>({...o,kind:o.value===''?'unset':missing&&i===options.length-1?'missing':'collection',name:o.value})));
}

// The lines of the window when a save changes the target (obs.scene_collection): what the change means (4.6), then the result that the server worked out
// (「止まります」 / 「動き始めます」: a code in preview.warnings, which is the message of the server as it is; other warnings are not drawn here).
export function collectionLines(preview,payload,t){
 if(!(preview?.fields||[]).some(f=>f.path==='obs.scene_collection'))return [];
 const name=payload?.values?.obs?.scene_collection||'',lines=[];
 if(name)lines.push(t('collection_change_to').replace('{name}',()=>name),t('collection_change_note'));
 for(const warning of preview.warnings||[]){
  const code=warning.Code||warning.code;
  if(code==='settings.collection_stops')lines.push(t('settings_collection_stops'));
  else if(code==='settings.collection_starts')lines.push(t('settings_collection_starts'));
 }
 return lines;
}
