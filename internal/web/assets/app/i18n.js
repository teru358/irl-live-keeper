// The language of the admin page is the `language` of the config (ja / en), and auto follows the browser. Nothing is remembered in the browser (spec v0.43).
export function selectLanguage(config, languages) {
 if(config==='ja'||config==='en')return config;
 return (languages[0]||'').toLowerCase().split('-')[0]==='ja'?'ja':'en';
}
// True when the saved language (the `language` of the settings read after the body came back) gives another language than the one this page was made with (S2-107).
// Then the page is read again (location.reload()), so that the whole screen follows. An unreadable value changes nothing.
export function languageChanged(shownLang, saved, languages) {
 return typeof saved==='string'&&saved!==''&&selectLanguage(saved,languages)!==shownLang;
}
export function createI18n(boot, languages=navigator.languages, storage=globalThis.localStorage) {
 // The choice that an older page remembered is not used any more.
 try{storage?.removeItem('language');}catch(_){}
 const lang=selectLanguage(boot.language,languages);
 return {lang,t:key=>boot.catalogs[lang][key]};
}
