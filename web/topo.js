'use strict';
/* The PC map in the grass: a topographic map of this PC. Each part is a hill, as tall as it is busy or full, and dotted
   paths join what is using what. The notes are on it too, a hill for each topic. A drive, a program or a topic opens with a click,
   so the map is also a way around. It reads only while it is on the screen. */

const H = 1080, STEP = 12;   // the stage is 1080 high; the height field is sampled every STEP pixels
const REGIONS = { files: ['Files', .2, .31], programs: ['Programs', .5, .4], online: ['Online', .8, .28], mode: ['Mode', .2, .73], notes: ['Notes', .48, .76], hardware: ['Hardware', .77, .71] };
const SLOTS = [[0, -20], [-165, 45], [165, 55], [-85, 140], [95, -110], [-120, -95], [85, 160]];   // where a region's hills stand, far enough apart to read

const el = (tag, cls, text, ...kids) => { const e = document.createElement(tag); if (cls) e.className = cls; if (text != null) e.textContent = text; e.append(...kids); return e; };
const gb = b => { const v = b / 2 ** 30; return v >= 1000 ? (v / 1024).toFixed(1) + ' TB' : v >= 100 ? Math.round(v) + ' GB' : v.toFixed(1) + ' GB'; };
const rate = b => b >= 1e6 ? (b / 1e6).toFixed(1) + ' MB/s' : b >= 1e3 ? Math.round(b / 1e3) + ' KB/s' : 'Quiet';
const clamp = v => Math.max(0, Math.min(1, v || 0));
const many = (n, one) => n + ' ' + one + (n === 1 ? '' : 's');

/* the hills and the paths between them, from one reading */
export function read(slow, fast, kb) {
  const hills = [], paths = [];
  const hill = (region, id, name, note, load, facts = [], open = null) => { hills.push({ id, region, name, note, load: clamp(load), facts, open }); return id; };
  const path = (a, b, set = '') => { if (a && b && a !== b && !paths.some(p => p.a === a && p.b === b || p.a === b && p.b === a)) paths.push({ a, b, set }); };

  const g = fast.gpu, m = fast.mem;
  const cpu = hill('hardware', 'cpu', 'Processor', Math.round(fast.cpu) + '% busy', fast.cpu / 100, [slow.machine?.cpu]);
  const mem = m?.total && hill('hardware', 'memory', 'Memory', gb(m.used) + ' of ' + gb(m.total), m.used / m.total, []);
  const gpu = g && hill('hardware', 'gpu', 'Graphics', `${Math.round(g.load)}% busy, ${Math.round(g.temp)} °C`, g.load / 100, [g.name, g.total && gb(g.used) + ' of ' + gb(g.total) + ' of its memory in use']);

  const drives = {};
  for (const v of (slow.volumes || []).slice(0, SLOTS.length)) {
    const used = v.size ? 1 - v.free / v.size : 0, d = (fast.disks || []).find(x => x.n === v.disk), moving = d ? d.read + d.write : 0;
    drives[v.letter] = hill('files', 'vol:' + v.letter, `${v.label || (v.remote ? 'Network drive' : 'Drive')} (${v.letter}:)`, v.size ? gb(v.free) + ' free' : '', Math.max(used * .7, moving / 2e8), [v.size && gb(v.size) + ' in all', d && rate(moving) + ' on ' + d.name], { kind: 'drive', path: v.letter + ':\\' });
  }

  const reach = {}; for (const c of fast.conns || []) if (!c.to.startsWith('app:')) reach[c.to] = (reach[c.to] || 0) + c.n;
  const net = (fast.nets || []).filter(n => n.up).sort((a, b) => b.in + b.out - a.in - a.out)[0];
  const world = { internet: 'Internet', tailnet: 'Tailscale network', lan: 'Home network' }, out = {};
  for (const k in world) if (reach[k]) out[k] = hill('online', 'w:' + k, world[k], many(reach[k], 'connection'), .2 + reach[k] / 120, []);
  if (net) hill('online', 'net:' + net.id, net.name, rate(net.in + net.out), (net.in + net.out) / 1.2e7, [net.desc]);
  const server = (slow.volumes || []).find(v => v.remote && /vps/i.test(v.label));

  const weight = a => (a.focus ? 1e12 : 0) + (a.cpu + (a.gpu || 0)) * 5e8 + a.mem;
  const apps = (fast.apps || []).filter(a => a.kind !== 'windows').sort((a, b) => weight(b) - weight(a)).slice(0, SLOTS.length - 1);
  for (const a of apps) {
    const id = hill('programs', 'app:' + a.id, a.title || a.id, gb(a.mem) + (a.cpu >= 1 ? ', ' + Math.round(a.cpu) + '% of the processor' : ''),
      Math.max(a.cpu / 25, (a.gpu || 0) / 100, m?.total ? a.mem / m.total * 4 : 0), [a.focus && 'In front', a.gpu >= 1 && Math.round(a.gpu) + '% of the graphics card', a.io > 1e6 && rate(a.io) + ' to disk'], { kind: 'app', names: [a.id, a.title || a.id] });
    if (a.cpu >= 3) path(id, cpu);
    if (a.gpu >= 3 && gpu) path(id, gpu);
    if (m?.total && a.mem > m.total * .06 && mem) path(id, mem);
    for (const c of fast.conns || []) if (c.app === a.id) path(id, out[c.to] || (c.to.startsWith('app:') && apps.some(x => 'app:' + x.id === c.to) ? c.to : null));
    if (server && /^(rclone|sshfs)$/.test(a.id)) path(id, drives[server.letter]);
  }

  const mode = (slow.extra?.modes || []).find(x => x.on);
  if (mode) {
    const id = hill('mode', 'mode', mode.name, 'The mode that is on', .5, [mode.apps?.length && 'Places ' + mode.apps.join(', ')]);
    for (const n of mode.apps || []) { const to = 'app:' + ({ terminal: 'windowsterminal' }[n.toLowerCase()] || n.toLowerCase()); if (hills.some(h => h.id === to)) path(id, to, 'mode'); }
  }
  const topics = [...(kb?.topics || [])].sort((a, b) => b.notes - a.notes).slice(0, SLOTS.length);
  for (const k of topics) {
    const own = (kb.notes || []).filter(n => n.topic === k.id);
    hill('notes', 'kb:' + k.id, k.title, many(k.notes, 'note'), k.notes / 30, own.slice(0, 4).map(n => n.title), { kind: 'note', id: k.id + '/' });
  }
  for (const [i, j] of kb?.links || []) {
    const a = 'kb:' + kb.notes[i]?.topic, b = 'kb:' + kb.notes[j]?.topic;
    if (hills.some(h => h.id === a) && hills.some(h => h.id === b)) path(a, b, 'note');
  }
  return { hills, paths };
}

/* what a report may say of a hill: its kind, never its name */
const KIND = { vol: 'drive', net: 'network', w: 'online', app: 'program', kb: 'notes' }, kindOf = id => KIND[id.split(':')[0]] || id.split(':')[0];
let marking = false, box, es, timer, kb, slow, fast, cv, names, card, state, seen, W = 1920, chosen = '', frame = 0, hooks, ready = false;
const tall = new Map();   // each hill's height as drawn, so that it rises and sinks instead of jumping

export function show(target, on, how) {
  if (!on) return stop();
  if (box === target && target.querySelector('.topo')) return;
  stop(); box = target; hooks = how;
  cv = el('canvas'); names = el('div', 'hills'); card = el('div', 'hillcard'); state = el('p', 'topostate', 'Reading this PC…');
  const back = el('button', 'quiet back', 'Back'), full = el('button', 'quiet full', 'Every part and process');
  back.addEventListener('click', e => { e.stopPropagation(); hooks.back(); });
  full.addEventListener('click', e => { e.stopPropagation(); hooks.full(); });
  const root = el('div', 'topo', null, cv, el('h1', 'topotitle', 'PC map'), names, card, state,
    el('p', 'topokey', 'A taller hill is busier or fuller. Dotted lines join what is in use now; faint ones come from your mode or your notes. Click a drive, a program or notes to open it.'), full, back);
  if (how.point) {
    const key = root.querySelector('.topokey'), usual = key.textContent;
    const mark = on => { marking = on; report.textContent = on ? 'Never mind' : 'Report a problem'; report.setAttribute('aria-pressed', on); key.textContent = on ? 'Press the hill where it went wrong.' : usual; };
    const report = el('button', 'quiet report', ''); report.addEventListener('click', e => { e.stopPropagation(); mark(!marking); });
    root.append(report); mark(!!how.marking?.());
  }
  if (how.world) { const w = el('button', 'quiet world2', 'The world'); w.addEventListener('click', e => { e.stopPropagation(); how.world(); }); root.append(w); }
  root.addEventListener('click', () => pick(''));
  box.replaceChildren(root);
  addEventListener('visibilitychange', watch); addEventListener('resize', size);
  size(); watch();
}
/* nothing is read while nothing of it can be seen */
function watch() {
  if (document.hidden) { es?.close(); es = null; return; }
  if (es) return;
  slow = fast = null;
  notes(); clearInterval(timer); timer = setInterval(notes, 60000);
  es = new EventSource(hooks.events);
  es.addEventListener('slow', e => { slow = JSON.parse(e.data); if (fast) take(); });
  es.addEventListener('fast', e => { fast = JSON.parse(e.data); if (slow) take(); });
  es.onerror = () => { state.textContent = 'The live reading stopped. Go back and open the map again.'; state.hidden = false; };
}
/* the notes' titles and the links between them; no text of any note */
async function notes() {
  if (!hooks.notes || document.hidden) return;
  const at = box, r = await fetch(hooks.notes + '?rev=' + encodeURIComponent(kb?.rev || '')).catch(() => null);
  if (at !== box || !es || r?.status !== 200) return;
  kb = await r.json().catch(() => null); if (slow && fast && es) take();
}
function stop() {
  clearInterval(timer); kb = null; es?.close(); es = null; cancelAnimationFrame(frame); frame = 0; seen = null; chosen = ''; ready = false; tall.clear();
  removeEventListener('visibilitychange', watch); removeEventListener('resize', size);
  if (box?.querySelector('.topo')) box.replaceChildren();
}
function size() {
  if (!box) return;
  const r = box.getBoundingClientRect(), k = r.height / H || 1;
  W = r.width / k || 1920;
  const d = Math.min(2, (devicePixelRatio || 1) * k);
  cv.width = Math.round(W * d); cv.height = Math.round(H * d);
  if (seen) { place(); draw(); }
}
function take() {
  seen = read(slow, fast, kb); state.hidden = true;
  if (chosen && !seen.hills.some(h => h.id === chosen)) chosen = '';
  place(); tell();
  if (!ready || matchMedia('(prefers-reduced-motion: reduce)').matches) { for (const h of seen.hills) tall.set(h.id, h.load); ready = true; return draw(); }
  cancelAnimationFrame(frame);
  const from = new Map(tall), t0 = performance.now();
  const step = t => {
    const k = Math.min(1, (t - t0) / 600), e = 1 - (1 - k) ** 3;
    for (const h of seen.hills) { const a = from.get(h.id) ?? 0; tall.set(h.id, a + (h.load - a) * e); }
    draw(); frame = k < 1 ? requestAnimationFrame(step) : 0;
  };
  frame = requestAnimationFrame(step);
}
/* a hill keeps its place while it is there, whatever its rank becomes */
function place() {
  const taken = {};
  for (const h of seen.hills) { const old = names.querySelector(`[data-id="${CSS.escape(h.id)}"]`); if (old) (taken[h.region] ||= new Set()).add(h.slot = +old.dataset.slot); else h.slot = -1; }
  for (const h of seen.hills) {
    const t = taken[h.region] ||= new Set();
    if (h.slot < 0) { h.slot = SLOTS.findIndex((_, i) => !t.has(i)); t.add(h.slot); }
    const [, x, y] = REGIONS[h.region], s = SLOTS[h.slot] || SLOTS[0];
    h.x = x * W + s[0]; h.y = y * H + s[1];
  }
}
function tell() {
  const keep = new Map([...names.children].map(e => [e.dataset.id || 'r:' + e.textContent, e])), next = [];
  for (const [key, [title, x, y]] of Object.entries(REGIONS)) {
    if (!seen.hills.some(h => h.region === key)) continue;
    const e = keep.get('r:' + title) || el('h2', null, title); e.style.cssText = `left:${x * W}px;top:${y * H - 190}px`; next.push(e);
  }
  for (const h of seen.hills) {
    let e = keep.get(h.id);
    if (!e) {
      e = el('button', 'hill', null, el('span'), el('small')); e.dataset.id = h.id;
      e.addEventListener('click', ev => { ev.stopPropagation(); if (marking) return hooks.point(kindOf(h.id)); const now = seen.hills.find(x => x.id === h.id); if (!now?.open || !hooks.open?.(now.open)) pick(h.id); });
      for (const on of ['pointerenter', 'focus']) e.addEventListener(on, () => pick(h.id));
    }
    e.dataset.slot = h.slot; e.children[0].textContent = h.name; e.children[1].textContent = h.note;
    e.style.cssText = `left:${h.x}px;top:${h.y + 9}px`; e.setAttribute('aria-pressed', chosen === h.id); next.push(e);
  }
  for (const e of [...names.children]) if (!next.includes(e)) e.remove();
  for (const e of next) if (e.parentNode !== names) names.append(e);   // moving one that is already there would lose its focus
  const h = seen.hills.find(x => x.id === chosen);
  card.hidden = !h;
  if (h) {
    const joined = seen.paths.filter(p => p.a === h.id || p.b === h.id).map(p => (seen.hills.find(x => x.id === (p.a === h.id ? p.b : p.a))?.name || '') + ({ mode: ' (set by the mode)', note: ' (linked in your notes)' }[p.set] || ''));
    const node = walkable(h.id), more = node && hooks.walk && el('button', 'quiet walk', 'What depends on it');
    if (more) more.addEventListener('click', e => { e.stopPropagation(); hooks.walk(node); });
    card.replaceChildren(el('h3', null, h.name), el('p', null, h.note), ...h.facts.filter(Boolean).map(f => el('p', null, f)), ...(joined.length ? [el('p', 'joined', 'Joined to ' + joined.join(', '))] : []), ...(more ? [more] : []));
  }
}
/* the same thing on the map of everything, where a hill has one */
function walkable(id) { const [kind, rest] = [id.split(':')[0], id.slice(id.indexOf(':') + 1)]; return kind === 'app' ? id : kind === 'vol' ? 'drive:' + rest : kind === 'w' ? 'net:' + rest : kind === 'kb' ? 'note:' + rest : ''; }
function pick(id) { if (!seen || chosen === id) return; chosen = id; tell(); draw(); }

/* ---------- the drawing: height lines over the grass ---------- */
function draw() {
  const c = cv.getContext('2d'), k = cv.height / H;
  c.setTransform(k, 0, 0, k, 0, 0); c.clearRect(0, 0, W, H);
  const cols = Math.ceil(W / STEP) + 1, rows = Math.ceil(H / STEP) + 1, f = new Float32Array(cols * rows);
  const raise = (x, y, high, wide) => {
    const r = wide * 3, x0 = Math.max(0, (x - r) / STEP | 0), x1 = Math.min(cols - 1, (x + r) / STEP | 0), y0 = Math.max(0, (y - r) / STEP | 0), y1 = Math.min(rows - 1, (y + r) / STEP | 0);
    for (let j = y0; j <= y1; j++) for (let i = x0; i <= x1; i++) f[j * cols + i] += high * Math.exp(-((i * STEP - x) ** 2 + (j * STEP - y) ** 2) / (2 * wide * wide));
  };
  for (const [key, [, x, y]] of Object.entries(REGIONS)) if (seen.hills.some(h => h.region === key)) raise(x * W, y * H, .42, 175);
  for (const h of seen.hills) { const t = tall.get(h.id) || 0; raise(h.x, h.y, .22 + t * .85, 46 + t * 30); }
  let n = 0;
  for (let level = .16; level < 2.4; level += .12, n++) {
    c.beginPath(); contour(c, f, cols, rows, level);
    c.strokeStyle = n % 4 === 3 ? 'rgba(255,224,214,.5)' : 'rgba(227,215,219,.17)'; c.lineWidth = n % 4 === 3 ? 1.4 : 1; c.stroke();
  }
  const at = new Map(seen.hills.map(h => [h.id, h]));
  for (const p of seen.paths) {
    const a = at.get(p.a), b = at.get(p.b); if (!a || !b) continue;
    const lit = chosen && (p.a === chosen || p.b === chosen), dim = chosen && !lit;
    c.beginPath(); c.moveTo(a.x, a.y); c.quadraticCurveTo((a.x + b.x) / 2 + (b.y - a.y) * .12, (a.y + b.y) / 2 - (b.x - a.x) * .12, b.x, b.y);
    c.setLineDash([1, p.set ? 14 : 7]); c.lineCap = 'round'; c.lineWidth = lit ? 3 : 2;
    c.strokeStyle = `rgba(241,243,250,${dim ? .08 : lit ? .95 : p.set ? .28 : .5})`; c.stroke(); c.setLineDash([]);
  }
  for (const h of seen.hills) {
    c.beginPath(); c.arc(h.x, h.y, chosen === h.id ? 6 : 3.5, 0, 7);
    c.fillStyle = h.load > .8 ? '#d6605a' : '#f8f2f4'; c.fill();
  }
}
/* the line where the field passes one level: marching squares, one cell at a time */
export function contour(c, f, cols, rows, level, step = STEP) {
  for (let j = 0; j < rows - 1; j++) for (let i = 0; i < cols - 1; i++) {
    const a = f[j * cols + i], b = f[j * cols + i + 1], d = f[(j + 1) * cols + i], e = f[(j + 1) * cols + i + 1];
    const code = (a > level) | (b > level) << 1 | (e > level) << 2 | (d > level) << 3;
    if (code === 0 || code === 15) continue;
    const x = i * step, y = j * step, t = (p, q) => (level - p) / (q - p) * step;
    const side = [() => [x + t(a, b), y], () => [x + step, y + t(b, e)], () => [x + t(d, e), y + step], () => [x, y + t(a, d)]];   // top, right, bottom, left
    const cut = [[], [[3, 0]], [[0, 1]], [[3, 1]], [[1, 2]], [[3, 0], [1, 2]], [[0, 2]], [[3, 2]], [[2, 3]], [[2, 0]], [[0, 1], [2, 3]], [[2, 1]], [[1, 3]], [[1, 0]], [[0, 3]]][code];
    for (const [p, q] of cut) { c.moveTo(...side[p]()); c.lineTo(...side[q]()); }
  }
}
