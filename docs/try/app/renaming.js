/* New names for several chosen files at once, each shown before anything changes. One Undo takes them all back. */
export function namesFor(items, find, text) {
  const low = find.toLowerCase();
  return items.map((x, i) => {
    const dot = x.folder ? -1 : x.name.lastIndexOf('.'), stem = dot > 0 ? x.name.slice(0, dot) : x.name, ext = dot > 0 ? x.name.slice(dot) : '';
    if (!find) return text.trim() ? `${text.trim()} ${i + 1}${ext}` : x.name;
    let out = '', at = 0;
    for (let n; (n = stem.toLowerCase().indexOf(low, at)) >= 0; at = n + find.length) out += stem.slice(at, n) + text;
    return (out + stem.slice(at)).trim() + ext;
  });
}
export function renaming({ el, button }) {
  return (items, run, cancel) => {
    const field = label => { const i = el('input', 'name'); i.placeholder = label; i.setAttribute('aria-label', label); i.addEventListener('input', show); i.addEventListener('keydown', e => { e.stopPropagation(); if (e.key === 'Enter') go(); if (e.key === 'Escape') cancel(); }); return i; };
    const find = field('Find in the names'), text = field('Replace with'), rows = el('div', 'files renames'), ok = button('btn main', '', () => go());
    let changed = [];
    function show() {
      const to = namesFor(items, find.value, text.value); changed = items.map((x, i) => [x.name, to[i]]).filter(([a, b]) => a !== b);
      text.placeholder = find.value ? 'Replace with' : 'New name, numbered'; text.setAttribute('aria-label', text.placeholder);
      ok.textContent = changed.length ? `Rename ${changed.length}` : 'Rename'; ok.disabled = !changed.length;
      rows.replaceChildren(...items.map((x, i) => el('div', 'file', null, el('span', '', x.name), el('span', to[i] === x.name ? 'same' : '', to[i]))));
    }
    function go() { if (changed.length) run(changed.map(c => c[0]), changed.map(c => c[1])); }
    show(); setTimeout(() => text.focus());
    return { tools: [el('span', '', `${items.length} items`), find, text, ok, button('btn', 'Cancel', cancel)], rows };
  };
}
