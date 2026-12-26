/* Walking the map of everything: one thing at a time, with where it is, what stops if it goes and what it needs. */
import { retry } from './states.js';
export function walking(kit) {
  const { $, S, el, button, go } = kit;
  let at = 'pc', node = null, found = null, q = '', error = '', turn = 0, wait = 0;
  const here = () => S.view === 'area' && S.area === 'atlas' && !S.hide;
  async function load() {
    const me = ++turn, path = q.trim() ? 'atlas?q=' + encodeURIComponent(q.trim()) : 'atlas?at=' + encodeURIComponent(at);
    const r = await fetch(path).catch(() => null), text = r ? await r.text().catch(() => '') : '';   // a refusal is words, not data
    let d = null; if (r?.ok) try { d = JSON.parse(text); } catch { }
    const why = d ? '' : (!r?.ok && text.trim()) || kit.gone;
    if (me !== turn) return;
    if (!d && at !== 'pc' && !q.trim()) { at = 'pc'; return load(); }   // what was open is no longer there
    error = why; if (q.trim()) found = d?.found ?? null; else { node = d; found = null; } draw();
  }
  function open(id) { at = id; q = ''; const f = $('open').querySelector('.name'); if (f) f.value = ''; load().then(() => { const l = $('open').querySelector('.backlist'); if (l) l.scrollTop = 0; }); }
  const head = (t, more) => el('h2', '', t, more && el('small', '', more));
  const row = x => { const b = button('open', x.name, () => open(x.id), el('small', '', [x.kind === 'area' ? '' : x.kind, x.how].filter(Boolean).join(', '))); b.dataset.id = x.id; return el('div', 'file', null, b, el('span', '')); };
  const plural = c => c.n + ' ' + c.kind + (c.n === 1 ? '' : c.kind.endsWith('s') ? 'es' : 's');
  function rows() {
    if (error) return [el('div', 'row', error)];
    if (q.trim()) return !found ? [el('div', 'row', 'Reading…')] : found.length ? found.map(row) : [el('div', 'row', 'Nothing on the map has that in its name')];
    if (!node) return [el('div', 'row', 'Reading…')];
    const out = [];
    const about = [node.kind === 'area' ? '' : node.kind, ...(node.facts || []), node.state === 'needs_you' ? 'needs you' : node.state, node.counts?.length && 'joined to ' + node.counts.map(plural).join(', ')].filter(Boolean).join('. ');
    if (about) out.push(el('div', 'file', null, el('div', 'row', node.outside ? 'From outside this PC' : 'About it', el('small', '', about)), el('span', '')));
    for (const [title, list, more] of [['If it goes, this goes or changes', node.stops], ['It needs', node.leans], ['Also joined to', node.other], ['In here', node.holds]])
      if (list?.length) out.push(head(title, more), ...list.map(row));
    if (node.more) out.push(el('div', 'row', node.more + ' more are not listed. Search for one by its name'));
    if (node.failed?.length) out.push(el('div', 'row', 'Not read, so it may be missing here: ' + node.failed.join(', ')));
    return out;
  }
  function draw() {
    if (kit.held(draw)) return;
    if (!here()) return; const o = $('open'), key = document.activeElement?.closest('#open') && document.activeElement.dataset.id;
    if (!o.querySelector('.atlaspath')) {
      const f = el('input', 'name'); f.placeholder = 'Find anything on this PC'; f.setAttribute('aria-label', f.placeholder); f.addEventListener('input', () => { q = f.value; found = null; clearTimeout(wait); wait = setTimeout(load, 250); draw(); });
      o.replaceChildren(el('div', 'title', 'Map of everything'), button('quiet back', 'Back', () => go('area', 'pc')), el('div', 'under'), el('div', 'buttons filetools', null, f, el('span', 'atlaspath')), el('div', 'files backlist'));
      f.focus({ preventScroll: true });
    }
    o.querySelector('.under').textContent = q.trim() ? 'Found on the map' : node ? [...node.path.map(p => p.name), node.name].join(' › ') : 'Everything on this PC, and what depends on what';
    o.querySelector('.atlaspath').replaceChildren(...(!q.trim() && node?.path?.length ? [button('btn', 'Up to ' + node.path.at(-1).name, () => open(node.path.at(-1).id))] : []));
    o.querySelector('.backlist').replaceChildren(...rows()); retry(o, !!error, load); if (key) [...o.querySelectorAll('.open')].find(b => b.dataset.id === key)?.focus({ preventScroll: true });
  }
  return {
    to(id) { at = id; q = ''; node = found = null; $('open').querySelector('.atlaspath')?.closest('.filetools')?.remove(); },
    fill() {
      if (S.hide) { clearTimeout(wait); turn++; node = found = null; q = ''; at = 'pc'; return $('open').replaceChildren(el('div', 'title', 'Map of everything'), button('quiet back', 'Back', () => go('area', 'pc')), el('div', 'under', 'Details are hidden')); }
      if ($('open').querySelector('.atlaspath')) return;
      error = ''; node = found = null; q = ''; draw(); load();
    },
  };
}
