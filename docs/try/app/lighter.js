/* Parts of Windows whose job Duskgrass does: each can be switched off, and brought back as it was. */
import { retry } from './states.js';
export function lightening(kit) {
  const { $, S, el, button, post, say, go } = kit;
  let list = null, error = '', turn = 0;
  const here = () => S.view === 'area' && S.area === 'lighter', reason = async r => (r && (await r.text()).trim()) || kit.gone;
  const much = n => n >= 1048576 * 1000 ? (n / 1073741824).toFixed(1) + ' GB' : Math.max(1, Math.round(n / 1048576)) + ' MB';
  async function load() { const me = ++turn, r = await fetch('lighter').catch(() => null), bad = r?.ok ? '' : await reason(r), l = r?.ok ? await r.json() : list; if (me !== turn || !here()) return; error = bad; list = l; draw(); }
  const doing = async (what, id) => { const r = await post('do', { what, name: id }); if (!r.ok) say(await reason(r)); };
  const cost = p => p.state === 'none' ? 'Already off on this PC' : p.state === 'off' ? (p.later ? 'Off from the next time you sign in' : 'Off') + (p.mem ? `. It held ${much(p.mem)}` : '') : p.mem ? `Holds ${much(p.mem)} now` : 'Holds no memory now';
  const row = p => el('div', 'row', p.title, el('small', '', `${cost(p)}. ${p.instead}`),
    p.state !== 'none' && el('div', 'buttons', null, p.state === 'on' ? button('btn', 'Switch off', () => doing('lighter-off', p.id)) : button('btn', 'Bring back', () => doing('lighter-back', p.id))));
  function words() {
    if (error) return error; if (!list) return 'Reading…';
    const off = list.filter(p => p.state === 'off'), held = off.reduce((n, p) => n + (p.later ? 0 : p.mem || 0), 0);
    return off.length ? `${off.length} switched off${held ? ', which held ' + much(held) : ''}` : 'Duskgrass does what these do. Nothing is removed, and each can come back';
  }
  function draw() {
    if (kit.held(draw) || !here()) return;
    const at = document.activeElement?.closest('#open .row')?.dataset.id, l = (list || []).map(p => { const r = row(p); r.dataset.id = p.id; for (const b of r.querySelectorAll('button')) b.setAttribute('aria-label', `${b.textContent}: ${p.title}`); return r; }), half = Math.ceil(l.length / 2);
    $('open').replaceChildren(el('div', 'title lighterpage', 'A lighter PC'), el('div', 'under', words()), el('div', 'left', null, ...l.slice(0, half)), el('div', 'right', null, ...l.slice(half)), button('quiet back', 'Back', () => go('area', 'settings')));
    retry($('open'), error && !list, load);
    if (at) l.find(r => r.dataset.id === at)?.querySelector('button')?.focus();
  }
  return { fill() { if ($('open').querySelector('.lighterpage')) return; list = null; error = ''; draw(); load(); }, again() { if (here()) for (const ms of [500, 4000]) setTimeout(() => here() && load(), ms); } };   // a program that was stopped takes a moment to leave
}
