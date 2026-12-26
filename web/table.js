'use strict';
/* A table read here instead of in its program: all its rows, sorted by a column, filtered, with totals. Nothing is written. */
const DRAWN = 1000;   // rows on the page at once; sorting, filtering and totals use them all
const NUMBER = /^-?(0|[1-9]\d*|[1-9]\d{0,2}(,\d{2,3})+)(\.\d+)?$/;   // not 007 or a phone number with its leading nought
export const number = s => NUMBER.test(s) ? Number(s.replaceAll(',', '')) : null;

/* what each column of numbers adds up to; a column with anything else in it has no total */
export function totals(head, rows) {
  return head.flatMap((name, i) => {
    let sum = 0, n = 0;
    for (const r of rows) { const c = r[i] || ''; if (!c) continue; const x = number(c); if (x === null) return []; sum += x; n++; }
    return n > 1 && !/\b(id|no|number|year|phone|code|pin)\b/i.test(name) ? [[name || 'Column ' + (i + 1), Math.round(sum * 1e6) / 1e6]] : [];
  });
}

export function ordered(rows, col, dir) {
  if (col < 0) return rows;
  return [...rows].sort((a, b) => {
    const x = a[col] || '', y = b[col] || ''; if (!x || !y) return x ? -1 : y ? 1 : 0;   // empty cells stay last
    const m = number(x), n = number(y);
    return dir * (m !== null && n !== null ? m - n : x.localeCompare(y, undefined, { numeric: true }));
  });
}

export function sortable(v, { el, button }) {
  const [head = [], ...all] = v.rows || [];
  let col = -1, dir = 1, q = '';
  const find = el('input', 'name'), said = el('small', 'quiet'), t = el('table'), box = el('div', 'tablebox');
  find.placeholder = 'Filter the rows'; find.setAttribute('aria-label', 'Filter the rows');
  const cell = (tag, c) => el(tag, number(c) !== null || /^-?[\d.,]+%$/.test(c) ? 'n' : '', c);
  function draw() {
    const words = q.toLowerCase().split(/\s+/).filter(Boolean), hit = words.length ? all.filter(r => { const s = r.join(' ').toLowerCase(); return words.every(w => s.includes(w)); }) : all;
    const rows = ordered(hit, col, dir);
    const top = el('tr', '', null, ...head.map((name, i) => {
      const h = el('th', '', null, button(i === col ? 'on' : '', (name || ' ') + (i === col ? dir > 0 ? ' ↑' : ' ↓' : ''), () => { if (col !== i) { col = i; dir = 1; } else if (dir > 0) dir = -1; else col = -1; draw(); }));
      if (i === col) h.setAttribute('aria-sort', dir > 0 ? 'ascending' : 'descending'); return h;
    }));
    t.replaceChildren(top, ...rows.slice(0, DRAWN).map(r => el('tr', '', null, ...head.map((_, i) => cell('td', r[i] || '')))));
    const sums = totals(head, hit).slice(0, 4).map(([n, s]) => `${n} ${s.toLocaleString()}`);
    said.textContent = [words.length ? `${hit.length} of ${all.length} rows` : `${all.length} ${all.length === 1 ? 'row' : 'rows'}${v.cut ? ' read, there are more' : ''}`,
      rows.length > DRAWN && `the first ${DRAWN} are drawn`, sums.length && 'Totals: ' + sums.join(', ')].filter(Boolean).join('. ');
  }
  find.addEventListener('input', () => { q = find.value; draw(); });
  find.addEventListener('keydown', e => { if (e.key === 'Escape' && !find.value) return; e.stopPropagation(); if (e.key === 'Escape') { find.value = q = ''; draw(); } });
  draw(); box.append(el('div', 'tabletools', null, find, said), t);
  return box;
}
