/* How loud each program is, and the microphone. */
import { retry } from './states.js';
export function mixing(kit) {
  const { $, S, el, button, post, say, go, flip } = kit;
  let mix = null, error = '', timer = 0, touched = 0;
  const here = () => S.view === 'area' && S.area === 'mixer' && !S.hide, reason = async r => (r && (await r.text()).trim()) || kit.gone;
  async function load() {
    clearTimeout(timer); if (!here()) return; const at = Date.now();
    if (!document.hidden) { const r = await fetch('mixer').catch(() => null); if (!here()) return; if (touched < at) { error = r?.ok ? '' : await reason(r); if (r?.ok) mix = await r.json(); if (touched < at) draw(); } }
    clearTimeout(timer); timer = setTimeout(load, 3000);
  }
  async function change(what, name, text) { touched = Date.now(); const r = await post('do', { what, name }); if (!r.ok) say(await reason(r)); else if (text) say(text); }
  function slider(name, note, v, set, turn) {   // the slider moves the sound at once; the switch beside it turns it off
    const i = el('input', 'volume'), n = el('span', 'level'), mark = () => { i.style.setProperty('--at', i.value + '%'); n.textContent = v.mute ? 'Off' : i.value + '%'; }; let wait = 0;
    i.type = 'range'; i.min = 0; i.max = 100; i.value = v.level; i.setAttribute('aria-label', name); i.dataset.key = name; mark();
    i.addEventListener('input', () => { touched = Date.now(); v.level = +i.value; if (set.wakes) v.mute = false; mark(); clearTimeout(wait); wait = setTimeout(() => set(i.value), 60); });
    const b = button('quiet', v.mute ? 'Turn on' : 'Turn off', async () => { v.mute = !v.mute; draw(); await turn(v.mute); load(); }); b.setAttribute('aria-label', `${b.textContent} ${name}`); b.dataset.key = 'turn ' + name;
    return el('div', 'row slide' + (v.mute ? ' muted' : ''), null, el('div', '', null, el('span', '', name, note && el('small', '', note)), el('span', 'sides', null, n, b)), i);
  }
  function draw() {
    if (!here() || $('open').querySelector('.volume:active')) return; const key = document.activeElement?.dataset?.key, left = [], right = [], m = mix;
    for (const v of m?.voices || []) { const set = to => change('program-volume', v.name + '|' + to); set.wakes = true; left.push(slider(v.name, v.plays ? 'Playing' : '', v, set, off => change('program-volume', v.name + '|' + (off ? 'off' : 'on')))); }
    if (m && !left.length) left.push(el('div', 'row', m.wrong || 'No program has sound open', !m.wrong && el('small', '', 'Each one appears here once it plays something')));
    if (m?.mic) right.push(slider('Microphone', m.mic.mute ? 'Nobody can hear you' : '', m.mic, to => change('mic', to), off => change('mic', off ? 'off' : 'on', off ? 'Microphone off' : 'Microphone on')));
    for (const o of m?.mics || []) right.push(kit.row(o.name, o.on ? 'In use' : 'Use this one', o.on ? null : async () => { await change('mic-use', o.id, 'Now listening with ' + o.name); load(); }));
    if (m && !m.mic) right.push(el('div', 'row', 'No microphone is connected'));
    $('open').replaceChildren(el('div', 'title mixpage', 'Program volumes'), el('div', 'under', error || (m ? 'How loud each one is, and the microphone' : 'Reading…')), el('div', 'left', null, ...left), el('div', 'right', null, ...right), button('quiet back', 'Back', () => go('area', 'sound')));
    retry($('open'), error && !mix, load);
    if (key) [...$('open').querySelectorAll('[data-key]')].find(e => e.dataset.key === key)?.focus();
  }
  return {
    fill() {
      if (S.hide) { clearTimeout(timer); mix = null; return $('open').replaceChildren(el('div', 'title', 'Program volumes'), el('div', 'under', 'Details are hidden'), button('quiet back', 'Back', () => go('area', 'sound'))); }
      if ($('open').querySelector('.mixpage')) return; mix = null; error = ''; touched = 0; draw(); load();
    },
  };
}
