/* The picture on each screen, when the PC rests, and ending the day. */
import { retry } from './states.js';
export function powering(kit) {
  const { $, S, el, button, post, say, go, choices, flip } = kit;
  let now = null, error = '', size = {};
  const here = () => S.view === 'area' && S.area === 'power', reason = async r => (r && (await r.text()).trim()) || kit.gone;
  async function load() { const r = await fetch('power').catch(() => null); if (!here()) return; error = r?.ok ? '' : await reason(r); if (r?.ok) now = await r.json(); draw(); }
  const doing = async (what, name, text) => { const r = await post('do', { what, name }); if (!r.ok) say(await reason(r)); else if (text) say(text); };
  const change = async (what, name, text) => { await doing(what, name, text); load(); }, px = m => `${m.w} × ${m.h}`, mins = n => !n ? 'Never' : n < 60 ? n + ' min' : n === 60 ? '1 hour' : n / 60 + ' hours';
  function screen(s, i, all) {   // sizes first; the speeds are those of the size in use
    const name = all.length === 1 ? 'Screen' : s.main ? 'Main screen' : 'Screen ' + (i + 1), same = m => px(m) === px(s.now), sizes = [...new Set(s.modes.map(px))], few = sizes.slice(0, 6), hz = [...new Set(s.modes.filter(same).map(m => m.hz))].filter((h, _, l) => h >= 50 && !l.includes(h + 1));
    if (!few.includes(px(s.now))) few.push(px(s.now)); const use = m => change('picture', `${s.id}|${m.w}x${m.h}@${m.hz}`), best = s.best.w === s.now.w && s.best.h === s.now.h && s.best.hz <= s.now.hz + 1;
    const out = [choices(name, `${px(s.now)} at ${s.now.hz} Hz` + (best ? ', its best' : ''), few.map(t => [t, t]), px(s.now), t => t !== px(s.now) && use(s.modes.find(m => px(m) === t)))];
    if (hz.length > 1) out.push(choices('Refresh rate', 'Higher looks smoother', hz.slice(0, 7).map(h => [h, h + ' Hz']), hz.find(h => Math.abs(h - s.now.hz) < 2), h => h !== s.now.hz && use(s.modes.find(m => same(m) && m.hz === h))));
    if (!best) out.push(el('div', 'row', `It can show ${px(s.best)} at ${s.best.hz} Hz`, el('div', 'buttons', null, button('btn main', 'Use its best', () => use(s.best)))));
    return out;
  }
  function stay(a) {
    const note = a.on ? a.until ? 'Until ' + new Date(a.until).toLocaleTimeString('en-US', { hour: 'numeric', minute: '2-digit' }) : 'Until you turn it off, or Duskgrass closes' : a.working ? 'For now, while Duskgrass is working' : 'For a long download or a film';
    return el('div', '', null, choices('Stay awake', note, [['off', 'No'], ['60', '1 hour'], ['180', '3 hours'], ['on', 'Until I say']], !a.on ? 'off' : a.until ? null : 'on', v => change('awake', v)), flip('And keep the screen lit', a.screen ? 'While it is held awake' : 'It may still go dark', a.on && a.screen, () => change('awake-screen', a.on && a.screen ? 'off' : 'on')));
  }
  function draw() {
    if (kit.held(draw)) return;
    if (!here()) return; const p = now, left = (p?.screens || []).flatMap(screen), right = [], key = document.activeElement?.closest('#open') && document.activeElement.textContent, rest = (what, title, note) => p.rest[what] == null ? null : choices(title, note, [0, 5, 10, 15, 30, 60, 120].map(n => [n, mins(n)]), p.rest[what], n => change('power', what + '|' + n));
    if (p) {
      right.push(el('div', 'row', 'Leave the PC', el('div', 'buttons', null, button('btn', 'Lock', () => doing('lock', '')), button('btn', 'Sleep', () => doing('sleep', '', 'Going to sleep')), button('btn', 'Restart', () => doing('restart', '')), button('btn', 'Shut down', () => doing('shut-down', '')), button('btn', 'Sign out', () => doing('sign-out', '')))));
      right.push(rest('screen', 'Screen goes dark after', 'When nothing is touched'), rest('sleep', 'The PC sleeps after', 'Never while Duskgrass is working'), p.awake && stay(p.awake));
      if (p.plans.length > 1) right.push(choices('Power', 'A mode you choose can set its own', p.plans.map(x => [x.id, x.name]), p.plans.find(x => x.on)?.id, id => change('power', 'plan|' + id)));
      if (S.state?.options?.screen) left.push(choices('Brightness', 'Until you choose a mode, which sets its own', [['dimmer', 'Dimmer'], ['brighter', 'Brighter']], '', v => doing('screen', v)));
      if (!left.length) left.push(el('div', 'row', 'The screen could not be read'));
    }
    $('open').replaceChildren(el('div', 'title powerpage', 'Screen and power'), el('div', 'under', error || (p ? 'A new picture goes back by itself unless you keep it' : 'Reading…')), el('div', 'left', null, ...left), el('div', 'right', null, ...right.filter(Boolean)), button('quiet back', 'Back', () => go('area', 'settings')));
    retry($('open'), error && !now, load);
    if (key) [...$('open').querySelectorAll('button')].find(b => b.textContent === key)?.focus();
  }
  return { fill() { if ($('open').querySelector('.powerpage')) return; now = null; error = ''; draw(); load(); }, again: () => here() && setTimeout(load, 400) };
}
/* A Wi-Fi network this PC doesn't know yet. The password goes to Windows and is forgotten here at once. */
export function joining(kit) {
  const { $, S, el, button, post, say, go } = kit;
  let net = null, error = '', picked = '', busy = false, turn = 0;
  const here = () => S.view === 'area' && S.area === 'wifi' && !S.hide, reason = async r => (r && (await r.text()).trim()) || kit.gone, strong = n => n > 65 ? 'Strong signal' : n > 35 ? 'Fair signal' : 'Weak signal';
  async function load() {
    const me = ++turn; for (const scan of [0, 1]) { const r = await fetch('wifi?scan=' + scan).catch(() => null); if (me !== turn || !here()) return; error = r?.ok ? '' : await reason(r); if (r?.ok) { net = await r.json(); net.looking = !scan; } if (error || !picked) draw(); if (error) return; }
  }
  async function join(n, password) {
    if (busy) return; busy = true; draw(); const r = await post('wifi', { name: n.name, password }); busy = false; if (!here()) return;
    if (r.ok) { say('Connected to ' + n.name); go('area', 'sound'); } else { say(await reason(r)); draw(); }
  }
  function draw() {
    if (kit.held(draw)) return;
    if (!here()) return; const l = net?.list || [], rows = l.map(n => {
      const on = picked === n.name, b = button('row' + (on ? ' on' : ''), n.name, () => { if (busy) return; if (n.keep) return say(n.keep); picked = on ? '' : n.name; draw(); $('open').querySelector('input')?.focus(); }, el('small', '', n.keep || strong(n.signal) + (n.locked ? '' : '. No password, so others can listen in'))); b.setAttribute('aria-expanded', on); if (!on) return b;
      if (busy) return el('div', '', null, b, el('div', 'buttons', null, el('span', 'quiet', 'Connecting…')));
      if (!n.locked) return el('div', '', null, b, el('div', 'buttons', null, button('btn main', 'Connect', () => join(n, ''))));
      const i = el('input', 'name'); i.type = 'password'; i.placeholder = 'Password'; i.autocomplete = 'off'; i.setAttribute('aria-label', 'Password for ' + n.name); i.addEventListener('keydown', e => { e.stopPropagation(); if (e.key === 'Enter') join(n, i.value); if (e.key === 'Escape') { picked = ''; draw(); } });
      const show = button('btn', 'Show', () => { i.type = i.type === 'text' ? 'password' : 'text'; show.textContent = i.type === 'text' ? 'Hide' : 'Show'; i.focus(); }); return el('div', '', null, b, el('div', 'buttons joinrow', null, i, show, button('btn main', 'Connect', () => join(n, i.value)))); });
    $('open').replaceChildren(el('div', 'title wifipage', 'New network'), el('div', 'under', error || (!net ? 'Reading…' : !net.has ? 'This PC has no Wi-Fi' : !net.seen ? 'Windows does not let Duskgrass see which networks are near' : net.looking ? 'Looking around…' : l.length ? 'Choose the one to join' : 'No new network is near')), el('div', 'left wifilist', null, ...rows), button('quiet back', 'Back', () => go('area', 'sound')));
    retry($('open'), error && !net, load);
  }
  return { fill() { if (S.hide) { turn++; net = null; picked = ''; return $('open').replaceChildren(el('div', 'title', 'New network'), el('div', 'under', 'Details are hidden'), button('quiet back', 'Back', () => go('area', 'sound'))); } if ($('open').querySelector('.wifipage')) return; net = null; picked = error = ''; busy = false; draw(); load(); } };
}
