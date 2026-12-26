/* What fills a drive: the largest first, folder by folder. It only looks. Removing is done on the Files page. */
import { retry } from './states.js';
export function filling(kit) {
  const { $, S, el, button, row, go, size, gb, showFile, gone } = kit;
  let at = '', now = null, disks = null, error = '', timer = 0, turn = 0;
  const here = () => S.view === 'area' && S.area === 'space' && !S.hide;
  async function load() {
    clearTimeout(timer); if (!here()) return; const me = ++turn, r = await fetch('space?path=' + encodeURIComponent(at)).catch(() => null); if (me !== turn || !here()) return;
    error = r?.ok ? '' : (r && (await r.text()).trim()) || gone;
    if (r?.ok) { const d = await r.json(); if (at) now = d; else disks = d.drives; }
    draw(); if (at && !error && !now.done) timer = setTimeout(load, 1000);
  }
  const open = path => { at = path; now = null; error = ''; draw(); load(); };
  const up = () => { const p = at.replace(/\\$/, '').split('\\'); p.pop(); open(!p.length ? '' : p.length === 1 ? p[0] + '\\' : p.join('\\')); };
  const under = () => error || (!at ? disks ? 'Choose a drive' : 'Reading…' : !now ? 'Reading…' : `${at.replace(/\\$/, '')} holds ${size(now.size)}` + (now.done ? '' : `. Still reading, ${now.files.toLocaleString()} files so far`) + (now.done && now.unread ? `. Windows kept ${now.unread.toLocaleString()} folders closed` : ''));
  function line(x) {
    const path = at.replace(/\\$/, '') + '\\' + x.name, share = now.size ? x.size / now.size : 0;
    const b = button('open', null, () => x.folder ? open(path) : showFile(at, x.name)); b.append(el('span', '', x.name), el('small', '', x.folder ? 'Folder' : 'File')); b.title = path;
    const bar = el('i'); bar.style.width = Math.round(share * 100) + '%';
    return el('div', 'file', null, b, el('span', 'share', null, bar), el('span', '', size(x.size)));
  }
  function draw() {
    if (kit.held(draw) || !here()) return; const o = $('open'), old = o.querySelector('.spacelist'), y = old && o.dataset.space === at ? old.scrollTop : 0, key = o.contains(document.activeElement) ? document.activeElement.title || document.activeElement.textContent : '';
    const list = !at ? (disks || []).map(d => { const b = button('open', null, () => open(d.path)); b.title = d.path; b.append(el('span', '', `${d.path.slice(0, 2)} ${d.label || 'Drive'}`), el('small', '', `${gb(d.free)} free of ${gb(d.size)}`)); const bar = el('i'); bar.style.width = Math.round((1 - d.free / d.size) * 100) + '%'; return el('div', 'file', null, b, el('span', 'share', null, bar), el('span', '', gb(d.size - d.free))); })
      : now ? [...now.items.map(line), ...(now.more ? [el('div', 'row', `${now.more} smaller ones are not listed`)] : [])] : [];
    o.dataset.space = at;
    o.replaceChildren(el('div', 'title spacepage', 'What fills the disk'), el('div', 'under', under()), button('quiet back', 'Back', () => go('area', 'pc')),
      el('div', 'buttons filetools', null, ...(at ? [button('btn', 'Up', up), button('btn', 'Show in Files', () => showFile(at, '', false))] : [])), el('div', 'files spacelist', null, ...list));
    o.querySelector('.spacelist').scrollTop = y; if (key) [...o.querySelectorAll('button')].find(b => (b.title || b.textContent) === key)?.focus({ preventScroll: true });
    retry(o, error && !(at ? now : disks), load);
  }
  return {
    fill() {
      if (S.hide) { turn++; clearTimeout(timer); at = ''; now = disks = null; return $('open').replaceChildren(el('div', 'title', 'What fills the disk'), button('quiet back', 'Back', () => go('area', 'pc')), el('div', 'under', 'Details are hidden')); }
      if ($('open').querySelector('.spacelist')) return; at = ''; now = disks = null; error = ''; draw(); load();
    },
  };
}
