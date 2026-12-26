/* The everyday pages of Windows' own Settings: mouse, keys, looks, games, the time zone, and who may use the camera and the rest. */
import { retry } from './states.js';

export function tuning(kit) {
  const { $, S, el, button, post, say, go, choices, flip } = kit;
  let now = null, error = '', turn = 0, asking = false, typed = '', found = [];
  const here = () => S.view === 'area' && S.area === 'tune', reason = async r => (r && (await r.text()).trim()) || kit.gone;
  async function load() { const me = ++turn, r = await fetch('tune').catch(() => null), bad = r?.ok ? '' : await reason(r), v = r?.ok ? await r.json() : now; if (me !== turn || !here()) return; error = bad; now = v; draw(); }
  async function set(what, name) { const r = await post('do', { what, name }); if (!r.ok) say(await reason(r)); load(); return r.ok; }

  function row(s) {
    const to = v => set('tune', s.id + ' ' + v), note = [s.note, s.was && 'It was ' + s.was].filter(Boolean).join('. ');
    const known = !s.choices || s.choices.some(c => c.value === s.now);
    const r = s.choices ? choices(s.title, known ? note : [`Now ${s.words}`, note].filter(Boolean).join('. '), s.choices.map(c => [c.value, c.name]), s.now, v => v !== s.now && to(v)) : flip(s.title, note, s.now === 1, () => to(s.now ? 'off' : 'on'));
    if (s.was) { const b = button('btn', 'As it was', () => set('tune-back', s.id)); b.setAttribute('aria-label', 'As it was: ' + s.title); s.choices ? r.querySelector('.choices').append(b) : r.lastChild.before(b); }
    r.dataset.id = s.id; return r;
  }

  /* the zone is found by a city or a country, as nobody knows what Windows calls theirs */
  async function look() { const q = typed, r = q.trim() ? await fetch('zones?q=' + encodeURIComponent(q)).catch(() => null) : null; const l = r?.ok ? await r.json() : []; if (q !== typed || !here()) return; found = l || []; list(); }
  function list() {
    const at = $('open').querySelector('.zonelist'); if (!at) return;
    at.replaceChildren(...found.map(z => button('btn', z.name, async () => { if (await set('time-zone', z.id)) { asking = false; typed = ''; found = []; say('The clock follows ' + z.name.replace(/^\(.*?\)\s*/, '') + '. Times already on the page follow when Duskgrass starts again'); draw(); } })), ...(typed.trim() && !found.length ? [el('small', '', 'Nothing with that name. Try the nearest large city')] : []));
  }
  function zone() {
    const r = el('div', 'row', 'Time zone', el('small', '', now.zone.name || 'Windows does not say'));
    if (!asking) { r.append(el('div', 'buttons', null, button('btn', 'Change', () => { asking = true; draw(); $('open').querySelector('.zoneask')?.focus(); }))); return r; }
    const i = el('input', 'name zoneask'); i.value = typed; i.placeholder = 'City or country'; i.setAttribute('aria-label', 'City or country'); i.maxLength = 60;
    i.addEventListener('input', () => { typed = i.value; look(); });
    i.addEventListener('keydown', e => { e.stopPropagation(); if (e.key === 'Enter') $('open').querySelector('.zonelist button')?.click(); if (e.key === 'Escape') { asking = false; typed = ''; found = []; draw(); } });
    r.append(el('div', 'buttons', null, i), el('div', 'buttons zonelist')); return r;
  }

  function draw() {
    if (kit.held(draw) || !here()) return;
    const focus = document.activeElement?.closest('#open [data-id]'), id = focus?.dataset.id, label = focus && (document.activeElement.getAttribute('aria-label') || document.activeElement.textContent), ask = document.activeElement?.classList.contains('zoneask');
    const groups = [...new Set((now?.list || []).map(s => s.group))], side = l => l.flatMap(g => [el('h2', '', g), ...now.list.filter(s => s.group === g).map(row)]);
    const ys = [...$('open').querySelectorAll('.setlist')].map(x => x.scrollTop);
    $('open').replaceChildren(el('div', 'title tunepage', 'Everyday settings'), el('div', 'under', error || (now ? 'These are Windows’ own settings. Each can go back to how it was' : 'Reading…')),
      el('div', 'left cardlist setlist', null, ...side(groups.slice(0, 2))), el('div', 'right cardlist setlist', null, ...(now ? [zone()] : []), ...side(groups.slice(2))), button('quiet back', 'Back', () => go('area', 'settings')));
    $('open').querySelectorAll('.setlist').forEach((x, i) => { x.scrollTop = ys[i] || 0; });
    list(); retry($('open'), error && !now, load);
    if (ask) $('open').querySelector('.zoneask')?.focus();
    if (id) { const l = [...$('open').querySelectorAll(`[data-id="${id}"] button`)]; (l.find(b => (b.getAttribute('aria-label') || b.textContent) === label) || l[0])?.focus(); }
  }
  return { fill() { if ($('open').querySelector('.tunepage')) return; now = null; error = ''; asking = false; typed = ''; found = []; draw(); load(); } };
}

export function allowing(kit) {
  const { $, S, el, button, post, say, go, flip } = kit;
  let list = null, error = '', turn = 0, shown = 'webcam';
  const here = () => S.view === 'area' && S.area === 'mayuse' && !S.hide, reason = async r => (r && (await r.text()).trim()) || kit.gone;
  async function load() { const me = ++turn, r = await fetch('mayuse').catch(() => null), bad = r?.ok ? '' : await reason(r), v = r?.ok ? await r.json() : list; if (me !== turn || !here()) return; error = bad; list = v; draw(); }
  async function set(...name) { const r = await post('do', { what: 'may-use', name: name.join('|') }); if (!r.ok) say(await reason(r)); load(); }
  const last = a => a.last ? 'Last used it ' + kit.when(Date.parse(a.last)) : 'Has not used it';
  function draw() {
    if (kit.held(draw) || !here()) return;
    const label = document.activeElement?.closest('#open') && (document.activeElement.getAttribute('aria-label') || document.activeElement.textContent);
    const s = list?.find(x => x.id === shown), left = [], right = [], what = s?.name.toLowerCase();
    if (s) {
      left.push(el('div', 'choices', null, ...list.map(x => { const b = button(x === s ? 'on' : '', x.name, () => { shown = x.id; draw(); }); b.setAttribute('aria-pressed', x === s); return b; })));
      if (s.whole) left.push(el('div', 'row', s.name + ' is off for this whole PC', el('small', '', 'Set in Windows for everybody who uses this PC, so nothing below has it')));
      left.push(flip(s.name, s.on ? 'Programs may use it, as chosen here' : 'Off, no program from the Store may use it', s.on, () => set(s.id, s.on ? 'off' : 'on')));
      if (s.on) {
        left.push(flip('All other programs', s.others ? 'Browsers, games and calls. Windows has one switch for all of them' : 'Off. Calls in a browser have no ' + what + ' either', s.others, () => set(s.id, 'others', s.others ? 'off' : 'on')));
        left.push(...s.programs.slice(0, 12).map(a => el('div', 'row', a.name, el('small', '', last(a)))));
        right.push(el('h2', '', 'Programs from the Store'), ...s.apps.map(a => flip(a.name, last(a), a.on, () => set(s.id, 'app', a.key, a.on ? 'off' : 'on'))));
        if (!s.apps.length) right.push(el('div', 'row', 'None has asked for it'));
      }
    }
    const ys = [...$('open').querySelectorAll('.setlist')].map(x => x.scrollTop);
    $('open').replaceChildren(el('div', 'title maypage', 'Camera and mic'), el('div', 'under', error || (list ? 'Which programs may use them, and your location' : 'Reading…')),
      el('div', 'left cardlist setlist', null, ...left), el('div', 'right cardlist setlist', null, ...right), button('quiet back', 'Back', () => go('area', 'settings')));
    $('open').querySelectorAll('.setlist').forEach((x, i) => { x.scrollTop = ys[i] || 0; });
    retry($('open'), error && !list, load);
    if (label) [...$('open').querySelectorAll('button')].find(b => (b.getAttribute('aria-label') || b.textContent) === label)?.focus();
  }
  return { fill() {
    if (S.hide) { turn++; list = null; return $('open').replaceChildren(el('div', 'title', 'Camera and mic'), button('quiet back', 'Back', () => go('area', 'settings')), el('div', 'under', 'Details are hidden')); }
    if ($('open').querySelector('.maypage')) return; list = null; error = ''; draw(); load();
  } };
}
