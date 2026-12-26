import { mark } from './mark.js';
import { retry } from './states.js';
/* What is installed: open it, update it, remove it, or find something new. In place of Windows' own list and its store. */
export function programs(kit) {
  const { $, S, el, button, post, say, go, size } = kit;
  let list = null, news = null, win = null, other = null, made = null, found = null, error = '', tab = 'all', q = '', picked = '', busy = '', turn = 0, wait = 0, looking = false;
  const here = () => S.view === 'area' && S.area === 'programs' && !S.hide, reason = async r => (r && (await r.text()).trim()) || kit.gone;
  const get = async path => { const r = await fetch(path).catch(() => null); if (!r?.ok) throw Error(await reason(r)); return r.json(); };
  async function load() { try { list = await get('programs'); error = ''; } catch (e) { error = e.message; } draw(); }
  async function loadNews() { news = null; draw(); try { news = await get('updates'); } catch (e) { news = { error: e.message }; } draw(); }
  async function loadWindows() { win = null; draw(); try { win = await get('winupdates'); } catch (e) { win = { error: e.message }; } draw(); }   // Windows takes a while to answer, so it does not hold up the programs
  async function loadMade() { try { made = await get('updatehistory'); } catch (e) { made = { error: e.message }; } draw(); }
  const again = load => el('div', 'buttons', null, button('btn', 'Try again', load));
  function madeRows(fits) {
    if (!made) return []; const head = el('h2', '', 'Changed earlier', made.error && el('small', '', made.error));
    if (made.error) return [head, again(loadMade)];
    if (!made.length) return [head, el('div', 'row', 'Nothing yet. What you update from here is listed, with a way back where there is one')];
    return [head, ...made.filter(fits).map(c => { const note = [c.what, c.noway].filter(Boolean).join('. '); return c.back ? row(c, note, 'Go back', () => [button('btn main', 'Go back', () => act('go-back', c))]) : el('div', 'file', null, el('div', 'row', c.name, el('small', '', note)), el('span', '')); })];
  }
  async function loadOther() { other = null; try { other = await get('otherupdates'); } catch (e) { other = { error: e.message }; } draw(); }
  async function openSteam() { const r = await fetch('otherupdates/steam', { method: 'POST' }).catch(() => null); if (!r?.ok) say(await reason(r)); }
  function otherRows(fits) {
    if (!other) return []; const out = [], head = (t, more) => el('h2', '', t, more && el('small', '', more)), line = (name, note) => el('div', 'file', null, el('div', 'row', name, note && el('small', '', note)), el('span', ''));
    if (other.error) return [head('Games', other.error), again(loadOther)];
    out.push(head('Games', !other.steam ? 'Each launcher updates its own games when you open it' : other.games.length ? '' : 'Steam has noted nothing waiting'));
    out.push(...other.games.filter(fits).map(g => line(g.name, g.state)));
    if (other.steam) out.push(line('Games outside Steam', 'Their own launchers update them, and can’t be asked from here'), el('div', 'buttons', null, button('btn', 'Open Steam’s downloads', openSteam)));
    if (other.firmware) out.push(head('Firmware', 'Shown only'), line(other.firmware, 'The maker’s own page says whether there is a newer one'));
    return out;
  }
  async function openWindows() { const r = await fetch('winupdates/open', { method: 'POST' }).catch(() => null); if (!r?.ok) say(await reason(r)); }
  function windowsRows(fits) {
    const head = el('h2', '', 'Windows and drivers', el('small', '', !win ? 'Asking Windows…' : win.error || (win.waiting.length ? '' : 'Nothing is waiting') + (win.last ? (win.waiting.length ? '' : '. ') + 'Last installed ' + win.last : '')));
    const kinds = { security: 'Security update', driver: 'Driver', other: 'Windows update', firmware: 'Firmware' };
    const waiting = (win?.waiting || []).filter(fits).map(p => { const note = [kinds[p.kind], p.extra && 'only if you want it', p.reboot && 'may restart the PC', p.size && size(p.size)].filter(Boolean).join(', ');
      return p.id ? row(p, note, 'Install', () => [button('btn main', 'Install', () => act('windows-update', p))]) : el('div', 'file', null, el('div', 'row', p.name, el('small', '', p.back || note)), el('span', '')); });
    return [head, ...waiting, win?.error && again(loadWindows), win && !win.error && el('div', 'buttons', null, button('btn', 'Open Windows Update', openWindows))].filter(Boolean);
  }
  function find() {   // what is not here yet is looked up a moment after the last letter
    clearTimeout(wait); found = null; const me = ++turn, text = q.trim(); looking = tab === 'all' && text.length > 2; if (!looking) return;
    wait = setTimeout(async () => { let l; try { l = await get('shop?q=' + encodeURIComponent(text)); } catch (e) { l = { error: e.message }; } if (me !== turn) return; found = l; looking = false; draw(); }, 450);
  }
  async function act(what, p, text) {   // the answer to a click can take a while: the question first needs the size of the download
    if (busy) return; busy = p.id; draw(); const r = await post('do', { what, name: what === 'app' ? p.name : p.id }); busy = ''; if (!r.ok) say(await reason(r)); else if (text) say(text); draw();
  }
  const has = p => list?.some(i => i.name.toLowerCase() === p.name.toLowerCase());
  function row(p, note, end, buttons) {
    const on = picked === p.id, b = button('open', p.name, () => { picked = on ? '' : p.id; draw(); }, el('small', '', note)); b.prepend(mark(p.name)); b.setAttribute('aria-expanded', on); b.dataset.id = p.id;
    return el('div', 'file' + (on ? ' at' : ''), null, b, on ? el('div', 'buttons', null, ...(busy === p.id ? [el('span', 'quiet', 'Looking it up…')] : buttons())) : el('span', '', end));
  }
  function rows() {
    const fits = p => (p.name + ' ' + (p.maker || '')).toLowerCase().includes(q.trim().toLowerCase()), head = (t, more) => el('h2', '', t, more && el('small', '', more));
    if (tab === 'new') return [head('Programs'), ...(!news ? [el('div', 'row', 'Looking for updates…')] : news.error ? [el('div', 'row', news.error), again(loadNews)] : !news.length ? [el('div', 'row', 'Everything is up to date')] : news.filter(fits).map(p => row(p, `${p.version} to ${p.more}`, 'Update', () => [button('btn main', 'Update', () => act('update', p))]))), ...windowsRows(fits), ...otherRows(fits), ...madeRows(fits)];
    const mine = (list || []).filter(fits), out = mine.map(p => row(p, [p.maker, p.version].filter(Boolean).join(', '), p.size ? size(p.size) : '', () => [p.open && button('btn main', 'Open', () => act('app', p, 'Opening ' + p.name)), p.keep ? el('span', 'quiet', p.keep) : button('btn', 'Remove', () => act('remove', p))].filter(Boolean)));
    if (q.trim().length < 3) return out.length || !list ? out : [el('div', 'row', q ? 'Nothing here has that in its name' : 'Nothing is installed')];
    const other = Array.isArray(found) ? found.filter(p => !has(p)) : []; if (out.length) out.unshift(head('On this PC'));
    out.push(head('Can be installed', looking ? 'Looking…' : found?.error || (other.length ? '' : 'Nothing with that name')), ...other.map(p => row(p, p.id, p.version, () => [button('btn main', 'Install', () => act('install', p))])));
    return out;
  }
  function draw() {
    if (kit.held(draw)) return;
    if (!here()) return; const o = $('open'), old = o.querySelector('.proglist'), y = old?.scrollTop || 0, key = document.activeElement?.closest('#open') && document.activeElement.dataset.id;
    if (!old) {
      const f = el('input', 'name'), tabs = el('nav', 'places'); f.placeholder = 'Find a program, or a new one'; f.setAttribute('aria-label', f.placeholder); f.addEventListener('input', () => { q = f.value; picked = ''; find(); draw(); $('open').querySelector('.proglist').scrollTop = 0; });
      o.replaceChildren(el('div', 'title', 'Programs'), button('quiet back', 'Back', () => go('area', 'pc')), el('div', 'under'), tabs, el('div', 'buttons filetools', null, f), el('div', 'files proglist')); if (!error) f.focus({ preventScroll: true });
    }
    const at = document.activeElement?.closest?.('.places'), to = t => () => { if (tab === t) return; tab = t; picked = ''; find(); if (t === 'new') { loadNews(); loadWindows(); loadOther(); loadMade(); } draw(); };
    o.querySelector('.places').replaceChildren(button(tab === 'all' ? 'on' : '', 'Installed', to('all')), button(tab === 'new' ? 'on' : '', 'Updates', to('new'))); if (at) o.querySelector('.places .on').focus();
    const field = o.querySelector('.name'); if (field.value !== q) field.value = q;
    const total = (list || []).reduce((a, p) => a + p.size, 0); o.querySelector('.under').textContent = error || (!list ? 'Reading…' : `${list.length} program${list.length === 1 ? '' : 's'}` + (total ? `, ${size(total)}` : ''));
    retry(o, error && !list, load);
    const l = o.querySelector('.proglist'); l.replaceChildren(...rows()); l.scrollTop = y; if (key) [...l.querySelectorAll('.open')].find(b => b.dataset.id === key)?.focus({ preventScroll: true });
  }
  return {
    fill() {
      if (S.hide) { clearTimeout(wait); turn++; list = news = win = other = made = found = null; q = picked = ''; return $('open').replaceChildren(el('div', 'title', 'Programs'), button('quiet back', 'Back', () => go('area', 'pc')), el('div', 'under', 'Details are hidden')); }
      if ($('open').querySelector('.proglist')) return;
      tab = 'all'; picked = busy = error = ''; list = news = win = other = made = null; find(); draw(); load();
    },
    show(text) { q = text; if (here()) { tab = 'all'; picked = ''; find(); draw(); } else go('area', 'programs'); },   // somebody asked for a program in words, and more than one fits
    again() { if (here()) { picked = ''; load(); if (tab === 'new') { loadNews(); loadWindows(); loadOther(); loadMade(); } } },
    leave() { if (S.view !== 'area' || S.area !== 'programs') q = ''; },
  };
}
