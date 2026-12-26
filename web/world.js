/* The world on one map, drawn the way the PC map is: land by its coastline, and a hill wherever something is happening,
   taller the more there is of it. Every line says who said it and when. What a feed says is put in as plain words. */
import { LINES, ZONES } from './land.js';
import { contour } from './topo.js';

const KINDS = [['', 'All'], ['trending', 'Trending'], ['conflict', 'Conflicts'], ['disaster', 'Disasters'], ['health', 'Outbreaks'], ['politics', 'Politics'], ['here', 'Near you']];
const LABEL = { official: 'Official', report: 'Report', unconfirmed: 'Unconfirmed' };
const OLD = { 'Asia/Calcutta': 'Asia/Kolkata', 'Asia/Saigon': 'Asia/Ho_Chi_Minh', 'Asia/Katmandu': 'Asia/Kathmandu', 'Asia/Rangoon': 'Asia/Yangon', 'Europe/Kiev': 'Europe/Kyiv' };
const STEP = 8, TOP = 82, FOOT = -58;   // degrees of latitude shown; the ice at the bottom says nothing
const miller = lat => 1.25 * Math.asinh(Math.tan(.8 * lat * Math.PI / 180));

export function worlding(kit) {
  const { $, S, el, button, post, say, go, gone } = kit;
  let data = null, error = '', kind = '', label = '', words = '', chosen = '', place = null, sources = false, timer = 0, turn = 0;
  let root = null, cv, list, chips, card, state, view = { k: 1, x: 0, y: 0 }, dots = [], over = null, drag = null;
  const here = () => S.view === 'area' && S.area === 'world' && !S.hide;
  const zone = () => { const z = Intl.DateTimeFormat().resolvedOptions().timeZone; return ZONES[OLD[z] || z]; };
  const ago = at => { const m = Math.max(0, Math.round((Date.now() - Date.parse(at)) / 6e4)); return m < 2 ? 'just now' : m < 60 ? m + ' min ago' : m < 48 * 60 ? Math.round(m / 60) + ' h ago' : Math.round(m / 1440) + ' days ago'; };
  const far = (i, at) => { const r = Math.PI / 180, a = Math.sin((i.lat - at[0]) * r / 2) ** 2 + Math.cos(at[0] * r) * Math.cos(i.lat * r) * Math.sin((i.lon - at[1]) * r / 2) ** 2; return 12742 * Math.asin(Math.min(1, Math.sqrt(a))); };

  const passes = i => {
    if (label && i.label !== label) return false;
    if (kind === 'trending') { if (!i.also?.length) return false; }
    else if (kind === 'here') { const z = zone(); if (!z || !i.placed || far(i, z) > 1500) return false; }
    else if (kind && i.kind !== kind) return false;
    if (words) { const t = (i.title + ' ' + (i.text || '') + ' ' + (i.place || '') + ' ' + i.source + ' ' + (i.also || []).join(' ')).toLowerCase(); if (!words.toLowerCase().split(/\s+/).every(w => t.includes(w))) return false; }
    return true;
  };
  const found = () => (data?.items || []).filter(passes).sort(kind === 'trending' ? (a, b) => b.also.length - a.also.length : () => 0);

  /* ---------- reading ---------- */
  async function load(again) {
    const me = ++turn; clearTimeout(timer);
    const r = await fetch('world' + (again ? '?again=1' : '')).catch(() => null);
    const got = r?.ok ? await r.json().catch(() => null) : null;
    if (me !== turn || !here()) return;
    if (got) { data = got; error = ''; } else error = (r && !r.ok && (await r.text()).trim()) || gone;
    draw();
    timer = setTimeout(() => here() && !document.hidden ? load() : timer = 0, data?.reading ? 2500 : 5 * 60000);
  }
  async function send(path, body) { const r = await post('world/' + path, body); if (!r.ok) say((await r.text()).trim() || gone); return r.ok; }

  /* ---------- the map ---------- */
  let W = 1280, H = 690;
  const base = () => { const w = W / (2 * Math.PI), tall = (miller(TOP) - miller(FOOT)) * w; return { w, top: Math.max(0, (H - tall) / 2) }; };
  const xy = (lat, lon) => { const { w, top } = base(); return [((lon + 180) * Math.PI / 180 * w - view.x) * view.k, ((miller(TOP) - miller(lat)) * w + top - view.y) * view.k]; };
  const hold = () => { view.k = Math.max(1, Math.min(8, view.k)); view.x = Math.max(0, Math.min(W - W / view.k, view.x)); view.y = Math.max(0, Math.min(H - H / view.k, view.y)); };
  /* where the sun is overhead, near enough for shading the night */
  const sun = now => { const d = now / 864e5 - 10957.5, g = (357.529 + .98560028 * d) * Math.PI / 180, l = (280.459 + .98564736 * d + 1.915 * Math.sin(g) + .02 * Math.sin(2 * g)) * Math.PI / 180, e = 23.439 * Math.PI / 180, dec = Math.asin(Math.sin(e) * Math.sin(l)), ra = Math.atan2(Math.cos(e) * Math.sin(l), Math.cos(l)), gmst = (280.46061837 + 360.98564736629 * d) % 360; return { dec, lon: ((ra * 180 / Math.PI - gmst) % 360 + 540) % 360 - 180 }; };

  function paint() {
    if (!cv?.isConnected) return;
    const k = cv.getBoundingClientRect().width / W || 1, d = Math.min(2, (devicePixelRatio || 1) * k);
    if (cv.width !== Math.round(W * d)) { cv.width = Math.round(W * d); cv.height = Math.round(H * d); }
    const c = cv.getContext('2d'); c.setTransform(d, 0, 0, d, 0, 0); c.clearRect(0, 0, W, H);
    // night
    const s = sun(Date.now()), edge = [];
    for (let lon = -180; lon <= 180; lon += 3) edge.push(xy(Math.max(FOOT, Math.min(TOP, Math.atan(-Math.cos((lon - s.lon) * Math.PI / 180) / Math.tan(s.dec || 1e-6)) * 180 / Math.PI)), lon));
    const dark = s.dec > 0 ? FOOT : TOP;
    c.beginPath(); edge.forEach(([x, y], i) => i ? c.lineTo(x, y) : c.moveTo(x, y)); c.lineTo(...xy(dark, 180)); c.lineTo(...xy(dark, -180)); c.fillStyle = 'rgba(0,0,0,.28)'; c.fill();
    // land
    c.beginPath();
    for (const l of LINES) {
      let x = l[0], y = l[1], up = false;
      for (let i = 0; i < l.length; i += 2) {
        const step = i ? l[i] : 0; if (i) { x += step; y += l[i + 1]; }
        if (y < FOOT * 10 || y > TOP * 10 || Math.abs(x) >= 1799) { up = false; continue; }
        if (up && Math.abs(step) < 900) c.lineTo(...xy(y / 10, x / 10)); else c.moveTo(...xy(y / 10, x / 10));
        up = true;
      }
    }
    c.lineWidth = 1; c.strokeStyle = 'rgba(227,215,219,.34)'; c.stroke();
    // hills: the same height lines as the PC map
    const items = found().filter(i => i.placed), at = new Map();
    for (const i of items) { const [x, y] = xy(i.lat, i.lon), key = Math.round(x / 14) + ',' + Math.round(y / 14), p = at.get(key) || at.set(key, { x, y, list: [], high: 0 }).get(key); p.list.push(i); p.high += i.weight + (i.also?.length || 0) * .1; }
    dots = [...at.values()];
    const cols = Math.ceil(W / STEP) + 1, rows = Math.ceil(H / STEP) + 1, f = new Float32Array(cols * rows);
    for (const p of dots) {
      const high = .2 + Math.min(1.3, Math.log1p(p.high) * .55), wide = 16 + high * 14, r = wide * 3;
      for (let j = Math.max(0, (p.y - r) / STEP | 0); j <= Math.min(rows - 1, (p.y + r) / STEP | 0); j++) for (let i = Math.max(0, (p.x - r) / STEP | 0); i <= Math.min(cols - 1, (p.x + r) / STEP | 0); i++) f[j * cols + i] += high * Math.exp(-((i * STEP - p.x) ** 2 + (j * STEP - p.y) ** 2) / (2 * wide * wide));
    }
    for (let level = .18, n = 0; level < 2.6; level += .16, n++) { c.beginPath(); contour(c, f, cols, rows, level, STEP); c.strokeStyle = n % 4 === 3 ? 'rgba(255,224,214,.55)' : 'rgba(227,215,219,.2)'; c.lineWidth = n % 4 === 3 ? 1.3 : 1; c.stroke(); }
    // one mark for each place: full for an official word, a ring for a report, a broken ring for the unconfirmed
    for (const p of dots) {
      const best = p.list.some(i => i.label === 'official') ? 'official' : p.list.some(i => i.label === 'report') ? 'report' : 'unconfirmed', r = 3.5 + Math.min(5, Math.sqrt(p.list.length) - 1) + p.list.reduce((m, i) => Math.max(m, i.weight), 0) * 3;
      const on = p.list.some(i => i.id === chosen || place?.includes(i.id));
      c.beginPath(); c.arc(p.x, p.y, r, 0, 7); c.setLineDash(best === 'unconfirmed' ? [2.5, 2.5] : []);
      c.fillStyle = best === 'official' ? (p.list.some(i => i.label === 'official' && i.weight >= .6) ? '#ffe0d6' : '#f8f2f4') : '#12060a'; c.fill();
      c.lineWidth = 1.6; c.strokeStyle = best === 'unconfirmed' ? '#c0aeb4' : '#f8f2f4'; c.stroke(); c.setLineDash([]);
      if (on) { c.beginPath(); c.arc(p.x, p.y, r + 5, 0, 7); c.lineWidth = 1.2; c.strokeStyle = '#f8f2f4'; c.stroke(); }
    }
    // this PC, from its time zone alone
    const z = zone();
    if (z) { const [x, y] = xy(...z); c.beginPath(); c.moveTo(x, y - 8); c.lineTo(x + 7, y + 5); c.lineTo(x - 7, y + 5); c.closePath(); c.fillStyle = '#f8f2f4'; c.fill(); c.strokeStyle = '#12060a'; c.lineWidth = 1.5; c.stroke(); c.font = '15px "Segoe UI",sans-serif'; c.fillStyle = '#f8f2f4'; c.shadowColor = '#12060a'; c.shadowBlur = 6; c.fillText('This PC', x + 11, y + 6); c.shadowBlur = 0; }
  }

  /* ---------- the lines ---------- */
  function line(i) {
    const open = chosen === i.id;
    const b = button('row worldrow' + (open ? ' on' : ''), i.title, () => { chosen = open ? '' : i.id; lines(); paint(); },
      el('small', '', null, el('span', i.label === 'official' && i.weight >= .6 ? 'need' : i.label, LABEL[i.label]), ' · ' + [i.source, ago(i.at), i.place && (i.named ? 'names ' + i.place : i.place)].filter(Boolean).join(' · ')));
    b.dataset.id = i.id; b.setAttribute('aria-expanded', open);
    if (!open) return b;
    return el('div', 'worldopen', null, b, i.text && el('p', '', i.text), i.also?.length ? el('p', '', 'Also told by ' + i.also.join(', ')) : '',
      el('div', 'buttons', null, ...(i.link ? [button('btn', 'Open the source', () => send('open', { id: i.id }))] : []), ...(i.placed ? [button('btn', 'Show on the map', () => { view.k = 4; const [x, y] = xy(i.lat, i.lon); view.x += (x - W / 2) / view.k; view.y += (y - H / 2) / view.k; hold(); paint(); })] : [])));
  }
  function sourceRows() {
    const add = el('input'); add.className = 'reachbox'; add.placeholder = 'Add a feed by its https address'; add.setAttribute('aria-label', 'Feed to add'); add.spellcheck = false;
    add.onkeydown = async e => { e.stopPropagation(); if (e.key === 'Enter' && add.value.trim() && await send('add', { address: add.value })) { add.value = ''; load(true); } if (e.key === 'Escape') { sources = false; lines(); } };
    return [...data.sources.map(s => {
      const flip = button('row', s.name, async () => { if (await send('source', { id: s.id, on: !s.on })) load(true); }, el('small', '', (!s.on ? 'Off' : s.why ? 'Not read: ' + s.why + (s.read ? '. Showing what it said ' + ago(s.read) : '') : s.read ? 'Read ' + ago(s.read) : 'Not read yet') + ' · ' + LABEL[s.label] + ' · ' + s.terms));
      flip.setAttribute('aria-pressed', s.on);
      return s.own ? el('div', 'worldown', null, flip, button('quiet', 'Take away', async () => { if (await send('drop', { id: s.id })) load(); })) : flip;
    }), el('div', 'row', null, add)];
  }
  function lines() {
    if (!list || !data) return;
    const at = list.scrollTop;
    if (sources) return list.replaceChildren(...sourceRows()), list.scrollTop = at;
    let l = found(); if (place) l = l.filter(i => place.includes(i.id));
    const rows = l.slice(0, 80).map(line);
    if (place) rows.unshift(button('quiet', 'Only this place. Show everywhere', () => { place = null; lines(); paint(); }));
    if (!l.length) rows.push(el('div', 'row', data.reading ? 'Reading the feeds' : words || kind || label ? 'Nothing here matches' : 'Nothing has arrived', el('small', '', words || kind || label ? 'Take a filter off to see more' : 'Sources shows which feeds answered')));
    list.replaceChildren(...rows); list.scrollTop = at;
  }
  function filters() {
    const chip = (text, on, run) => { const b = button('chip', text, run); b.setAttribute('aria-pressed', on); return b; };
    const set = () => { place = null; chosen = ''; sources = false; filters(); lines(); list.scrollTop = 0; paint(); };
    chips.replaceChildren(el('div', '', null, ...KINDS.filter(([k]) => k !== 'here' || zone()).map(([k, t]) => chip(t, kind === k, () => { kind = k; set(); }))),
      el('div', '', null, ...Object.entries(LABEL).map(([k, t]) => chip(t, label === k, () => { label = label === k ? '' : k; set(); }))));
  }
  function hover(e) {
    const r = cv.getBoundingClientRect(), x = (e.clientX - r.left) * W / r.width, y = (e.clientY - r.top) * H / r.height;
    return { x, y, p: dots.find(p => (p.x - x) ** 2 + (p.y - y) ** 2 < 144) };
  }
  function build() {
    cv = el('canvas', 'worldmap'); cv.setAttribute('role', 'img'); cv.setAttribute('aria-label', 'World map. The same lines are listed beside it');
    list = el('div', 'worldlist'); chips = el('div', 'worldchips'); card = el('div', 'hillcard worldcard'); card.hidden = true; state = el('div', 'under');
    const search = el('input'); search.className = 'reachbox worldfind'; search.placeholder = 'Search the world'; search.setAttribute('aria-label', 'Search the world'); search.spellcheck = false; search.value = words;
    search.oninput = () => { words = search.value; sources = false; place = null; lines(); paint(); };
    search.onkeydown = e => { e.stopPropagation(); if (e.key === 'Escape') { if (words) { words = search.value = ''; lines(); paint(); } else go('glance'); } };
    cv.addEventListener('wheel', e => { e.preventDefault(); const { x, y } = hover(e), was = view.k; view.k = Math.max(1, Math.min(8, was * (e.deltaY < 0 ? 1.25 : .8))); view.x += x / was - x / view.k; view.y += y / was - y / view.k; hold(); paint(); }, { passive: false });
    cv.addEventListener('pointerdown', e => { drag = { ...hover(e), vx: view.x, vy: view.y, moved: false }; cv.setPointerCapture(e.pointerId); });
    cv.addEventListener('pointermove', e => {
      const h = hover(e);
      if (drag) { if (Math.abs(h.x - drag.x) + Math.abs(h.y - drag.y) > 4) drag.moved = true; if (drag.moved) { view.x = drag.vx - (h.x - drag.x) / view.k; view.y = drag.vy - (h.y - drag.y) / view.k; hold(); paint(); } return; }
      if (h.p === over) return; over = h.p; card.hidden = !over; cv.style.cursor = over ? 'pointer' : 'default';
      if (over) card.replaceChildren(el('h3', '', over.list[0].place || 'Here'), el('p', '', over.list.length === 1 ? '1 line' : over.list.length + ' lines'), ...over.list.slice(0, 4).map(i => el('p', '', LABEL[i.label] + ': ' + i.title)));
    });
    cv.addEventListener('pointerup', () => { if (drag && !drag.moved) { const l = drag.p?.list; place = l ? l.map(i => i.id) : null; sources = false; chosen = l?.length === 1 ? l[0].id : ''; lines(); list.scrollTop = 0; paint(); } drag = null; });
    cv.addEventListener('dblclick', () => { view = { k: 1, x: 0, y: 0 }; paint(); });
    root = el('div', 'world', null, el('div', 'title', 'The world'), state, cv, card,
      el('p', 'worldkey', 'A taller hill has more happening. A full mark is an official word, a ring a news report, a broken ring unconfirmed. Scroll to come closer. The triangle is this PC, placed by its time zone.'),
      el('div', 'worldside', null, search, chips, list),
      el('div', 'worldtools', null, button('btn', 'Sources', () => { sources = !sources; place = null; lines(); list.scrollTop = 0; }), button('btn', 'Read again', () => load(true)), button('btn', 'PC map', () => go('area', 'map'))),
      button('quiet back', 'Back', () => go('glance')));
    filters();
    $('open').replaceChildren(root);
  }
  function draw() {
    if (kit.held(draw) || !here() || !root?.isConnected) return;
    const failed = data?.sources.filter(s => s.on && s.why) || [];
    state.replaceChildren(error || (data.reading ? 'Reading…' : failed.length ? (failed.length === 1 ? failed[0].name + ' did not answer' : failed.length + ' sources did not answer') : data.items.length + ' lines from the last two weeks'));
    if (error) state.append(button('btn again', 'Try again', () => load(true)));
    if (!list.contains(document.activeElement) || document.activeElement.tagName !== 'INPUT') lines();
    paint();
  }
  return {
    fill() {
      if (S.hide) { turn++; clearTimeout(timer); root = data = null; return $('open').replaceChildren(el('div', 'title', 'The world'), el('div', 'under', 'Details are hidden'), button('quiet back', 'Back', () => go('glance'))); }
      if (root?.isConnected) { if (!timer) load(); return; }
      view = { k: 1, x: 0, y: 0 }; chosen = ''; place = null; sources = false; error = ''; build(); state.textContent = 'Reading…'; if (data) draw(); load();
    },
  };
}
