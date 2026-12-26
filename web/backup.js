/* One locked copy of what Duskgrass remembers: saved, brought back, or taken to another PC. The passphrase stays in its
   box and goes only to the helper on this PC. */
export function backingUp(kit) {
  const { $, S, el, button, choices, post, say, go } = kit;
  let now = null, error = '', chosen = '', picked = '', said = '', busy = false, turn = 0;
  const here = () => S.view === 'area' && S.area === 'backup', reason = async r => (r && (await r.text()).trim()) || kit.gone;
  async function load() { const me = ++turn, r = await fetch('backup').catch(() => null), bad = r?.ok ? '' : await reason(r), v = r?.ok ? await r.json() : null; if (me !== turn || !here()) return; error = bad; now = v; draw(); }
  const day = t => new Date(t).toLocaleString('en-GB', { day: 'numeric', month: 'long', year: 'numeric', hour: '2-digit', minute: '2-digit' });
  function box(label, type) {
    const i = el('input', 'name backupbox'); i.type = type; i.autocomplete = 'off'; i.spellcheck = false; i.placeholder = label; i.setAttribute('aria-label', label);
    i.addEventListener('keydown', e => { if (e.key !== 'Escape') e.stopPropagation(); }); return i;
  }
  function draw() {
    if (!here()) return;
    const top = [el('div', 'title backuppage', 'Backup'), button('quiet back', 'Back', () => go('area', 'settings'))];
    if (!now) return $('open').replaceChildren(...top, el('div', 'under', error || 'Reading…'), ...(error ? [el('div', 'left', null, button('btn', 'Try again', () => { error = ''; draw(); load(); }))] : []));
    const places = now.places || [], copies = now.copies || [];
    if (!places.some(p => p.folder === chosen)) chosen = places[0]?.folder || '';
    const pass = box('A passphrase, 8 letters or more', 'password'), again = box('The same again', 'password');
    const save = button('btn main', 'Save a copy', async () => {
      if (busy) return;
      if (pass.value !== again.value) return say('The two passphrases differ');
      busy = true; save.disabled = true; said = 'Saving, and reading it back…'; note.textContent = said;
      const r = await post('backup/save', { folder: chosen, passphrase: pass.value });
      busy = false; save.disabled = false;
      if (!r.ok) { said = ''; note.textContent = ''; return say(await reason(r)); }
      const d = await r.json();
      said = `Saved and checked: ${d.files === 1 ? '1 file' : d.files + ' files'} in ${d.file}` + (d.left.length ? `. Too large to take: ${d.left.join(', ')}` : '');
      picked = d.file; load();
    });
    const note = el('p', 'quiet', said);
    const left = [el('div', 'row', 'Save', el('small', '', 'Settings, what it has learned, reminders, your year, browser history and favourites, and Claude’s jobs. Locked with your passphrase, which nobody can recover')),
      choices('Where to', (p => p ? `${p.note}. ${p.folder}` : 'No folder was found')(places.find(p => p.folder === chosen)), places.map(p => [p.folder, p.name]), chosen, v => { chosen = v; draw(); }),
      el('div', 'row', null, pass, again, save, note),
      el('div', 'row', 'Not in a copy', el('small', '', 'Saved sign-ins and passwords in the browser, which Windows ties to this account. AI models, which download again. What Duskgrass switched off in Windows'))];
    const where = box('Or the path of a copy, such as E:\\copy.duskgrass', 'text'), open = box('Its passphrase', 'password');
    where.value = picked; where.addEventListener('input', () => { picked = where.value; });
    const restore = button('btn', 'Restore', async () => {
      if (busy) return;
      if (!picked) return say('Choose a copy first');
      busy = true; restore.disabled = true;
      const r = await post('backup/restore', { file: picked, passphrase: open.value });
      busy = false; restore.disabled = false;
      if (!r.ok) say(await reason(r));
    });
    const right = [el('div', 'row', 'Restore', el('small', '', now.refused || 'On this PC or a new one. You are asked before anything changes')),
      copies.length ? choices('Copies found', (c => c ? `${c.in}. ${c.name}` : 'Choose one')(copies.find(c => c.file === picked)), copies.map(c => [c.file, day(c.when)]), picked, v => { picked = v; draw(); })
        : el('div', 'row', 'No copy yet', el('small', '', 'The one you save shows here. A copy from elsewhere opens by its path')),
      el('div', 'row', null, where, open, restore),
      now.undo && el('div', 'row', 'Take the last restore back', el('small', '', `The copy from ${day(now.undo)} went in`), button('btn', 'Take it back', async () => { const r = await post('backup/undo', {}); if (!r.ok) say(await reason(r)); }))];
    $('open').replaceChildren(...top, el('div', 'under', 'What Duskgrass remembers, in one file you keep'), el('div', 'left cardlist setlist', null, ...left), el('div', 'right cardlist setlist', null, ...right));
  }
  return { fill() { if (S.hide) { turn++; now = null; said = picked = ''; return $('open').replaceChildren(el('div', 'title', 'Backup'), button('quiet back', 'Back', () => go('area', 'settings')), el('div', 'under', 'Details are hidden')); } if (!$('open').querySelector('.backuppage')) { now = null; error = ''; said = ''; draw(); load(); } } };
}
