// S2-104: a login page opened with a session already in the cookie (a move that began in another app can leave the person here) goes straight in.
// Only a 200 of /api/status moves; a 401 (or anything else, or no answer) leaves the login as it is.
export async function enterIfLoggedIn({fetcher=fetch,redirect=url=>location.replace(url)}={}){
 try{const r=await fetcher('/api/status',{headers:{'X-IRL-Live-Keeper':'1'},cache:'no-store'});if(r.status===200){redirect('/');return true;}}catch(_){}
 return false;
}
