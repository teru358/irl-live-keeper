import {html,svg} from '../vendor/lit-html-3.3.3/lit-html.js';
// The icons of the bottom tabs and of the menu (S2-99). They are drawn the way the eye of eye.js is: a 24x24 box, a line of 2 in currentColor, no fill.
// The text of the button stays and names it, so the icon is not read (aria-hidden). No set of icons from outside is used.
const shapes={
 links:svg`<path d="M5 20v-4M12 20v-9M19 20V5"/>`,
 scenes:svg`<rect x="3" y="5" width="18" height="14" rx="2"/><path d="m10 9 5 3-5 3Z"/>`,
 operations:svg`<path d="M4 7h9M19 7h1M4 17h1M11 17h9"/><circle cx="16" cy="7" r="2.5"/><circle cx="8" cy="17" r="2.5"/>`,
 status:svg`<path d="M2 12h5l3-8 4 16 3-8h5"/>`,
 cameras:svg`<rect x="2" y="6" width="14" height="12" rx="2"/><path d="m16 10 6-3v10l-6-3"/>`,
 sources:svg`<path d="m8 8-5 4 5 4M16 8l5 4-5 4M14 5l-4 14"/>`,
 settings:svg`<circle cx="12" cy="12" r="3"/><path d="M12 2v3M12 19v3M2 12h3M19 12h3M5 5l2 2M17 17l2 2M5 19l2-2M17 7l2-2"/>`,
};
export const iconNames=Object.keys(shapes);
// The svg of an icon. name is a key of shapes; cls is the class that the CSS sizes ('ti' in a tab, 'ni' in a menu item).
export const icon=(name,cls)=>html`<svg class=${cls} viewBox="0 0 24 24" width="24" height="24" aria-hidden="true" focusable="false" fill="none" stroke="currentColor" stroke-width="2">${shapes[name]}</svg>`;
