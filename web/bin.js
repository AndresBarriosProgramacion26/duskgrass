/* The Recycle Bin: what was deleted, from where, and the way back. */
import { fileIcon } from './icons.js';
import { retry } from './states.js';
export function recycled(kit) {
  const { $, S, el, button, post, say, go, size, when } = kit;
  let bin = null, error = '', chosen = new Set(), turn = 0, filter = '';
  const here = () => S.view === 'area' && S.area === 'bin' && !S.hide, some = n => n === 1 ? '1 item' : n.toLocaleString('en') + ' items';
  async function load() {
    const me = ++turn, r = await fetch('bin').catch(() => null); if (me !== turn) return;
    if (r?.ok) { bin = await r.json(); error = ''; chosen = new Set([...chosen].filter(id => bin.items.some(i => i.id === id))); } else error = (r && (await r.text()).trim()) || kit.gone;
    if (here()) draw();
  }
  const todo = async (what, name, text) => { const r = await post('do', { what, name }); if (!r.ok) say((await r.text()).trim() || 'That didn’t happen'); else if (text) say(text); if (what === 'put-back') { chosen.clear(); load(); } };
  function draw() {
    const top = [el('div', 'title', 'Recycle Bin'), button('quiet back', 'Back', () => go('area', 'drive'))], old = $('open').querySelector('.binlist'), y = old?.scrollTop || 0, typing = document.activeElement === $('open').querySelector('.name');
    if (!bin) { $('open').replaceChildren(...top, el('div', 'under', error || 'Reading…')); return retry($('open'), error, load); }
    const all = bin.items.filter(i => (i.name + ' ' + i.from).toLowerCase().includes(filter.toLowerCase())), ids = [...chosen], tools = el('div', 'buttons filetools');
    if (ids.length) tools.append(el('span', '', some(ids.length)), button('btn main', 'Put back', () => todo('put-back', ids.join('|'), some(ids.length) + ' put back')), button('btn', 'Delete for good', () => todo('bin-forget', ids.join('|'))), button('btn', 'Choose none', () => { chosen.clear(); draw(); }));
    else if (bin.items.length) { const f = el('input', 'name'); f.value = filter; f.placeholder = 'Filter by name or folder'; f.setAttribute('aria-label', f.placeholder); f.addEventListener('input', () => { filter = f.value; draw(); }); tools.append(f, button('btn', 'Empty the bin', () => todo('bin-empty', ''))); }
    const list = el('div', 'files binlist', null, ...all.map(i => {
      const on = chosen.has(i.id), turnIt = () => { on ? chosen.delete(i.id) : chosen.add(i.id); const n = [...document.querySelectorAll('.binlist .open')].findIndex(b => b.dataset.id === i.id); draw(); document.querySelectorAll('.binlist .open')[n]?.focus({ preventScroll: true }); };
      const pick = button('pick' + (on ? ' on' : ''), null, turnIt), b = button('open', i.name, turnIt, el('small', '', i.from)); pick.tabIndex = -1; pick.setAttribute('aria-hidden', 'true'); b.prepend(fileIcon(i.name, i.folder)); b.dataset.id = i.id; b.setAttribute('role', 'checkbox'); b.setAttribute('aria-checked', on);
      return el('div', 'file' + (on ? ' on' : '') + (i.folder ? ' folder' : ''), null, pick, b, el('span', '', when(i.time)), el('span', '', size(i.size))); }),
      !all.length && el('div', 'row', bin.items.length ? 'Nothing here has that in its name' : 'The Recycle Bin is empty'), bin.count > bin.items.length && el('div', 'quiet note', `Only the newest ${bin.items.length} are shown`));
    $('open').replaceChildren(...top, el('div', 'under', bin.count ? `${some(bin.count)}, ${size(bin.size)}` : ''), tools, bin.items.length ? el('div', 'file head', null, el('span'), el('span', '', 'Name'), el('span', '', 'Deleted'), el('span', '', 'Size')) : '', list);
    list.scrollTop = y; if (typing) { const n = $('open').querySelector('.name'); n?.focus(); n?.setSelectionRange(filter.length, filter.length); }
  }
  return {
    fill() {
      if (S.hide) { bin = null; chosen.clear(); filter = ''; turn++; return $('open').replaceChildren(el('div', 'title', 'Recycle Bin'), button('quiet back', 'Back', () => go('area', 'drive')), el('div', 'under', 'Details are hidden')); }
      if ($('open').querySelector('.binpage, .binlist')) return;   // a fresh reading elsewhere must not take away what is chosen
      chosen.clear(); filter = ''; bin = null; draw(); load();
    },
    again: () => here() && load(),
    step() { if (!here() || !chosen.size) return false; chosen.clear(); draw(); return true; },
    key(e) {   // the same keys as on the Files page
      if (!here() || !bin) return false; const at = document.activeElement.closest?.('.binlist .file')?.querySelector('.open').dataset.id, ids = chosen.size ? [...chosen] : at ? [at] : [];
      if (e.ctrlKey && e.key.toLowerCase() === 'a') { bin.items.filter(i => (i.name + ' ' + i.from).toLowerCase().includes(filter.toLowerCase())).forEach(i => chosen.add(i.id)); draw(); return true; }
      if (e.key === 'Delete' && !e.ctrlKey && ids.length) { todo('bin-forget', ids.join('|')); return true; }
      return false;
    },
  };
}
