// The window that renames a source: askRename(spec, opener) resolves to the new name, or null when nothing was changed (see rename-dialog.js).
import {html,render,nothing} from '../vendor/lit-html-3.3.3/lit-html.js';
import {live} from '../vendor/lit-html-3.3.3/directives/live.js';
import {createRename} from './rename-dialog.js';
let ask;
export const askRename=(spec,opener)=>(ask||=createRename({document,html,render,live,nothing}))(spec,opener);
