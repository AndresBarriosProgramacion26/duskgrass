'use strict';
import * as eggs from './eggs.js';
import { reading, larger } from './access.js';
import * as flowers from './flowers.js';   // one for each thing finished today
import * as motion from './motion.js';   // what you change moves there instead of jumping
import * as sky from './sky.js';     // how dark it is outside, tonight's moon and the fireflies
import { parts } from './parts.js';
import * as make from './make.js';   // new files from chosen ones
import { fileIcon } from './icons.js';
import { renaming } from './renaming.js';
import { mark } from './mark.js';
import { rest } from './rest.js';   // the rest of that one list
import * as flow from './flow.js';   // what waits, reminders, and one thing for a set time
import * as claude from './claude.js';   // bigger jobs for Claude
import * as words from './words.js';   // plain ways of asking for the everyday things
import * as chain from './chain.js';   // several things from one sentence
import * as search from './found.js';   // files by name, on a page
import { sum } from './sums.js';   // sums and measures
import * as hosting from './hosting.js'; // services of one's own, on the Server page
import * as server from './server.js';   // the person's own server, read while its page is open
import { starting } from './start.js';   // Start, the machine menu and the month
import { system } from './system.js';   // power, welcome back and good night
import * as knowledge from './knowledge.js';   // the notes: find, ask, add and tidy
import * as topo from './topo.js';   // the PC map in the grass
import * as panel from './blocks.js';   // an answer drawn out of Duskgrass's own blocks
import { retry } from './states.js';
/* The page over the grass. It only shows what the helper sends and asks the helper to do things;
   it never reaches the internet, and every name and number is put in as plain text. */
const $ = id => document.getElementById(id);
const Q0 = new URLSearchParams(location.search), DEMO = Q0.has('demo');
const nowMs = () => DEMO && Q0.get('demo') ? Date.parse(Q0.get('demo')) : Date.now();
const DAY = 0, AREAS = 1, DATES = 2, NET = 3;               // groups of marks in the grass
const S = { view: 'glance', area: '', hide: true, state: null, pc: null, at: 0, pick: 0, from: 'pc' };

const el = (tag, cls, text, ...kids) => {
  const e = document.createElement(tag);
  if (cls) e.className = cls;
  if (text != null) e.textContent = text;
  e.append(...kids.filter(Boolean));
  return e;
};
const button = (cls, text, run, ...kids) => {
  const b = el('button', cls, text, ...kids);
  b.addEventListener('click', e => { e.stopPropagation(); run(); });
  return b;
};

/* Put new content in without taking away what is already right: a fresh reading must not swallow a click or the keyboard's place. */
const same = (a, b) => a.nodeName === b.nodeName && a.className === b.className && a.childNodes.length === b.childNodes.length;
function patch(a, b) {
  if (a.nodeType === 3 && b.nodeType === 3) { if (a.data !== b.data) a.data = b.data; return; }
  if (!same(a, b) || a.nodeName === 'BUTTON' && (a.textContent !== b.textContent || a.getAttribute('aria-label') !== b.getAttribute('aria-label'))) return a.replaceWith(b);
  if (a.style && a.style.cssText !== b.style.cssText) a.style.cssText = b.style.cssText;
  const next = [...b.childNodes]; [...a.childNodes].forEach((x, i) => patch(x, next[i]));
}
function put(box, ...kids) { if (box.childNodes.length !== kids.length) return box.replaceChildren(...kids); [...box.childNodes].forEach((x, i) => patch(x, kids[i])); }

/* ---------- time ---------- */
const DAYS = ['Sunday', 'Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday'];
const MONTHS = ['January', 'February', 'March', 'April', 'May', 'June', 'July', 'August', 'September', 'October', 'November', 'December'];
const midnight = t => new Date(t).setHours(0, 0, 0, 0);
const daysFrom = t => Math.round((midnight(t) - midnight(nowMs())) / 864e5);
const clock = t => { const d = new Date(t), m = d.getMinutes(); return (d.getHours() % 12 || 12) + (m ? ':' + String(m).padStart(2, '0') : '') + (d.getHours() < 12 ? ' AM' : ' PM'); };
const span = (a, b) => { const x = clock(a), y = clock(b); return (x.slice(-2) === y.slice(-2) ? x.slice(0, -3) : x) + ' to ' + y; };
const dayName = t => { const n = daysFrom(t), d = new Date(t); return n === 0 ? (d.getHours() >= 17 ? 'Tonight' : 'Today') : n === 1 ? 'Tomorrow' : n > 1 && n < 7 ? DAYS[d.getDay()] : DAYS[d.getDay()] + ' ' + d.getDate() + ' ' + MONTHS[d.getMonth()]; };
const since = t => { if (!t) return ''; const n = daysFrom(t); return 'On since ' + (n === 0 ? '' : n === -1 ? 'yesterday, ' : DAYS[new Date(t).getDay()] + (n > -7 ? ', ' : ' ' + new Date(t).getDate() + ' ' + MONTHS[new Date(t).getMonth()] + ', ')) + clock(t); };
const counted = (n, one) => n === 1 ? '1 ' + one : n + ' ' + one + 's';
const inDays = n => n === 0 ? 'Today' : n === 1 ? '1 day' : n + ' days';
const gb = b => { const v = b / 2 ** 30; return (v >= 1000 ? (v / 1024).toFixed(1) + ' TB' : v >= 100 ? Math.round(v) + ' GB' : v.toFixed(1) + ' GB'); };

/* ---------- what is known ---------- */
const day = () => S.state?.day || {};
const live = x => !x.until_restart || !S.state?.boot || S.state.boot < Date.parse(x.until_restart);
const needs = area => (day().needs || []).filter(n => (!area || n.area === area) && live(n));
const events = area => (day().events || []).filter(e => Date.parse(e.end) > nowMs() && (!area || e.area === area)).sort((a, b) => Date.parse(a.start) - Date.parse(b.start));
/* whole days from the person's calendars */
const wholeDays = area => (day().days || []).filter(d => Date.parse(d.end) > nowMs() && (!area || d.area === area));
const dayOf = d => Math.max(Date.parse(d.start), nowMs()), allDay = d => (daysFrom(dayOf(d)) ? dayName(dayOf(d)) : 'Today') + ', all day';
const dates = area => (day().dates || []).filter(d => d.area === area && daysFrom(Date.parse(d.on)) >= 0);
const facts = area => old() ? [] : (day().facts || []).filter(f => f.area === area && live(f));   // yesterday's checks are not today's facts
/* the brief is written once a morning; say so when it is not from today */
const old = () => { const w = Date.parse(day().written || ''); return !w || daysFrom(w) === 0 ? '' : daysFrom(w) > -7 ? DAYS[new Date(w).getDay()] : dayName(w); };
const tidy = n => n.replace(/^Tom Clancy's /, '').replace(/[®™]/g, '');
const game = id => (S.state?.games || []).find(g => g.id === id);

const AREAS_LIST = [
  { id: 'business', name: 'Business', size: 1, facts() {
    const m = dates('business').find(d => d.main);
    return [m ? (daysFrom(Date.parse(m.on)) ? inDays(daysFrom(Date.parse(m.on))) + ' to the ' : 'Today: the ') + m.short : facts('business')[0]?.title]; } },
  { id: 'personal', name: 'Personal', size: .72, facts() { const e = events('personal')[0]; return [e && e.title + ', ' + (daysFrom(Date.parse(e.start)) ? DAYS[new Date(e.start).getDay()].slice(0, 3) : 'today') + ' ' + clock(Date.parse(e.start))]; } },
  { id: 'games', name: 'Games', size: .9, facts() { const n = (S.state?.games || []).length; return [S.state?.warmup && game('359550') ? 'Siege is ready to warm up' : n ? n + (n === 1 ? ' game installed' : ' games installed') : 'No games found']; } },
  { id: 'pc', name: 'This PC', size: .66, facts() { const p = S.pc; return [p ? `Processor ${Math.round(p.cpu)}%, memory ${gb(p.used)}` : 'Reading…']; } },
  { id: 'server', name: 'Server', size: .62, facts() { return [facts('server')[0]?.title || (old() ? 'Last checked ' + old() : 'Not checked yet')]; } },
  { id: 'drive', name: 'Files', size: .5, facts() { return [S.state?.drive ? 'Google Drive is connected' : 'Google Drive is not running']; } },
  { id: 'network', name: 'Your network', size: .6, facts() { const n = S.state?.network; return [n ? `${counted(n.accounts, 'account')}, ${counted(n.links, 'link')}` : 'Not connected yet']; } },
  { id: 'privacy', name: 'Privacy', size: .42, facts() { const p = S.state?.privacy; return [p ? p.line : 'Reading…']; } },
];
/* an area is shown once something feeds it, so a new PC is not met by empty ones */
const fed = id => id === 'network' ? !!S.state?.network : !['business', 'personal', 'server'].includes(id) || !!day().written || !!(needs(id).length || events(id).length || wholeDays(id).length || dates(id).length);
const waiting = id => needs(id).length + (id === 'network' ? S.state?.network?.needs || 0 : id === 'privacy' && S.state?.privacy?.needs ? 1 : 0);
const needLine = id => { if (id === 'network') { const k = waiting(id); return k ? k + (k === 1 ? ' account needs you' : ' accounts need you') : ''; } if (id === 'privacy') return S.state?.privacy?.needs || ''; const n = needs(id); return n.length > 1 ? n.length + ' things need you' : n[0]?.title || ''; };

/* ---------- drawing with blades ---------- */
const seeded = seed => () => (seed = seed * 16807 % 2147483647) / 2147483647;
let zoom = 1, W = 1920;
const X = t => 84 + Math.min(1, Math.max(0, (t - 6) / 18)) * (W - 168);
const hour = t => (t - midnight(nowMs())) / 36e5;
/* the next event in today's row, and the one going on */
flowers.start(nowMs);
const near = () => { const l = events().filter(e => daysFrom(Date.parse(e.start)) === 0), now = l.filter(e => Date.parse(e.start) <= nowMs()); return { now, next: l.find(e => Date.parse(e.start) > nowMs()) }; };

function drawDay() {
  const R = seeded(11), n = Math.round(430 * W / 1920), list = [], t0 = hour(nowMs()), { now, next } = near(), lit = [...now, next].filter(Boolean).map(e => [hour(Date.parse(e.start)), hour(Date.parse(e.end))]);
  for (let i = 0; i < n; i++) {
    const u = (i + R()) / n, t = 5 + 20 * u, x = 84 + (t - 6) / 18 * (W - 168), z = R(), pick = R(), lean = (R() - .42) * .8, w = 2.4 + R() * 2.6, shade = R(), seed = R();
    const ev = lit.some(([a, b]) => t > a && t < b), pale = ev && pick < .62;
    list.push({ x: x * zoom, y: 1092 * zoom, h: ((ev ? 92 : 56) + z * z * (ev ? 84 : 92)) * zoom, lean, w: w * zoom, pale: pale ? 1 : 0, shade: t < t0 ? shade * .45 : .25 + shade * .75, seed, wind: .55 });
  }
  for (let k = 0; k < 3; k++) list.push({ x: (X(t0) + k * 9 - 9) * zoom, y: 1092 * zoom, h: [118, 156, 104][k] * zoom, lean: [-.1, .12, .4][k], w: 4.2 * zoom, pale: 1, shade: 1, seed: .2 + k * .3, wind: .45 });
  field.set(DAY, list); field.flowers(flowers.places(t => X(hour(t)), zoom));
}

function drawAreas() {
  const list = [];
  document.querySelectorAll('.area').forEach((e, i) => {
    const a = AREAS_LIST[i], b = e.getBoundingClientRect(), R = seeded(101 + i * 977), k = Math.min(waiting(a.id), 5), cx = b.left + 96 * zoom, y = b.top + 134 * zoom;
    for (let j = 0; j < 74; j++) { const u = R() + R() - 1, h = (1 - u * u * .55) * ((56 + R() * 86) * a.size + 16) * .76; list.push({ x: cx + u * 64 * zoom, y: y + (R() - .5) * 7 * zoom, h: h * zoom, lean: u * .95 + (R() - .5) * .35, w: (2.2 + R() * 2.2) * zoom, pale: 0, shade: R(), seed: R(), id: i, wind: .5 }); }
    for (let j = 0; j < k; j++) { const u = j - (k - 1) / 2; list.push({ x: cx + u * 22 * zoom, y, h: (98 + R() * 18) * Math.max(a.size, .82) * zoom, lean: u * .28 + .06, w: 3.7 * zoom, pale: 1, shade: 1, seed: R(), id: i, wind: .5 }); }
  });
  field.set(AREAS, list);
}

let labels = [];
function setLabels(list) {
  labels.forEach(l => { if (S.hide) return l.remove(); l.classList.remove('on'); setTimeout(() => l.remove(), 450); });
  labels = list.map(([x, y, a, b]) => { const e = el('div', 'lab', a, b && el('small', '', b)); e.style.left = x + 'px'; e.style.top = y + 'px'; $('labels').append(e); requestAnimationFrame(() => e.classList.add('on')); return e; });
  // keep every label on the screen and off its neighbour
  let edge = -1e9;
  labels.map((e, i) => [list[i][0], e.offsetWidth, e]).sort((a, b) => a[0] - b[0]).forEach(([x, w, e]) => { const at = Math.max(edge + 28 + w / 2, Math.min(W - 40 - w / 2, Math.max(84 + w / 2 - 20, x))); e.style.left = at + 'px'; edge = at + w / 2; });
}
let labelled = '';
function dayLabels() {
  const { now, next } = near(), t = X(hour(nowMs())), out = [[t, 892, 'Now', '']];
  if (!S.hide) { if (now[0]) out[0][2] = now[0].title + ', until ' + clock(Date.parse(now[0].end)); if (next) { const a = Date.parse(next.start), b = Date.parse(next.end); out.push([X((hour(a) + hour(b)) / 2), 868, next.title + ', ' + clock(a), '']); } }
  return out;
}
const range = () => { const l = dates(S.area), last = Math.max(...l.map(d => daysFrom(Date.parse(d.on))), 1); return { l, last, x: d => 150 + d / last * (W - 300) }; };
function drawDates() {
  const { l, last, x } = range(), R = seeded(37), list = [], n = Math.round(470 * W / 1920);
  for (let i = 0; i < n; i++) {
    const at = -40 + (W + 80) * (i + R()) / n; let b = 0, main = false;
    for (const d of l) { const p = x(daysFrom(Date.parse(d.on))), v = Math.exp(-(((at - p) / 24) ** 2)); if (v > b) { b = v; main = !!d.main; } }
    const z = R(), pale = b > .4 && R() < .6;
    list.push({ x: at * zoom, y: 1092 * zoom, h: (50 + z * z * 78 + b * (main ? 120 : 64) * (.5 + R() * .5)) * zoom, lean: (R() - .4) * (pale ? .5 : .8), w: (2.4 + R() * 2.6) * zoom, pale: pale ? 1 : 0, shade: .2 + R() * .8, seed: R(), wind: .55 });
  }
  for (let k = 0; k < 3; k++) list.push({ x: (x(0) + k * 9 - 9) * zoom, y: 1092 * zoom, h: [112, 150, 98][k] * zoom, lean: [-.1, .12, .4][k], w: 4.2 * zoom, pale: 1, shade: 1, seed: .2 + k * .3, wind: .45 });
  field.set(DATES, list);
}
const dateLabels = () => { const { l, x } = range(); return [[x(0), 878, 'Today', ''], ...(S.hide ? [] : l.filter(d => daysFrom(Date.parse(d.on))).map(d => { const t = Date.parse(d.on); return [x(daysFrom(t)), d.main ? 800 : 838, d.title, daysFrom(t) < 7 ? DAYS[new Date(t).getDay()] + ' ' + new Date(t).getDate() : dayName(t).replace(/^(\w{3})\w*/, '$1')]; }))]; };

/* ---------- views ---------- */
const row = (title, note, run) => { const small = note && el('small', '', note); return run ? button('row', title, run, small) : el('div', 'row', title, small); };
/* the same row with a thin line that shows how much is used */
const metered = (r, part) => { const i = el('i'), v = Math.max(0, Math.min(1, part || 0)); i.style.width = (v * 100).toFixed(1) + '%'; r.append(el('div', 'meter' + (v > .9 ? ' full' : ''), null, i)); return r; };
const failed = async r => (r && (await r.text().catch(() => '')).trim()) || GONE;
const GONE = 'Duskgrass isn’t answering right now';
const blanks = n => Array.from({ length: n }, (_, i) => { const r = el('div', 'row'), a = el('div', 'blank'), b = el('div', 'blank'); a.style.width = [62, 48, 70, 40][i % 4] + '%'; b.style.width = [38, 56, 30, 44][i % 4] + '%'; r.append(a, b); return r; });

function fillToday() {
  const n = needs(), rows = [];
  /* what programs sent and what isn't working are on the one list too; the number is the bar's */
  const faults = (S.faults || []).filter(f => !f.later), sent = S.notices?.count || 0, k = sent + faults.length + (S.notices?.own || 0);
  if (sent + faults.length) rows.push(row(k === 1 ? '1 thing waiting' : k + ' things waiting', faults[0]?.title || S.notices?.groups?.find(g => !g.quiet)?.app, () => go('area', 'waiting')));
  for (const x of n.slice(0, 3 - rows.length)) rows.push(row(x.title, x.note, () => go('area', x.area)));
  for (const e of events().slice(0, 3 - rows.length)) { const a = Date.parse(e.start), b = Date.parse(e.end); rows.push(row(e.title, a <= nowMs() ? 'Now, until ' + clock(b) : dayName(a) + ', ' + span(a, b), () => go('area', e.area))); }
  for (const d of wholeDays().filter(d => daysFrom(dayOf(d)) === 0).slice(0, Math.max(0, 3 - rows.length))) rows.push(row(d.title, allDay(d), () => go('area', d.area)));
  if (!rows.length) rows.push(row(S.state ? 'Nothing is waiting' : 'Reading…'));
  put($('today'), ...(S.hide ? blanks(rows.length) : rows), ...(old() && !S.hide && !S.state?.brief ? [el('small', 'quiet', `From ${old()}'s brief`)] : []), ...(S.state?.brief && !S.hide ? [button('whole', old() ? `Read ${old()}'s brief` : 'Read the whole brief', () => { go('area', 'waiting'); more.readBrief(); })] : []), ...(S.hide ? [] : [button('whole', 'Everything waiting on you', () => go('area', 'waiting'))]));
}
function fillAreas() {
  if (!$('areas').children.length) AREAS_LIST.forEach((a, i) => { const b = button('area', null, () => go('area', a.id), el('h2', '', a.name)); b.addEventListener('pointerenter', () => field.hot(i)); b.addEventListener('pointerleave', () => field.hot(-1)); $('areas').append(b); });
  [...$('areas').children].forEach((e, i) => {
    const a = AREAS_LIST[i]; e.hidden = !fed(a.id); const lines = S.hide ? [] : [...a.facts().filter(Boolean).map(t => el('p', '', t)), needLine(a.id) && el('p', 'need', needLine(a.id))].filter(Boolean), text = lines.map(l => l.textContent).join('\n');
    if (e.dataset.text !== text) { e.dataset.text = text; e.replaceChildren(e.firstChild, ...lines); }
  });
}
const MODES = ['Work', 'Research', 'Build', 'Business', 'AI', 'Learn', 'Game', 'Relax'];   // others follow
/* the windows that are open, most recent first, so any of them is one click away */
function fillWindows() {
  const l = S.hide ? [] : (S.windows || []).slice(0, 8);
  put($('windows'), ...(S.hide ? [] : [el('h2', '', l.length ? 'Open now' : 'Nothing is open')]), ...l.map(w => button('win', null, () => act('window', w.id, ''), el('span', '', w.title), el('small', '', w.app))));
}
function fillModes() {
  const place = m => (MODES.indexOf(m.name) + 99) % 99;
  put($('modes'), ...[...(S.state?.modes || [])].sort((a, b) => place(a) - place(b)).map(m => { const b = button(m.on ? 'on' : '', m.name, () => act('mode', m.name, m.name + ' mode is starting')); b.title = m.about; if (m.on) b.setAttribute('aria-current', 'true'); return b; }));
  // while no mode is on only the word Modes is shown, so the word itself has to take the keyboard
  if ($('modes').childElementCount && !$('modes').querySelector('.on')) $('modes').tabIndex = 0; else $('modes').removeAttribute('tabindex');
}
const drives = () => (S.pc?.drives || []).map(d => row(`${d.letter}: ${d.label || 'Drive'}`, `${gb(d.free)} free of ${gb(d.size)}`)).map((r, i) => metered(r, 1 - S.pc.drives[i].free / S.pc.drives[i].size));
let checks = [], checksError = '', guard = null, netGuard = null;
async function loadNetGuard() { const r = await fetch('netsafe').catch(() => null); netGuard = r?.ok ? await r.json().catch(() => null) : { rows: null, why: await failed(r) }; if (S.view === 'area' && S.area === 'privacy') fillOpen(); }
async function loadGuard() { const r = await fetch('protection').catch(() => null); guard = r?.ok ? await r.json().catch(() => null) : { rows: [], why: await failed(r) }; if (S.view === 'area' && S.area === 'privacy') fillOpen(); }
/* what the watch for attacks has found, and "is this a scam?". The box is made once, so that what is typed stays. */
let watched = null, scamBox = null;
async function loadWatch() { const r = await fetch('watch').catch(() => null); watched = r?.ok ? await r.json().catch(() => null) : null; if (S.view === 'area' && S.area === 'privacy') fillOpen(); }
const after = (what, id) => async () => { await act(what, id, ''); setTimeout(loadWatch, 800); };
function scamCheck() {
  const text = el('textarea'), said = el('small', '', 'Paste a message you are unsure of. It stays on this PC'); text.rows = 3; text.setAttribute('aria-label', 'Is this a scam?');
  const check = button('btn', 'Check it', async () => {
    said.textContent = 'Looking…';
    const r = await post('watch/scam', { text: text.value }); if (!r.ok) { said.textContent = await failed(r); return; }
    const v = await r.json(), head = { scam: 'This looks like a scam. Do not pay, click or reply', careful: 'Be careful with this' }[v.level] || 'No known signs. That does not make it safe';
    said.textContent = [head, ...v.why, v.wants && 'The small AI on this PC reads it as: ' + v.wants, v.thinks && 'It can be wrong: ' + v.thinks].filter(Boolean).join('. ');
  });
  return el('div', 'row', 'Is this a scam?', text, check, said);
}
function watching(left, tools) {
  if (!watched) return;
  for (const f of watched.list) {
    const r = el('div', 'row', f.title, el('small', 'need', `${f.why}. ${f.paused ? 'It is paused now' : f.do}`));
    if (f.pause) r.append(button('quiet', 'Pause it', after('watch-pause', f.id)));
    if (f.paused) r.append(button('quiet', 'Resume', after('watch-resume', f.id)));
    else r.append(button('quiet', 'Put away', after('watch-seen', f.id)));
    left.push(r);
  }
  left.push(scamBox ||= scamCheck());
  tools.push(watched.decoys ? button('btn', 'Take decoys away', after('watch-decoys-off', '')) : button('btn', 'Watch my files', after('watch-decoys', '')));
}
/* more of Windows' own protection: what is on, and one button for the rest */
function guarded(right, tools, left) {
  if (netGuard) {
    for (const g of netGuard.rows || []) { const r = row(g.name, (g.on ? 'On. ' : 'Off. ') + g.note); if (!g.on) r.querySelector('small').classList.add('need'); left.push(r); }
    if (netGuard.why) left.push(row('Network protection', netGuard.why));
    if (netGuard.add) tools.push(button('btn', 'Protect this network', () => act('net-safe', '', '')));
    if (netGuard.back) tools.push(button('btn', 'Undo network protection', () => act('net-safe-back', '', '')));
  }
  if (!guard) return;
  for (const g of guard.rows) { const r = row(g.name, (g.on ? 'On. ' : 'Off. ') + g.note); if (!g.on) r.querySelector('small').classList.add('need'); right.push(r); }
  if (guard.why) right.push(row('More protection', guard.why));
  if (guard.add) tools.push(button('btn main', 'Turn these on', () => act('protect', '', '')));
  if (guard.back) tools.push(button('btn', 'Put back as it was', () => act('protect-back', '', '')));
}
async function loadPrivacy() { const r = await fetch('privacy').catch(() => null); if (r?.ok) { checks = await r.json(); checksError = ''; } else checksError = await failed(r); if (S.view === 'area' && S.area === 'privacy') fillOpen(); }
function fillOpen() {
  const a = AREAS_LIST.find(x => x.id === S.area); if (!a) return;
  const left = [], right = [], tools = [], p = S.pc;
  left.push(...flow.needs(needs(a.id), [a.id], fillOpen));
  for (const f of facts(a.id)) right.push(row(f.title, f.note));
  let under = a.facts()[0] || '';
  if (a.id === 'personal' || a.id === 'business') for (const d of wholeDays(a.id).slice(0, 3)) left.push(row(d.title, allDay(d)));
  if (a.id === 'business') for (const e of events('business').slice(0, 4)) { const s = Date.parse(e.start); left.push(row(e.title, dayName(s) + ', ' + span(s, Date.parse(e.end)))); }
  if (a.id === 'personal') { for (const e of events('personal').slice(0, 6)) { const s = Date.parse(e.start); left.push(row(e.title, dayName(s) + ', ' + span(s, Date.parse(e.end)))); } under = 'The week ahead'; tools.push(...part.more.personal()); }
  if (a.id === 'pc') {
    under = since(S.state?.boot) || S.state?.name || '';
    if (p) { left.push(metered(row('Processor', Math.round(p.cpu) + '% busy'), p.cpu / 100), metered(row('Memory', gb(p.used) + ' of ' + gb(p.total) + ' in use'), p.used / p.total)); if (p.gpu) left.push(metered(row('Graphics', `${p.gpu.load}% busy, ${p.gpu.temp} °C, ${gb(p.gpu.used)} of ${gb(p.gpu.total)} in use`), p.gpu.load / 100)); }
    right.push(...drives()); tools.push(button('btn main', 'Open the PC map', () => go('area', 'map')), ...part.more.pc(), S.state?.devices && button('btn', 'Devices', () => go('area', 'devices')));
  }
  if (a.id === 'business' && S.state?.notes) tools.push(button('btn', 'Open the notes', () => go('area', 'knowledge')));
  for (const l of day().links || []) if (l.area === a.id) tools.push(button('btn', l.title, () => act('link', l.url, 'Opening ' + l.title)));
  if (a.id === 'server') { const s = server.now(); left.push(...s.left, ...hosting.now().left); right.unshift(...s.right); tools.push(...s.tools); under = s.under || under; }
  if (under && under === facts(a.id)[0]?.title) under = 'From this morning’s brief';   // the list below says it already
  if (a.id === 'privacy') { under = checks.length ? 'Read just now. Nothing changes without your yes' : ''; for (const c of checks) { const r = row(c.name, c.value); if (c.status === 'needs_you') r.querySelector('small').classList.add('need'); (c.where === 'net' ? left : right).push(r); } if (!checks.length) left.push(row(checksError || 'Reading…')); guarded(right, tools, left); watching(left, tools); }
  if (!left.length && !right.length) left.push(a.id === 'games' ? row('Nothing to play yet', 'What you install in Steam shows up here by itself') : row('Nothing is waiting'));
  const box = (c, l) => el('div', c, null, ...l), secret = S.hide;
  put($('open'), el('div', 'title', a.name), el('div', 'under', secret ? 'Details are hidden' : under), box('left', secret ? blanks(3) : left),
    box('right', [...(secret ? blanks(2) : right), tools.length && !secret ? box('buttons', tools) : null]), button('quiet back', 'Back', () => go('glance')));
    retry($('open'), a.id === 'privacy' && !S.hide && !checks.length && checksError, loadPrivacy);
}
/* ---------- the network: one clump for each kind of account, dotted paths where they depend on each other ---------- */
const GROUPS_NAMED = { google: 'Google', server: 'Server', 'cloudflare-domain': 'Domain', code: 'Code', ai: 'AI', social: 'Social', 'shop-devices': 'Shop devices', games: 'Games', 'business-tools': 'Business tools', personal: 'Personal', money: 'Money', study: 'Study' };
const STATUS = { ok: 'Fine', needs_you: 'Needs you', unknown: 'Not checked' };
let net = null, netError = '', netGroups = [], pickedGroup = '', pickedAccount = '';
async function loadNet() {
  const r = await fetch('network').catch(() => null); net = r?.ok ? await r.json() : null; netError = net ? '' : await failed(r);
  if (S.view === 'area' && S.area === 'network') paint();
}
function fillNet() {
  netGroups = [];
  for (const a of net?.accounts || []) { let g = netGroups.find(x => x.id === a.group); if (!g) netGroups.push(g = { id: a.group, name: GROUPS_NAMED[a.group] || a.group, list: [] }); g.list.push(a); }
  netGroups.sort((a, b) => b.list.length - a.list.length);
  if (!netGroups.some(g => g.id === pickedGroup)) { pickedGroup = netGroups[0]?.id || ''; pickedAccount = ''; }
  const grid = el('div', 'groups', null, ...netGroups.map((g, i) => {
    const b = button('group' + (g.id === pickedGroup ? ' on' : ''), null, () => { pickedGroup = g.id; pickedAccount = ''; fillNet(); }, el('h2', '', g.name), el('p', '', g.list.length + (g.list.length === 1 ? ' account' : ' accounts')));
    b.setAttribute('aria-pressed', g.id === pickedGroup); b.addEventListener('pointerenter', () => field.hot(100 + i)); b.addEventListener('pointerleave', () => field.hot(-1)); return b; }));
  const g = netGroups.find(x => x.id === pickedGroup), name = id => net.accounts.find(a => a.id === id)?.name || id;
  const list = (g?.list || []).map(a => {
    const on = a.id === pickedAccount, b = button('row' + (on ? ' on' : ''), a.name, () => { pickedAccount = on ? '' : a.id; fillNet(); }, el('small', a.status === 'needs_you' ? 'need' : '', a.status === 'needs_you' ? a.note || STATUS.needs_you : a.purpose)); b.setAttribute('aria-expanded', on);
    if (!on) return b;
    const more = [a.note && a.status !== 'needs_you' ? a.note : '', (STATUS[a.status] || STATUS.unknown) + (a.last_checked ? ', ' + dayName(Date.parse(a.last_checked)).toLowerCase() : ''),
      ...net.links.filter(l => l.from === a.id).map(l => `Linked to ${name(l.to)}: ${l.why}`), ...net.links.filter(l => l.to === a.id).map(l => `${name(l.from)} is linked to it: ${l.why}`)].filter(Boolean);
    return el('div', '', null, b, el('div', 'more', null, ...more.map(t => el('p', '', t)), a.settings_url?.startsWith('https://') && box1(button('btn', 'Open its settings', () => act('link', a.settings_url, 'Opening ' + a.name + "'s settings"))))); });
  const scroll = $('open').querySelector('.accounts')?.scrollTop || 0, title = [el('div', 'title', 'Your network'), button('quiet back', 'Back', () => go('glance'))];
  if (S.hide || !net) { $('open').replaceChildren(...title, el('div', 'under', S.hide ? 'Details are hidden' : netError || (S.state?.network ? 'Reading…' : 'Not connected yet'))); return retry($('open'), !S.hide && netError, loadNet); }
  const svg = document.createElementNS('http://www.w3.org/2000/svg', 'svg'); svg.setAttribute('class', 'paths');
  $('open').replaceChildren(...title, el('div', 'under', `${counted(net.accounts.length, 'account')}, ${counted(net.links.length, 'link')} between them`), svg, grid, el('div', 'accounts', null, el('h2', '', g?.name), ...list));
  $('open').querySelector('.accounts').scrollTop = scroll;
  // the dotted paths, lit where they touch the chosen kind or account
  const at = id => { const k = netGroups.findIndex(x => x.list.some(a => a.id === id)), e = grid.children[k]; return e && { k, x: 84 + e.offsetLeft + 100, y: 262 + e.offsetTop + 96 }; };
  const seen = new Map(); for (const l of net.links) { const a = at(l.from), b = at(l.to); if (!a || !b || a.k === b.k) continue; const key = [a.k, b.k].sort().join(), lit = pickedAccount ? l.from === pickedAccount || l.to === pickedAccount : netGroups[a.k].id === pickedGroup || netGroups[b.k].id === pickedGroup; seen.set(key, { a, b, lit: lit || seen.get(key)?.lit }); }
  for (const { a, b, lit } of seen.values()) { const p = document.createElementNS('http://www.w3.org/2000/svg', 'path'), bow = a.y === b.y ? -(40 + Math.abs(a.x - b.x) * .12) : 26 + Math.abs(a.x - b.x) * .10 /* along a row it passes over the names */; p.setAttribute('d', `M${a.x} ${a.y}Q${(a.x + b.x) / 2} ${(a.y + b.y) / 2 + bow} ${b.x} ${b.y}`); if (lit) p.setAttribute('class', 'lit'); svg.append(p); }
}
const box1 = b => el('div', 'buttons', null, b);
function drawNet() {
  const list = [];
  document.querySelectorAll('.group').forEach((e, i) => {
    const g = netGroups[i], b = e.getBoundingClientRect(), R = seeded(701 + i * 577), size = .42 + Math.min(1, g.list.length / 12) * .5, k = Math.min(5, g.list.filter(a => a.status === 'needs_you').length), cx = b.left + 100 * zoom, y = b.top + 96 * zoom;
    for (let j = 0; j < 46; j++) { const u = R() + R() - 1, h = (1 - u * u * .55) * (44 + R() * 62) * size + 12; list.push({ x: cx + u * (34 + 34 * size) * zoom, y: y + (R() - .5) * 6 * zoom, h: h * zoom, lean: u * .95 + (R() - .5) * .35, w: (1.9 + R() * 1.8) * zoom, pale: 0, shade: R(), seed: R(), id: 100 + i, wind: .5 }); }
    for (let j = 0; j < k; j++) { const u = j - (k - 1) / 2; list.push({ x: cx + u * 15 * zoom, y, h: (84 + R() * 16) * zoom, lean: u * .28 + .06, w: 3 * zoom, pale: 1, shade: 1, seed: R(), id: 100 + i, wind: .5 }); }
  });
  field.set(NET, list);
}
/* ---------- the keyboard, the mouse and the headphone adapter ---------- */
let gear = null, gearError = '';
async function loadDevices() {
  gear = null; gearError = ''; const r = await fetch('devices').catch(() => null);
  if (r?.ok) gear = await r.json(); else gearError = (r && (await r.text()).trim()) || 'The devices did not answer';
  if (S.area === 'devices') fillDevices(true);
}
async function setGear(c, value) {
  const r = await post('device', { id: c.id, value });
  if (r.ok && r.json) Object.assign(c, await r.json()); else if (!r.ok) say((await r.text()).trim() || 'That didn’t happen');
  /* choosing an effect also turns the lights on */
  if (r.ok && c.id.startsWith('keyboard.') && c.id !== 'keyboard.light') { const l = gear?.controls.find(x => x.id === 'keyboard.light'); if (l) l.value = true; }
  if (S.area === 'devices') fillDevices(true);
}
const reads = c => c.value == null ? 'Not set from here yet' : c.type === 'switch' ? (c.value ? 'On' : 'Off') : much(c, c.value);
const much = (c, v) => v + (c.unit === '%' ? '%' : c.unit ? ' ' + c.unit : '');
function gearRow(c, flick = () => setGear(c, !c.value)) {
  const note = el('small', '', reads(c)), r = el('div', 'row gear', null, el('div', '', c.name, note));
  if (c.type === 'switch') { const b = button('switch' + (c.value ? ' on' : ''), null, flick); b.setAttribute('role', 'switch'); b.setAttribute('aria-checked', !!c.value); b.setAttribute('aria-label', c.name); r.append(b); }
  if (c.type === 'number') { const i = el('input'); i.type = 'range'; i.min = c.min; i.max = c.max; i.step = c.step; i.value = c.value ?? c.min; const lit = () => i.style.setProperty('--at', (i.value - c.min) / (c.max - c.min) * 100 + '%'); lit(); i.setAttribute('aria-label', c.name); i.addEventListener('input', () => { lit(); note.textContent = much(c, i.value); }); i.addEventListener('change', () => setGear(c, +i.value)); r.append(i); }
  return r;
}
let gearShown = '';
function fillDevices(force) {
  if (!force && gearShown === 'devices' && $('open').querySelector('.gearpage')) return;   // a repaint must not take a slider out of the hand
  gearShown = 'devices';
  const all = gear?.controls || [], keys = all.filter(c => c.id.startsWith('keyboard.')), light = keys.find(c => c.id === 'keyboard.light'), effect = keys.find(c => c.type === 'choice'), eq = all.find(c => c.id === 'dac.eq');
  const left = [], right = [], screen = all.find(c => c.id === 'screen.light');
  if (screen) left.push(gearRow(screen));
  if (light) left.push(gearRow(light));
  left.push(...keys.filter(c => c.type === 'number').map(gearRow));
  if (effect) right.push(el('div', 'row', effect.name, el('small', '', effect.value == null ? 'Choosing one also turns the lights on' : effect.value), el('div', 'choices', null, ...effect.options.map(o => { const b = button(o === effect.value ? 'on' : '', o, () => setGear(effect, o)); b.setAttribute('aria-pressed', o === effect.value); return b; }))));
  /* the lights: the keyboard's own switch is above. One whose state is known is a switch as well; the rest get a button for what they can do */
  for (const c of all.filter(c => c.id.startsWith('lights.') && c.id !== 'lights.keyboard')) {
    const flick = v => { say(v ? 'Turning them on' : 'Turning them off'); setGear(c, v).then(() => c.id === 'lights.all' && loadDevices()); };
    const both = !['lights.all', 'lights.ram'].includes(c.id), to = v => { const b = button('', v ? 'Turn on' : 'Turn off', () => flick(v)); b.setAttribute('aria-label', (v ? 'Turn on: ' : 'Turn off: ') + c.name); return b; };
    left.push(both && c.value != null ? gearRow(c, () => flick(!c.value)) : el('div', 'row gear', null, el('div', '', c.name, el('small', '', c.value == null ? 'Not known yet' : reads(c))), el('div', 'choices lamps', null, both && to(true), to(false))));
  }
  const dpi = all.find(c => c.id === 'mouse.dpi'), lights = all.find(c => c.id === 'mouse.dpilight');
  if (dpi) right.push(row('Mouse', (dpi.value == null ? 'Speed not known' : dpi.value + ' DPI') + (lights?.value == null ? '' : ', button lights ' + (lights.value ? 'on' : 'off')) + '. Only shown here for now'));
  if (eq) right.push(row('Headphone adapter', `Its own equaliser is ${eq.value ? 'on' : 'off'}${eq.detail ? ', ' + eq.detail : ''}. The modes shape the sound instead`));
  for (const w of gear?.wireless || []) right.push(row(S.hide ? 'Bluetooth device' : w.name, w.on ? 'Bluetooth, connected' : 'Bluetooth, paired but not connected'));
  for (const m of gear?.missing || []) (left.length > 4 ? right : left).push(row(m, 'Not plugged in'));
  if (gear && !S.hide) right.push(el('div', 'buttons', null, ...part.more.air('devices')));
  const o = $('open'), a = o.contains(document.activeElement) && document.activeElement, name = b => b.getAttribute('aria-label') || b.textContent, key = a && name(a), ys = o.querySelector('.gearpage') ? [...o.querySelectorAll('.setlist')].map(l => l.scrollTop) : [];
  o.replaceChildren(el('div', 'title gearpage', 'Devices'), el('div', 'under', all.length ? 'Changes reach the device at once' : gearError || (!gear ? 'Reading…' : 'None of them is plugged in')), el('div', 'left cardlist setlist', null, ...left), el('div', 'right cardlist setlist', null, ...right), button('quiet back', 'Back', back));
  retry(o, !all.length && gearError, loadDevices);
  o.querySelectorAll('.setlist').forEach((l, i) => { l.scrollTop = ys[i] || 0; }); if (key) [...o.querySelectorAll('button,input')].find(b => name(b) === key)?.focus({ preventScroll: true });   // the keyboard stays where it was
}
/* ---------- sound and network ---------- */
let links = null, linksError = '', sliding = 0;
async function loadLinks() { const r = await fetch('links').catch(() => null); if (!r?.ok) { linksError = await failed(r); if (!links && S.area === 'sound') fillLinks(); } else if (Date.now() - sliding > 900) { links = await r.json(); linksError = ''; if (S.area === 'sound') fillLinks(); } }
function fillLinks() {
  if ($('open').querySelector('.volume:active')) return;
  const l = links, left = [], right = [], s = l?.sound, change = async (what, id, text) => { say(text); const r = await post('do', { what, name: id }); if (!r.ok) say((await r.text()).trim()); setTimeout(loadLinks, what === 'wifi' ? 3500 : 300); };
  if (s) {
    const v = el('input', 'volume'); v.type = 'range'; v.min = 0; v.max = 100; v.value = s.level; v.setAttribute('aria-label', 'Volume'); v.style.setProperty('--at', s.level + '%');
    const n = el('span', 'level', s.mute ? 'Off' : s.level + '%'); let sent = 0;
    v.addEventListener('input', () => { sliding = Date.now(); n.textContent = v.value + '%'; v.style.setProperty('--at', v.value + '%'); clearTimeout(sent); sent = setTimeout(() => post('do', { what: 'volume', name: v.value }), 60); });
    left.push(el('div', 'row slide', null, el('div', '', 'Volume', n), v), flip('Mute', s.mute ? 'Nothing is heard' : 'Sound is on', s.mute, () => change(s.mute ? 'unmute' : 'mute', '', s.mute ? 'Sound on' : 'Sound off')));
  }
  for (const o of l?.outputs || []) left.push(row(o.name, o.on ? 'In use' : 'Use this one', o.on ? null : () => change('output', o.id, 'Sound now goes to ' + o.name)));
  if (l) left.push(...part.more.sound());
  const nets = [...(l?.wifi || [])].filter(w => w.on || w.near || !l.range).sort((a, b) => b.on - a.on || b.signal - a.signal).slice(0, 7);
  for (const w of nets) right.push(row(w.name, w.on ? 'Connected' : w.near ? (w.signal > 65 ? 'Strong signal' : w.signal > 35 ? 'Fair signal' : 'Weak signal') : 'Known to this PC', w.on ? null : () => change('wifi', w.name, 'Joining ' + w.name)));
  if (S.hide) right.push(...blanks(2)); else if (l && !nets.length) right.push(row(l.hasWifi ? 'No known network is in range' : 'This PC has no Wi-Fi', ''));
  const more = el('div', 'buttons', null, ...(l?.hasWifi ? part.more.net() : []), ...part.more.air('sound'));
  put($('open'), el('div', 'title', 'Sound and network'), el('div', 'under', l ? (s?.mute ? 'Sound is off' : 'Changes are heard at once') : linksError || 'Reading…'), el('div', 'left', null, ...left), el('div', 'right', null, ...right, more), button('quiet back', 'Back', () => go('glance')));
  retry($('open'), !l && linksError, loadLinks);
}
setInterval(() => { if (S.view === 'area' && S.area === 'sound' && !document.hidden && !DEMO) loadLinks(); }, 5000);
/* ---------- written text, as the morning brief and notes are ---------- */
/* its text is Markdown; headings, lists and bold are drawn, everything else stays plain words */
function written(text, open) {   // open: what a click on an address does; without it only its words are shown
  const bare = x => x.replace(/`([^`]+)`/g, '$1').replace(/(^|\s)[*_](\S.*?\S|\S)[*_](?=\s|[.,;:!?]|$)/g, '$1$2');
  const plainly = (box, t) => { let at = 0; if (open) for (const m of t.matchAll(/\[([^\]]+)\]\((https:\/\/[^\s)]+)\)|https:\/\/[^\s<>()[\]|]*[^\s<>()[\]|.,;:!?'"`]/g)) { const to = m[2] || m[0], b = button('link', m[1] ? bare(m[1]) : host(to), () => open(to)); b.title = to; box.append(bare(t.slice(at, m.index)), b); at = m.index + m[0].length; } box.append(bare(t.slice(at).replace(/\[([^\]]+)\]\([^)]*\)/g, '$1'))); };
  const words = (box, t) => { t.split(/\*\*(.+?)\*\*/).forEach((x, i) => { if (!x) return; if (i % 2) { const b = el('b'); plainly(b, x); box.append(b); } else plainly(box, x); }); return box; };
  const host = u => { try { return new URL(u).host.replace(/^www\./, ''); } catch { return u; } }, out = []; let rows = null;
  for (const l of text.split(/\r?\n/)) {
    if (/^\s*\|.*\|\s*$/.test(l)) {
      const cells = l.trim().slice(1, -1).split(/(?<!\\)\|/).map(c => c.trim().replace(/\\\|/g, '|')); if (cells.every(c => /^:?-+:?$/.test(c))) continue;
      const tag = rows ? 'td' : 'th'; if (!rows) out.push(el('div', 'sheet', null, rows = el('table'))); rows.append(el('tr', '', null, ...cells.map(c => words(el(tag, /^[^a-z]*\d[\d.,]*\s*%?$/i.test(c) ? 'n' : ''), c)))); continue;
    }
    rows = null; if (!l.trim() || /^\s*([-*_]\s*){3,}$/.test(l)) continue;
    const h = /^#{1,6}\s+(.*)/.exec(l), li = /^\s*(?:[-*+]|\d+[.)])\s+(.*)/.exec(l); out.push(h ? words(el('h2'), h[1]) : li ? words(el('p', 'item'), li[1]) : words(el('p'), l.trim()));
  }
  return out;
}
/* ---------- one area on one card: what it needs, what changed, where you were ---------- */
let card = null, cardError = '', asking = '', told = null, note1 = null, cardId = '';
const areaOf = id => (S.state?.areas || []).find(a => a.id === id);
async function openCard(id) { cardId = id; card = told = note1 = null; cardError = asking = ''; S.view === 'area' && S.area === 'card' ? fillCard(true) : go('area', 'card');
  const r = await fetch('card?area=' + encodeURIComponent(id)).catch(() => null); if (cardId !== id) return;
  if (r?.ok) card = await r.json(); else cardError = (r && (await r.text()).trim()) || GONE; if (S.area === 'card') fillCard(true); }
// from the wheel: files to hand to Claude
const giveFiles = g => claude.withFiles(g.dir, g.names);
// from the wheel: the area last worked in
function pickUp() { const a = (S.state?.areas || []).find(a => a.last) || S.state?.areas?.[0]; a ? openCard(a.id) : go('glance'); }
async function openNote(p) { const r = await fetch(`page?area=${encodeURIComponent(cardId)}&id=${encodeURIComponent(p.id)}`).catch(() => null); if (!r?.ok) return say((r && (await r.text()).trim()) || 'That didn’t happen'); note1 = await r.json(); if (S.area === 'card') fillCard(true); }
async function askNotes(q) { const id = cardId; asking = q; told = null; fillCard(true); const r = await post('asknotes', { what: id, name: q }); if (cardId !== id || asking !== q) return;
  told = r.ok ? await r.json() : { pages: [], why: (await r.text()).trim() || 'That didn’t happen' }; if (S.area === 'card') { fillCard(true); field.gust?.(); } }
const dated = p => [p.asOf && 'As of ' + (d => d.getDate() + ' ' + MONTHS[d.getMonth()] + (d.getFullYear() === new Date(nowMs()).getFullYear() ? '' : ' ' + d.getFullYear()))(new Date(p.asOf + 'T12:00:00')), p.status !== 'verified' && 'not checked yet'].filter(Boolean).join(', ');
const pageRow = p => row(p.title, dated(p), () => openNote(p));
function fillCard(force) {
  if (!force && !S.hide && $('open').querySelector('.cardpage')) return;   // a repaint must not take away what is being typed
  const a = areaOf(cardId), title = t => [el('div', 'title cardpage', t), button('quiet back', 'Back', back)];
  if (S.hide || !a) return $('open').replaceChildren(...title('Details are hidden'));
  if (note1) return $('open').replaceChildren(...title(a.name), el('div', 'under', [note1.page.title, dated(note1.page)].filter(Boolean).join('. ')), el('div', 'brief', null, ...written(note1.text.replace(/\[\[([^\]]+)\]\]/g, '$1'))));
  const mine = l => (l || []).filter(x => (a.day || []).includes(x.area)), left = [], right = [], head = t => el('h3', '', t);
  left.push(...flow.needs(mine(day().needs).filter(live), a.day || [], () => fillCard(true)));
  const e = mine(day().events).filter(e => Date.parse(e.end) > nowMs()).sort((x, y) => Date.parse(x.start) - Date.parse(y.start))[0]; if (e) { const s = Date.parse(e.start); left.push(row(e.title, dayName(s) + ', ' + span(s, Date.parse(e.end)))); }
  for (const d of mine(day().dates).filter(d => daysFrom(Date.parse(d.on)) >= 0).slice(0, 3)) left.push(row(d.title, daysFrom(Date.parse(d.on)) ? dayName(Date.parse(d.on)) + ', in ' + inDays(daysFrom(Date.parse(d.on))) : 'Today'));
  if (!left.length) left.push(row('Nothing is waiting'));
  if (old()) left.push(el('small', 'quiet', `From ${old()}'s brief`));
  if (card) {
    if (card.changed.length) right.push(head('Changed in your notes'), ...card.changed.slice(0, 3).map(pageRow)); else right.push(row(card.notes ? 'No note has changed since then' : 'Your notes can’t be reached', card.notes ? '' : 'Google Drive may not be running'));
    if (card.places.length) right.push(head('Where you were'), ...card.places.slice(0, 4).map(w => row(w.title, w.id ? (w.app ? w.app + ', still open' : 'Still open') : w.app, w.id ? () => act('window', w.id, '') : w.start ? () => act('app', w.start, 'Opening ' + w.start) : null)));
    if (card.files.length) right.push(head('Latest files'), ...card.files.slice(0, 3).map(f => row(f.name, when(f.time), () => act('area-file', f.path, 'Opening ' + f.name))));
  }
  const i = el('input', 'askarea'); i.placeholder = 'Ask your notes about ' + a.name; i.setAttribute('aria-label', i.placeholder); i.value = asking; i.addEventListener('keydown', e => { if (e.key === 'Escape' && !i.value) return; e.stopPropagation(); if (e.key === 'Enter' && i.value.trim()) askNotes(i.value.trim()); if (e.key === 'Escape') { asking = ''; told = null; fillCard(true); } });
  const out = el('div', 'told' + (asking ? ' on' : '')); out.setAttribute('role', 'status');
  if (asking && !told) out.append(el('p', '', 'Reading your notes…')); else if (told?.found) out.append(el('p', '', told.answer), button('whole', [told.page.title, dated(told.page)].filter(Boolean).join('. '), () => openNote(told.page))); else if (told) out.append(el('p', '', told.why), ...told.pages.map(p => button('whole', p.title, () => openNote(p))));
  const go1 = [card?.mode && !S.state.modes?.find(m => m.name === card.mode)?.on && button('btn', card.mode + ' mode', () => act('mode', card.mode, card.mode + ' mode is starting')), card && !flow.running() && button('btn', '45 minutes of ' + a.name, () => flow.during(a.name)), card?.notes && button('btn', 'All your notes', () => go('area', 'knowledge')), ...(card?.links || []).map(l => button('btn', l.title, () => act('link', l.url, 'Opening ' + l.title)))].filter(Boolean);
  const ago = card && (daysFrom(card.since) === 0 ? 'Since ' + clock(card.since) : daysFrom(card.since) === -1 ? 'Since yesterday, ' + clock(card.since) : 'Since ' + DAYS[new Date(card.since).getDay()] + ' ' + new Date(card.since).getDate() + ' ' + MONTHS[new Date(card.since).getMonth()]);
  const had = document.activeElement?.className === 'askarea', ys = [...$('open').querySelectorAll('.cardlist')].map(x => x.scrollTop); $('open').replaceChildren(...title(a.name), el('div', 'under', cardError || ago || 'Reading…'), el('div', 'left cardlist' + (asking ? ' short' : ''), null, ...left, go1.length && el('div', 'buttons', null, ...go1)), el('div', 'right cardlist' + (asking ? ' short' : ''), null, ...right), out, i); [...$('open').querySelectorAll('.cardlist')].forEach((x, k) => { x.scrollTop = ys[k] || 0; }); if (had || !asking) i.focus();
}
/* ---------- put away: a list first, one yes, one Undo ---------- */
let plan = null, planError = '', planFrom = '', planDone = null, planOut = new Set(), planBusy = false, planTurn = 0;
const files1 = n => n === 1 ? '1 file' : n + ' files';
async function openAway(name) { const me = ++planTurn; planFrom = name; plan = planDone = null; planError = ''; planOut.clear(); planBusy = false; S.view === 'area' && S.area === 'away' ? fillAway() : go('area', 'away'); if (S.hide) return;
  const r = await post('away/plan', { name }); if (me !== planTurn) return; if (r.ok) plan = await r.json(); else planError = (await r.text()).trim() || 'That didn’t happen'; if (S.area === 'away') fillAway(); }
let plan0 = 0;   // the run its flower stands for
let planStep = 0;
async function bringAwayBack() {   // from any page
  if (S.view === 'area' && S.area === 'away' && !S.hide) { await runAway(true); return !planError; }
  const r = await post('away/undo', { id: '', names: [] }); if (!r.ok) say((await r.text()).trim() || 'That didn’t happen'); return r.ok;
}
async function runAway(undo) { if (planBusy) return; planBusy = true; const me = planTurn, names = plan ? plan.files.filter(f => f.place && !f.taken && !planOut.has(f.name)).map(f => f.name) : []; fillAway();
  const r = await post(undo ? 'away/undo' : 'away/do', { id: plan?.id || '', names }); if (me !== planTurn) return; planBusy = false; if (r.ok) { planDone = { ...await r.json(), undo }; plan = null; undo ? part.did.drop(planStep) : planDone.moved && (planStep = part.did.keep(files1(planDone.moved) + ' put away', bringAwayBack)); undo ? flowers.close('away ' + plan0) : flowers.open('away ' + (plan0 = me)); drawDay(); field.gust?.(undo); } else { planError = (await r.text()).trim() || 'That didn’t happen'; plan = null; } if (S.area === 'away') fillAway(); }
function fillAway() {
  const title = [el('div', 'title', 'Put away'), button('quiet back', 'Back', back)], from = planFrom === 'desktop' ? 'Desktop' : 'Downloads', again = () => button('btn', 'Look again', () => openAway(planFrom));
  if (S.hide) return $('open').replaceChildren(...title, el('div', 'under', 'Details are hidden'));
  const page = (under, list, ...b) => { const l = $('open').querySelector('.awaylist'), y = l?.scrollTop || 0; $('open').replaceChildren(...title, el('div', 'under', under), el('div', 'awaylist', null, el('div', 'cols', null, ...list)), el('div', 'awaydo buttons', null, ...b)); $('open').querySelector('.awaylist').scrollTop = y; };
  if (planError) return page(planError, [], again());
  if (planDone) { const d = planDone; return page(`${files1(d.moved)} ${d.undo ? 'brought back' : 'put away'}` + (d.left.length ? `, ${d.left.length} left where ${d.left.length === 1 ? 'it was' : 'they were'}` : ''), d.left.map(x => row(x.name, x.why)), ...(d.undo || !d.moved ? [] : [button('btn', 'Undo', () => runAway(true))]), again()); }
  if (!plan) return page(`Reading ${from}…`, []);
  const list = [], go1 = plan.files.filter(f => f.place && !f.taken), n = go1.filter(f => !planOut.has(f.name)).length, cloud = plan.places.some(p => p.cloud && go1.some(f => f.place === p.id && !planOut.has(f.name)));
  for (const p of plan.places) { const l = go1.filter(f => f.place === p.id); if (!l.length) continue; list.push(el('h3', '', p.name + (p.folder ? ', ' + p.folder : '')));
    for (const f of l) { const on = !planOut.has(f.name), b = row(f.name, on ? size(f.size) + ', ' + when(f.time) : 'Stays in ' + from, () => { if (planBusy) return; on ? planOut.add(f.name) : planOut.delete(f.name); const i = [...$('open').querySelectorAll('.awaylist button')].indexOf(document.activeElement); fillAway(); $('open').querySelectorAll('.awaylist button')[i]?.focus(); }); b.setAttribute('aria-pressed', on); if (!on) b.classList.add('stays'); list.push(b); } }
  const stay = plan.files.filter(f => !f.place || f.taken); if (stay.length) list.push(el('h3', '', 'Stays in ' + from), ...stay.map(f => row(f.name, f.taken ? 'Its place already has a file with that name' : 'Not clear where it belongs')));
  const more = (plan.more ? `. ${plan.more} more can follow after these` : '') + (plan.young ? `. ${files1(plan.young)} changed in the last two minutes ${plan.young === 1 ? 'stays' : 'stay'} for now` : '');
  page(planBusy ? 'Moving…' : go1.length ? `Nothing has moved yet. Choose a file to leave it where it is${more}${cloud ? '. Google Drive uploads its files after the move, so keep the PC on' : ''}` : 'Nothing here has a clear place' + more, list, ...(planBusy ? [] : [n && button('btn', 'Move ' + files1(n), () => runAway(false)), plan.undo && button('quiet', `Undo the last ${files1(plan.undo)}`, () => runAway(true))].filter(Boolean)));
}
/* ---------- talking: a dictation tool types into the box; Duskgrass only starts and stops it ---------- */
let talk = '', heard1 = 0, talkBefore = '', deaf = new Set();
const talkers = () => (S.state?.talk || []).filter(t => !deaf.has(t));
function drawTalk() { const b = $('talk'); b.hidden = !S.state?.talk?.length; b.textContent = talk === 'on' ? 'Done' : talk ? 'Writing…' : 'Speak'; b.classList.toggle('on', talk === 'on'); b.setAttribute('aria-pressed', talk === 'on'); $('find').placeholder = talk === 'on' ? 'Listening. Click Done when you have finished' : talk ? 'Writing down what you said' : 'Ask, find or open anything'; }
async function startTalk() {
  if (talk) return; if (S.view !== 'glance' && !$('stage').classList.contains('framed')) go('glance'); $('find').focus(); reply('');
  if (!talkers().length) deaf.clear(); const how = talkers()[0]; if (!how) return reply('Dictation needs Claude’s Quick Write or Handy on this PC');
  talk = 'on'; talkBefore = $('find').value; startTalk.how = how; drawTalk(); clearTimeout(heard1);
  heard1 = setTimeout(stopTalk, 112000);
  const r = await post('do', { what: 'talk', name: how }); if (!r.ok) { endTalk(); reply((await r.text()).trim() || 'That didn’t happen'); } }
function stopTalk() { if (talk !== 'on') return; talk = 'wait'; drawTalk(); $('find').focus(); post('do', { what: 'talk', name: 'stop' }); clearTimeout(heard1); heard1 = setTimeout(() => { const how = startTalk.how; endTalk(); if (how !== 'here') deaf.add(how);
  const next = talkers()[0]; reply(how === 'here' ? 'Nothing was written' : how === 'quick' ? 'Nothing was written. In Claude, open Settings, Desktop app, Quick write and turn on dictating anywhere' + (next ? '. Speak uses Handy until then' : '') : 'Handy wrote nothing. It may still be loading its speech model'); }, 9000); }
function endTalk() { clearTimeout(heard1); talk = ''; drawTalk(); }
function dropTalk() { if (talk === 'on') post('do', { what: 'talk', name: 'cancel' }); if (talk) endTalk(); }
$('talk').addEventListener('mousedown', e => e.preventDefault());   // the cursor stays in the box
$('talk').addEventListener('click', e => { e.stopPropagation(); talk === 'on' ? stopTalk() : startTalk(); });
$('find').addEventListener('input', () => { if (talk && $('find').value !== talkBefore) { if (talk === 'wait') { deaf.delete(startTalk.how); endTalk(); } } });

/* ---------- files ---------- */
let dir = null, dirError = '', chosen = new Set(), held = null, sortBy = 'time', filter = '', naming = '', lastPick = '';
const size = b => b < 1024 ? b + ' B' : b < 2 ** 20 ? Math.round(b / 1024) + ' KB' : b < 2 ** 30 ? (b / 2 ** 20).toFixed(1) + ' MB' : gb(b);
const when = t => { const n = daysFrom(t), d = new Date(t); return n === 0 ? clock(t) : n === -1 ? 'Yesterday' : `${d.getDate()} ${MONTHS[d.getMonth()].slice(0, 3)}${d.getFullYear() === new Date(nowMs()).getFullYear() ? '' : ' ' + d.getFullYear()}`; };
let dirTurn = 0;
async function openDir(path = '') {
  const me = ++dirTurn, r = await fetch('files?dir=' + encodeURIComponent(path)).catch(() => null); if (me !== dirTurn) return;   // a later folder was asked for
  if (r?.ok) { const was = dir?.path; dir = await r.json(); dirError = ''; if (dir.path !== was) { chosen.clear(); filter = ''; naming = ''; } } else if (dir) return say((r && (await r.text()).trim()) || 'That didn’t happen'); else dirError = (r && (await r.text()).trim()) || GONE;
  if (S.view === 'area' && S.area === 'drive' && !S.hide) fillFiles(true);
}
async function fileJob(job, done, what) { const r = await post('files', job), half = +r.headers?.get('X-Undo'); if (!r.ok) { say((await r.text()).trim() || 'That didn’t happen'); if (half) part.did.files('the part that was done', half); } else if (done) await part.did.filed(r, done, what); if (dir) await openDir(dir.path); }
async function connectDrive(m) { await act(m.do, '', 'Connecting…'); if (S.view === 'area' && S.area === 'drive') await openDir(dir.path); }
/* what can be done with chosen files, the same for a button and for its key */
const hold = (what, names) => { held = { what, dir: dir.path, names }; post('files', { what: 'clip', dir: dir.path, names, to: what }).catch(() => {}); chosen.clear();   // other programs can paste them as well
  say(`${things(names.length)} ready. Go to a folder and choose ${what === 'copy' ? 'Copy here' : 'Move here'}`); fillFiles(true); };
const drop = () => { const h = held; held = null; fileJob({ ...h, to: dir.path }, `${things(h.names.length)} ${h.what === 'copy' ? 'copied' : 'moved'} here`); };
/* Duskgrass asks before it deletes. One short line in place of the buttons, the yes already under the keys: Delete, Enter. */
const askRecycle = names => { chosen = new Set(names); naming = 'recycle'; fillFiles(true); };
const recycle = names => { naming = ''; chosen.clear(); fileJob({ what: 'delete', dir: dir.path, names }, `${things(names.length)} in the Recycle Bin`); };
const putIn = (from, names, place) => { chosen.clear(); naming = ''; return fileJob({ what: 'move', dir: from, names, to: place.path }, `${things(names.length)} in ${place.name}`); };
const seen = () => dir.items.filter(x => x.name.toLowerCase().includes(filter.toLowerCase()));
function folderUp() { const p = dir.path.replace(/\\$/, '').split('\\'); if (p.length > 1) openDir(p.slice(0, -1).join('\\') + '\\'); }
let shifted = false; addEventListener('click', e => shifted = e.shiftKey, true);
addEventListener('mouseup', e => { if (e.button === 3 && S.view === 'area' && S.area === 'drive' && !S.hide && dir) { e.preventDefault(); folderUp(); } });
function fileKey(e) {
  if (S.view !== 'area' || S.area !== 'drive' || S.hide || !dir || naming || !$('asks').hidden) return false;
  const row = document.activeElement.closest?.('#open .file') || $('open').querySelector('.file.at'), at = row?.querySelector('.open')?.title, names = chosen.size ? [...chosen] : at ? [at] : [], k = e.key.toLowerCase();
  if (e.altKey && k === 'arrowup') { folderUp(); return true; }
  if (!e.ctrlKey) { if (!names.length) return false; if (k === 'delete') { askRecycle(names); return true; } if (k === 'f2' && names.length === 1) { chosen = new Set(names); naming = 'old'; fillFiles(true); return true; } return false; }
  if (k === 'a') { chosen = new Set(seen().map(x => x.name)); fillFiles(true); return true; }
  if (k === 'v') { if (held) drop(); else fileJob({ what: 'paste', dir: dir.path }, 'Pasted here'); return true; }   // what another program copied
  if ((k === 'c' || k === 'x') && names.length && !String(getSelection())) { hold(k === 'c' ? 'copy' : 'move', names); return true; }
  return false;
}
/* Esc goes back one step at a time: first out of what was begun, then out of what was chosen */
function fileStep() {
  if (S.area !== 'drive' || S.hide || !dir) return false;
  if (part.stopMaking()) ; else if (naming) naming = ''; else if (chosen.size) chosen.clear(); else if (held) held = null; else return false; fillFiles(true); return true;
}
/* dragged out of the list into another program: Windows carries the files, the same as from its own file windows */
async function dragOut(e, x) {
  e.preventDefault(); const names = chosen.has(x.name) ? [...chosen] : [x.name];
  const r = await post('drag', { dir: dir.path, names }).catch(() => null); dispatchEvent(new PointerEvent('pointercancel'));   // the drag took the release of the button
  if (r && !r.ok) say((await r.text()).trim() || 'That didn’t happen');
}
async function takeOut(d) {
  const there = dir.path.toLowerCase().startsWith(d.path.toLowerCase()); held = null; chosen.clear(); if (there) await openDir(dir.places[0].path);   // nothing of the drive stays open here
  say('Letting go of ' + d.name + '…'); const r = await post('eject', { dir: d.path }); say(r.ok ? d.name + ' can be pulled out now' : (await r.text()).trim() || 'That didn’t happen'); await openDir(dir.path);
}
/* to where these are, with them chosen, so that everything the page can do with them is at hand */
async function chooseThere(at, names, then = '', words = '') {
  go('area', 'drive'); await openDir(at); if (!dir || S.hide) return; const there = names.filter(n => dir.items.some(x => x.name === n)); if (!there.length) return;
  chosen = new Set(there); filter = ''; naming = then === 'put' ? 'put' : ''; if (then === 'make') part.startMaking(dir.path, there, words); fillFiles(true);
  [...$('open').querySelectorAll('.file .open')].find(b => b.title === there[0])?.scrollIntoView({ block: 'center' });
}
function writeNote(names) { chosen.clear(); go('glance'); const i = $('find'); i.value = `note About ${names.join(', ')}: `; i.focus(); i.setSelectionRange(i.value.length, i.value.length); drawFind(); }
/* the person's own places, to put files in */
let own = [], ownAt = 0;
let lists = [], listsAt = 0;
async function loadLists() { if (S.hide || Date.now() - listsAt < 5000) return; listsAt = Date.now(); const r = await fetch('lists').catch(() => null); const l = r?.ok && await r.json().catch(() => null); if (Array.isArray(l)) lists = l; }
const RULES = /^(?:(?:every .+?|daily) at \d.*[ ,].+|(?:at (?:start|startup|sign[- ]in)|when (?:duskgrass|the pc) starts)\b.+|when .+ mode (?:starts|is on|comes on)\b.+|(?:show )?(?:me )?my (?:rules|lists)\??|(?:remove|stop|delete|forget) rule \d+|what (?:did|have) my rules (?:do|done)\??|suggest (?:me )?(?:a )?rules?|(?:show )?(?:me )?my habits\??)$/i;
const LISTS = /^(?:(?:make|start|create|new) (?:me )?(?:a |an )?(?:new )?list\b.+|(?:what(?:'s| is) )?coming up.*|what(?:'s| is) linked to .+|what links to .+|undo (?:the |my )?(?:last )?list(?: change)?)$/i;
// words that name a list are only ours when the list is there
function ownWords(q) {
  if (RULES.test(q) || LISTS.test(q)) return true;
  const low = q.toLowerCase(), one = s => s.replace(/ies$/, 'y').replace(/s$/, '');
  const named = s => lists.some(l => one(l) === one(s.replace(/^(?:my|the) /, '').replace(/ list$/, '')));
  const m = /^(?:add to (.+?)\s*:|change .+ in (.+?)\s*:|(?:remove|delete) .+ from (.+)$|(?:remove|delete) (?:the |my )?list (.+)$|show (?:me )?(.+)$)/.exec(low);
  return !!m && named(m.slice(1).find(x => x));
}
async function loadOwn() { if (S.hide || Date.now() - ownAt < 3e5) return; ownAt = Date.now(); const r = await fetch('files?dir=').catch(() => null); const d = r?.ok && await r.json().catch(() => null); if (d) own = d.put || []; else ownAt = 0; }
async function newText(to) { const at = dir.path, had = dir.items.some(x => x.name === to); await fileJob({ what: 'text', dir: at, to }, 'New text ' + to); const x = dir.items.find(x => x.name === to); if (!had && x && dir.path === at) { part.look(at, x); part.edit(at, x); } }
const things = n => n === 1 ? '1 item' : n + ' items';
function fillFiles(force) {
  if (!force && !S.hide && $('open').querySelector('.filepage')) return;   // a repaint must not take away what is being typed or chosen
  const go1 = [el('div', 'title filepage', 'Files'), button('quiet back', 'Back', () => go('glance'))];
  if (S.hide || !dir) { $('open').replaceChildren(...go1, el('div', 'under', S.hide ? 'Details are hidden' : dirError || 'Reading…')); return retry($('open'), !S.hide && dirError, () => openDir()); }
  const parts = dir.path.split('\\').filter(Boolean), crumbs = el('div', 'under crumbs', null, ...parts.map((p, i) => button('', p, () => openDir(parts.slice(0, i + 1).join('\\') + '\\'))));
  const home = dir.places.filter(p => (dir.path + '\\').toLowerCase().startsWith(p.path.replace(/\\$/, '').toLowerCase() + '\\')).sort((a, b) => b.path.length - a.path.length)[0];
  const side = el('nav', 'places', null, ...dir.places.map(p => button(p === home ? 'on' : '', p.name, () => openDir(p.path))), ...part.places(), ...(dir.out || []).map(d => button('', 'Take out ' + d.name, () => takeOut(d))), ...(dir.missing || []).map(m => button('', `Connect ${m.name.replace(/^The /, 'the ')}`, () => connectDrive(m))), !S.state?.drive && button('', 'Start Google Drive', () => act('app', 'Google Drive', 'Starting Google Drive')));
  const all = dir.items.filter(x => x.name.toLowerCase().includes(filter.toLowerCase())).sort((a, b) => !!b.folder - !!a.folder || (sortBy === 'time' ? b.time - a.time : sortBy === 'size' ? b.size - a.size : 0) || a.name.localeCompare(b.name, undefined, { numeric: true }));
  let making, renames; const names = [...chosen], tools = el('div', 'buttons'), put1 = (...l) => tools.append(...l.filter(Boolean));
  if (naming === 'many') {
    renames = renaming({ el, button })(all.filter(x => chosen.has(x.name)), (from, tos) => { naming = ''; chosen.clear(); fileJob({ what: 'renames', dir: dir.path, names: from, tos }, `${from.length} items renamed`); }, () => { naming = ''; fillFiles(true); });
    put1(...renames.tools);
  } else if (naming === 'put') {
    put1(el('span', '', things(names.length) + ', put in'), ...(dir.put || []).map(p => button('btn', p.name + (p.cloud ? ', in Google Drive' : ''), () => putIn(dir.path, names, p))), button('btn', 'Cancel', () => { naming = ''; fillFiles(true); }));
  } else if (naming === 'recycle') {
    const yes = button('btn main', 'Move to Recycle Bin', () => recycle(names));
    put1(el('span', '', `Put ${names.length === 1 ? names[0] : things(names.length)} in the Recycle Bin? Undo brings ${names.length === 1 ? 'it' : 'them'} back`), yes, button('btn', 'Keep', () => { naming = ''; fillFiles(true); }));
    setTimeout(() => yes.focus());
  } else if (naming) {
    const i = el('input', 'name'); i.value = naming === 'old' ? names[0] : ''; i.placeholder = naming === 'text' ? 'Name of the new text' : 'Name of the new folder'; i.setAttribute('aria-label', 'Name');
    const end = ok => { let to = i.value.trim(); const what = naming; naming = ''; if (ok && to && what === 'text') { if (!/\.\w+$/.test(to)) to += '.txt'; return newText(to); } if (ok && to && to !== names[0]) { chosen.clear(); what === 'new' ? fileJob({ what, dir: dir.path, to }, 'New folder ' + to) : fileJob({ what: 'rename', dir: dir.path, names, to }, `${names[0]} is now ${to}`); } else fillFiles(true); };
    i.addEventListener('keydown', e => { e.stopPropagation(); if (e.key === 'Enter') end(true); if (e.key === 'Escape') end(false); }); put1(i, button('btn main', naming === 'new' ? 'Make folder' : naming === 'text' ? 'Start writing' : 'Rename', () => end(true)), button('btn', 'Cancel', () => end(false)));
    setTimeout(() => { i.focus(); const dot = i.value.lastIndexOf('.'); i.setSelectionRange(0, dot > 0 ? dot : i.value.length); });
  } else if (names.length && (making = part.maker(dir.path, names, () => fillFiles(true), () => { chosen.clear(); fillFiles(true); }))) {
    put1(el('span', '', things(names.length)), ...making);
  } else if (names.length) {
    put1(el('span', '', things(names.length)), button('btn', 'Copy', () => hold('copy', names)), button('btn', 'Move', () => hold('move', names)), dir.put?.some(p => p.path !== dir.path) && button('btn', 'Put in…', () => { naming = 'put'; fillFiles(true); }), button('btn', 'Rename', () => { naming = names.length === 1 ? 'old' : 'many'; fillFiles(true); }), button('btn', 'To the Recycle Bin', () => askRecycle(names)), button('btn', aiNow('jobs')?.cloud === false ? 'Give to the AI on this PC' : 'Give to Claude', () => claude.withFiles(dir.path, names)), ...part.tools(dir.path, names, () => { chosen.clear(); fillFiles(true); }, () => fillFiles(true)), button('btn', 'Choose none', () => { chosen.clear(); fillFiles(true); }));
  } else {
    const f = el('input', 'name'); f.value = filter; f.placeholder = 'Filter this folder'; f.setAttribute('aria-label', 'Filter this folder'); f.addEventListener('input', () => { filter = f.value; fillFiles(true); const n = $('open').querySelector('.name'); n.focus(); n.setSelectionRange(filter.length, filter.length); });
    put1(f, held && button('btn main', `${held.what === 'copy' ? 'Copy' : 'Move'} ${things(held.names.length)} here`, drop) , held && button('btn', 'Cancel', () => { held = null; fillFiles(true); }) ,
      dir.undo && button('btn undo', dir.undo, () => part.did.undoFile(dir.undoId)), button('btn', 'New folder', () => { naming = 'new'; fillFiles(true); }), button('btn', 'New text', () => { naming = 'text'; fillFiles(true); }), button('btn', 'Terminal here', () => part.terminal('here', dir.path)), button('btn', 'File window', () => { say('Opening a Windows file window'); fileJob({ what: 'show', dir: dir.path }); }));
  }
  const head = el('div', 'file head', null, el('span'), ...[['name', 'Name'], ['time', 'Changed'], ['size', 'Size']].map(([id, n]) => button(sortBy === id ? 'on' : '', n, () => { sortBy = id; fillFiles(true); })));
  const list = el('div', 'files', null, ...all.slice(0, 600).map(x => {
    const on = chosen.has(x.name), pick = button('pick' + (on ? ' on' : ''), null, () => { const from = shifted ? all.findIndex(y => y.name === lastPick) : -1, to = all.indexOf(x); if (from >= 0) all.slice(Math.min(from, to), Math.max(from, to) + 1).forEach(y => chosen.add(y.name)); else on ? chosen.delete(x.name) : chosen.add(x.name); lastPick = x.name; naming = ''; fillFiles(true); }); pick.setAttribute('role', 'checkbox'); pick.setAttribute('aria-checked', on); pick.setAttribute('aria-label', 'Choose ' + x.name);
    const b = button('open', x.name, () => x.folder ? openDir(dir.path.replace(/\\$/, '') + '\\' + x.name) : part.look(dir.path, x));
    b.title = x.name; b.prepend(fileIcon(x.name, x.folder)); b.draggable = true; b.addEventListener('dragstart', e => dragOut(e, x)); return el('div', 'file' + (on ? ' on' : '') + (x.folder ? ' folder' : ''), null, pick, b, el('span', '', when(x.time)), el('span', '', x.folder ? 'Folder' : size(x.size))); }),
    !all.length && el('div', 'row', filter ? 'Nothing here has that in its name' : 'This folder is empty'), (dir.cut || all.length > 600) && el('div', 'quiet note', 'Only the first ' + Math.min(all.length, 600) + ' are shown. Filter to find the rest'));
  const y = $('open').querySelector('.files')?.scrollTop || 0, same = $('open').dataset.dir === dir.path; $('open').dataset.dir = dir.path;
  $('open').replaceChildren(...go1, crumbs, side, tools, ...(renames ? [renames.rows] : [head, list])); tools.classList.add('filetools'); if (same) list.scrollTop = y; part.files(dir, all.slice(0, 600));
}
/* ---------- the one settings page ---------- */
/* What is plugged in (package part): each part says what it touches, and switches here. */
let plugged = null;
async function loadParts() { const r = await fetch('parts').catch(() => null); plugged = r?.status === 200 ? await r.json().catch(() => null) : null; if (S.area === 'settings') fillSettings(); }
function partRows() {
  const l = (plugged?.list || []).filter(p => !p.fixed);
  return [...l.map(p => flip(p.name, p.on ? p.touches.join(' · ').replace(/^./, c => c.toUpperCase()) || 'Touches nothing outside Duskgrass' : 'Off', p.on, async () => { const r = await post('parts/use', { id: p.id, on: !p.on }); if (!r.ok) say((await r.text()).trim() || 'That didn’t happen'); loadParts(); })),
    ...(plugged?.refused || []).map(f => row(f.file + ' was not plugged in', f.why))];
}
async function setOption(what, name, after) { const r = await post('set', { what, name }); if (r.ok) after?.(); else say((await r.text()).trim() || 'That didn’t happen'); if (S.area === 'settings') fillSettings(); }
const flip = (title, note, on, run) => { const b = button('switch' + (on ? ' on' : ''), null, run); b.setAttribute('role', 'switch'); b.setAttribute('aria-checked', on); b.setAttribute('aria-label', title); return el('div', 'row gear', null, el('div', '', title, el('small', '', note)), b); };
const choices = (title, note, list, now, run) => el('div', 'row', title, el('small', '', note), el('div', 'choices', null, ...list.map(([value, name]) => { const b = button(value === now ? 'on' : '', name, () => run(value)); b.setAttribute('aria-pressed', value === now); return b; })));
const at = t => { const [h, m] = t.split(':').map(Number); return clock(new Date(nowMs()).setHours(h, m, 0, 0)); };
function fillSettings() {
  const o = S.state?.options || {}, left = [], right = [];
  if (S.state?.base === 'linux') {   // Duskgrass as its own system: only what it can set there so far
    left.push(flip('Hide details', S.hide ? 'Names, numbers and events are hidden' : 'Names, numbers and events are shown', S.hide, () => $('hide').click()));
    left.push(row('Earlier versions of my files', o.versions ? 'Each save in the shared folders leaves a copy' : 'Off. Turned on from Go back', () => go('area', 'goback')));
    left.push(row('Network check', 'Why it is slow, whether it is safe, speed', () => go('area', 'netcheck')));
    return $('open').replaceChildren(el('div', 'title', 'Settings'), el('div', 'under', 'For Duskgrass and everything it runs'), el('div', 'left cardlist setlist', null, ...left), button('quiet back', 'Back', back));
  }
  left.push(flip('Start with Windows', o.start ? (S.state?.capture ? 'From sign-in, together with the capture box' : 'The OS is up from sign-in') : 'Duskgrass opens only when you open it', !!o.start, () => setOption('start', o.start ? 'off' : 'on', () => { o.start = !o.start; })));
  left.push(flip('Hide details', S.hide ? 'Names, numbers and events are hidden' : 'Names, numbers and events are shown', S.hide, () => $('hide').click()));
  left.push(flip('Duskgrass bar', o.bar ? 'In place of the Windows taskbar' : 'The Windows taskbar is shown', !!o.bar, () => setOption('bar', o.bar ? 'off' : 'on', () => { o.bar = !o.bar; })));
  if (o.bar) left.push(flip('Small icons on the bar', o.tray ? 'Other programs show theirs there' : 'Under More, on the Windows taskbar', !!o.tray, () => setOption('tray', o.tray ? 'off' : 'on', () => { o.tray = !o.tray; })));
  if (o.canStart) left.push(flip('Start key opens Duskgrass', o.startKey ? 'In place of the Windows Start menu' : 'The Windows Start menu opens', !!o.startKey, () => setOption('startKey', o.startKey ? 'off' : 'on', () => { o.startKey = !o.startKey; })));
  // both act only where Duskgrass is the desktop, and a switch that seems to do nothing needs its reason beside it
  if (S.state?.trial && (o.bar || o.startKey)) left.push(el('div', 'needstart', null, el('small', '', 'The bar and the Start key are not running in this window'), button('btn', 'Start them now', () => setOption(o.bar ? 'bar' : 'startKey', 'on'))));
  left.push(flip('Open files here', o.files ? 'Under Open with in Windows, for pictures, video, music, PDFs, tables, text and archives' : 'Windows opens them in its own programs', !!o.files, () => setOption('files', o.files ? 'off' : 'on', () => { o.files = !o.files; })));
  if (o.files) left.push(button('btn', 'Choose what opens here', () => setOption('files', 'choose')));
  if (o.newer) left.push(row('Duskgrass ' + o.newer + ' is out', 'Open the download page. Nothing is downloaded until you choose it there', () => act('release', '', 'Opening the download page')));
  if (o.updates) left.push(flip('New versions', o.noUpdates ? 'Off, it never looks' : 'Once a day it asks GitHub whether there is one. Nothing about this PC is sent', !o.noUpdates, () => setOption('updates', o.noUpdates ? 'on' : 'off', () => { o.noUpdates = !o.noUpdates; paint(); })));
  left.push(flip('Fill in missing details', o.details ? 'Game numbers, ISBNs and titles from your music, books and films go to Wikidata, MusicBrainz, the Cover Art Archive and Open Library. A list of parts is fetched whole' : 'Off, nothing is sent. What was fetched is removed', !!o.details, () => setOption('details', o.details ? 'off' : 'on', () => { o.details = !o.details; paint(); })));
  left.push(flip('Offers of help', o.noOffers ? 'Off, it only speaks when asked' : 'A line under Waiting when a program hangs or a disk fills up', !o.noOffers, () => setOption('offers', o.noOffers ? 'on' : 'off', () => { o.noOffers = !o.noOffers; paint(); })));
  left.push(flip('Small surprises', o.plain ? 'Off, the field stays plain' : 'The moon, fireflies and other things you’ll come across', !o.plain, () => setOption('plain', o.plain ? 'off' : 'on', () => { o.plain = !o.plain; paint(); })));
  left.push(el('div', 'row', 'What is kept about you', el('small', '', 'All of it stays on this PC')), ...kept.map(keptRow));
  if (o.key) left.push(row('Open from any app', o.key + ', except in full-screen games'));
  if (S.state?.devices) left.push(row('Devices', 'Key lights, mouse and headphone adapter', () => go('area', 'devices')));
  if (o.canSet) right.push(choices('Evening wind-down', o.wind ? `Asks at ${at(o.wind)}, then dims and warms the screen${o.later ? '. Later moves it to ' + at(o.later) : ''}` : 'Off', [['off', 'Off'], ...['17:00', '18:00', '19:00', '20:00', '21:00'].map(t => [t, at(t)])], o.wind || 'off', v => { say(v === 'off' ? 'Turning the wind-down off' : 'Moving the wind-down to ' + at(v)); setOption('wind', v, () => { o.wind = v === 'off' ? '' : v; }); }));
  right.push(row('Keys for each app', 'What Alt and a letter do where you are', () => go('area', 'keys')));
  right.push(row('Sound and network', 'Volume, outputs and Wi-Fi', () => go('area', 'sound')), ...part.more.settings());
  if (!S.hide && plugged?.list) right.push(el('div', 'row', 'Parts', el('small', '', 'Switch any of them off, at once')), ...partRows());
  if (S.state?.capture) right.push(row('Capture box', 'Ctrl + Alt + C, from anywhere', () => act('capture', '', 'Opening the capture box')));
  const ys = [...$('open').querySelectorAll('.setlist')].map(x => x.scrollTop);
  $('open').replaceChildren(el('div', 'title', 'Settings'), el('div', 'under', 'For Duskgrass and everything it runs'), el('div', 'left cardlist setlist', null, ...left), el('div', 'right cardlist setlist', null, ...right), button('quiet back', 'Back', back));
  $('open').querySelectorAll('.setlist').forEach((x, i) => { x.scrollTop = ys[i] || 0; });
}
/* Each record Duskgrass keeps about the person, as in keptRecords in the helper: its name there, what it is called, and
   what it says while on and while off. Each can be switched off and cleared here. */
const kept = [
  ['learn', 'Learns how you work', 'Offers what you are likely to open next, and remembers your words', 'Off, nothing is learned'],
  ['year', 'Your year', 'How long you were here each day and what you finished, on this PC for a year', 'Off, no day is written down'],
  ['slowed', 'What slowed the PC', 'Which programs were behind a slow time', 'Off, slow times are not written down'],
  ['changed', 'What changed on this PC', 'Settings, devices, programs, drivers, Windows itself, default printer and sound, and DNS', 'Off, changes are not noted'],
  ['history', 'Record of changes', 'Updates, file steps and the old text of edited files, so you can go back, also after a restart', 'Off, updates can’t be taken back and Undo is lost at a restart'],
  ['versions', 'Earlier versions of your files', 'Copies kept on this PC once you turn it on under Go back', 'Off, no copies are made'],
  ['misses', 'Missed requests', 'What you asked for that could not be done', 'Off, nothing is put on the list'],
  ['waiting', 'Reminders and what waits', 'Your reminders, timed sessions and what you ticked off', 'Off, no new reminder or timed session'],
  ['health', 'Timings and errors', 'How long things took, which pages were used and what went wrong. Nothing about you', 'Off, faults are not written down'],
  ['spent', 'What the AIs used', 'How often each answered and the tokens it took. No words', 'Off, nothing is counted'],
  ['study', 'Study progress', 'Topics a plugged-in AI teaches you, and when to ask again', 'Off, no progress is kept'],
  ['library', 'Library', 'When you opened something from it, to offer it again', 'Off, only Steam’s own last-played times show'],
  ['tests', 'Corrected requests', 'What you asked for, when you said no or took it back and chose to keep it as a test', 'Off, keeping is not offered']];
function keptRow([id, title, onNote, offNote]) {
  const o = S.state?.options || {}, flag = 'no' + id[0].toUpperCase() + id.slice(1), off = !!o[flag];
  const r = flip(title, off ? offNote : id === 'spent' && o.spent && !S.hide ? 'This week: ' + o.spent : onNote, !off, () => setOption(id, off ? 'on' : 'off', () => { o[flag] = !off; }));
  if (!S.hide) { const c = button('btn', 'Clear', async () => { const a = await post('kept/clear', { name: id }); if (!a.ok) say((await a.text()).trim() || 'That didn’t happen'); }); c.setAttribute('aria-label', 'Clear ' + title); r.lastChild.before(c); }
  return r;
}
/* The keys of each kind of app, as binds in the helper has them. */
let binds = null, bindSet = '', bindsError = '';
async function loadBinds() { const r = await fetch('binds').catch(() => null); binds = r?.ok ? await r.json() : null; bindsError = binds ? '' : await failed(r); bindSet = binds?.last || binds?.sets[0]?.name || ''; if (S.area === 'keys') fillKeys(); }
function fillKeys() {
  const top = [el('div', 'title', 'Keys for each app'), button('quiet back', 'Back', back)];
  if (!binds) { $('open').replaceChildren(...top, el('div', 'under', bindsError || 'Reading…')); return retry($('open'), bindsError, loadBinds); }
  const s = binds.sets.find(s => s.name === bindSet) || binds.sets[0], left = [], right = [];
  left.push(flip('Keys that follow the app', binds.bad || (binds.on ? 'Hold Alt; your left hand does the rest' : 'Every app keeps only its own keys'), binds.on, async () => { const r = await post('set', { what: 'binds', name: binds.on ? 'off' : 'on' }); if (r.ok) binds.on = !binds.on; else say((await r.text()).trim() || 'That didn’t happen'); if (S.area === 'keys') fillKeys(); }));
  left.push(choices('Shown here', 'The same key does the same kind of thing everywhere', binds.sets.map(s => [s.name, s.name]), s.name, v => { bindSet = v; fillKeys(); }));
  left.push(row('In games', 'All of these are off, and each game uses its own'));
  if (S.state?.taken?.length) left.push(el('div', 'row', 'Keys Duskgrass could not take', el('small', 'need', S.state.taken.join(', ') + '. Another program or Windows has them')));
  for (const k of s.keys) right.push(el('div', 'row bind', null, el('kbd', '', k.press.replace('+', ' + ')), el('span', '', k.does), k.taken ? el('small', 'need', 'Another program has this key') : ''));
  $('open').replaceChildren(...top, el('div', 'under', 'They change by themselves with the app you use'), el('div', 'left', null, ...left), el('div', 'right bindlist', null, ...right));
}
const PICTURES = { 359550: 'siege', 730: 'cs2', 238960: 'poe', 2694490: 'poe2' }, ORDER = ['359550', '730', '238960', '2694490'];
let gamesKey = '';
function fillGames() {
  const rank = g => (ORDER.indexOf(g.id) + 9) % 9, l = [...(S.state?.games || [])].sort((a, b) => rank(a) - rank(b)).slice(0, 5), key = JSON.stringify([l, S.hide, S.state?.warmup, S.state?.privacy?.vpn]);
  if (gamesKey === key) return; gamesKey = key;
  $('games').replaceChildren(...l.map((g, i) => {
    const big = i === 0, play = () => act('game', g.id, 'Opening ' + tidy(g.name)), siege = g.id === '359550' && S.state.warmup, words = el('div', 'words');
    if (!S.hide) { words.append(el('h2', '', tidy(g.name)), el('p', '', g.id === '359550' && S.state.privacy?.vpn ? 'Turn your VPN off before Siege' : siege ? 'Siege sound, game screen, local AI out of the way' : gb(g.size)));
      if (big) words.append(el('div', 'buttons', null, siege && button('btn main', 'Warm up and play', () => act('warmup', '', 'Warming up for Siege')), button('btn' + (siege ? '' : ' main'), siege ? 'Just play' : 'Play', play))); }
    const e = el('div', 'game' + (big ? ' big' : ''), null, !big && !S.hide && button('all', null, play), words), pic = PICTURES[g.id];
    e.querySelector('.all')?.setAttribute('aria-label', 'Play ' + tidy(g.name)); if (pic) e.style.backgroundImage = `url(${pic}.jpg)`; else { e.classList.add('tinted'); e.style.backgroundColor = `hsl(${330 + [...g.id].reduce((n, c) => n * 31 + c.charCodeAt(0), 7) * 37 % 90} 42% 30%)` /* warm, like the rest */; } return e;
  }), ...(S.hide ? [] : [button('quiet tolibrary', 'Library', () => go('area', 'library'))]), button('quiet back', 'Back', () => go('glance')));
}

/* the live map of this PC, there only while it is open: hills in the grass first, and from there every part and process
   as a page of its own inside this one */
const back = () => S.area === 'knowledge' && knowledge.back() ? null : S.area === 'card' && note1 ? (note1 = null, fillCard(true)) : go(...(S.area === 'map' || S.area === 'devices' ? S.from ? ['area', S.from] : ['glance'] : S.area === 'keys' ? ['area', 'settings'] : part.from[S.area] ? ['area', part.from[S.area]] : ['glance']));
function fillMap(on) {
  on &&= !S.hide; if (!on) S.mapFull = false;
  topo.show($('map'), on && !S.mapFull, { events: 'map/events', notes: 'kb/map', back, full: () => { S.mapFull = true; paint(); }, open: fromMap, walk: id => { part.walkTo(id); go('area', 'atlas'); }, marking: part.reports.marking, point: part.reports.point, world: () => go('area', 'world') });
  if (on && !S.mapFull) return;
  if (!on === !$('map').children.length) return;
  if (!on) return $('map').replaceChildren();
  const f = el('iframe'); f.title = 'PC map'; f.src = 'map/' + (DEMO ? 'index.html' : '') + '#' + zoom.toFixed(3);
  f.addEventListener('load', () => { f.contentWindow.focus(); for (const k of ['pointermove', 'pointerdown', 'wheel', 'keydown']) f.contentDocument.addEventListener(k, touched, { passive: true }); f.contentDocument.addEventListener('contextmenu', e => e.preventDefault()); });
  $('map').replaceChildren(f, button('quiet back', 'Back', mapBack));
}
const mapBack = () => { S.mapFull = false; paint(); };
/* what a hill opens: its notes, its drive or its program's window; false when there is nothing to open */
function fromMap(o) {
  if (o.kind === 'note') return go('area', 'knowledge', o.id), true;
  if (o.kind === 'drive') return go('area', 'drive'), openDir(o.path), true;
  const names = o.names.map(n => n.toLowerCase()), w = (S.windows || []).find(w => names.includes((w.app || '').toLowerCase()));
  if (w) act('window', w.id, '');
  return !!w;
}
addEventListener('message', e => { if (e.origin === location.origin && e.data === 'back' && S.area === 'map') mapBack(); });

const FRAMED = ['program', 'privacy', 'sound', 'devices', 'pc', 'server', 'business', 'personal', 'settings', 'keys', 'waiting', 'power', 'tune', 'mayuse', 'lighter', 'quiet', 'bluetooth', 'wifi', 'mixer', 'learned', 'missed', 'behind', 'ais', 'netcheck', 'report', 'doing', 'backup', 'moving', 'putback', 'you'];
const ZONE = Intl.DateTimeFormat().resolvedOptions().timeZone || '';
function paint() {
  const v = S.view, d = new Date(nowMs()), games = v === 'area' && S.area === 'games' && !!S.state?.games?.length, map = v === 'area' && S.area === 'map', timeline = v === 'area' && !games && !map && dates(S.area).length > 0;
  motion.digits($('clock'), (d.getHours() % 12 || 12) + ':' + String(d.getMinutes()).padStart(2, '0'));
  const kind = !S.state?.options?.plain, night = kind ? sky.dark(+d) : 0;
  $('date').replaceChildren(DAYS[d.getDay()] + ' ' + d.getDate() + ' ' + MONTHS[d.getMonth()], ...(night ? [sky.moon(+d)] : []));
  const time = kind ? sky.season(+d, ZONE) : { wind: 1, light: 1 }; field.season(time.wind, time.light);
  field.quiet(!kind); field.night(night, kind && (sky.fireflies(+d) || S.grass === 'night'));
  $('hide').textContent = S.hide ? 'Show details' : 'Hide details'; $('hide').setAttribute('aria-pressed', S.hide);
  document.body.className = games || map ? 'at-games away' : v === 'area' ? 'at-area away' : v === 'glance' ? 'at-glance away' : '';
  for (const [id, on] of [['glance', v === 'glance'], ['open', v === 'area' && !games && !map], ['games', games], ['map', map]]) { $(id).classList.toggle('on', on); $(id).inert = !on; }
  fillToday(); fillAreas(); fillWindows(); fillMap(map); if (v === 'area' && !map) games ? fillGames() : S.area === 'network' ? fillNet() : S.area === 'devices' ? fillDevices() : S.area === 'keys' ? fillKeys() : S.area === 'drive' ? fillFiles() : S.area === 'sound' ? fillLinks() : S.area === 'card' ? fillCard() : S.area === 'waiting' ? flow.fill() : S.area === 'claude' ? claude.fill() : S.area === 'found' ? search.fill() : S.area === 'knowledge' ? knowledge.fill() : part.pages[S.area] ? part.pages[S.area]() : S.area === 'away' ? ($('open').querySelector('.awaylist') && !S.hide || fillAway()) : S.area === 'settings' ? fillSettings() : fillOpen();
  part.paint();
  if (S.hide && v !== 'area') { $('open').replaceChildren(); $('games').replaceChildren(); gamesKey = ''; }
  if (S.hide || S.area !== 'away') { plan = planDone = null; planTurn++; }
  if (S.hide || S.area !== 'waiting') flow.forget();
  claude.paint(); server.paint(); hosting.paint();
  if (S.hide) { own = []; ownAt = 0; part.did.forget(); seenFiles = { q: '', list: [] }; card = told = note1 = null; more.forget(); asking = ''; knowledge.forget(); dir = held = null; chosen.clear(); filter = ''; delete $('open').dataset.dir; }
  if (S.hide || v !== 'area' || S.area !== 'network') { net = null; if (S.area !== 'network') field.set(NET, []); }   // nothing private stays behind, not even unseen
  const year = v === 'area' && S.area === 'year'; drawDay(); drawAreas(); if (timeline) drawDates(); const nets = v === 'area' && S.area === 'network' && !S.hide && !!net; if (nets) drawNet(); field.show(NET, nets);
  field.dim(v === 'glance' ? .36 : games ? 0 : v === 'area' && S.area === 'world' ? .16 : map ? S.mapFull ? .16 : .55 : .26); field.show(DAY, v !== 'area' || !games && !map && !timeline && !year && S.area !== 'world'); field.show(DATES, timeline || year && !S.hide); field.show(AREAS, false);   // the areas are a plain row now
  document.body.classList.toggle('grass', !!S.grass); $('stage').inert = !!S.grass; if (S.grass) { field.dim({ night: .22, words: .54 }[S.grass] ?? 1, S.grass === 'night'); for (const g of [DAY, AREAS, DATES, NET]) field.show(g, false); }
  // these pages take the first screen's shape, with the same box to ask in
  const framed = v === 'area' && FRAMED.includes(S.area), finder = $('finder'), home = framed && !timeline ? $('stage') : $('glance');   // a page with dates along the bottom keeps that room for them
  $('stage').classList.toggle('framed', framed); if (finder.parentNode !== home) home.append(finder);
  wayHome.hidden = v !== 'area' || S.area === 'games' || S.area === 'map';
  if (S.sys) for (const g of [DAY, AREAS, DATES, NET]) field.show(g, false);
  if (S.sys === 'first') { field.set(NET, [{ x: W * .72 * zoom, y: 1092 * zoom, h: 300 * zoom, lean: -.18, w: 4.5 * zoom, pale: 1, shade: 1, seed: .4, wind: .6 }]); field.show(NET, true); }   // the one blade there is on the first day
  relabel();
}
function relabel() {
  const inside = S.view === 'area', list = inside && (S.area === 'map' || S.area === 'world' || S.area === 'games' && !!S.state?.games?.length) ? [] : inside && S.area === 'year' ? part.year.labels() : inside && dates(S.area).length ? dateLabels() : dayLabels(), key = JSON.stringify(list);
  if (key !== labelled) { labelled = key; setLabels(list); }
}
let entering;
function go(view, area = '', at = '') {   // at is a place on that page, such as a note
  if (view === S.view && area === S.area) return at && area === 'knowledge' && !S.hide ? knowledge.fresh(at) : undefined;
  if (view !== 'glance') closeFind();
  if (area === 'map' || area === 'devices') S.from = S.area === 'settings' ? 'settings' : S.view === 'glance' ? '' : 'pc';
  if (view === 'area') { const o = $('open'); clearTimeout(entering); o.classList.remove('enter'); void o.offsetWidth; o.classList.add('enter'); entering = setTimeout(() => o.classList.remove('enter'), 900); }
  S.view = view; S.area = area; field.hot(-1); paint(); fresh(area, at);
  if (view === 'area') window.opened?.(area);
}
/* what a page reads when it is opened */
function fresh(area, at) {
  if (area === 'network' && !S.hide) loadNet(); if (area === 'devices') loadDevices(); if (area === 'keys') loadBinds(); if (area === 'settings' && !S.hide) loadParts(); if (area === 'waiting' && !S.hide) more.load(); if (area === 'sound') loadLinks(); if (area === 'knowledge' && !S.hide) knowledge.fresh(at); if (area === 'drive' && !S.hide) openDir(dir?.path); if (area === 'privacy' && !S.hide) { checks = []; guard = netGuard = watched = null; loadPrivacy(); loadGuard(); loadNetGuard(); loadWatch(); }
}

/* ---------- find, open or save ---------- */
const plain = q => q.toLowerCase().replace(/^(please )?(open|start|play|switch to|go to|show( me)?|launch|run) (the )?/, '').replace(/ (mode|please)$/, '');
/* what can be done at once, without the AI */
const cardOf = a => ({ name: a.name, kind: 'Pick up where you left off', run: () => openCard(a.id) });
function commands(q) {
  const t = q.toLowerCase().trim(), set = chain.level(t.replace(/[.!]+$/, ''));
  const address = q.trim().match(make.ADDRESS);
  if (address) return [{ name: address[3] ? 'Download it, then' + address[3].replace(/^ (?:(?:and|then) )+/i, ' ') : 'Download it', kind: 'Asks first', run: () => act('download', address[1], 'Looking at it…') }];
  if (/^undo(?: (?:it|that|this|the last(?: thing)?))?$/.test(t)) return [{ name: 'Undo', kind: S.hide ? 'The last thing you did' : part.did.top() || 'The last thing you did', run: () => part.did.undo() }];
  // said outright, it goes straight to the thing that does it, so a missing piece is named even with no AI set up
  const guest = !S.hide && (/^(?:please )?(start|stop) (?:the |my )?project (.+?)[.!]?$/i.exec(q.trim()) || /^(?:please )?(?:open|start) (.+?) (?:on|from) (?:my |the )?(phone)[.!]?$/i.exec(q.trim()) || /^(?:please )?(?:open|start) (.+?) (?:on|in) (android)[.!]?$/i.exec(q.trim()));
  if (guest) { const [, a, b] = guest, of = /^(start|stop)$/i.test(a) && !/^(phone|android)$/i.test(b), verb = of && a.toLowerCase();
    return [of ? { name: `${verb === 'stop' ? 'Stop' : 'Start'} the project ${b}`, kind: verb === 'stop' ? 'Project' : 'Asks first', run: () => act(verb === 'stop' ? 'project-stop' : 'project', b, verb === 'stop' ? 'Stopping ' + b : 'Looking at it…') }
      : { name: `Open ${a} on ${b.toLowerCase() === 'phone' ? 'your phone' : 'Android'}`, kind: b.toLowerCase() === 'phone' ? 'Phone' : 'Asks first', run: () => act(b.toLowerCase(), a, b.toLowerCase() === 'phone' ? `Opening ${a} on your phone` : 'Looking at it…') }]; }
  const last = !S.hide && !flow.matches(q).length && words.pickUp(q, S.state?.areas); if (last) return [...S.state.areas || []].sort((a, b) => (b.id === last) - (a.id === last) || !!b.last - !!a.last).slice(0, 5).map(cardOf);   // the one named, then the last one
  const away = !S.hide && words.putAway(q);   // “this” is the folder on the screen
  if (away) { const n = away === 'this' ? S.view === 'area' && S.area === 'drive' && /\\Desktop\\?$/i.test(dir?.path) ? 'desktop' : 'downloads' : away; return [{ name: `Put my ${n} away`, kind: 'Shows a list first', run: () => openAway(n) }]; }
  if (!S.hide && make.WORDS.test(t) && (make.OWN_SHOT.test(t) || make.SHOT.test(t) && !meant())) return [{ name: q.trim(), kind: 'Your newest screenshot', run: () => makeShot(q.trim()) }];
  if (make.LOCK.test(t) && !S.hide) { const m = meant(); return [{ name: /^(please )?(unlock|decrypt|remove|take off|delete)\b/.test(t) ? 'Remove the password' : 'Lock with a password', kind: m ? 'You type it next' : 'Choose the PDF on the Files page first', run: () => m ? chooseThere(m.dir, m.names, 'make', q.trim()) : say('Choose the PDF on the Files page first. The password is typed into the box it gives you') }]; }
  if (!S.hide && /^(please )?(forget|remove|delete) my signature[.!]?$/.test(t)) return [{ name: 'Forget my signature', kind: 'It goes to the Recycle Bin', run: () => makeShot('forget my signature') }];
  const these = meant(), into = these && make.PUT.exec(q.trim()), place = into && own.find(p => p.name.toLowerCase() === into[1].toLowerCase());
  if (place) return [{ name: `Put ${named(these.names)} in ${place.name}`, kind: place.cloud ? 'Google Drive uploads it' : 'Your place for it', run: () => putIn(these.dir, these.names, place) }];
  if (these && make.WORDS.test(t)) return [{ name: q.trim(), kind: chosen.size ? things(chosen.size) + ' chosen' : named(these.names), run: () => makeChosen(q.trim()) }];
  if (set) { const n = +set.name, [name, kind, said = name] = set.action === 'volume' ? [`Volume ${set.name}%`, 'Sound', `Volume ${n}%`] : set.action === 'mute' ? ['Mute', 'Sound', 'Sound off'] : set.action === 'unmute' ? ['Unmute', 'Sound', 'Sound on']
      : [set.name === 'brighter' ? 'Brighter' : set.name === 'dimmer' ? 'Dimmer' : `Screen ${n}%`, 'Screen']; return [{ name, kind, run: () => act(set.action, set.name, said) }]; }
  if (/^(?:(?:open )?(?:the |duskgrass )*browser|browse(?: the web)?)$/.test(t)) return [{ name: 'Browser', kind: 'Duskgrass’s own', run: () => act('browser', '', 'Opening the browser') }];
  if (/^(?:go )?touch(?: some)? grass$/.test(t)) return [{ name: 'Touch grass', kind: 'For one minute', run: touchGrass }];
  const up = /^(?:keep|stay)(?: (?:the |my )?(?:pc|computer))? awake(?: for (\d{1,4}) ?(m|h)\w*)?[.!]?$/.exec(t);
  if (up) { const n = up[1] ? +up[1] * (up[2] === 'h' ? 60 : 1) : 0; return [{ name: n ? `Stay awake for ${up[1]} ${up[2] === 'h' ? 'hours' : 'minutes'}` : 'Stay awake until I say', kind: 'The PC does not sleep by itself', run: () => act('awake', n ? String(n) : 'on', 'Staying awake') }]; }
  if (/^(?:show )?(?:me )?(?:the )?first evening$/.test(t)) return [{ name: 'The first evening', kind: 'What Duskgrass showed when it was new', run: () => sys.first() }];
  if (/^good ?night$/.test(t)) return [{ name: 'Good night', kind: 'The field goes dark until a key or a click', run: goodNight }];
  if (/^(?:show )?(?:me )?(?:my |the )?(?:last )?year$/.test(t)) return [{ name: 'Your year', kind: 'Every day a blade, everything finished a flower', run: () => go('area', 'year') }];
  const ended = q.trim().match(/^(?:i(?:['’]ve| have)? )?finished (?:with )?(\S.{1,119})$/i);
  if (ended && !S.hide && !S.state?.options?.noYear) return [{ name: `Finished: ${ended[1]}`, kind: 'A flower in your year', run: () => finished(ended[1]) }];
  const word = q.trim().match(/^write [“"']?(.{1,40}?)[”"']? (?:in|on|into) the (?:grass|field)[.!]?$/i);
  if (word) return [{ name: `Write “${word[1]}”`, kind: 'In the grass, until a key or a click', run: () => writeGrass(word[1]) }];
  if (/^(?:breathe|breathe with me|take a (?:deep )?breath)$/.test(t)) return [{ name: 'Breathe', kind: 'For one minute: in as the grass rises, out as it sinks', run: breathe }];
  return S.state?.options?.plain ? [] : eggs.typed(t, { field, say, writeGrass, now: nowMs(), zone: ZONE });
}
/* something finished away from here still gets its flower */
async function finished(text) { const r = await post('do', { what: 'finished', name: text }); if (!r.ok) return say((await r.text()).trim() || 'That didn’t happen'); flowers.open('typed ' + text); drawDay(); field.gust?.(); say('A flower for “' + text + '”'); part.year.again(); }
/* everything steps aside and only the field is left, for a minute or until a key or a click */
let resting = 0;
function touchGrass() { closeFind(); leaveGrass(); S.grass = true; paint(); field.gust?.(); clearTimeout(resting); resting = setTimeout(leaveGrass, 6e4); }
/* the last thing of the day: the light goes down slowly and stays down */
function goodNight() { closeFind(); clearTimeout(resting); S.grass = 'night'; paint(); say('Good night'); sys.today().then(t => { if (t && S.grass === 'night') say('Good night. ' + t); }); }
/* once, where Duskgrass has never been before */
const MET = 'duskgrass-met';
function meet() { remember(); if (!S.state?.first) return; try { if (localStorage.getItem(MET)) return; localStorage.setItem(MET, '1'); } catch { return; } sys.first(); }
/* once on a day that has a year behind it */
let remembered = '';
async function remember() {
  const o = S.state?.options, day = new Date(nowMs()).toDateString(); if (!o || o.plain || o.noYear || S.hide || S.grass || document.hidden || remembered === day) return; remembered = day;
  try { if (localStorage.getItem('duskgrass-remembered') === day) return; const line = eggs.yearAgo((await (await fetch('year')).json()).days, nowMs()); if (line && !S.hide && !S.grass) { localStorage.setItem('duskgrass-remembered', day); say(line); } } catch { /* nothing to remember */ }
}
/* a few words written by the wind; and a minute at the pace of a slow breath */
function writeGrass(text) { closeFind(); S.grass = 'words'; paint(); field.write(text); clearTimeout(resting); resting = setTimeout(leaveGrass, 2e4); }
function breathe() { closeFind(); S.grass = 'breath'; paint(); field.breathe(true); clearTimeout(resting); resting = setTimeout(leaveGrass, 6e4); }
function leaveGrass() { if (!S.grass) return; clearTimeout(resting); S.grass = false; field.write(''); field.breathe(false); paint(); }
for (const k of ['keydown', 'pointerdown']) addEventListener(k, e => { if (S.grass) { e.preventDefault(); e.stopImmediatePropagation(); leaveGrass(); touched(); } }, true);
/* what is chosen on the Files page goes with a request, for "these" and "them" */
const meant = () => S.hide ? null : dir && chosen.size ? { dir: dir.path, names: [...chosen] } : part.did.last();   // or else what was made or downloaded a moment ago
const named = l => l.length === 1 ? l[0] : things(l.length);
const picked = words => { const m = meant(); return post('make', { dir: m?.dir || '', names: m?.names || [], words }); };
async function makeShot(words) { const bad = await part.make('', [], words); reply(bad); if (!bad && words === 'forget my signature') say('Your signature is in the Recycle Bin'); }
async function makeChosen(words) { const m = meant(); if (m) reply(await part.make(m.dir, m.names, words)); }
let asked = 0, asking1 = null;   // the request the AI is working on, so it can be given up
/* one Stop for whatever is being done: the AI is let go, which ends its request, and no further step starts */
function stopAll() {
  const thinking = !!asking1; if (thinking) { asked++; asking1.abort(); asking1 = null; }
  const steps = chain.stop(); if (thinking && !steps) reply('Stopped');
  return thinking || steps;
}
async function askField(q, from) {
  const me = ++asked; panel.forget(); const who = aiNow('box'), thinking = who?.cloud ? `Asking ${who.name}, in the cloud…` : 'Thinking…'; reply(thinking);
  if (!S.hide) await picked(''); if (me !== asked) return;
  const mine = asking1 = new AbortController(), r = await post('ask', { name: q, from }, mine.signal); if (asking1 === mine) asking1 = null; if (me !== asked) return;
  if (!r.ok) { const why = (await r.text()).trim() || 'That didn’t happen'; return lesson ? teach({ say: why + '\n\n' + lesson, going: true }) : reply(why); }
  if (!r.json) return reply('');
  const a = await r.json(); if (a.action === 'page') { reply(''); if ([...AREAS_LIST.map(x => x.id), 'devices', 'settings', 'keys', 'map', 'waiting', 'claude', 'knowledge', ...Object.keys(part.pages)].includes(a.name)) return go('area', a.name); }
  if (a.action === 'steps') return chain.show(a.id);
  if (a.action === 'show') return panel.show(a.id);
  if (a.action === 'lesson') return teach(a);
  reply(a.say);
}
/* a lesson keeps its question on the screen while the answer is typed, and what is typed goes to it */
let lesson = '';
function teach(a) { lesson = ''; reply(a.say); $('reply').classList.add('lesson'); if (a.going) { lesson = a.say; $('find').focus(); } }
async function note(text, here) {   // words that could not be saved go back into the box
  const c = clip, full = c?.line ? text.replace(c.line, () => c.text) : text;
  const r = await post('note', { text: full, picture: c?.picture, here: !!here });
  if (r.ok && c && clip === c) { dropClip(); drawFind(); }
  if (r.ok) return say(here ? 'Saved on this PC' : 'Saved to your notes');
  say((await r.text()).trim() || 'Not saved'); if (!$('find').value) { $('find').value = 'note ' + text; drawFind(); $('find').focus(); }
}
/* what was pasted into the box: a picture, or text of several lines, which one line can't show */
let clip = null;
function dropClip() { clip = null; $('clip')?.remove(); }
$('find').addEventListener('paste', async e => {
  const f = [...e.clipboardData.files].find(f => f.type.startsWith('image/')), t = e.clipboardData.getData('text');
  if (f) { e.preventDefault(); const b = await createImageBitmap(f), c = el('canvas'); c.width = b.width; c.height = b.height; c.getContext('2d').drawImage(b, 0, 0); dropClip(); clip = { picture: c.toDataURL('image/png').split(',')[1] }; const i = el('img'); i.src = c.toDataURL('image/jpeg', .7); i.alt = 'Picture to save'; const box = button('', null, () => { dropClip(); drawFind(); }, i, el('span', '', 'Take out')); box.id = 'clip'; $('finder').append(box); drawFind(); }
  else if (/\n/.test(t.trim())) { dropClip(); clip = { text: t, line: t.replace(/[\r\n]+/g, '').trim() }; }
});
function isWaitWords(text) { return text === 'Thinking…' || /^Asking .+, in the cloud…$/.test(text); }
function reply(text) { if (lesson && !isWaitWords(text)) { lesson = ''; post('lesson/stop', {}); }   // something else took its place
  $('reply').classList.remove('lesson'); $('reply').textContent = text; $('reply').classList.toggle('wait', isWaitWords(text)); $('reply').classList.toggle('on', !!text); }
const FILES = /^(?:txt|md|pdf|docx?|xlsx?|pptx?|csv|jpe?g|png|gif|webp|svg|mp[34]|mkv|mov|wav|flac|zip|rar|7z|exe|msi|bat|cmd|ps1|lnk|html?|css|js|ts|go|py|json|ya?ml|toml|ini|log|psd|iso)$/i;   // endings of files, not of addresses
const askedOf = () => { const p = aiNow('box'); return !p || p.name === 'local' && !p.cloud ? 'AI on this PC' : p.cloud ? p.name + ' · leaves this PC' : p.name + ' · on this PC'; };
function matches(q) {
  const out = [], add = (name, kind, run) => out.push({ name, kind, run }), st = S.state || {};
  const taken = new Set((st.apps || []).map(a => a.toLowerCase()));
  for (const m of st.modes || []) add(m.name, 'Mode', () => act('mode', m.name, m.name + ' mode is starting'));
  for (const a of st.apps || []) add(a, 'App', () => act('app', a, 'Opening ' + a));
  for (const a of installed) if (!taken.has(a.toLowerCase())) add(a, 'App', () => act('app', a, 'Opening ' + a));
  if (!S.hide) { if (st.warmup) add('Warm up and play Siege', 'Game', () => act('warmup', '', 'Warming up for Siege')); for (const g of st.games || []) add(tidy(g.name), 'Game', () => act('game', g.id, 'Opening ' + tidy(g.name))); }
  const said = plain(q).trim().toLowerCase(), mine = S.hide || said.length < 2 ? [] : (st.areas || []).filter(a => [a.name, a.id, ...(a.words || [])].some(w => w.toLowerCase() === said || said.length > 2 && w.toLowerCase().startsWith(said)));
  for (const a of AREAS_LIST) if (fed(a.id)) add(a.name, 'Area', () => go('area', a.id));
  // the pages of the parts, so each can be reached by its name with no AI
  for (const [n, p, own] of [['Go back', 'goback'], ['Map of everything', 'atlas', 1], ['Programs', 'programs'], ['What is running', 'running'], ['Terminal', 'terminal', 1], ['Recycle Bin', 'bin', 1], ['Copied', 'copied', 1], ['Screen and power', 'power'], ['Everyday settings', 'tune'], ['Mouse speed', 'tune'], ['Dark or light', 'tune'], ['Time zone', 'tune'], ['Camera and mic', 'mayuse', 1], ['AI access', 'ais'], ['A lighter PC', 'lighter'], ['Quiet times', 'quiet'], ['Bluetooth', 'bluetooth', 1], ['Wi-Fi: join a network', 'wifi', 1], ['Program volumes', 'mixer', 1], ['Your digital profile', 'you', 1], ['Snags and misses', 'missed'], ['What it has learned', 'learned'], ['Behind Duskgrass', 'behind'], ['Your calendars', 'calendars', 1], ['Your year', 'year', 1]])
    if (!(own && S.hide) && part.pages[p]) add(n, 'Duskgrass', () => go('area', p));
  if (!S.hide) { for (const n of needs()) add(n.title, 'Needs you', () => go('area', n.area)); for (const e of events().slice(0, 12)) add(e.title, dayName(Date.parse(e.start)), () => go('area', e.area)); }
  if (st.brief && !S.hide) add('Morning brief', 'Today', () => { go('area', 'waiting'); more.readBrief(); });
  if (!S.hide) for (const n of ['Downloads', 'Desktop']) add('Put my ' + n.toLowerCase() + ' away', 'Shows a list first', () => openAway(n.toLowerCase()));
  add('Waiting on you', 'Notifications, reminders, what isn’t working', () => go('area', 'waiting')); if (st.talk?.length) add('Speak', 'Instead of typing', startTalk);
  const key = k => st.taken?.includes(k) ? 'Another program has its key' : k;
  add('Screenshot: a part of the screen', key('Win + Alt + A'), () => act('grab', '', '')); add('Copy words from the screen', key('Win + Alt + X'), () => act('grab-words', '', ''));
  add('Sound and network', 'This PC', () => go('area', 'sound'));
  if (!S.hide) add('What fills the disk', 'This PC', () => go('area', 'space'));
  if (!S.hide) add('Network check: why is the internet slow', 'This PC', () => go('area', 'netcheck'));
  if (!S.hide) add('Window layouts', 'This PC', () => go('area', 'layouts'));
  if (!S.hide) add('Library', 'Games and apps', () => go('area', 'library'));
  add('Settings', 'Duskgrass', () => go('area', 'settings'));
  add('Keys', 'For each app', () => go('area', 'keys'));
  if (!S.hide) add('Your notes', 'Knowledge base', () => go('area', 'knowledge'));
  if (st.devices) add('Devices', 'This PC', () => go('area', 'devices'));
  if (!S.hide) add('PC map', 'This PC', () => go('area', 'map'));
  if (!S.hide) add('The world: news, conflicts, disasters and outbreaks', 'Map', () => go('area', 'world'));
  for (const w of S.hide ? [] : S.windows || []) add(w.title, w.app || 'Open now', () => act('window', w.id, ''));
  const words = plain(q).split(/\s+/).filter(Boolean), score = n => { n = n.toLowerCase(); return !words.every(w => n.includes(w)) ? 0 : n.startsWith(words[0]) ? 3 : words.every(w => (' ' + n).includes(' ' + w)) ? 2 : 1; };
  if (clip?.picture) return [{ name: q ? `Save the picture with “${q}”` : 'Save the picture', kind: 'Your notes', run: () => note(q) }, { name: 'Save it on this PC only', kind: 'Never sent anywhere', run: () => note(q, true) }];
  const choice = aiChoices(q); if (choice.length) return choice;
  // a rule, or words about the person's own lists: read by the program with no AI, so nothing else may take them first
  if (ownWords(q.trim())) return [{ name: `Ask: ${q}`, kind: 'Your rules and lists', run: () => askField(q) }];
  const big = claude.matches(q); if (big.only) return big;   // Claude by name
  const n = st.capture && /^(?:note|remember|save)(?:\s*:\s*|\s+)(\S.*)$/is.exec(q.trim());
  if (n) return [{ name: `Save “${n[1]}”`, kind: 'Your notes', run: () => note(n[1]) }, { name: 'Save it on this PC only', kind: 'Never sent anywhere', run: () => note(n[1], true) }];
  const site = /^(?:(?:go to|open)\s+)?((?:https?:\/\/)?(?:[a-z0-9](?:[a-z0-9-]*[a-z0-9])?\.)+([a-z]{2,})(?::\d+)?(?:[/?#]\S*)?)$/i.exec(q.trim());
  if (site && (/^https?:/i.test(site[1]) || !FILES.test(site[2]))) return [{ name: 'Go to ' + site[1].replace(/^https?:\/\//i, ''), kind: 'Browser', run: () => act('address', site[1], 'Opening ' + site[1]) }, { name: `Look for “${q}” in your files`, kind: 'Files', run: () => search.open(q) }];
  const total = sum(q); if (total) return [{ name: '= ' + total.name, kind: 'Enter copies it', run: () => copy(total.value) }, { name: `Look for “${q}” in your files`, kind: 'Files', run: () => search.open(q) }, ...(st.web ? [{ name: `Search the web for “${q}”`, kind: 'Browser', run: () => act('web', q, 'Searching the web') }] : [])];
  const snag = /^snag(?:\s*:\s*|\s+)(\S.*)$/is.exec(q.trim());
  if (snag) return [{ name: `Note the snag “${snag[1]}”`, kind: 'Kept on this PC', run: async () => { const r = await post('missed/snag', { name: snag[1] }); say(r.ok ? 'Noted' : (await r.text()).trim() || 'Not saved'); } }];
  if (/^(?:report(?: a)? (?:bug|problem)|(?:send |give )?feedback|i have an idea)[.!]*$/i.test(q.trim())) return [{ name: 'Report a problem', kind: 'You read it before you send it', run: () => go('area', 'report') }];
  const quick = commands(q); if (quick.length) return quick; const several = chain.matches(q, installed);
  const cards = mine.map(cardOf);
  const best = out.map(o => [score(o.name), o]).filter(o => o[0]).sort((a, b) => b[0] - a[0]).slice(0, 5).map(o => o[1]);
  best.unshift(...cards);
  // a web service by its name, when no program here has it
  const service = said.replace(/^open\s+/, ''), here = [...(st.apps || []), ...installed].map(a => a.toLowerCase());
  if (service.length > 1) best.push(...webs.filter(s => [s.name.toLowerCase(), ...(s.also || [])].some(n => n === service || service.length > 2 && n.startsWith(service)) && !here.some(a => a.includes(s.name.toLowerCase()))).slice(0, 2).map(s => ({ name: s.name, kind: 'Web', run: () => act('app', s.name, 'Opening ' + s.name) })));
  // the browser's own pages: a tab that is open, a favourite, somewhere been before
  if (!S.hide && q.trim().length > 1) best.push(...(S.state.places || []).filter(p => score(p.title + ' ' + p.url)).slice(0, 3).map(p => ({ name: p.title || p.url, kind: p.kind, run: () => act('browse-to', p.url, 'Opening ' + (p.title || p.url)) })));
  const noAI = ai?.ready === false;   // nothing to ask: Enter goes to files or the web
  if (q.length > 2 && !noAI) best.splice(q.trim().split(/\s+/).length > 3 ? 0 : best.length, 0, { name: `Ask: ${q}`, kind: askedOf(), run: () => askField(q) });
  if (!S.hide && seenFiles.q === q.trim()) best.push(...seenFiles.list.slice(0, 4).map(f => ({ name: f.name, kind: f.folder ? 'Folder' : f.dir.split('\\').filter(Boolean).pop(), run: () => openFound(f) })));
  if (st.capture && q.length > 2) best.push({ name: `Save “${q}”`, kind: 'Your notes', run: () => note(q) });
  best.push({ name: `Look for “${q}” in your files`, kind: 'Files', run: () => search.open(q) });
  if (noAI && q.length > 2) best.push({ name: `Ask: ${q}`, kind: askedOf(), run: () => askField(q) });
  if (st.web) best.push({ name: `Search the web for “${q}”`, kind: 'Browser', run: () => act('web', q, 'Searching the web') });
  const days = flow.matches(q); return days.only ? days : big.first ? [...big, ...best] : [...several, ...days, ...best.slice(0, 1), ...big, ...best.slice(1)];
}
const copy = text => navigator.clipboard.writeText(text).then(() => say('Copied ' + text), () => say('It could not be copied'));
let found = [], installed = [], webs = [], installedAt = 0, seenFiles = { q: '', list: [] }, looking;
/* which AIs there are and which one is switched to. Read again each time the box is used, as a settings file may have changed */
let ai = null;
async function loadAI() { if (S.hide) return; const r = await fetch('ai').catch(() => null); if (r?.status === 200) { const d = await r.json(); if (d.list) { ai = d; if ($('find').value) drawFind(true); } } }
const aiNow = role => ai?.list.find(p => p.name === (ai.use || ai[role]));
async function useAI(name) {
  const r = await post('ai/use', { name }); if (!r.ok) return say((await r.text()).trim() || 'That didn’t happen');
  const d = await r.json?.().catch(() => null); if (!d?.asked) say(name ? 'Now using ' + name : 'Back to the usual AI for each thing'); await loadAI(); if (S.area === 'claude') claude.news();
}
/* “use claude”, “use local”, “use auto” or “ai” */
function aiChoices(q) {
  const m = /^(?:ai|(?:use|switch (?:the )?ai to)\s+(.+))$/i.exec(q.trim()); if (!m || !ai || S.hide) return [];
  const want = (m[1] || '').toLowerCase(), entry = (name, label, cloud, on, ms) => ({ name: 'Use ' + label, kind: (on ? 'In use · ' : '') + (cloud === null ? 'As the settings say' : cloud ? 'Leaves this PC' : 'Stays on this PC') + (ms ? ' · last answer ' + (ms / 1000).toFixed(1) + ' s' : ''), run: () => useAI(name) });
  return [...ai.list.map(p => entry(p.name, p.name, p.cloud, ai.use === p.name, p.ms)), entry('', 'auto', null, !ai.use)].filter(e => e.name.slice(4).toLowerCase().startsWith(want));
}
/* what is installed and which files have these words in their name; both come a moment after the typing */
async function loadInstalled() { if (Date.now() - installedAt < 3e5) return; installedAt = Date.now(); const r = await fetch('apps').catch(() => null); if (r?.ok) { installed = await r.json(); const w = await fetch('webnames').catch(() => null); const l = w?.ok ? await w.json().catch(() => null) : null; if (Array.isArray(l)) webs = l; if ($('find').value) drawFind(true); } else installedAt = 0; }
function lookForFiles(q) {
  clearTimeout(looking); if (S.hide || q.length < 3 || q.split(/\s+/).length > 6 || seenFiles.q === q) return;
  looking = setTimeout(async () => { const r = await fetch('find?q=' + encodeURIComponent(q)).catch(() => null); if (!r?.ok || $('find').value.trim() !== q || S.hide) return; const d = await r.json(); seenFiles = { q, list: d.files || [] }; if (!d.whole) seenFiles.q = ''; if (seenFiles.list.length) drawFind(true); }, 140);
}
const showFile = async (d, name = '', folder = false) => { go('area', 'drive'); await openDir(folder ? d + '\\' + name : d); const x = !folder && dir?.items?.find?.(x => x.name === name); if (x) part.look(dir.path, x); };   // in its folder, with a look into it
const openOutside = async p => {   // a file opened from Windows: shown large, or ready to be written in
  if (S.hide) return say('Details are hidden. Show them, then open the file again');
  const i = p.lastIndexOf('\\'), at = p.slice(0, i), name = p.slice(i + 1); closeFind(); await showFile(/^\w:$/.test(at) ? at + '\\' : at, name); if (!dir) return;
  let x = dir.items.find(x => x.name === name); if (!x) part.look(dir.path, x = { name });
  if (part.plain(name)) part.edit(dir.path, x); else part.large(true);
};
const openFound = async f => { if (part.plain(f.name) && !f.folder) { await showFile(f.dir, f.name); const x = dir?.items?.find?.(x => x.name === f.name); if (x) return part.edit(dir.path, x); } if (f.folder) { go('area', 'drive'); return openDir(f.dir.replace(/\\$/, '') + '\\' + f.name); } say('Opening ' + f.name); post('files', { what: 'open', dir: f.dir, names: [f.name] }).then(async r => { if (!r.ok) say((await r.text()).trim() || 'That didn’t happen'); }); };
/* what is likely to be opened next: offered when the empty box is pressed */
let usual = [];
function thing(k) {
  const g = k.what === 'game' && (S.state?.games || []).find(g => g.id === k.name), name = k.what === 'mode' ? k.name + ' mode' : g ? tidy(g.name) : k.what === 'server' ? 'Server' : k.what === 'capture' ? 'Capture' : k.what === 'folder' ? (k.name === 'notes' ? 'Notes folder' : 'Google Drive') : k.name;
  return { name, kind: 'Likely next', app: k.what === 'app', run: () => act(k.what, k.name, 'Opening ' + name) };
}
async function offerUsual() {
  if (S.hide || $('find').value || clip || lesson) return;
  const r = await fetch('usual').catch(() => null); if (!r?.ok) return;
  const d = await r.json(); usual = (d.list || []).filter(k => !(k.what === 'mode' && S.state?.modes?.some(m => m.name === k.name && m.on)));
  if (document.activeElement === $('find') && !$('find').value) drawFind();
}
function drawFind(keep) {
  if ($('find').value && !lesson) reply('');
  const q = $('find').value.trim(); found = lesson && q ? [{ name: q, kind: 'Your answer', run: () => askField(q) }] : q || clip?.picture ? matches(q) : document.activeElement === $('find') && !S.hide ? usual.map(thing) : []; S.pick = keep ? Math.min(S.pick, found.length - 1) : 0;
  $('results').replaceChildren(...found.map((f, i) => { const name = el('span', '', f.name); if (f.kind === 'App' || f.app) name.prepend(mark(f.name)); else if (found.some(x => x.kind === 'App' || x.app)) name.prepend(el('i', 'mark')); const b = button(i === S.pick ? 'at' : '', null, () => choose(i), name, el('span', '', f.kind)); b.tabIndex = -1; b.id = 'result-' + i; b.setAttribute('role', 'option'); b.setAttribute('aria-selected', i === S.pick); return b; }));
  $('find').setAttribute('aria-expanded', found.length > 0); if (found.length) $('find').setAttribute('aria-activedescendant', 'result-' + S.pick); else $('find').removeAttribute('aria-activedescendant');   // a screen reader says which one Enter would take
  $('results').classList.toggle('on', found.length > 0);
}
function choose(i) { const f = found[i]; closeFind(); f?.run(); }
function closeFind() { usual = []; $('find').value = ''; $('find').blur(); drawFind(); }
$('find').addEventListener('click', offerUsual); $('find').addEventListener('blur', () => setTimeout(() => { if (document.activeElement !== $('find') && !$('find').value && found.length && !clip) { usual = []; drawFind(); } }, 200));
$('find').addEventListener('focus', loadInstalled); $('find').addEventListener('focus', loadLists); $('find').addEventListener('focus', loadOwn); $('find').addEventListener('focus', loadAI); $('find').addEventListener('input', () => { drawFind(); lookForFiles($('find').value.trim()); });
$('find').addEventListener('keydown', e => {
  if (e.key === 'ArrowDown' && !found.length && !$('find').value) { e.preventDefault(); offerUsual(); return; }
  if (e.key === 'ArrowDown' || e.key === 'ArrowUp') { e.preventDefault(); if (found.length) { S.pick = (S.pick + (e.key === 'ArrowDown' ? 1 : -1) + found.length) % found.length; drawFind(true); } }
  if (e.key === 'Enter') { e.preventDefault(); talk === 'on' ? stopTalk() : choose(S.pick); }
});

/* ---------- the helper ---------- */
const post = (path, body, signal) => DEMO && path !== 'asknotes' && !path.startsWith('away/') && !Q0.has('real') ? Promise.resolve({ ok: true }) : fetch(path, { method: 'POST', headers: { 'X-Field': '1', 'Content-Type': 'application/json' }, body: JSON.stringify(body), signal }).catch(() => ({ ok: false, text: async () => GONE }));
const reread = () => { if (S.view === 'area' && S.area === 'drive' && dir && !naming) openDir(dir.path); };
const part = parts({ seeing: () => launch.seeing(), field, nowMs, back, space: () => ({ zoom, W }), relabel: () => relabel(), unfinished: f => { flowers.close(f.id); flowers.close('typed ' + f.text); drawDay(); }, $, S, el, button, row, flip, choices, post, say, go, thing, size, when, gb, written, gone: GONE, writeNote, showFile: (...a) => showFile(...a), refresh: d => { if (dir?.path === d) reread(); }, reread,
  next: (at, names) => [['Show', () => chooseThere(at, names)], make.choices(names).length && ['Make…', () => chooseThere(at, names, 'make')], names.length === 1 && make.ARCHIVE.test(names[0]) && ['Extract', () => part.make(at, names, 'extract').then(bad => bad && say(bad))], own.length && ['Put in…', () => chooseThere(at, names, 'put')]].filter(Boolean) });
let quiet;
motion.start($('open'));
const voice = reading({ $, say: t => say(t) });
cv.setAttribute('aria-hidden', 'true');   // the grass is scenery; what it shows is also written
function say(text) { motion.words($('say'), text, $('say').classList.contains('on')); $('say').classList.add('on'); clearTimeout(quiet); quiet = setTimeout(() => $('say').classList.remove('on'), Math.max(3200, text.length * 70)); }   // long enough to read
async function act(what, name, text) { say(text); const r = await post('do', { what, name }); if (!r.ok) say((await r.text()).trim() || 'That didn’t happen'); }
const sys = system({ $, S, el, button, row, go, post, say, paint, clock, dayName, daysFrom, nowMs, needs, events, gone: GONE, grow: id => { flowers.open(id); drawDay(); field.gust?.(); } });
const launch = starting({ voice, $, S, el, button, post, say, go, clock, nowMs, events, wholeDays, gone: GONE, openFound: f => openFound(f), ask: q => { $('find').value = q; drawFind(); $('find').focus(); } });
const wayHome = button('quiet', 'Home', () => go('glance')); wayHome.id = 'gohome'; wayHome.hidden = true; $('stage').append(wayHome);
function receive(kind, d) {
  if (kind === 'jobs' && d?.length) loadOwn();
  part.receive(kind, d);
  if (kind === 'back' && !S.grass) sys.welcome(d.since);
  if (kind === 'leaving') sys.leaving(d.what);
  if (kind === 'asks' && !d?.length && $('reply').textContent.startsWith('Answer the question first')) reply('');
  if (kind === 'page' || kind === 'box' || kind === 'asks' && d?.length) sys.end();
  if (kind === 'state') { S.state = d; S.hide = d.hide; larger(d.options?.textSize); if (d.hide) voice.stop(); fillModes(); drawTalk(); paint(); meet(); }
  if (kind === 'sound') S.sound = d;
  if (kind === 'notices' || kind === 'faults') { S[kind] = d; kind === 'faults' ? more.faults(d) : more.sent(d); if (!S.grass && S.view === 'glance') fillToday(); if (S.view === 'area' && S.area === 'waiting') flow.changed(); }
  if (S.grass && (kind === 'page' || kind === 'box' || kind === 'asks' && d?.length)) leaveGrass();
  if (kind === 'page' && d !== 'winkey' || kind === 'box') launch.end();
  if (kind === 'page' && d.startsWith?.('of:')) { closeFind(); reply(''); launch.of(d.slice(3)); }
  else if (kind === 'page' && d === 'home') { closeFind(); go('glance'); } else if (kind === 'page' && d === 'winkey') { closeFind(); reply(''); if (launch.showing() === 'start') { launch.end(); post('do', { what: 'away' }); } else launch.start(); } else if (kind === 'page' && ['start', 'menu', 'calendar'].includes(d)) { closeFind(); reply(''); launch[d](); }
  else if (kind === 'page') { closeFind(); d === 'talk' ? startTalk() : d === 'pickup' ? pickUp() : d === 'undo' ? part.did.undo() : d.startsWith('give ') ? giveFiles(JSON.parse(d.slice(5))) : d.startsWith('away ') ? openAway(d.slice(5)) : d.startsWith('found ') ? search.open(d.slice(6)) : d.startsWith('folder ') ? showFile(d.slice(7)) : d.startsWith('file ') ? openOutside(d.slice(5)) : d.startsWith('program ') ? part.helper(d.slice(8)) : d.startsWith('job ') ? claude.began(d.slice(4)) : go('area', d); }
  if (kind === 'claude') claude.news();
  if (kind === 'steps') chain.news(d);
  if (kind === 'keeptest' && !S.hide) part.did.line(`Keep “${d.say}” as a test? It stays on this PC`, { does: [['Keep it', async () => { const r = await post('asked/keep', { id: d.id }); say(r.ok ? 'Kept' : (await r.text()).trim() || 'That didn’t happen'); }]] });
  if (kind === 'did') part.did.line(d.what, { step: part.did.keep(d.what, async () => { const r = await post('asked/undo', { id: d.id }); if (!r.ok) say((await r.text()).trim() || 'That didn’t happen'); return r.ok; }) });
  if (kind === 'panel') panel.news(d);
  if (kind === 'heard') livelyAudioListener(d.map(v => v / 1000));   // the grass moves to what plays
  if (kind === 'box') { closeFind(); reply(''); go('glance'); $('find').focus(); }
  if (kind === 'windows') { S.windows = d; fillWindows(); }
  if (kind === 'flash') say(d);
  if (kind === 'tray') S.tray = d;
  if (kind === 'pc') { S.pc = d; fillAreas(); if (S.view === 'area' && S.area === 'pc') fillOpen(); }
}
const more = rest({ $, S, el, button, post, say, go, act, when, written, daysFrom, dayName, gone: GONE, state: () => S.state || {}, load: () => S.view === 'area' && S.area === 'waiting' && flow.changed(), more: () => part.more.waiting() });
flow.start({ rest: more, held: draw => part.held(draw), ended: sys.session, did: part.did, S, $, el, button, row, go, say, reply, back, act, openCard, nowMs, clock, dayName, daysFrom, day, drawFind, gone: GONE, gust: back => field.gust?.(back), finished: (id, yes) => { yes ? flowers.open(id) : flowers.close(id); drawDay(); field.gust?.(!yes); } });
/* a lost connection is said once it has lasted four seconds, and the words stay until it is back */
let lost = 0;
function lost1() { lost ||= setTimeout(() => { say('Duskgrass lost its connection and is trying again'); clearTimeout(quiet); lost = -1; }, 4000); }
function found1() {
  clearTimeout(lost); if (lost < 0) $('say').classList.remove('on'); lost = 0;
  if (S.view === 'area' && $('open').textContent.includes(GONE)) { $('open').replaceChildren(); flow.forget(); paint(); fresh(S.area); if (S.area === 'claude') claude.news(); }   // a page that could not be read reads again
}
hosting.start({ S, el, button, row, act, post, say, draw: () => S.view === 'area' && S.area === 'server' && fillOpen() });
server.start({ gone: GONE, terminal: w => part.terminal(w), S, el, button, row, metered, act, gb, draw: () => S.view === 'area' && S.area === 'server' && fillOpen() });
search.start({ S, $, el, button, go, back, when, fileIcon, showFile, gone: GONE, held: d => part.held(d) });
chain.start({ S, $, el, button, reply, go, say, tidy, gone: GONE, areas: AREAS_LIST });
panel.start({ $, el, button, row, reply, go, act, post, say, ask: q => askField(q, 'panel') });   // an AI wrote these words
knowledge.start({ S, $, el, button, row, post, say, written, dated, leave: back, gone: GONE });
claude.start({ S, $, el, button, row, go, say, back, when, written, showFile, ai: () => aiNow('jobs'), loadAI, gone: GONE, gust: () => field.gust?.() });
if (!DEMO) { const es = new EventSource('events'); es.onopen = () => { found1(); post('look', { open: !document.hidden }); }; es.onerror = lost1; for (const k of ['state', 'pc', 'windows', 'flash', 'tray', 'box', 'sound', 'heard', 'page', 'notices', 'claude', 'steps', 'back', 'leaving', 'panel', 'faults', 'did', 'keeptest', ...part.kinds]) es.addEventListener(k, e => receive(k, JSON.parse(e.data))); } else window.receive = receive;

/* ---------- hands ---------- */
$('settings').addEventListener('click', e => { e.stopPropagation(); go('area', 'settings'); });
$('pcmap').addEventListener('click', e => { e.stopPropagation(); go('area', 'map'); });
$('world').addEventListener('click', e => { e.stopPropagation(); go('area', 'world'); });
$('notes').addEventListener('click', e => { e.stopPropagation(); go('area', 'knowledge'); });
$('hide').addEventListener('click', e => { e.stopPropagation(); S.hide = !S.hide; closeFind(); paint(); post('hide', { hide: S.hide }); });
document.addEventListener('click', e => { if (e.target.closest('button,input,#results,#reply')) return; if ($('find').value || found.length) { usual = []; closeFind(); } else if (S.view === 'area') back(); });
document.addEventListener('keydown', e => {
  touched();
  if (e.ctrlKey && e.shiftKey && !e.altKey && e.key.toLowerCase() === 'u') { e.preventDefault(); return voice.toggle(); }
  if (e.key === 'Escape' && voice.stop()) return e.preventDefault();
  if (e.key === 'Escape') { const boxed = getComputedStyle($('find')).visibility !== 'hidden';   // on a page without the box, what was left in it takes no press
    if (talk) { asked++; dropTalk(); } else if (stopAll()) e.preventDefault(); else if (asked++, boxed && $('reply').classList.contains('on')) reply(''); else if (boxed && ($('find').value || clip || found.length)) { usual = []; dropClip(); closeFind(); } else if (S.view === 'area') part.step() || fileStep() || claude.back() || back(); else { $('find').blur(); post('do', { what: 'away' }); } return; }
  const writing = document.activeElement.matches('input:not([type=range]),textarea') && document.activeElement;
  if (!writing && (!e.altKey || e.key === 'ArrowUp') && !e.metaKey && (fileKey(e) || part.key(e))) return e.preventDefault();
  if (e.ctrlKey && !e.altKey && !e.shiftKey && e.key.toLowerCase() === 'z' && !writing?.value && $('asks').hidden) { e.preventDefault(); return part.did.undo(); }
  if (e.ctrlKey || e.altKey || e.metaKey || document.activeElement.nodeName === 'INPUT' && !(/^Arrow(Up|Down)$/.test(e.key) && document.activeElement.matches('#open input:not([type=range])'))) return;
  if (/^Arrow/.test(e.key)) return walk(e);
  if (e.key.length === 1 && e.key !== ' ') { if (S.view !== 'glance') go('glance'); $('find').focus(); }   // the same key press then types its letter
});
/* the arrow keys go to the nearest thing that way, on every page; the letters and Enter do the rest */
function walk(e) {
  const root = $(['games', 'open', 'glance'].find(id => $(id).classList.contains('on'))), at = document.activeElement, side = /Left|Right/.test(e.key), sign = /Down|Right/.test(e.key) ? 1 : -1;
  const all = root ? [...root.querySelectorAll('button:not(:disabled):not([tabindex="-1"]):not(.back),input:not(:disabled),nav[tabindex="0"]')].filter(b => b.offsetParent) : []; if (!all.length) return; e.preventDefault();
  const to = b => { b.focus(); b.scrollIntoView({ block: 'nearest' }); }; if (!all.includes(at)) return to(all.find(b => b.matches('.row,.open,.area,.all')) || all[0]);
  const a = at.getBoundingClientRect(), gap = (a1, a2, b1, b2) => Math.max(0, b1 - a2, a1 - b2); let best = null, least = 1 / 0;
  for (const b of all) {
    if (b === at) continue; const r = b.getBoundingClientRect(), ahead = side ? sign * (r.left + r.right - a.left - a.right) / 2 : sign * (r.top + r.bottom - a.top - a.bottom) / 2, off = side ? gap(a.top, a.bottom, r.top, r.bottom) : gap(a.left, a.right, r.left, r.right);
    if (ahead < 6 || side && off || !side && gap(a.left, a.right, r.left, r.right) > 60) continue;   // the other column is reached with left and right
    const far = ahead + off * 3 + (side ? Math.abs(r.top - a.top) : Math.abs(r.left - a.left)) * .2; if (far < least) { least = far; best = b; }
  }
  if (best) to(best);
}
document.addEventListener('contextmenu', e => e.preventDefault());
/* a screen reader hears which page it has come to, and can jump to its name as a heading */
let came = '';
new MutationObserver(() => {
  const t = $('open').querySelector('.title'); if (t) { t.setAttribute('role', 'heading'); t.setAttribute('aria-level', '2'); }
  const name = S.view === 'area' && t ? t.textContent : ''; if (name !== came) $('where').textContent = came = name;
}).observe($('open'), { childList: true, subtree: true, characterData: true });
/* a file dropped where nothing takes it must not be opened in place of this page */
for (const k of ['dragover', 'drop']) addEventListener(k, e => { if (e.defaultPrevented) return; e.preventDefault(); if (k === 'dragover') e.dataTransfer.dropEffect = 'none'; });
/* left alone for two minutes, it goes back to the first view */
document.addEventListener('visibilitychange', () => post('look', { open: !document.hidden }));
let idle; function touched() { clearTimeout(idle); idle = setTimeout(() => { if (S.view === 'area' && S.area === 'terminal' || S.state?.options?.reader) return /* somebody listening to the page sends it no keys */; closeFind(); go('glance'); }, 12e4); }   // what runs in a terminal is being watched
for (const k of ['pointermove', 'pointerdown', 'wheel']) document.addEventListener(k, touched, { passive: true });
document.addEventListener('keydown', touched, true);
document.addEventListener('focusin', touched, true);   // also where a field keeps its keys to itself: writing is not being away

function fit() { zoom = innerHeight / 1080; W = innerWidth / zoom; $('stage').style.zoom = zoom; $('stage').style.setProperty('--w', W + 'px'); Object.assign($('map').style, { width: W + 'px', height: '1080px', transform: zoom === 1 ? '' : `scale(${zoom})` }); labelled = ''; paint(); }
addEventListener('resize', fit); fit(); touched();
(function minute() { setTimeout(() => { paint(); if (S.view === 'glance' && !document.hidden && sky.fallingStar(nowMs())) field.star(); minute(); }, 60010 - Date.now() % 60000); })();
