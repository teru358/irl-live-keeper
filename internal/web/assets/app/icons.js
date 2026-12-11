import {html,svg} from '../vendor/lit-html-3.3.3/lit-html.js';
// The icons of the bottom tabs and of the menu (S2-99). They are drawn the way the eye of eye.js is: a 24x24 box, a line of 2 in currentColor, no fill.
// The text of the button stays and names it, so the icon is not read (aria-hidden). No set of icons from outside is used.
const shapes={
 links:svg`<path d="M5 20v-4M12 20v-9M19 20V5"/>`,
 scenes:svg`<rect x="3" y="5" width="18" height="14" rx="2"/><path d="m10 9 5 3-5 3Z"/>`,
 operations:svg`<path d="M4 7h9M19 7h1M4 17h1M11 17h9"/><circle cx="16" cy="7" r="2.5"/><circle cx="8" cy="17" r="2.5"/>`,
 status:svg`<path d="M2 12h5l3-8 4 16 3-8h5"/>`,
 cameras:svg`<rect x="2" y="6" width="14" height="12" rx="2"/><path d="m16 10 6-3v10l-6-3"/>`,
// switching: a scene that hands over to another one (two screens and an arrow between them).
 switching:svg`<rect x="2" y="4" width="8" height="7" rx="1.5"/><rect x="14" y="13" width="8" height="7" rx="1.5"/><path d="M6 11v3a2 2 0 0 0 2 2h3M9 13l2 3-2 3"/>`,
 sources:svg`<path d="m8 8-5 4 5 4M16 8l5 4-5 4M14 5l-4 14"/>`,
 bell:svg`<path stroke-linejoin="round" d="M6 16v-5a6 6 0 0 1 12 0v5l2 2H4Z"/><path d="M10 21h4"/>`,
 phone:svg`<rect x="7" y="2" width="10" height="20" rx="2"/><path d="M11 18h2"/>`,
 settings:svg`<path stroke-linejoin="round" d="M10.1 4.9L10.3 2.2L13.7 2.2L13.9 4.9L15.7 5.6L17.7 3.8L20.2 6.3L18.4 8.3L19.1 10.1L21.8 10.3L21.8 13.7L19.1 13.9L18.4 15.7L20.2 17.7L17.7 20.2L15.7 18.4L13.9 19.1L13.7 21.8L10.3 21.8L10.1 19.1L8.3 18.4L6.3 20.2L3.8 17.7L5.6 15.7L4.9 13.9L2.2 13.7L2.2 10.3L4.9 10.1L5.6 8.3L3.8 6.3L6.3 3.8L8.3 5.6Z"/><circle cx="12" cy="12" r="3"/>`,
};
export const iconNames=Object.keys(shapes);
// The svg of an icon. name is a key of shapes; cls is the class that the CSS sizes ('ti' in a tab, 'ni' in a menu item).
export const icon=(name,cls)=>html`<svg class=${cls} viewBox="0 0 24 24" width="24" height="24" aria-hidden="true" focusable="false" fill="none" stroke="currentColor" stroke-width="2">${shapes[name]}</svg>`;
