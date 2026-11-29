// The first password (spec v0.52, S2-109). DOM-free, so Node can run it.
// The form has novalidate: the browser's own bubble (「8文字以上で入力してください」), which the page cannot keep still, is not used. The check is here, on the press of
// 「パスワードを決める」, and its answer is written once into the one place for it (#login-error). The answer stays while the person types or clears the fields (it is not
// cleared and written again on every key, so it does not flicker, and the screen reader does not read it again), until the next press of the button, or until what
// is typed meets every condition: then it is cleared once.
// The length is counted in characters (code points), as the body counts them (utf8.RuneCountInString).
export const MIN_PASSWORD=8;
// The key of the text that says what is wrong, or '' when nothing is.
export const setupProblem=({password,confirmation})=>[...password].length<MIN_PASSWORD?'setup_short':password!==confirmation?'setup_mismatch':'';
// The person typed in a field of the form (state s is changed): the answer on the screen is cleared only when the form has nothing wrong any more.
export function typed(s,key,value,setup){
 s[key]=value;
 if(setup&&s.error&&!setupProblem(s))s.error='';
}
