/* What every page does the same way when it can't be read: say why in its own words (each page does that),
   and offer to try again. Add or take away the button with one call, after the page is drawn. */
export function retry(root, show, run) {
  const under = root.querySelector('.under') || root;
  let b = under.querySelector(':scope > .again');
  if (!show) return b?.remove();
  if (!b) {
    b = document.createElement('button'); b.type = 'button'; b.className = 'btn again'; b.textContent = 'Try again';
    b.addEventListener('click', async e => { e.stopPropagation(); b.textContent = 'Trying…'; try { await b.run(); } finally { b.textContent = 'Try again'; } });
    under.append(b);
  }
  b.run = run;
}
