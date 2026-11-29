// S2-96: the version is at the bottom of the admin page (inside the main area, so it is shown on every page after login only),
// and it comes from the body (boot.version), not from a constant of the page.
import {test} from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';

const shell=readFileSync(new URL('../assets/app/shell.js',import.meta.url),'utf8');
const css=readFileSync(new URL('../assets/style.css',import.meta.url),'utf8');

test('the shell shows the version of the body at the end of main',()=>{
 assert.match(shell,/<p id="app-version" class="app-version">IRL Live Keeper \$\{boot\.version\|\|"dev"\}<\/p><\/main>/);
 assert.ok(shell.indexOf('id="app-version"')>shell.indexOf('id="cameras-panel"'),'after the last panel');
 assert.ok(shell.indexOf('id="app-version"')<shell.indexOf('id="admin"')+shell.slice(shell.indexOf('id="admin"')).indexOf('</main>')+1);
});

test('the version is small and muted',()=>{
 assert.match(css,/\.app-version\{[^}]*font-size:var\(--fs-1\)[^}]*color:var\(--muted\)/);
});
