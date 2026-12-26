'use strict';
/* The knowledge base on one page: find by typing, ask with Enter, read, add a note and tidy. The page only draws; finding,
   reading, asking and every change are the helper's, and a change on the server is asked about first. */
import { retry } from './states.js';
let f, d = null, q = '', told = null, asking = '', open = null, adding = false, unsure = false, wrong = '', turn = 0, later = 0, draft = '', reading = false, topic = '';
export function start(tools) { f = tools; }
const redraw = () => f.S.view === 'area' && f.S.area === 'knowledge' && fill(true);
async function read(url, options) {
  const r = await fetch(url, options).catch(() => null);
  if (r?.ok) return { got: await r.json() };
  return { why: (r && (await r.text()).trim()) || f.gone };
}
export function fresh(at = '') {   // 'folder/name' opens that note, 'folder/' lists that topic
  q = asking = wrong = draft = ''; told = open = d = null; adding = unsure = false; topic = at.endsWith('/') ? at.slice(0, -1) : ''; look(); if (at && !topic) show(at);
}
export function forget() { turn++; reading = false; q = asking = draft = ''; d = told = open = null; adding = false; }
async function look() {
  const me = ++turn; reading = true; const a = await read('kb?q=' + encodeURIComponent(q) + (topic && '&in=' + encodeURIComponent(topic))); if (me !== turn) return; reading = false;
  if (a.why) wrong = a.why; else d = q && d ? { ...d, pages: a.got.pages } : a.got;
  q && d ? lists() : redraw();
}
export async function show(id) {
  const a = await read('kb/page?id=' + encodeURIComponent(id)); if (a.why) return f.say(a.why); open = a.got; redraw();
}
async function ask(words) {
  asking = words; told = null; redraw();
  const a = await read('kb/ask', { method: 'POST', headers: { 'X-Field': '1', 'Content-Type': 'application/json' }, body: JSON.stringify({ name: words }) });
  if (asking !== words) return;
  told = a.why ? { why: a.why, pages: [] } : a.got; redraw();
}
export function back() {   // true when there was something on this page to step back from
  if (open) open = null; else if (adding) adding = false; else if (unsure) unsure = false; else if (topic) { topic = q = ''; d = null; look(); } else return false;
  redraw(); return true;
}
async function change(what) { const r = await f.post('do', { what, name: open.page.id }); if (!r.ok) f.say((await r.text()).trim() || 'That didn’t happen'); }
async function save(here) {
  if (!draft.trim()) return; const text = draft, r = await f.post('note', { text, here });
  if (!r.ok) return f.say((await r.text()).trim() || 'Not saved');
  draft = ''; adding = false; f.say(here ? 'Saved on this PC' : 'Saved to your notes'); redraw();
}
const sub = p => [p.id.split('/')[0], f.dated(p)].filter(Boolean).join('. ');
const pageRow = p => f.row(p.title, sub(p), () => show(p.id));
function sides() {
  const { el, row } = f, head = t => el('h3', '', t), left = [], right = [], u = d.upkeep;
  if (unsure) return [[head('Not checked yet'), ...d.unchecked.map(pageRow)], [row('Open one and say if it is right', 'Or retire it if it no longer is')]];
  left.push(head(topic ? topic[0].toUpperCase() + topic.slice(1) : q ? 'Found' : 'Changed lately'), ...d.pages.map(pageRow));
  if (!d.pages.length) left.push(row(!d.notes ? 'Your notes can’t be reached' : q ? 'No note has these words' : 'There are no notes here yet', !d.notes ? 'Google Drive may not be running' : ''));
  right.push(head('To tidy'));
  for (const x of u.findings) right.push(row(x.title[0].toUpperCase() + x.title.slice(1), x.lines.join('; ')));
  if (d.unchecked.length) right.push(row(d.unchecked.length + (d.unchecked.length === 1 ? ' page is not checked' : ' pages are not checked'), 'Look through them', () => { unsure = true; redraw(); }));
  if (u.inbox) right.push(row(u.inbox + (u.inbox === 1 ? ' line waits to be filed' : ' lines wait to be filed'), 'In the inbox of the knowledge base'));
  if (u.imported) right.push(row(u.imported + (u.imported === 1 ? ' old page was never checked' : ' old pages were never checked'), 'Left out of finding and answers here'));
  if (right.length === 1) right.push(row('Nothing is waiting', ''));
  return [left, right];
}
function lists() {   // while typing only the lists are drawn anew, so the box keeps what is in it
  const o = f.$('open'), a = o.querySelector('.left'), b = o.querySelector('.right'); if (!a || !d) return redraw();
  const [l, r] = sides(); a.replaceChildren(...l); b.replaceChildren(...r);
}
export function fill(force = false) {
  const { $, S, el, button } = f, o = $('open');
  if (!force && !S.hide && o.querySelector('.kbpage')) return;   // a repaint must not take away what is being typed
  const title = (t, under) => [el('div', 'title kbpage', t), button('quiet back', 'Back', f.leave), el('div', 'under', under)];
  if (S.hide) return o.replaceChildren(el('div', 'title', 'Details are hidden'), button('quiet back', 'Back', f.leave));   // not marked, so showing them draws the page again
  if (open) {
    const p = open.page, tools = [open.check && button('btn main', 'It is right', () => change('note-checked')), open.retire && button('btn', 'Retire it', () => change('note-retire'))].filter(Boolean);
    return o.replaceChildren(...title(p.title, sub(p)), el('div', 'brief', null, tools.length && el('div', 'buttons', null, ...tools), ...f.written(open.text.replace(/\[\[([^\]]+)\]\]/g, '$1'))));
  }
  if (adding) {
    const t = el('textarea', 'kbnote'); t.placeholder = 'What should be kept?'; t.setAttribute('aria-label', t.placeholder); t.value = draft;
    t.addEventListener('input', () => { draft = t.value; }); t.addEventListener('keydown', e => { if (e.key === 'Escape') return; e.stopPropagation(); if (e.key === 'Enter' && e.ctrlKey) save(false); });
    o.replaceChildren(...title('Add a note', 'It is sorted and filed like any note'), t, el('div', 'buttons kbsave', null, button('btn main', 'Save', () => save(false)), button('btn', 'Save on this PC only', () => save(true))));
    return t.focus();
  }
  if (!d && !reading && !wrong) look();   // details were hidden and are shown again
  if (!d) { o.replaceChildren(...title('Your notes', wrong || 'Reading…')); return retry(o, wrong, () => { wrong = ''; return look(); }); }
  const [left, right] = sides();
  const i = el('input', 'askarea'); i.placeholder = 'Type to find, press Enter to ask'; i.setAttribute('aria-label', i.placeholder); i.value = q || asking;
  i.addEventListener('input', () => { q = i.value.trim(); asking = ''; told = null; o.querySelector('.told')?.classList.remove('on'); o.querySelectorAll('.cardlist').forEach(x => x.classList.remove('short')); clearTimeout(later); later = setTimeout(look, 150); });
  i.addEventListener('keydown', e => { if (e.key === 'Escape' && !i.value) return; e.stopPropagation(); if (e.key === 'Enter' && i.value.trim() && d.ask) ask(i.value.trim()); if (e.key === 'Escape') { q = asking = ''; told = null; i.value = ''; look(); redraw(); } });
  const out = el('div', 'told' + (asking ? ' on' : '')); out.setAttribute('role', 'status');
  if (asking && !told) out.append(el('p', '', 'Reading your notes…')); else if (told?.found) out.append(el('p', '', told.answer), button('whole', [told.page.title, f.dated(told.page)].filter(Boolean).join('. '), () => show(told.page.id))); else if (told) out.append(el('p', '', told.why), ...(told.pages || []).map(p => button('whole', p.title, () => show(p.id))));
  const short = asking ? ' short' : '';
  o.replaceChildren(...[...title('Your notes', d.total + (d.total === 1 ? ' note' : ' notes')), el('div', 'left cardlist' + short, null, ...left), el('div', 'right cardlist' + short, null, ...right), d.capture && el('div', 'buttons kbadd', null, button('btn', 'Add a note', () => { adding = true; redraw(); })), out, i].filter(Boolean));
  i.focus();
}
