// When the scene list is read again (S2-103b, S2-102 point 7). The list says which scenes hold a camera that is shown, and a camera that is hidden by the app
// changes it, so it is read again soon after the stream starts or stops and after a camera changes its state (as well as every 10 seconds).
const cameraStates=status=>(status?.cameras||[]).map(c=>c.id+':'+c.state).join(',');
export function sceneReloadNeeded(before,after){
 if(!after?.obs?.connected||!before)return false;
 return !!before.obs?.streaming!==!!after.obs.streaming||cameraStates(before)!==cameraStates(after);
}
// A hidden camera is written to the map a little after the state changes, so the list is read once more after this many milliseconds.
export const sceneReloadDelay=2000;
