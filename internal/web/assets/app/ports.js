// The ports that the cameras are told to send to (stream.publish_rtmp_port / publish_srt_port) follow the ports that MediaMTX receives on
// (mediamtx.rtmp_port / srt_port) while they are 0 in config.yaml (spec v0.50). The field shows the real number: 0 is shown as the receiving port.
// The draft keeps what the user typed (a number; null while the field is empty), and these functions say what it means:
// empty, 0 and the same number as the receiving port are all 「従う」 (0), so showing the number does not make a draft, and a save does not write it.
export const PUBLISH_PORTS={publish_rtmp_port:'rtmp_port',publish_srt_port:'srt_port'};
// The number that a publish port field shows: the receiving port while it follows, nothing while the user has emptied it.
export function shownPort(value,receiving){
 if(value===null||value===undefined)return '';
 return value===0?String(receiving??''):String(value);
}
// A copy of the stream block with each publish port reduced to its meaning (0 follows). mediamtx holds the receiving ports.
export function canonStream(stream,mediamtx){
 if(!stream||typeof stream!=='object')return stream;
 const out={...stream};
 for(const [key,receiving] of Object.entries(PUBLISH_PORTS)){
  if(!(key in out))continue;
  const v=out[key];
  out[key]=v===null||v===undefined||v===0||v===mediamtx?.[receiving]?0:v;
 }
 return out;
}
// The values of a page with the publish ports reduced to their meaning (nothing else changes). Used for 「未保存」, the diff and what is sent.
export function canonValues(values,mediamtx){
 if(!values||typeof values!=='object'||!values.stream)return values;
 return {...values,stream:canonStream(values.stream,mediamtx)};
}
