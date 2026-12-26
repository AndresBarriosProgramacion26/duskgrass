/* A panel the AI chose the blocks of. Duskgrass draws every one with its own controls, and everything the AI wrote
   goes in as text, never as markup. blocks.go decides what may be here. */
let f, id = '', now = null;
export function start(x) { f = x; }
export function show(panel) { id = panel; if (now?.id === id) draw(); else f.reply('Drawing…'); }
export function news(d) { now = d; if (d.id === id) draw(); }
export function forget() { id = ''; }

const table = (columns, rows) => { const { el } = f; return el('table', '', null, el('thead', '', null, el('tr', '', null, ...columns.map(c => el('th', '', c)))), el('tbody', '', null, ...rows.map(r => el('tr', '', null, ...r.map(c => el('td', '', c)))))); };
const number = v => Number(v.toFixed(2)).toLocaleString('en-US');
function chart(b) {
  const { el } = f, most = Math.max(...b.points.map(p => p.value)) || 1, unit = b.unit ? ' ' + b.unit : '';
  if (b.kind === 'line') {
    const svg = (tag, attrs) => { const e = document.createElementNS('http://www.w3.org/2000/svg', tag); for (const [k, v] of Object.entries(attrs)) e.setAttribute(k, v); return e; };
    const at = (p, i) => [(i + .5) * 1000 / b.points.length, 108 - 100 * p.value / most], g = svg('svg', { viewBox: '0 0 1000 116', preserveAspectRatio: 'none', 'aria-hidden': 'true' });
    g.append(svg('polyline', { points: b.points.map(at).join(' ') }), ...b.points.map((p, i) => svg('path', { d: `M${at(p, i)}h0`, class: 'dot' })));
    const c = el('div', 'line', null, g, el('div', 'under-line', null, ...b.points.map(p => el('span', '', null, el('b', '', number(p.value) + unit), el('small', '', p.label)))));
    return c;
  }
  return el('div', 'bars', null, ...b.points.map(p => { const i = el('i'); i.style.width = (100 * p.value / most).toFixed(1) + '%'; return el('div', '', null, el('span', '', p.label), el('div', 'track', null, i), el('span', 'n', number(p.value) + unit)); }));
}
function form(b) {
  const { el, button } = f, values = b.fields.map(() => '');
  const send = () => { const said = b.fields.map((x, i) => values[i].trim() && x.label + ': ' + values[i].trim()).filter(Boolean).join('; '); if (said) f.ask(said); };
  return el('form', '', null, ...b.fields.map((x, i) => {
    if (x.kind === 'choice') {
      const row = el('div', 'choices', null, ...x.options.map(o => { const c = button('', o, () => { values[i] = o; for (const y of row.children) { y.classList.toggle('on', y === c); y.setAttribute('aria-pressed', y === c); } }); c.type = 'button'; c.setAttribute('aria-pressed', 'false'); return c; }));
      return el('div', 'field', null, el('small', '', x.label), row);
    }
    const input = el('input', 'name'); input.setAttribute('aria-label', x.label); input.autocomplete = 'off'; if (x.kind === 'number') input.inputMode = 'decimal';
    input.addEventListener('input', () => values[i] = input.value);
    input.addEventListener('keydown', e => { if (e.key === 'Escape') return; e.stopPropagation(); if (e.key === 'Enter') { e.preventDefault(); send(); } });
    return el('label', 'field', null, el('small', '', x.label), input);
  }), (() => { const go = button('btn main', b.submit, send); go.type = 'button'; return go; })());
}
function control(b) {
  const { el } = f, name = b.what === 'volume' ? 'Volume' : 'Screen brightness', input = el('input', 'volume'), level = el('span', 'level');
  Object.assign(input, { type: 'range', min: 0, max: 100, step: 1, value: b.now ?? 50 }); input.setAttribute('aria-label', name);
  const paint = () => { input.style.setProperty('--at', input.value + '%'); level.textContent = input.value + '%'; };
  let wait, sent = 0;
  input.addEventListener('input', () => { paint(); clearTimeout(wait); wait = setTimeout(set, Math.max(0, 150 - (Date.now() - sent))); });
  input.addEventListener('keydown', e => { if (e.key !== 'Escape') e.stopPropagation(); });
  const set = async () => { sent = Date.now(); const r = await f.post('do', { what: b.what === 'volume' ? 'volume' : 'screen', name: String(input.value) }); if (!r.ok) f.say((await r.text()).trim() || 'That didn’t happen'); };
  paint();
  return el('div', 'slide', null, el('div', '', null, el('span', '', name), level), input);
}
const meter = b => { const { el } = f; return el('div', '', null, ...(b.reading || []).map(r => { const i = el('i'); i.style.width = (100 * r.part).toFixed(1) + '%'; return el('div', 'row', r.title, el('small', '', r.note), el('div', 'meter' + (r.part > .9 ? ' full' : ''), null, i)); })); };

function block(b) {
  const { el, button } = f;
  switch (b.type) {
    case 'text': return el('p', '', b.text);
    case 'facts': return el('div', '', null, ...b.pairs.map(p => el('div', 'row', p.value, el('small', '', p.label))));
    case 'table': return table(b.columns, b.rows);
    case 'chart': return chart(b);
    case 'list': return el(b.numbered ? 'ol' : 'ul', '', null, ...b.items.map(t => el('li', '', t)));
    case 'choice': return el('div', '', null, b.text && el('p', '', b.text), el('div', 'choices', null, ...b.options.map(o => button('', o, () => f.ask(o)))));
    case 'form': return form(b);
    case 'control': return control(b);
    case 'meter': return meter(b);
    case 'buttons': return el('div', 'buttons', null, ...b.buttons.filter(x => x.action !== 'page').map(x => button('btn', x.label, () => f.act(x.action, x.name, x.label))));
  }
  return null;
}
/* the blocks already drawn stay as they are, so what is being typed or dragged is not lost when the next one comes */
function draw() {
  const { $, el, button, row } = f, box = $('reply');
  let card = box.querySelector('.panel');
  if (!card || card.dataset.id !== now.id) {
    if (!box.classList.contains('on')) return;   // closed while it was still being drawn: it stays closed
    f.reply(' '); card = el('div', 'panel'); card.dataset.id = now.id; box.replaceChildren(card);
    card.append(el('h2', ''), el('div', 'parts'), el('small', 'from', ''));
  }
  const [title, parts, from] = card.children;
  title.textContent = now.title;
  for (const b of now.blocks.slice(parts.children.length)) {
    const part = el('div', 'part p-' + b.type, null, block(b));
    for (const x of (b.buttons || []).filter(x => x.action === 'page')) part.append(row(x.label, '', () => f.go('area', x.name)));
    parts.append(part);
  }
  from.textContent = !now.done ? 'Drawing…' : now.why ? now.why : now.by !== 'Duskgrass' && now.blocks.some(b => ['table', 'chart', 'facts'].includes(b.type)) ? `Drawn by ${now.by}. Check figures that matter` : `Drawn by ${now.by}`;
  from.classList.toggle('wait', !now.done);
}
