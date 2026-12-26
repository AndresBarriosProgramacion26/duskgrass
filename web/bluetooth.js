/* Bluetooth: what this PC knows, what is near, and connecting it. It looks around only while this page is open. */
import { retry } from './states.js';
export function wireless(kit) {
  const { $, S, el, button, post, say, go, flip } = kit;
  let now = null, error = '', timer = 0, from = 'sound', drawn = '';
  const here = () => S.view === 'area' && S.area === 'bluetooth' && !S.hide, words = async r => (r && (await r.text()).trim()) || kit.gone;
  async function load() {
    clearTimeout(timer); if (!here() || document.hidden) return stop(); const r = await fetch('bluetooth?look=1').catch(() => null); if (!here()) return stop();
    error = r?.ok ? '' : await words(r); if (r?.ok) now = await r.json(); draw(); clearTimeout(timer); timer = setTimeout(load, now?.pairing ? 700 : 1500);
  }
  const stop = () => { clearTimeout(timer); timer = 0; };
  async function pair(d) {
    if (now.pairing) return; now.pairing = d.id; draw(); clearTimeout(timer); timer = setTimeout(load, 700);
    const r = await post('bluetooth', { what: 'pair', id: d.id }).catch(() => null); say(r?.ok ? d.name + ' is connected' : await words(r)); if (now) now.pairing = ''; load();
  }
  async function change(what, name) { const r = await post('do', { what, name }).catch(() => null); if (!r?.ok) say(await words(r)); load(); }
  function near(d) {
    if (now.pairing !== d.id) { const b = button('row', d.name, () => pair(d), el('small', '', now.pairing ? 'Wait until the other one is done' : 'Connect')); b.setAttribute('aria-disabled', !!now.pairing); return b; }
    const end = button('btn', 'Stop', () => post('bluetooth', { what: 'stop' }));
    if (now.pin) { const i = el('input', 'name'); i.placeholder = 'Number on the device'; i.autocomplete = 'off'; i.setAttribute('aria-label', 'Number that ' + d.name + ' shows'); const ok = () => { const pin = i.value.trim(); if (!pin) return; now.pin = false; post('bluetooth', { what: 'pin', pin }); draw(); }; i.addEventListener('keydown', e => { e.stopPropagation(); if (e.key === 'Enter') ok(); }); setTimeout(() => i.focus());
      return el('div', 'row', d.name, el('small', '', 'It shows a number. Type it here'), el('div', 'buttons joinrow', null, i, button('btn main', 'Connect', ok), end)); }
    return el('div', 'row', d.name, now.type ? el('small', '', 'Type ', el('b', 'code', now.type), ' on it, then press Enter there') : el('small', '', 'Connecting…'), el('div', 'buttons', null, end));
  }
  function draw() {
    if (kit.held(draw)) return;
    if (!here()) return; const key = JSON.stringify([now, error]); if (key === drawn && $('open').querySelector('.airpage')) return; drawn = key;   // nothing jumps while it only looks
    const v = now, left = [], right = [], at = document.activeElement?.closest('#open') && document.activeElement.textContent, on = v?.radio === 'on', ys = [...$('open').querySelectorAll('.airnear')].map(l => l.scrollTop);
    if (v && v.radio !== 'none') {
      left.push(flip('Bluetooth', on ? 'On' : 'Off. Nothing can connect through it', on, () => change('bluetooth', on ? 'off' : 'on')));
      for (const d of v.known) left.push(el('div', 'row gear', null, el('div', '', d.name, el('small', '', on && d.on ? 'Connected' : 'Known here, not connected now')), button('btn', 'Remove', () => change('bluetooth-forget', d.id))));
      if (on) right.push(...(v.near.length ? v.near.map(near) : [el('div', 'row', v.looking ? 'Looking around…' : 'Nothing new is near', el('small', '', 'Hold the Bluetooth button on the device until its light blinks'))]));
    }
    $('open').replaceChildren(el('div', 'title airpage', 'Bluetooth'), el('div', 'under', error || (!v ? 'Reading…' : v.radio === 'none' ? 'This PC has no Bluetooth. A small USB adapter adds it' : !on ? 'Turn it on to connect something' : 'New devices appear on the right by themselves')), el('div', 'left airnear', null, ...left), el('div', 'right airnear', null, ...right), button('quiet back', 'Back', () => go('area', from)));
    retry($('open'), error && !now, load);
    $('open').querySelectorAll('.airnear').forEach((l, i) => { l.scrollTop = ys[i] || 0; });
    if (at && !$('open').contains(document.activeElement)) [...$('open').querySelectorAll('button')].find(b => b.textContent === at)?.focus();
  }
  return {
    fill() { if (S.hide) { stop(); now = null; return $('open').replaceChildren(el('div', 'title', 'Bluetooth'), el('div', 'under', 'Details are hidden'), button('quiet back', 'Back', () => go('area', from))); } if ($('open').querySelector('.airpage')) return; if (!now?.pairing) now = null; error = drawn = ''; draw(); load(); },
    open(at) { from = at; go('area', 'bluetooth'); }, again: () => here() && setTimeout(load, 400),
  };
}
