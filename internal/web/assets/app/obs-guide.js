// The guide on top of the status page (spec v0.54): shown only while OBS is not connected AND no OBS password is set (status.obs.password_set is the flag; the password itself is never sent).
// A server that does not send the flag (undefined) shows nothing.
export const obsGuideVisible=data=>!!data?.obs&&!data.obs.connected&&data.obs.password_set===false;
