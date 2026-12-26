/* What was copied, to paste it again. It is kept in memory only. */
import { retry } from './states.js';
export function copied(kit) {
  const { $, S, el, button, post, say, go, flip } = kit;
  let now = null, error = '', q = '', timer = 0, seen = '';
  const here = () => S.view === 'area' && S.area === 'copied' && !S.hide;
  async function ask(what, name, done) { const r = await post('do', { what, name }).catch(() => null); if (!r?.ok) say((r && (await r.text()).trim()) || kit.gone); else if (done) say(done); await load(); }
  async function load() {
    clearTimeout(timer); const r = await fetch('copied').catch(() => null); if (!here()) return;
    error = r?.ok ? '' : (r && (await r.text()).trim()) || kit.gone; if (r?.ok) now = await r.json();
    const s = JSON.stringify([now, error]); if (s !== seen) { seen = s; draw(); }   // only what is new is drawn, so a look at the list stays quiet
    clearTimeout(timer); timer = setTimeout(load, 2000);
  }
  const use = i => ask('copied-use', String(i.id), 'Copied. Ctrl+V pastes it');
  function rows() {
    const w = q.trim().toLowerCase(), l = (now?.list || []).filter(i => !w || i.text.toLowerCase().includes(w));
    if (!l.length) return [el('div', 'row', w ? 'Nothing copied has that in it' : 'Nothing copied yet')];
    return l.map(i => {
      const b = button('open', null, () => use(i)); b.dataset.id = i.id; b.append(el('span', '', i.secret ? 'Looks like a password' : i.text + (i.more ? '…' : '')), el('small', '', kit.when(i.at) + (i.secret ? '. It is forgotten after a minute' : '')));
      const x = button('quiet', 'Forget', () => ask('copied-forget', String(i.id))); x.setAttribute('aria-label', 'Forget ' + (i.secret ? 'the password' : i.text.slice(0, 40))); const s = !i.secret && button('quiet', 'Send', () => kit.sendCopied(i.id)); if (s) s.setAttribute('aria-label', 'Send ' + i.text.slice(0, 40)); return el('div', 'file', null, ...[b, s, x].filter(Boolean));
    });
  }
  function draw() {
    if (kit.held(draw) || !here()) return; const o = $('open'), old = o.querySelector('.copylist'), y = old?.scrollTop || 0, key = document.activeElement?.closest('#open') && document.activeElement.dataset.id;
    if (!old) {
      const f = el('input', 'name'); f.placeholder = 'Find in what you copied'; f.setAttribute('aria-label', f.placeholder); f.addEventListener('input', () => { q = f.value; draw(); $('open').querySelector('.copylist').scrollTop = 0; });
      o.replaceChildren(el('div', 'title', 'Copied'), button('quiet back', 'Back', () => go('area', 'drive')), el('div', 'under'), el('div', 'buttons filetools copytools', null, f, button('btn', 'Forget all', () => ask('copied-forget', 'all', 'Forgotten'))), el('div', 'files copylist'), el('div', 'right copykeep'));
    }
    const on = !!now?.on; o.querySelector('.under').textContent = error || (!now ? 'Reading…' : on ? 'Choose one to copy it again. The list stays in memory on this PC, for a day at most' : 'Duskgrass is not remembering what you copy'); o.querySelector('.copytools').hidden = !now?.list.length;
    retry(o, error && !now, load);
    const l = o.querySelector('.copylist'); l.replaceChildren(...(on ? rows() : [])); l.scrollTop = y; if (key) [...l.querySelectorAll('.open')].find(b => b.dataset.id === key)?.focus({ preventScroll: true });
    o.querySelector('.copykeep').replaceChildren(...(now ? [flip('Remember what I copy', on ? 'Copies that a password manager marks as private are left out' : 'Turning it on starts with an empty list', on, () => ask('copied-keep', on ? 'off' : 'on'))] : []));
  }
  return {
    fill() {
      if (S.hide) { now = null; q = seen = ''; clearTimeout(timer); return $('open').replaceChildren(el('div', 'title', 'Copied'), button('quiet back', 'Back', () => go('area', 'drive')), el('div', 'under', 'Details are hidden')); }
      if ($('open').querySelector('.copylist')) return; now = null; error = q = seen = ''; draw(); load();
    },
  };
}
