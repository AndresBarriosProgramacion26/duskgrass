'use strict';
/* What waits, reminders, and one thing for a set time with the work brought back after it. The helper reads the sentences and
   keeps the list; this page shows them. page.js hands over its own tools in start. */
import { retry } from './states.js';
let f, list = null, error = '', open = '', gone = new Map(), turn = 0, busy = false, seen = { q: '' };
export const start = tools => { f = tools; };

const session = () => f.day().session, over = () => session() && Date.parse(session().until) <= f.nowMs();
const at = (t, today) => { const d = new Date(t); return today || f.daysFrom(t) === 0 ? f.clock(t) : f.dayName(t).replace('Tonight', 'Today') + (d.getHours() || d.getMinutes() ? ', ' + f.clock(t) : ''); };
const send = body => fetch('flow/do', { method: 'POST', headers: { 'X-Field': '1', 'Content-Type': 'application/json' }, body: JSON.stringify(body) }).catch(() => ({ ok: false, text: async () => f.gone }));
async function run(body) {   // gives what was said, or null when it did not work
  const r = await send(body); if (r.ok) return r.json();
  f.say((await r.text()).trim() || 'That didn’t happen'); return null;
}

/* ---------- the box ---------- */
const reminds = /^(?:please\s+)?(?:can you\s+)?(?:remind me|reminder|don['’]?t let me forget)\b/i, lasts = /\s(?:for|until|till)\s+\S/i;
const waits = /^(?:what(?:['’]?s| is)?\s+)?(?:notifications|morning brief|what isn['’]?t working|waiting(?: (?:on|for) me)?|due|on my plate|left to do|needs me)\??$|^what (?:do i (?:have|need) to do|needs me)\b|^(?:my )?(?:reminders?|to[ -]?dos?|to[ -]?do list|tasks|day)$/i;
export function matches(q) {
  q = q.trim(); const out = [], s = session();
  if (reminds.test(q)) {
    look(q); const now = seen.q === q ? seen : null, name = now?.name || q.replace(reminds, '').replace(/^[\s:,]*(?:to|that|about)?\s+/i, '') || '…';
    return Object.assign([{ name: 'Remind me: ' + name, kind: now?.note || 'Reminder', run: () => remind(q) }], { only: true });
  }
  if (lasts.test(q) && !f.S.hide) { look(q); if (seen.q === q && seen.kind === 'session') out.push({ name: q[0].toUpperCase() + q.slice(1), kind: seen.note, run: () => begin(q) }); }
  if (waits.test(q)) out.push({ name: 'Waiting on you', kind: 'Now, today and soon', run: () => f.go('area', 'waiting') });
  if (s && /^(?:i['’]?m back|(?:bring )?(?:my )?(?:work|everything|it all) back|back to work|come back)$/i.test(q)) out.push({ name: 'Bring your work back', kind: 'After ' + s.name, run: bringBack });
  if (s && /^(?:stop|end)(?: the)? (?:timer|session)$/i.test(q)) out.push({ name: 'Stop the time', kind: s.name, run: end });
  const more = s && /^(?:another |give me )?(.+?) (?:more|longer)$/i.exec(q); if (more && /\d|half|hour|minute/i.test(more[1])) out.push({ name: 'Go on for ' + more[1], kind: s.name, run: () => longer(more[1]) });
  return out;
}
function look(q) {
  if (seen.q === q || look.now === q) return; look.now = q;
  fetch('flow/said?q=' + encodeURIComponent(q)).then(r => r.ok ? r.json() : {}).catch(() => ({})).then(d => { if (look.now !== q) return; look.now = ''; seen = { ...d, q }; if (f.$('find').value.trim() === q) f.drawFind(true); });
}
async function remind(q) {
  const r = await send({ what: 'remind', name: q });
  if (r.ok) return f.reply((await r.json()).say);
  f.reply((await r.text()).trim()); f.$('find').value = q; f.$('find').focus();   // the words are not lost
}
async function begin(q) { const d = await run({ what: 'session', name: q }); if (!d) return; f.gust(); f.say(d.say); if (d.area) f.openCard(d.area); }
async function bringBack() { if (busy) return; busy = true; const s = session(), d = await run({ what: 'back' }); busy = false; if (d) { f.say(d.say); f.finished('session ' + f.nowMs(), true); f.go('glance'); ended(s); } }
async function end() { const s = session(); if (await run({ what: 'end' })) { f.say('Stopped'); load(); ended(s); } }
const ended = s => s && f.ended(s.name, Date.parse(s.from));
async function longer(t) { const d = await run({ what: 'more', name: t }); if (d) { f.say(d.say); load(); } }

/* ---------- the list ---------- */
export function forget() { if (list || error) { list = null; error = open = ''; gone.clear(); turn++; } }
let again = null, on = '';   // the same lines on the page of an area: again draws that page
/* What needs doing in an area, each with Later and Done. What was just done stays in its place with Undo until the page is left. */
export function needs(l, areas, redraw) {
  const page = f.S.area + ' ' + areas.join(); if (on !== page) { on = page; gone.clear(); open = ''; }
  again = redraw; const left = [...gone.values()].filter(i => areas.includes(i.where) && !l.some(n => n.id === i.id));
  return [...l.map(n => n.id && n.id !== 'session' ? line({ id: n.id, title: n.title, note: n.detail || n.note, where: n.area }, 'now') : f.row(n.title, n.detail || n.note)), ...left.map(i => line(i, 'now'))];
}
const groups = ['now', 'today', 'soon', 'whenever', 'off'], spot = id => { for (const g of groups) { const n = list?.[g].findIndex(i => i.id === id) ?? -1; if (n >= 0) return { group: g, n }; } return {}; };
/* the lines of one part of the list, and in its old place what was just done there and is no longer on it */
function lines(g) { const l = [...list[g]]; for (const i of [...gone.values()].filter(i => i.group === g && !spot(i.id).group).sort((a, b) => a.n - b.n)) l.splice(i.n, 0, i); return l.map(i => line(i, g)); }
const redraw = () => f.S.area === 'waiting' ? draw() : again?.();
export const running = () => !!f.day().session;
export const during = name => begin(name + ' for 45 minutes');
async function load() {
  if (f.S.area !== 'waiting' || f.S.hide) return;
  const me = ++turn, r = await fetch('flow/waiting').catch(() => null); if (me !== turn) return;
  if (r?.ok) { list = await r.json(); error = ''; } else error = (r && (await r.text()).trim()) || f.gone;
  draw();
}
let shown = '';
/* something beside the list itself changed */
export const changed = () => draw();
export function fill() {   // the page calls this for every new reading; only a change of the day asks again
  const key = JSON.stringify([f.day().needs, f.day().events, f.day().session]);
  if (f.S.hide) return draw(); if (!list && !error || key !== shown) { shown = key; if (!list) draw(); load(); }
}
async function change(what, i, name, was = gone.get(i.id)?.how) {   // gives whether it worked. was: how it was put away, when that is taken back from another page
  if (busy) return false; busy = true; const d = await run({ what, id: i.id, name }); busy = false; if (!d) { redraw(); return false; } if (what === 'done' || what === 'undo' && was === 'Done') f.finished(i.id, what === 'done');
  if (what === 'undo') { f.did.drop(gone.get(i.id)?.step); gone.delete(i.id); } else { const how = what === 'done' ? 'Done' : d.say; gone.set(i.id, { ...i, ...spot(i.id), how, t: Date.now(), step: f.did.keep(i.title, () => change('undo', i, '', how)) }); }
  open = ''; if (what === 'undo' && f.S.area === 'waiting') await load(); else redraw(); return true;
}
const soft = (text, run, name) => { const b = f.button('soft', text, run); b.setAttribute('aria-label', name); return b; };
/* a line drawn through the words, left to right, is the same as Done */
export function strikes(words, done) {
  let struck = false;
  words.addEventListener('pointerdown', e => { const x = e.clientX, y = e.clientY; struck = false;
    addEventListener('pointerup', u => { if (u.clientX - x > 80 && Math.abs(u.clientY - y) < 30) { struck = true; done(); } }, { once: true }); });
  words.addEventListener('click', e => { if (struck) e.stopImmediatePropagation(); }, true);   // not also a press that leads to its area
}
function line(i, group) {
  const left = gone.get(i.id), el = f.el, today = group === 'today', when = i.at && (i.kind === 'date' ? f.dayName(i.at).replace('Tonight', 'Today') : i.kind === 'reminder' && group === 'now' ? 'You asked for ' + at(i.at) : at(i.at, today));
  if (left) return el('div', 'row wait gone', null, left.how === 'Done' ? el('div', '', null, el('span', Date.now() - left.t < 600 ? 'struck now' : 'struck', i.title), el('small', '', left.how)) : el('div', '', i.title, el('small', '', left.how)), el('div', 'does', null, soft('Undo', () => change('undo', i), 'Undo: ' + i.title)));
  const note = [group === 'off' ? 'Comes back ' + when : i.note || when, i.every && 'every ' + (/^(mon|tues|wednes|thurs|fri|satur|sun)day/.test(i.every) ? i.every[0].toUpperCase() + i.every.slice(1) : i.every)].filter(Boolean).join(', ');
  if (!i.id) return f.row(i.title, note, i.area && i.area !== 'waiting' ? () => f.go('area', i.area) : null);
  const words = i.area && i.area !== 'waiting' ? f.button('words', i.title, () => f.go('area', i.area), note && el('small', '', note)) : el('div', 'words', i.title, note && el('small', '', note));
  const box = el('div', 'row wait', null, words, group === 'off' ? el('div', 'does', null, soft('Bring back', () => change('undo', i), 'Bring back: ' + i.title)) :
    el('div', 'does', null, soft('Later', () => { open = open === i.id ? '' : i.id; redraw(); }, 'Later: ' + i.title), soft('Done', () => change('done', i), 'Done: ' + i.title)));
  if (group !== 'off') strikes(words, () => change('done', i));
  if (open === i.id) { const evening = new Date(f.nowMs()).getHours() < 17; box.append(el('div', 'choices', null, ...[['hour', 'In an hour'], evening && ['evening', 'This evening'], ['tomorrow', 'Tomorrow morning']].filter(Boolean).map(([id, n]) => f.button('', n, () => change('later', i, id))))); }
  return box;
}
function draw() {
  const { el, button, S, $ } = f, o = $('open'); if (S.view !== 'area' || S.area !== 'waiting') return;
  const top = under => [el('div', 'title', 'Waiting on you'), el('div', 'under', under), button('quiet back', 'Back', f.back)];
  if (S.hide) return o.replaceChildren(...top('Details are hidden'));
  if (f.held(draw)) return;
  const rest = f.rest.blocks();
  if (!list) { o.replaceChildren(...top(error || 'Reading…'), el('div', 'left cardlist', null, ...rest.first, ...rest.broken), el('div', 'right cardlist', null, ...rest.programs), el('div', 'awaydo buttons', null, ...rest.foot)); return retry(o, error, load); }
  const held = document.activeElement?.getAttribute?.('aria-label'), ys = [...o.querySelectorAll('.cardlist')].map(x => x.scrollTop), head = t => el('h3', '', t);
  const n = list.now.filter(i => !gone.has(i.id)).length + (list.over ? 1 : 0) + rest.count, left = [...rest.first], right = [...rest.programs], s = list.session;
  if (s) left.push(el('div', 'row wait', null, el('div', 'words', s.name, el('small', list.over ? 'need' : '', list.over ? 'Time is up' : 'Until ' + at(Date.parse(s.until)))),
    el('div', 'buttons', null, button('btn main', 'Bring my work back', bringBack), button('btn', '15 minutes more', () => longer('15 minutes')), button('btn', 'Stop the time', end))));
  left.push(...lines('now'), ...rest.broken); if (!left.length) left.push(f.row(n ? 'Nothing of yours is due now' : 'Nothing needs you now', list.written ? '' : 'No brief has arrived yet'));
  for (const [id, name] of [['today', 'Later today'], ['soon', 'Soon'], ['whenever', 'Whenever you have time'], ['off', 'Put off']]) { const l = lines(id); if (l.length) right.push(head(name), ...l); }
  if (rest.aside.length) right.push(head('Set aside'), ...rest.aside); if (rest.brief) right.unshift(rest.brief); if (rest.kept) right.unshift(rest.kept); if (!right.length) right.push(f.row('Nothing is planned', ''));
  const under = [n && n + (n === 1 ? ' thing needs you now' : ' things need you now'), ...rest.under].filter(Boolean).join('. ');
  o.replaceChildren(...top(under), el('div', 'left cardlist', null, ...left), el('div', 'right cardlist', null, ...right), el('div', 'awaydo buttons', null, ...rest.foot), el('div', 'hint', 'To add one, type “remind me at 6 to call the supplier”'));
  [...o.querySelectorAll('.cardlist')].forEach((x, k) => { x.scrollTop = ys[k] || 0; });
  if (held) [...o.querySelectorAll('button')].find(b => b.getAttribute('aria-label') === held)?.focus();
}
