/* Quiet times: notifications still arrive and wait in the list, without a sound or a banner. */
import { retry } from './states.js';
export function quieting(kit) {
  const { $, S, el, button, post, say, go, choices, flip } = kit;
  let now = null, error = '', typing = 0;
  const here = () => S.view === 'area' && S.area === 'quiet', clock = t => { const d = typeof t === 'string' ? new Date(2000, 0, 1, ...t.split(':')) : new Date(t), m = d.getMinutes(); return (d.getHours() % 12 || 12) + (m ? ':' + String(m).padStart(2, '0') : '') + (d.getHours() < 12 ? ' AM' : ' PM'); };
  const state = () => !now?.on ? '' : now.for ? 'Quiet during ' + now.for : now.until ? 'Quiet until ' + clock(now.until) : 'Quiet until you turn it off';
  async function change(name) { const r = await post('do', { what: 'quiet', name }).catch(() => null); if (!r?.ok) { say((r && (await r.text()).trim()) || kit.gone); draw(); } }
  async function load() { const r = await fetch('quiet').catch(() => null); error = r?.ok ? '' : (r && (await r.text()).trim()) || kit.gone; if (r?.ok) now = await r.json(); draw(); }
  function time(which, name) {
    const i = el('input', 'name'); i.type = 'time'; i.value = now[which]; i.setAttribute('aria-label', name); i.addEventListener('keydown', e => e.stopPropagation());
    i.addEventListener('input', () => { clearTimeout(typing); if (i.value) typing = setTimeout(() => { typing = 0; if (i.value === now[which]) return; const v = { ...now, [which]: i.value }; change(`daily ${v.from}-${v.to}`); }, 900); }); return i;   // a time is typed in parts
  }
  function draw() {
    if (kit.held(draw)) return;
    if (!here() || typing) return; const v = now, left = [], right = [], key = document.activeElement?.closest('#open') && (document.activeElement.getAttribute('aria-label') || document.activeElement.textContent);
    if (v?.can) {
      left.push(choices('Quiet now', 'For a while, or until you end it', [['30', '30 min'], ['60', '1 hour'], ['120', '2 hours'], ['until 7:00', 'Until 7 AM'], ['on', 'Until I turn it off']], v.on && !v.until ? 'on' : null, change));
      if (v.on) left.push(el('div', 'row', state(), el('div', 'buttons', null, button('btn main', 'End it now', () => change('off')))));
      right.push(flip('Quiet every day', v.daily ? `From ${clock(v.from)} to ${clock(v.to)}` : 'At the same time each day', v.daily, () => change(v.daily ? 'daily off' : `daily ${v.from}-${v.to}`)));
      right.push(flip('Wait during calls and focus', v.holds ? 'Notices and installs wait, then arrive together' : 'Off, they arrive as they come', v.holds, () => change(v.holds ? 'wait off' : 'wait on')));
      if (v.daily) right.push(el('div', 'row', 'Its hours', el('div', 'buttons quiettimes', null, time('from', 'Quiet from'), time('to', 'Quiet to'))));
    }
    $('open').replaceChildren(el('div', 'title quietpage', 'Quiet times'), el('div', 'under', error || (!v ? 'Reading…' : !v.can ? 'Windows does not let Duskgrass quiet the notifications' : 'Notifications wait in the list without a sound or a banner. Alarms still ring')), el('div', 'left', null, ...left), el('div', 'right', null, ...right), button('quiet back', 'Back', () => go('area', 'waiting')));
    retry($('open'), error && !now, load);
    if (key) [...$('open').querySelectorAll('button,input')].find(b => (b.getAttribute('aria-label') || b.textContent) === key)?.focus();
  }
  return { fill() { if ($('open').querySelector('.quietpage')) return; clearTimeout(typing); typing = 0; error = ''; draw(); load(); }, show(v) { now = v; draw(); }, state };
}
