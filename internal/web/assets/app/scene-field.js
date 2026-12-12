// The scene fields of the switching page (spec v0.54): while OBS is not connected the field is empty and disabled, with a small note under it (the value is kept as it is).
export const sceneFieldMode=connected=>connected?'select':'disabled';
// 「OBS につなぐと選べます（今の値: …）」; no parentheses when the value is empty. t has the two keys settings_scene_offline and settings_scene_offline_value.
export function sceneOfflineNote(t,value){return value?t('settings_scene_offline_value').replace('{value}',()=>value):t('settings_scene_offline');}

// The options of a select get a key each (a lit-html `repeat`), made of the kind and the name, so that an option whose name changes is a new element (SI-19).
// An element that keeps its place and only gets another name leaves the select without a selection: the `value` of the select is set before its options are updated.
// A name that comes twice gets the number of its turn in the key (the first one keeps the plain key).
export function optionKeys(entries){
 const seen=new Map();
 return entries.map(e=>{
  const base=JSON.stringify([e.kind,e.name]),turn=seen.get(base)??0;
  seen.set(base,turn+1);
  return {...e,key:turn?JSON.stringify([e.kind,e.name,turn]):base};
 });
}
// What the select of a scene shows: 「選んでください」 while there is no value, the value that OBS does not have (missing), then the scenes of OBS in its order.
export function sceneOptions(value,scenes){
 const entries=[];
 if(!value)entries.push({kind:'choose',name:''});
 else if(!scenes.some(x=>x.name===value))entries.push({kind:'missing',name:value});
 for(const x of scenes)entries.push({kind:'scene',name:x.name});
 return optionKeys(entries);
}
