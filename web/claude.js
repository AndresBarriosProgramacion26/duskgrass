'use strict';
/* Bigger jobs for Claude: what was asked, how far it is, and what came back. Only the person starts one.
   page.js hands over its own tools in start; the helper runs the jobs and keeps them. */
import { retry } from './states.js';
import { timeLeft } from './eta.js';
let f, ready = false, local = false, list = null, usual = {}, error = '', at = '', files = [], draft = '', turn = 0, busy = false, tried = false, reading = false;
export function start(tools) { f = tools; }

const send = body => fetch('claude/do', { method: 'POST', headers: { 'X-Field': '1', 'Content-Type': 'application/json' }, body: JSON.stringify(body) }).catch(() => ({ ok: false, text: async () => f.gone }));
async function run(body) { const r = await send(body); if (r.ok) return r.json(); f.say((await r.text()).trim() || 'That didn’t happen'); return null; }
async function look() {
  if (f.S.hide) return; tried = true; f.loadAI?.(); const me = ++turn; reading = true; const r = await fetch('claude').catch(() => null); if (me !== turn) return; reading = false; if (f.S.hide) return;
  if (r?.status === 200) { const d = await r.json(); ready = !!d.ready; local = !!d.local; list = d.list || []; usual = d.usual || {}; error = ''; } else error = (r && (await r.text()).trim()) || f.gone;
  see(); draw();
}
export const news = () => look();
function forget() { tried = false; list = null; error = at = draft = ''; files = []; turn++; }
const here = () => f.S.view === 'area' && f.S.area === 'claude' && !document.hidden;
function see() { const j = here() && (list || []).find(j => j.id === at); if (j && !j.seen && j.state !== 'going') { j.seen = true; send({ what: 'see', id: j.id }); } }

/* ---------- the box ---------- */
const told = /^(?:please\s+)?(?:(?:ask|tell|have|let|get)\s+claude(?:\s+to)?|claude|give (?:this |it )?to claude)[\s:,]+/i;
const toldHere = /^(?:please\s+)?(?:(?:ask|tell|have|let)\s+)?(?:the\s+)?(?:local ai|opencode)(?:\s+to)?[\s:,]+/i;   // a job that stays on this PC
export function matches(q) {
  q = q.trim();
  const h = toldHere.exec(q), words = h && q.slice(h[0].length).trim();
  if (words) return Object.assign([{ name: 'Give to the AI on this PC: ' + words, kind: 'Stays on this PC', run: () => begin(q) }], { only: true });
  const m = told.exec(q), text = m ? q.slice(m[0].length).trim() : q;
  if (m && text) return Object.assign([{ name: 'Give to Claude: ' + text, kind: 'Leaves this PC', run: () => begin(text, 'claude') }], { only: true });
  if (/^(?:jobs|claude|(?:ask|tell) claude|give to claude|claude jobs)$/i.test(q)) return Object.assign([{ name: 'Given to Claude', kind: 'Bigger jobs', run: () => open() }], { first: true });
  const p = f.ai?.(), here = p && !p.cloud;
  return (here ? local : ready) && !f.S.hide && q.split(/\s+/).length > 4 ? [{ name: 'Give to ' + (here ? 'the AI on this PC: ' : 'Claude: ') + q, kind: here ? 'Stays on this PC' : 'Leaves this PC', run: () => begin(q) }] : [];
}
export function open(id = '', words = '') { at = id; draft = words; f.S.view === 'area' && f.S.area === 'claude' ? (see(), draw(true)) : f.go('area', 'claude'); }
export const back = () => f.S.area === 'claude' && !f.S.hide && !!at && (open(), true);   // from one job to the list
export function withFiles(dir, names) { files = names.map(n => dir.replace(/\\$/, '') + '\\' + n); open(); }
async function begin(text, named = '') {   // named is empty for whichever is switched to
  const h = toldHere.exec(text), agent = h ? 'local' : named;
  if (busy) return; busy = true; const d = await run({ what: 'start', text: h ? text.slice(h[0].length).trim() : text, agent, files }); busy = false;
  if (!d) return open('', text);   // the words are not lost
  if (d.asked) { draft = text; return; } files = []; draft = ''; f.gust(); await look(); open(d.id);
}
export async function began(id) { files = []; draft = ''; await look(); open(id); }   // after the yes to sending files
async function more(text) { if (busy) return; busy = true; const d = await run({ what: 'more', id: at, text }); busy = false; if (d) { if (!d.asked) draft = ''; await look(); draw(true); } }

/* ---------- the page ---------- */
let shown = false;
export function fill() { if (!shown || f.S.hide) { shown = !f.S.hide; draw(true); look(); } }
// the time left counts down while the page is in sight
setInterval(() => { if (here() && !f.S.hide && (list || []).some(j => j.state === 'going' && usual[j.id])) draw(); }, 15000);
export function paint() { if (f.S.view !== 'area' || f.S.area !== 'claude') { shown = false; at = ''; } if (f.S.hide) tried && forget(); else if (!tried) look(); }
const working = j => [j.step || 'Working', timeLeft(usual[j.id])].filter(Boolean).join(' · ');
const state = j => j.state === 'going' ? working(j) : j.state === 'asks' ? 'Waits for your yes' : j.state === 'done' ? 'Finished ' + f.when(Date.parse(j.ended)) + (j.agent ? '' : ' · for you to check') : j.why;
const name = j => { const t = j.turns[0].ask.split('\n')[0]; return t.length > 80 ? t.slice(0, 79).trim() + '…' : t; };
const base = p => p.split('\\').pop();
function draw() {
  const { el, button, row, S, $ } = f, o = $('open'); if (S.view !== 'area' || S.area !== 'claude') return;
  const out = () => back() || f.back(), top = (title, under) => [el('div', 'title jobpage', title), el('div', 'under', under), button('quiet back', 'Back', out)];
  if (S.hide) return o.replaceChildren(...top('Given to Claude', 'Details are hidden')); if (!list) { o.replaceChildren(...top('Given to Claude', error || 'Reading…')); return retry(o, error, look); }
  const had = document.activeElement?.classList.contains('jobask'), sel = had && [document.activeElement.selectionStart, document.activeElement.selectionEnd], j = list.find(j => j.id === at), read = o.querySelector('.jobtext'), key = j ? j.id : '', y = read?.dataset.key === key ? read.scrollTop : null, parts = [];
  if (at && !j && !reading) at = '';   // one just begun may not be on the list yet
  const now = f.ai?.(), next = now && !now.cloud, onPc = !!j?.agent, who = onPc ? 'The AI on this PC' : 'Claude', can = !j ? (next ? local : ready || local) : onPc ? local : ready;
  const box = el('input', 'askarea jobask'); box.value = draft; box.disabled = !can || j?.state === 'going';
  box.placeholder = !can ? (onPc ? 'OpenCode is not on this PC' : 'Claude Code is not on this PC yet') : !j ? (next ? 'What should the AI on this PC do?' : !ready ? 'Start with “ask local AI to”' : files.length ? 'What should Claude do with ' + (files.length === 1 ? 'it' : 'them') + '?' : 'What should Claude do?') : j.state === 'going' ? who + ' is working. You can leave this page' : j.state === 'asks' ? 'Say what is different, or press Yes, go ahead' : 'Say what to change, or ask about it';
  box.setAttribute('aria-label', box.placeholder); box.addEventListener('input', () => { draft = box.value; });
  box.addEventListener('keydown', e => { if (e.key === 'Escape' && !box.value) return; e.stopPropagation(); if (e.key === 'Escape') { draft = box.value = ''; } if (e.key === 'Enter' && box.value.trim()) j ? more(box.value.trim()) : begin(box.value.trim()); });
  if (!j) {
    const l = list.map(j => { const b = row(name(j), state(j), () => open(j.id)); if (!j.seen) b.querySelector('small').classList.add('need'); return b; });
    if (files.length) parts.push(el('div', 'given', null, el('h3', '', files.length === 1 ? '1 file goes with it' : files.length + ' files go with it'), ...files.map(p => { const b = button('chip', base(p), () => { files = files.filter(x => x !== p); draw(); }); b.title = 'Leave it out'; b.setAttribute('aria-label', 'Leave out ' + base(p)); return b; })));
    o.replaceChildren(...top('Given to Claude', next ? 'This one stays on this PC' : 'Your words leave this PC. Your private notes never do'), el('div', 'joblist' + (files.length ? ' short' : ''), null, ...(l.length ? l : [row('Nothing yet', 'For example: compare three label printers under 30,000 and say which to buy')])), ...parts, box);
  } else {
    const going = j.state === 'going', talk = [];
    j.turns.forEach((t, i) => { talk.push(el('p', 'mine', t.ask)); if (t.answer) talk.push(...f.written(t.answer, u => run({ what: 'link', id: j.id, text: u }).then(ok => ok && f.say('Opening ' + u)))); else if (i === j.turns.length - 1) talk.push(el('p', going ? 'working' : 'why', state(j))); });
    const side = [], act = (n, r, main) => button('btn' + (main ? ' main' : ''), n, r);
    if (j.made.length) side.push(el('h3', '', j.made.length === 1 ? 'A file it made' : 'Files it made'), ...j.made.map(n => row(n, '', async () => { if (await run({ what: 'open', id: j.id, text: n })) f.say('Opening ' + n); })));
    if (j.given.length) side.push(el('h3', '', 'You gave it'), el('p', 'quiet', j.given.join(', ')));
    const last = j.turns.at(-1); side.push(el('div', 'buttons', null, ...(going ? [act('Stop', () => run({ what: 'stop', id: j.id }))] : [j.signIn && act('Sign in to Claude', async () => { if (await run({ what: 'signin' })) f.say('Claude opens its own sign-in'); }, true), !last.answer && act('Try again', () => more('')), j.state === 'asks' && act('Yes, go ahead', () => more('Yes, go ahead.'), true), j.made.length && act('Keep in Downloads', async () => { const d = await run({ what: 'keep', id: j.id }); if (d) { f.say('In your Downloads: ' + d.name); f.showFile(d.dir, d.name, j.made.length > 1); } }, true), last.answer && act('Copy', () => navigator.clipboard.writeText(last.answer).then(() => f.say('Copied'), () => f.say('It could not be copied'))), act('Remove', () => run({ what: 'remove', id: j.id }))]).filter(Boolean)));
    const text = el('div', 'brief jobtext', null, ...talk); text.dataset.key = key; if (going) text.setAttribute('aria-busy', 'true');
    o.replaceChildren(...top(going ? who + ' is working' : 'From ' + (onPc ? 'the AI on this PC' : 'Claude'), going ? 'Started ' + f.when(Date.parse(j.began)) + (timeLeft(usual[j.id]) && ' · ' + timeLeft(usual[j.id])) : state(j)), text, el('div', 'jobside', null, ...side), box); text.scrollTop = y ?? (j.turns.length > 1 ? text.scrollHeight : 0);
  }
  if (had && !box.disabled) { box.focus(); box.setSelectionRange(...sel); } else if (!had && !j && document.activeElement === document.body && can) box.focus();
}
