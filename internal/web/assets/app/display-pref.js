// The display of this browser (scene-identity spec v1.07, 6.3): the colour setting (auto, light, dark). It is kept in this browser (localStorage) only,
// has nothing to do with the save of the settings, and acts at once. It lives in the 「管理ページ」 group of the settings page.
// No DOM and no lit-html here: the renderer, the storage and the root element are handed in, so Node can run it with fakes.
export const THEMES=['system','light','dark'];
const KEY='theme';
// The storage of the browser, or null where even asking for it throws (storage that is forbidden). Everything below works with null: the automatic colour.
export function browserStorage(){try{return globalThis.localStorage??null;}catch(_){return null;}}
export const themeOf=raw=>THEMES.includes(raw)?raw:'system';
export function loadTheme(storage){try{return themeOf(storage.getItem(KEY));}catch(_){return 'system';}}
export function saveTheme(storage,theme){try{storage.setItem(KEY,themeOf(theme));}catch(_){}}
// root is document.documentElement: light and dark are written to data-theme, the automatic one takes it away (the CSS follows the system).
export function applyTheme(root,theme){
 if(theme==='light'||theme==='dark')root.dataset.theme=theme;
 else delete root.dataset.theme;
}
const LABELS={system:'theme_auto',light:'theme_light',dark:'theme_dark'};
// The field: a title, the note, and the three buttons. onSet(value) returns the handler of a button. hidden: another group of the settings page is shown.
export function themeView(html,{theme,t,onSet,hidden=false}){
 return html`<section id="display-pref" class="display-pref" ?hidden=${hidden}><h3>${t('display_title')}</h3><small class="settings-help">${t('display_help')}</small><div class="settings-field compact"><span id="theme-label">${t('display_color')}</span><div id="theme-switch" class="seg" role="group" aria-labelledby="theme-label">${THEMES.map(value=>html`<button type="button" data-theme-set=${value} aria-pressed=${String(theme===value)} @click=${onSet(value)}>${t(LABELS[value])}</button>`)}</div></div></section>`;
}
