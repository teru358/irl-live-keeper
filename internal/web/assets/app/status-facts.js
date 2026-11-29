// The words of the 「状態」 part of the status page (spec v0.43): OBS, the studio mode (only while it is on), the standby, MediaMTX. No DOM.
// data is the /api/status data.
export function statusFacts(data,t){
 const o=data?.obs||{},v=o.standby||{},owner=v.owner,scene=v.return_scene||'';
 const waiting=owner==='auto'||owner==='manual';
 return {
  connected:!!o.connected,
  obs:t(o.connected?'state_connected':'state_not_connected'),
  studio:o.connected&&o.studio_mode?t('studio_on'):'',
  standby:waiting?t('standby_kind_'+owner)+(scene?t('standby_return_paren').replace('{scene}',()=>scene):''):t('standby_inactive'),
  mediamtx:t(data?.mediamtx==='running'?'state_connected':'state_not_connected'),
 };
}
