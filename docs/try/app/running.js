/* What runs now and what starts with Windows, in place of Task Manager. */
import { retry } from './states.js';
export function running(kit) {
  const { $, S, el, button, post, say, go, gb, size } = kit;
  let now = null, starts = null, past = null, error = '', tab = 'now', by = 'load', picked = '', all = false, held = false, timer = 0, turn = 0, rows = new Map(), order = [], busy = new Set();
  const here = () => S.view === 'area' && ['running', 'earlier'].includes(S.area) && !S.hide, page = () => $('open').querySelector('.runpage');
  const reason = async r => (r && (await r.text()).trim()) || kit.gone, share = v => v >= 10 ? Math.round(v) + '%' : v >= .1 ? v.toFixed(1) + '%' : '';
  async function load() {
    clearTimeout(timer); if (!here()) return; const me = ++turn, what = tab, wait = () => { timer = setTimeout(load, 2000); };
    if (document.hidden) return wait();
    const r = await fetch({ now: 'running', starts: 'starts', earlier: 'earlier' }[what]).catch(() => null); if (me !== turn || !here()) return;
    error = r?.ok ? '' : await reason(r); if (r?.ok) { const d = await r.json(); if (what === 'now') now = d; else if (what === 'starts') starts = d; else past = d; }
    draw(); if (what === 'now') wait(); if (what === 'earlier') timer = setTimeout(load, 15000);
  }
  const doing = async (what, name, text) => { const r = await post('do', { what, name }); if (!r.ok) say(await reason(r)); else if (text) say(text); return r.ok; };

  /* a program that was once worth showing stays, so that the list does not jump */
  const heavy = p => p.kind === 'window' || p.stuck || p.kind === 'background' && (busy.has(p.id) || p.cpu >= 1 || p.gpu >= 1 || p.mem >= 300 * 2 ** 20);
  const weight = p => by === 'cpu' ? p.cpu : by === 'mem' ? p.mem : by === 'gpu' ? p.gpu : Math.max(p.cpu / 100, p.gpu / 100, p.mem / (now.total || 1)) + (p.stuck ? 9 : 0);
  const sum = (l, k) => l.reduce((a, p) => a + p[k], 0);
  function words() {   // the one sentence somebody opens this page for
    const l = now.programs.filter(p => p.kind !== 'windows'), stuck = l.filter(p => p.stuck), mem = Math.round(now.used / now.total * 100), top = (k, min) => { const p = [...l].sort((a, b) => b[k] - a[k])[0]; return p && p[k] >= min ? p : null; };
    if (stuck.length) return stuck.length === 1 ? stuck[0].title + ' has stopped answering' : stuck.length + ' programs have stopped answering';
    const c = top('cpu', 25), g = top('gpu', 40), m = mem >= 85 && top('mem', 2 ** 30);
    return c ? `${c.title} keeps the processor busy, ${share(c.cpu)}` : m ? `Memory is ${mem}% full. ${m.title} holds the most, ${gb(m.mem)}` : g ? `${g.title} keeps the graphics busy, ${share(g.gpu)}` : `All calm. ${gb(now.used)} of ${gb(now.total)} memory in use`;
  }
  function rowOf(p) {
    let r = rows.get(p.id); const pick = () => { picked = picked === p.id ? '' : p.id; draw(); };
    if (!r) { const name = el('span'), note = el('small'), b = button('open', null, pick, name, note), cells = [el('span'), el('span'), el('span')]; r = { e: el('div', 'file', null, b, ...cells), b, name, note, cells }; rows.set(p.id, r); }
    const set = (e, t) => { if (e.textContent !== t) e.textContent = t; };
    set(r.name, p.title); set(r.note, p.stuck ? 'Not answering' : p.open > 1 ? p.open + ' windows' : ''); r.note.className = p.stuck ? 'need' : '';
    set(r.cells[0], share(p.cpu)); set(r.cells[1], size(p.mem)); set(r.cells[2], share(p.gpu)); r.e.classList.toggle('at', p.id === picked); r.b.setAttribute('aria-pressed', p.id === picked);
    return r.e;
  }
  function drawNow(tools, list, head) {
    const l = now.programs; for (const p of l) if (heavy(p) && p.kind === 'background') busy.add(p.id);
    const p = l.find(x => x.id === picked); if (!p) picked = '';
    const main = l.filter(heavy), small = l.filter(x => !heavy(x) && x.kind === 'background'), win = l.filter(x => x.kind === 'windows');
    main.sort((a, b) => weight(b) - weight(a)); if ((held || picked) && order.length) main.sort((a, b) => (order.indexOf(a.id) + 1 || 1e4) - (order.indexOf(b.id) + 1 || 1e4));
    order = main.map(x => x.id);
    const rest = (name, x) => el('div', 'file', null, el('span', 'open', name, el('small', '', x.length + (x.length === 1 ? ' program' : ' programs'))), el('span', '', share(sum(x, 'cpu'))), el('span', '', size(sum(x, 'mem'))), el('span', '', share(sum(x, 'gpu'))));
    const name = (a, b) => a.title.localeCompare(b.title), want = [...main.map(rowOf), ...(all ? [...small.sort(name), ...win.sort(name)].map(rowOf) : [small.length && rest('Small ones in the background', small), win.length && rest('Windows itself', win)].filter(Boolean))];
    const sig = p ? p.id + p.title + p.open + p.keep + p.stuck : 'none' + all; if (tools.dataset.sig !== sig) {
      tools.dataset.sig = sig; tools.replaceChildren(...(p ? [el('span', '', p.title), p.open && button('btn' + (p.stuck ? '' : ' main'), 'Show', () => doing('show-program', p.id)), p.open && !p.keep && button('btn', 'Close', () => doing('close-program', p.id, 'Asked it to close').then(() => setTimeout(load, 500))), !p.keep && button('btn' + (p.stuck ? ' main' : ''), 'End it', () => doing('end-program', p.id)), p.keep && el('span', 'quiet', p.keep)].filter(Boolean)
        : [button('btn', all ? 'Show less' : 'Show everything', () => { all = !all; draw(); })])); }
    const sort = (k, t) => { const b = button(by === k ? 'on' : '', t, () => { by = by === k ? 'load' : k; order = []; picked = ''; draw(); list.scrollTop = 0; }); b.setAttribute('aria-pressed', by === k); return b; };
    if (head.dataset.by !== by) { head.dataset.by = by; const k = document.activeElement?.parentNode === head && document.activeElement.textContent; head.replaceChildren(el('span', '', 'Program'), sort('cpu', 'Processor'), sort('mem', 'Memory'), sort('gpu', 'Graphics')); if (k) [...head.querySelectorAll('button')].find(b => b.textContent === k)?.focus(); }
    want.forEach((e, i) => { if (list.children[i] !== e) list.insertBefore(e, list.children[i] || null); }); while (list.children.length > want.length) list.lastChild.remove();
    for (const id of rows.keys()) if (!l.some(x => x.id === id)) rows.delete(id);
  }
  function drawStarts(tools, list) {
    tools.replaceChildren(el('span', 'quiet', starts.length ? 'Switching one off keeps it installed' : 'Nothing starts with Windows'));
    const k = document.activeElement?.dataset?.id;
    list.replaceChildren(...starts.map(s => { const r = kit.flip(s.title, s.keep || (s.all ? 'For everyone on this PC. Windows asks before a change' : s.on ? 'Opens when you sign in' : 'Off'), s.on, async () => { if (s.keep) return say(s.keep); if (s.all) say('Windows asks for permission'); await doing('startup', s.id + '|' + (s.on ? 'off' : 'on')); load(); }), b = r.querySelector('button'); b.dataset.id = s.id; if (s.keep) b.setAttribute('aria-disabled', 'true'); return r; }));
    if (k) list.querySelector(`[data-id="${k}"]`)?.focus();
  }
  /* what slowed the PC, the newest first */
  const clock = t => { const d = new Date(t), m = d.getMinutes(); return (d.getHours() % 12 || 12) + ':' + String(m).padStart(2, '0'); }, half = t => new Date(t).getHours() < 12 ? ' AM' : ' PM', day = t => new Date(t).toDateString(), dayOf = t => { const w = kit.when(t); return /[AP]M$/.test(w) ? 'Today' : w; };
  function span(s) { const a = clock(s.from), b = clock(s.to), one = half(s.from) === half(s.to) && day(s.from) === day(s.to); return s.now ? `Since ${a}${half(s.from)}` : a === b && one ? a + half(s.to) : `${a}${one ? '' : half(s.from)} to ${b}${half(s.to)}`; }
  function spell(s) {
    const [w, ...more] = s.who, was = s.now ? 'keeps' : 'kept', also = more.length ? '. Also ' + more.map(m => m.title).join(' and ') : '';
    if (s.what === 'stuck') return [`${w.title} ${s.now ? 'has stopped' : 'stopped'} answering`, span(s)];
    if (s.what === 'memory') return [w ? `${w.title} held the most memory, ${gb(w.much)}` : 'Memory was nearly full', `${span(s)}, up to ${s.peak}% full${also}`];
    return [w ? `${w.title} ${was} the ${s.what} busy` : `The ${s.what} was busy`, `${span(s)}, up to ${s.peak}%${also}`];
  }
  function drawPast(tools, list) {
    const l = past.spells; if (tools.dataset.n !== String(l.length)) { tools.dataset.n = l.length; tools.replaceChildren(...(l.length ? [button('btn', 'Forget all this', () => doing('earlier-forget', ''))] : [])); }
    const key = JSON.stringify(l); if (list.dataset.key === key) return; list.dataset.key = key; const out = []; let at = '';
    for (const s of l) { const d = day(s.to); if (d !== at) { at = d; out.push(el('h2', '', dayOf(s.to))); } out.push(el('div', 'row', ...spell(s).map((t, i) => i ? el('small', '', t) : t))); }
    list.replaceChildren(...out);
  }
  const pastWords = () => { const n = past.spells.length, on = past.spells.find(s => s.now); return on ? spell(on)[0] : n ? `The PC was slow ${n === 1 ? 'once' : n + ' times'} in the last 2 days` : `Nothing has slowed this PC since ${clock(past.since)}${half(past.since)}${dayOf(past.since) === 'Today' ? '' : ', ' + dayOf(past.since).replace('Yest', 'yest')}`; };
  function draw() {
    if (!here()) return;
    if (!page() || page().dataset.tab !== tab) {
      const list = el('div', 'files ' + ({ now: 'runlist', starts: 'startlist', earlier: 'startlist pastlist' }[tab])), title = el('div', 'title runpage', 'Running'), to = t => () => { if (tab === t) return; tab = t; error = ''; draw(); $('open').querySelector('.places .on')?.focus(); load(); }; title.dataset.tab = tab; title.dataset.area = S.area; rows = new Map(); order = [];
      list.addEventListener('pointerenter', () => { held = true; }); list.addEventListener('pointerleave', () => { held = false; });
      $('open').replaceChildren(title, button('quiet back', 'Back', () => go('area', 'pc')), el('div', 'under'), el('nav', 'places', null, button(tab === 'now' ? 'on' : '', 'Running now', to('now')), button(tab === 'earlier' ? 'on' : '', 'What slowed it', to('earlier')), button(tab === 'starts' ? 'on' : '', 'Starts with Windows', to('starts'))), el('div', 'buttons filetools'), el('div', 'file head' + (tab === 'now' ? ' runhead' : '')), list);
    }
    const q = s => $('open').querySelector(s), d = { now, starts, earlier: past }[tab], on = tab === 'starts' && starts ? starts.filter(s => s.on).length : 0;
    q('.under').textContent = error || (!d ? 'Reading…' : tab === 'now' ? words() : tab === 'earlier' ? pastWords() : on === 1 ? '1 program starts with Windows' : on + ' programs start with Windows');
    retry($('open'), error && !d, load);
    if (d) tab === 'now' ? drawNow(q('.filetools'), q('.files'), q('.head')) : tab === 'earlier' ? drawPast(q('.filetools'), q('.files')) : drawStarts(q('.filetools'), q('.files'));
  }
  return {
    fill() {
      if (S.hide) { clearTimeout(timer); turn++; now = starts = past = null; picked = ''; rows.clear(); return $('open').replaceChildren(el('div', 'title', 'Running'), button('quiet back', 'Back', () => go('area', 'pc')), el('div', 'under', 'Details are hidden')); }
      if (page()?.dataset.area === S.area) return;
      tab = S.area === 'earlier' ? 'earlier' : 'now'; by = 'load'; picked = ''; all = held = false; busy = new Set(); now = starts = past = null; error = ''; draw(); load();
    },
    again: () => { if (here()) { picked = ''; load(); } },
  };
}
