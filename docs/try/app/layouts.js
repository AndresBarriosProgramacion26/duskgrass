/* Where the windows lie, kept under a name and brought back. */
import { retry } from './states.js';
export function arranging(kit) {
  const { $, S, el, button, post, say, go, gone } = kit;
  let list = null, error = '', typed = '';
  const here = () => S.view === 'area' && S.area === 'layouts' && !S.hide, why = async r => (r && (await r.text()).trim()) || gone;
  async function load() { const r = await fetch('layouts').catch(() => null); if (!here()) return; error = r?.ok ? '' : await why(r); if (r?.ok) list = (await r.json()).list; draw(); }
  async function ask(what, name, done) { const r = await post('do', { what, name }).catch(() => null); if (!r?.ok) say(await why(r)); else say(done); load(); }
  function draw() {
    if (kit.held(draw) || !here()) return;
    const i = el('input', 'name'); i.value = typed; i.placeholder = 'Name, such as Work'; i.setAttribute('aria-label', 'Name of the layout'); i.maxLength = 40;
    const save = () => { const n = typed.trim(); if (!n) return i.focus(); typed = ''; ask('layout-save', n, 'Saved as ' + n); };
    i.addEventListener('input', () => { typed = i.value; }); i.addEventListener('keydown', e => { e.stopPropagation(); if (e.key === 'Enter') save(); if (e.key === 'Escape') i.blur(); });
    const rows = (list || []).map(l => { const b = button('open', null, () => ask('layout', l.name, l.name + ' is back')); b.append(el('span', '', l.name), el('small', '', l.windows === 1 ? '1 window' : l.windows + ' windows')); const x = button('quiet', 'Forget', () => ask('layout-forget', l.name, 'Forgotten')); x.setAttribute('aria-label', 'Forget ' + l.name); return el('div', 'file', null, b, x); });
    $('open').replaceChildren(el('div', 'title layoutpage', 'Window layouts'), el('div', 'under', error || (!list ? 'Reading…' : list.length ? 'Choose one to put the open windows back. Saving under a used name replaces it' : 'Arrange your windows, then save them under a name')), button('quiet back', 'Back', () => go('area', 'pc')),
      el('div', 'buttons filetools', null, i, button('btn main', 'Save this layout', save)), el('div', 'files copylist', null, ...rows));
    retry($('open'), error && !list, load);
  }
  return { fill() { if (S.hide) { list = null; typed = ''; return $('open').replaceChildren(el('div', 'title', 'Window layouts'), button('quiet back', 'Back', () => go('area', 'pc')), el('div', 'under', 'Details are hidden')); } if ($('open').querySelector('.layoutpage')) return; list = null; error = ''; draw(); load(); } };
}
