'use strict';
/* Several things from one sentence. A plain one, such as "work mode, volume 30 and open Zen", is taken apart here and needs no AI;
   the AI on this PC takes apart the rest. The helper does them one after the other and says how far it is. */
let f, now = null, id = '', hiding = 0;
export function start(tools) { f = tools; }

/* ---------- taking a sentence apart ---------- */
const word = (name, part) => (' ' + name.toLowerCase().replace(/[^\p{L}\p{N}]+/gu, ' ') + ' ').includes(' ' + part + ' ');
const only = (list, part) => { const l = list.filter(x => x.name.toLowerCase() === part), m = l.length ? l : part.length > 2 ? list.filter(x => word(x.name, part)) : []; return m.length === 1 ? m[0] : null; };   // sure, or nothing
// sound and screen need nothing but the words themselves, so the box reads them here as well. null: a number out of range
export function level(t) {
  let m;
  if (m = /^(?:set |turn )?(?:the )?(?:volume|sound)(?: to| at| up to| down to)? (\d{1,3}) ?%?$/.exec(t)) return +m[1] <= 100 ? { action: 'volume', name: m[1] } : null;
  if (/^(?:mute|sound off|turn (?:off )?the sound(?: off)?)$/.test(t) && !/^turn the sound$/.test(t)) return { action: 'mute', name: '' }; if (/^(?:unmute|sound on|turn (?:on )?the sound(?: on)?)$/.test(t) && !/^turn the sound$/.test(t)) return { action: 'unmute', name: '' };
  if (m = /^(?:(?:set |make )?(?:the )?screen )?(brighter|dimmer)$/.exec(t)) return { action: 'screen', name: m[1] }; if (m = /^(?:set )?(?:the )?screen(?: to| at)? (\d{1,3}) ?%?$/.exec(t)) return +m[1] <= 100 ? { action: 'screen', name: m[1] } : null;
}
function one(text, installed) {
  let t = text.toLowerCase().replace(/^(?:please|also)\s+/, '').replace(/\s+please$/, '').replace(/[.!]+$/, '').trim();
  const set = level(t); if (set !== undefined) return set;
  const show = /^(?:show|show me|go to)\s+/.test(t); t = t.replace(/^(?:open|start|launch|run|play|switch to|turn on|put on|go to|show me|show)\s+(?:the |my )?/, '');
  const st = f.S.state || {}, mode = (st.modes || []).find(m => m.name.toLowerCase() === t.replace(/\s+mode$/, '')); if (mode && !show) return { action: 'mode', name: mode.name };
  const area = f.areas.find(a => a.name.toLowerCase() === t); if (area) return { action: 'page', name: area.id };
  const apps = [...new Set([...(st.apps || []), ...installed])].map(name => ({ name })), app = only(apps, t), game = f.S.hide ? null : only((st.games || []).map(g => ({ name: f.tidy(g.name), id: g.id })), t);
  return app && game ? null : app ? { action: 'app', name: app.name } : game ? { action: 'game', name: game.id, title: game.name } : null;
}
export function take(q, installed = []) {
  const parts = q.trim().split(/\s*[,;]\s*(?:and\s+)?(?:then\s+)?|\s+and\s+then\s+|\s+then\s+|\s+and\s+/i).filter(Boolean), out = []; if (parts.length < 2) return null;
  const whole = q.toLowerCase().replace(/[^\p{L}\p{N}]+/gu, ' ').trim().replace(/^(?:open|start|launch|play) /, ''); if ([...installed, ...(f.S.state?.apps || []), ...(f.S.state?.games || []).map(g => f.tidy(g.name))].some(n => word(n, whole))) return null;   // one name with an "and" in it
  for (let i = 0; i < parts.length; i++) {
    if (/^(?:please\s+)?remind me\b/i.test(parts[i])) { const at = q.toLowerCase().lastIndexOf('remind me'); if (q.toLowerCase().indexOf('remind me') !== at) return null; out.push({ action: 'remind', name: q.slice(at).trim() }); break; }   // the rest belongs to it
    const s = one(parts[i], installed); if (!s) return null; out.push(s);
  }
  return out.length > 1 && out.length <= 5 && out.filter(s => s.action === 'page').length < 2 ? out : null;
}
const NAMES = { mode: s => s.name + ' mode', app: s => s.name, game: s => s.title, volume: s => `sound at ${+s.name}%`, mute: () => 'sound off', unmute: () => 'sound on', screen: s => /\d/.test(s.name) ? `screen at ${+s.name}%` : 'screen ' + s.name, page: s => f.areas.find(a => a.id === s.name).name, remind: s => 'a reminder' };
export function matches(q, installed) {
  const l = take(q, installed); if (!l) return []; const name = l.map(s => NAMES[s.action](s)).join(', ');
  return [{ name: name[0].toUpperCase() + name.slice(1), kind: l.length + ' steps', run: () => run(l) }];
}

/* ---------- how far it is ---------- */
const send = body => fetch('steps', { method: 'POST', headers: { 'X-Field': '1', 'Content-Type': 'application/json' }, body: JSON.stringify(body) }).catch(() => ({ ok: false, text: async () => f.gone }));
async function run(list) { f.reply('Starting…'); const r = await send({ steps: list.map(s => ({ action: s.action, name: s.name })) }); if (!r.ok) return f.reply((await r.text()).trim() || 'That didn’t happen'); show((await r.json()).id); }
export function show(run) { id = run; if (now?.id === id) draw(); }
/* stops the list that is being done, wherever it was asked from; true if there was one */
export function stop() { if (!now || now.over) return false; id = now.id; send({ stop: true }); draw(); return true; }
export function news(d) {
  now = d; if (d.id !== id && !d.over && !f.$('reply').classList.contains('on')) id = d.id;   // a list begun elsewhere is shown too
  if (d.id !== id) return; const page = d.over && d.list.find(s => s.page && s.state === 'done'); if (!page) return draw();
  id = ''; f.reply(''); f.go('area', page.page); const bad = d.list.find(s => s.state === 'failed'); if (bad) f.say(bad.words + ': ' + bad.why);   // the page comes last, and the reply is not seen there
}
const STATES = { waits: 'Waiting', going: 'Now', done: 'Done', failed: 'Did not work', left: 'Left' };
function draw() {
  const { $, el, button } = f, box = $('reply'), fine = now.over && now.list.every(s => s.state === 'done'); clearTimeout(hiding);
  f.reply(' '); box.replaceChildren(el('div', 'chain', null, ...now.list.map(s => { const r = el('div', s.state, null, el('span', '', s.words), el('small', '', s.why || STATES[s.state])); return r; })), ...(now.over ? [] : [button('btn', 'Stop', () => send({ stop: true })), el('small', '', 'or press Esc')]));
  if (fine) { const mine = now; hiding = setTimeout(() => { if (now === mine && box.querySelector('.chain')) f.reply(''); }, 4000); }
}
