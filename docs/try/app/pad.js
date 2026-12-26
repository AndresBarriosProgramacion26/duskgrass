'use strict';
/* Writing in a text file, in the place where it is shown. Ctrl+S saves. What was not saved is kept while Duskgrass runs, and comes back when the file is opened again. */
export function writing(kit, look) {
  const { $, el, button, post, say, gone } = kit, box = $('look'), left = new Map(), id = (dir, x) => (dir + '\\' + x.name).toLowerCase(); let turn = 0;
  const plain = name => /\.(txt|log)$/i.test(name), can = (name, v) => v.kind === 'text' || v.kind === 'table' && /\.[ct]sv$/i.test(name) || !v.size && /\.(txt|md|markdown|csv|ini|json|log)$/i.test(name) && v.kind === 'none';

  async function edit(dir, x) {
    const me = ++turn; if (!look.is(dir, x)) look.look(dir, x);
    const r = await fetch(`text?dir=${encodeURIComponent(dir)}&name=${encodeURIComponent(x.name)}`).catch(() => null); if (me !== turn || !look.is(dir, x)) return;
    if (!r?.ok) return say((r && (await r.text()).trim()) || gone);
    const d = await r.json(); if (me !== turn || !look.is(dir, x)) return; draw(dir, x, d, left.get(id(dir, x)));
  }

  /* d is what the file holds now, was what is not saved of it */
  function draw(dir, x, d, was) {
    const key = id(dir, x), first = was?.first ?? d.text; let saved = was ? was.saved : d.text, mark = was ? was.mark : d.mark, busy = false, over = was && was.mark !== d.mark ? d.mark : '';
    const area = el('textarea', 'writing'), state = el('small'), old = button('btn', 'As it was', () => { area.focus(); area.select(); document.execCommand('insertText', false, first) || (area.value = first); changed(); area.setSelectionRange(0, 0); area.scrollTop = 0; });
    const main = button('btn main', 'Save', save); area.value = was?.text ?? d.text; area.spellcheck = false; area.setAttribute('aria-label', 'Text of ' + x.name);
    const changed = () => { const open = area.value !== saved; open ? left.set(key, { text: area.value, first, saved, mark }) : left.delete(key); state.textContent = over ? 'Something else changed this file since you opened it. Saving puts your text in its place' : open ? 'Not saved yet' : saved === first ? 'Ctrl+S saves' : 'Saved'; main.textContent = over ? 'Save mine' : 'Save'; main.disabled = !open && !over; old.hidden = area.value === first; };
    async function save() {
      if (busy || main.disabled) return; busy = true; const text = area.value, r = await post('text', { dir, name: x.name, text, mark: over || mark }); busy = false;
      if (r.ok) { const n = await r.json(); saved = text; mark = n.mark; over = ''; say('Saved ' + x.name); if (n.undo) kit.did.files(x.name + ', the last save', n.undo); changed(); kit.refresh(dir); return; }
      const why = (await r.text()).trim(); say(why || 'It was not saved'); if (/Something else changed/.test(why)) { const n = await fetch(`text?dir=${encodeURIComponent(dir)}&name=${encodeURIComponent(x.name)}`).catch(() => null); if (n?.ok) { over = (await n.json()).mark; changed(); } }
    }
    area.addEventListener('input', changed);
    area.addEventListener('keydown', e => {
      e.stopPropagation();
      if (e.key === 'Escape') { e.preventDefault(); done(); }
      if (e.ctrlKey && !e.altKey && e.key.toLowerCase() === 's') { e.preventDefault(); save(); }
      if (e.key === 'Tab' && !e.ctrlKey && !e.shiftKey && !e.altKey) { e.preventDefault(); document.execCommand('insertText', false, '\t'); }
    });
    const done = () => { if (left.has(key)) say('Not saved. Your text waits here until you go on writing'); turn++; look.large(false); look.show(dir, x); };
    look.large(true); box.replaceChildren(el('div', 'lookin pad', null, area), el('h2', '', x.name), state, el('div', 'buttons', null, main, old, button('quiet', 'Done', done))); changed(); area.focus({ preventScroll: true }); area.setSelectionRange(0, 0); area.scrollTop = 0;
  }
  return { plain, can, edit, has: (dir, x) => left.has(id(dir, x)) };
}
