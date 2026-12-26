'use strict';
/* The bar: the time, what comes next, the open windows and what needs the person. The grass is drawn once and stands still, so the bar costs nothing while it waits. */
const $ = id => document.getElementById(id), S = { state: null, windows: [], sound: null, tray: [], notices: null, signs: null };
const Q = new URLSearchParams(location.search), DEMO = Q.has('demo'), now = () => DEMO ? Date.parse(Q.get('demo')) : Date.now();
const clock = t => { const d = new Date(t), m = d.getMinutes(); return (d.getHours() % 12 || 12) + (m ? ':' + String(m).padStart(2, '0') : '') + (d.getHours() < 12 ? ' AM' : ' PM'); };
const same = (a, b) => { a = a.toLowerCase(); b = b.toLowerCase(); return a === b || a.endsWith(' ' + b) || b.endsWith(' ' + a); };
const act = (what, name = '') => DEMO || fetch('do', { method: 'POST', headers: { 'X-Field': '1', 'Content-Type': 'application/json' }, body: JSON.stringify({ what, name }) }).catch(() => {});

function grass() {
  const c = $('grass'), k = devicePixelRatio, w = c.width = innerWidth * k, h = c.height = innerHeight * k, g = c.getContext('2d');
  let seed = 41; const R = () => (seed = seed * 16807 % 2147483647) / 2147483647;
  for (let i = 0, n = Math.round(innerWidth / 3.4); i < n; i++) {
    const x = (i + R()) / n * w, z = R(), up = (10 + z * z * 34) * k, lean = (R() - .45) * 20 * k, half = (.9 + R()) * k, f = g.createLinearGradient(0, h, 0, h - up);
    f.addColorStop(0, `rgba(120,18,24,${.16 + R() * .16})`); f.addColorStop(1, 'rgba(168,31,36,.05)'); g.fillStyle = f;
    g.beginPath(); g.moveTo(x - half, h); g.quadraticCurveTo(x + lean * .2, h - up * .6, x + lean, h - up); g.quadraticCurveTo(x + lean * .2 + half, h - up * .5, x + half, h); g.fill();
  }
}
let drawn = '';
// a program's mark, see package icons
function mark(name) { const i = document.createElement('img'); i.className = 'mark'; i.alt = ''; i.addEventListener('error', () => i.remove()); i.src = 'appicon?name=' + encodeURIComponent(name); return i; }
function paint() {
  const s = S.state, day = s && !s.hide ? s.day || {} : {}, t = now(), d = new Date(t), today = x => new Date(x).toDateString() === d.toDateString();
  $('time').textContent = (d.getHours() % 12 || 12) + ':' + String(d.getMinutes()).padStart(2, '0');
  // only what is about to happen or wants an answer; the rest is a click away
  const e = (day.events || []).filter(e => Date.parse(e.start) > t && Date.parse(e.start) - t <= 36e5 && today(Date.parse(e.start))).sort((a, b) => Date.parse(a.start) - Date.parse(b.start))[0];
  $('next').textContent = e ? `${e.title} at ${clock(Date.parse(e.start))}` : '';
  const due = (day.needs || []).find(n => n.due); $('needs').textContent = !due ? '' : due.title.length > 44 ? due.title.slice(0, 43).trim() + '…' : due.title;   // it came up by itself, so it says what it is
  $('asks').textContent = S.asks?.length ? (S.asks.length === 1 ? 'Duskgrass has a question' : `Duskgrass has ${S.asks.length} questions`) : '';
  $('sound').textContent = !S.sound ? 'Sound' : S.sound.mute ? 'Sound off' : `Sound ${S.sound.level}%`;
  /* one sign for the one list; in a game, a call or a focus time only protection speaks */
  const n = S.notices, faults = (S.faults || []).filter(f => !f.later), safe = !!n?.security || faults.some(f => f.security), held = n?.held && !safe, top = n?.groups?.[0];
  const k = (n?.count || 0) + (n?.own || 0) + faults.length;
  $('notices').textContent = safe ? 'Security warning' : held ? (S.quiet?.on ? 'Quiet' : '') : n?.played ? n.played + ' came during ' + (n.during || 'full screen') : k ? (k === 1 ? '1 thing waiting' : k + ' things waiting') : S.quiet?.on ? 'Quiet' : '';
  $('notices').className = safe ? 'warn' : '';
  $('notices').title = held ? (k ? 'Some things are waiting' : '') : S.quiet?.on && !safe ? 'Quiet' + (S.quiet.until ? ' until ' + clock(S.quiet.until) : '') : s?.hide ? '' : top ? top.app + ': ' + top.rows[0].title : faults[0]?.title || '';
  document.documentElement.style.setProperty('--larger', String(Math.min(1.35, (s?.options?.textSize || 100) / 100)));
  drawSigns();
  // one entry for each program; its windows take turns
  const apps = []; for (const w of S.windows) { const name = w.app || (s?.hide ? 'Window' : w.title), a = apps.find(a => a.name === name); a ? a.list.push(w) : apps.push({ name, list: [w] }); }
  apps.sort((a, b) => a.name.localeCompare(b.name));   // a fixed order, so nothing jumps under the pointer
  // what is kept on the bar comes first, in the order it was put there, open or not
  const kept = [];
  for (const pin of s?.hide ? [] : s?.options?.pins || []) { const i = apps.findIndex(a => same(pin, a.name)); kept.push(i < 0 ? { name: pin, list: [] } : apps.splice(i, 1)[0]); }
  apps.unshift(...kept);
  const key = JSON.stringify([apps, s?.hide]); if (key === drawn) return; drawn = key;
  keep($('open'), apps, a => (s?.hide ? '-' : '+') + a.name, a => {
    const b = document.createElement('button'); b.append(''); if (!s?.hide && !DEMO) b.prepend(mark(a.name));
    b.addEventListener('contextmenu', () => { if (!S.state?.hide) act('windows-of', b.of.name); });
    b.addEventListener('auxclick', e => { if (e.button === 1 && b.of.list.length && !S.state?.hide) act('close-program', b.of.name); });
    b.addEventListener('click', () => { const { list, name } = b.of; if (!list.length) return act('app', name); const at = list.findIndex(w => w.front); at < 0 ? act('window', list[0].id) : list.length > 1 ? act('window', list[list.length - 1].id) : act('toggle', list[0].id); }); return b;
  }, (b, a) => {
    const front = a.list.some(w => w.front); b.lastChild.data = a.name + (a.list.length > 1 ? ' ' + a.list.length : ''); b.title = s?.hide ? '' : a.list.map(w => w.title).join('\n') || 'Open ' + a.name;
    b.className = front ? 'on' : a.list.length ? '' : 'idle'; front ? b.setAttribute('aria-current', 'true') : b.removeAttribute('aria-current');
  });
}
/* Changes the buttons in place. One that was made anew while the pointer was down on it would lose the click, and its picture would blink. */
function keep(box, list, nameOf, make, fill) {
  const had = new Map([...box.children].map(b => [b.key, b])), now = list.map(x => { const k = nameOf(x), b = had.get(k) || make(x); had.delete(k); b.key = k; b.of = x; fill(b, x); return b; });
  had.forEach(b => b.remove()); now.forEach((b, i) => { if (box.children[i] !== b) box.insertBefore(b, box.children[i] || null); });
}
/* what a sound was for, for a few seconds */
let flashed;
function flash(words) { $('flash').textContent = words; clearTimeout(flashed); flashed = setTimeout(() => { $('flash').textContent = ''; }, 6000); }
/* Who has the camera, the microphone or the location, and whether the internet is gone. Names are left out while details are hidden. */
const HAS = [['camera', 'Camera'], ['mic', 'Microphone'], ['location', 'Location']];
function drawSigns() {
  const g = S.signs || {}, used = HAS.filter(([k]) => g[k]?.length), words = used.map(([, n], i) => i ? n.toLowerCase() : n);
  const text = used.length ? words.join(words.length > 2 ? ', ' : ' and ') + ' in use' : '', who = S.state?.hide ? '' : used.map(([k, n]) => n + ': ' + g[k].join(', ')).join('\n');
  if ($('signs').textContent !== text) $('signs').textContent = text; $('signs').title = who;
  if (who) $('signs').setAttribute('aria-label', text + '. ' + who.replace(/\n/g, '. ')); else $('signs').removeAttribute('aria-label');
  const off = g.offline ? 'No internet' : ''; if ($('offline').textContent !== off) $('offline').textContent = off;
}
$('signs').addEventListener('click', () => {
  const g = S.signs || {}, names = HAS.flatMap(([k]) => g[k] || []), w = S.state?.hide ? null : S.windows.find(w => names.some(n => w.app && same(n, w.app)));
  if (w) act('window', w.id); else if (g.mic?.length) act('sound');   // to the program that has it, or to where the microphone is switched off
});
$('offline').addEventListener('click', () => act('sound'));
let icons = '';
function drawIcons() {
  const key = JSON.stringify([S.tray, S.state?.hide]); if (key === icons) return; icons = key;
  keep($('icons'), S.tray, t => t.id, t => {
    const b = document.createElement('button'); b.append(document.createElement('img')); b.firstChild.alt = '';
    b.addEventListener('click', e => act('tray-icon', b.of.id + (e.detail === 2 ? ' double' : ' left'))); b.addEventListener('contextmenu', () => act('tray-icon', b.of.id + ' right')); return b;
  }, (b, t) => {
    const name = S.state?.hide ? 'Program' : t.tip || 'Program', src = DEMO ? t.src : `trayicon?id=${t.id}&look=${t.look}`; if (b.firstChild.getAttribute('src') !== src) b.firstChild.src = src; b.title = name; b.setAttribute('aria-label', name.split('\n')[0]);
  });
}
for (const id of ['next', 'needs']) $(id).addEventListener('click', () => act('field'));
$('home').addEventListener('click', () => act('home')); $('home').addEventListener('contextmenu', () => act('menu')); $('time').addEventListener('click', () => act('calendar'));
$('sound').addEventListener('click', () => act('sound')); $('asks').addEventListener('click', () => act('question')); $('notices').addEventListener('click', () => act('notices'));
$('sound').addEventListener('wheel', e => { if (!S.sound || !e.deltaY) return; const n = Math.max(0, Math.min(100, S.sound.level + (e.deltaY < 0 ? 4 : -4))); S.sound.level = n; paint(); act('volume', String(n)); }, { passive: true });
document.addEventListener('contextmenu', e => e.preventDefault());
visitor.start(() => !DEMO && !!S.state && !S.state.options?.plain && !S.asks?.length);
const receive = (kind, d) => { S[kind] = d; paint(); drawIcons(); if (S.asks?.length || S.state?.options?.plain) visitor.leave(); };
if (DEMO) window.receive = receive; else { const es = new EventSource('events?bar=1'); es.addEventListener('flash', e => flash(JSON.parse(e.data))); for (const k of ['state', 'windows', 'sound', 'tray', 'notices', 'asks', 'quiet', 'signs', 'faults']) es.addEventListener(k, e => receive(k, JSON.parse(e.data))); }
addEventListener('resize', grass); grass(); paint();
(function minute() { setTimeout(() => { paint(); minute(); }, 60010 - Date.now() % 60000); })();
