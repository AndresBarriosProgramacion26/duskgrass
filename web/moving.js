/* Moving in: the bookmarks already on this PC, read only after a yes. Moving out: what Duskgrass kept, as ordinary files. */
export function moving(kit) {
  const { $, S, el, button, choices, post, say, go } = kit;
  let now = null, error = '', chosen = '', out = '', typed = '', turn = 0;
  const here = () => S.view === 'area' && S.area === 'moving', reason = async r => (r && (await r.text()).trim()) || kit.gone;
  async function load() { const me = ++turn, r = await fetch('moving').catch(() => null), bad = r?.ok ? '' : await reason(r), v = r?.ok ? await r.json() : null; if (me !== turn || !here()) return; error = bad; now = v; draw(); }
  async function bring(what) { const r = await post('moving/in', what); if (!r.ok) say(await reason(r)); }
  function draw() {
    if (kit.held(draw) || !here()) return;
    const top = [el('div', 'title movingpage', 'Move in or out'), button('quiet back', 'Back', () => go('area', 'settings'))];
    if (!now) return $('open').replaceChildren(...top, el('div', 'under', error || 'Reading…'), ...(error ? [el('div', 'left', null, button('btn', 'Try again', () => { error = ''; draw(); load(); }))] : []));
    const places = now.places || [];
    if (!places.some(p => p.folder === chosen)) chosen = places[0]?.folder || '';
    const file = el('input', 'name backupbox'); file.placeholder = 'Or the path of an exported bookmarks file'; file.setAttribute('aria-label', file.placeholder); file.autocomplete = 'off'; file.spellcheck = false; file.value = typed;
    file.addEventListener('input', () => { typed = file.value; }); file.addEventListener('keydown', e => { if (e.key !== 'Escape') e.stopPropagation(); });
    const left = [el('div', 'row', 'Bring your bookmarks', el('small', '', now.said || 'Into the browser’s favourites. Nothing is read before your yes. Your installed programs are found already')),
      ...((now.found || []).length ? [] : [el('div', 'row', 'No browser bookmarks found here', el('small', '', 'A file of them can be brought in below'))]),
      ...(now.found || []).map(s => el('div', 'row', null, button('btn', s.name, () => bring({ name: s.name })), el('small', '', s.files === 1 ? 'One file' : s.files + ' files'))),
      el('div', 'row', 'From Firefox, Zen or anywhere else', el('small', '', 'Export the bookmarks there as a file, then give its path'), file, button('btn', 'Bring them in', () => typed ? bring({ file: typed }) : say('Give the file’s path first')))];
    const note = el('p', 'quiet', out);
    const save = button('btn main', 'Export everything', async () => {
      save.disabled = true; note.textContent = 'Writing…';
      const r = await post('moving/out', { folder: chosen }); save.disabled = false;
      if (!r.ok) { note.textContent = ''; return say(await reason(r)); }
      const d = await r.json(); out = `Saved ${d.files === 1 ? '1 file' : d.files + ' files'} in ${d.file}`; note.textContent = out;
    });
    const right = [el('div', 'row', 'Leave with your things', el('small', '', 'A zip any computer opens: favourites, history, reminders for a calendar, your year, and every file Duskgrass remembers. It is not locked, so anyone who has it can read it. For a locked copy, use Backup')),
      choices('Where to', chosen || 'No folder was found', places.map(p => [p.folder, p.name]), chosen, v => { chosen = v; draw(); }),
      el('div', 'row', null, save, note)];
    $('open').replaceChildren(...top, el('div', 'under', 'Bring what you have, and leave when you like'), el('div', 'left cardlist setlist', null, ...left), el('div', 'right cardlist setlist', null, ...right));
  }
  return { fill() { if (S.hide) { turn++; now = null; typed = out = ''; return $('open').replaceChildren(el('div', 'title', 'Move in or out'), button('quiet back', 'Back', () => go('area', 'settings')), el('div', 'under', 'Details are hidden')); } if (!$('open').querySelector('.movingpage')) { now = null; error = out = ''; draw(); load(); } }, again() { if (here()) load(); } };
}
