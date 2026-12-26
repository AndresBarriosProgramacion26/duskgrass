'use strict';
/* Files by name: from the places the box looks in, and then from every drive, which fill the list as they are read. The same page looks inside the files, by itself when no name has the words. A click shows a file in its folder, with a look into it. */
let f, q = '', list = null, whole = true, error = '', turn = 0, shown = false, into = null, chosen = false;   // into: what is found inside the files, once that is asked for
export function start(tools) { f = tools; }
export function open(text) { q = text.trim(); list = into = null; error = ''; shown = true; chosen = false; if (f.S.view === 'area' && f.S.area === 'found') draw(); else f.go('area', 'found'); look(0); }
export function fill() { if (f.S.hide) { turn++; list = into = null; shown = false; draw(); } else if (!shown) { shown = true; draw(); q && again(); } else if (!f.$('open').querySelector('.foundpage')) { draw(); if (error || !(into ? into.done : whole)) again(); } }
const close = l => l.some(x => !x.near);   // a name that has the words, not only one a slip away
const again = () => into ? inside() : look(0), here = me => me === turn && f.S.area === 'found' && !f.S.hide;
async function ask(path) { const r = await fetch(path + encodeURIComponent(q)).catch(() => null); return r?.ok ? r.json() : { error: (r && (await r.text()).trim()) || f.gone }; }
async function look(tries) {
  if (f.S.hide || !q) return; const me = tries ? turn : ++turn, d = await ask('find?all&q='); if (me !== turn || f.S.hide) return;
  if (d.error) error = d.error; else { const same = list && !error && d.whole === whole && JSON.stringify(d.files || []) === JSON.stringify(list); list = d.files || []; whole = d.whole; error = ''; if (whole && !close(list) && !chosen) return inside(); if (!whole && tries < 180) setTimeout(() => here(me) && look(tries + 1), 1000); if (same) return; }
  draw();
}
async function inside(more) {
  if (f.S.hide || !q) return; const me = more ? turn : ++turn; if (!more) { into ||= { files: [] }; error = ''; draw(); }
  const d = await ask('inside?q='); if (me !== turn || f.S.hide) return;
  if (d.error) error = d.error; else { into = d; if (!d.done) setTimeout(() => here(me) && inside(true), 700); else if (!chosen && !d.files.length && list?.length) { into = null; chosen = true; } }   // nothing inside either: back to the close names
  draw();
}
function names() { into = null; chosen = true; error = ''; draw(); look(0); }
const count = (n, one, many) => n.toLocaleString() + ' ' + (n === 1 ? one : many);
function said() {
  if (f.S.hide) return 'Details are hidden'; if (error) return error;
  if (!into) { const n = list?.length; if (n && !close(list)) return `No name has “${q}” in it. ${n === 1 ? 'This one comes' : 'These come'} close` + (whole ? '' : '. Still looking on your drives'); return !list ? 'Looking…' : (n ? (n === 200 ? 'The first 200' : n) + (n === 1 ? ' name has' : ' names have') + ` “${q}” in ${n === 1 ? 'it' : 'them'}` : `No name has “${q}” in it`) + (whole ? '' : '. Still looking on your drives'); }
  const n = into.files.length, none = list && !list.length ? `No name has “${q}” in it. ` : '';
  if (into.more) return `The first ${n} files with “${q}” inside`; if (n) return count(n, 'file has', 'files have') + ` “${q}” inside` + (into.done ? '' : `. ${count(into.read, 'file', 'files')} read so far`);
  return none + (into.done ? `No file has “${q}” inside` : into.of ? `Looking inside your files, ${into.read.toLocaleString()} of ${into.of.toLocaleString()} read` : 'Looking inside your files');
}
/* the words that were asked for stand out in the line */
function line(text) {
  const w = [...q.matchAll(/["“”]([^"“”]+)["“”]|[^\s"“”]+/g)].map(m => m[1] || m[0]).map(w => w.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')), out = f.el('span', 'line'); if (!w.length) { out.textContent = text; return out; }
  text.split(new RegExp(`(${w.join('|')})`, 'gi')).forEach((t, i) => t && out.append(i % 2 ? f.el('b', '', t) : t)); return out;
}
function draw() {
  const { S, $, el, button } = f, o = $('open'); if (S.view !== 'area' || S.area !== 'found' || !S.hide && f.held(draw)) return;
  const old = o.querySelector('.files'), y = old?.classList.contains('inside') === !!into ? old.scrollTop : 0, at = o.contains(document.activeElement) ? document.activeElement.title || document.activeElement.textContent : '';
  const rows = S.hide ? [] : (into ? into.files : list || []).map(x => {
    const b = button('open', x.name, () => f.showFile(x.dir, x.name, !!x.folder)); b.title = x.dir + '\\' + x.name; b.prepend(f.fileIcon(x.name, x.folder));
    return el('div', 'file' + (x.folder ? ' folder' : ''), null, el('span'), b, el('span', 'where', x.dir.split('\\').filter(Boolean).slice(-2).join(' › ')), el('span', '', x.time ? f.when(x.time) : ''), into && line(x.line)); });
  o.replaceChildren(el('div', 'title foundpage', 'Found'), el('div', 'under', said()), button('quiet back', 'Back', f.back), el('div', 'files found' + (into ? ' inside' : ''), null, ...rows), ...(S.hide || !list ? [] : [el('div', 'buttons foundmore', null, into ? button('btn', 'Look at names', names) : button('btn', 'Look inside files', () => inside()))]));
  o.querySelector('.files').scrollTop = y; if (at) [...o.querySelectorAll('button')].find(b => (b.title || b.textContent) === at)?.focus({ preventScroll: true });
}
