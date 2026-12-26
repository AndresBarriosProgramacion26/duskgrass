/* How things move when you change them: the chosen option slides over, a switch glides, rows go to their new place,
   changed words fade in and the clock's digits turn. The ideas are from transitions.dev by Jakub Antalik, written for Duskgrass's own timing.
   Only what follows a click or a key moves. A fresh reading that comes by itself never does. */
const EASE = 'cubic-bezier(.2,.7,.2,1)', MOVE = 300, WORDS = 220, DIGIT = 440, AFTER = 2500, MOST = 80, ON = 'rgb(168,31,36)', OFF = 'rgba(227,215,219,.16)';
const still = matchMedia('(prefers-reduced-motion:reduce)');
let box, before = null, going = new Map();

const own = e => e?.getAttribute('aria-label') || [...(e?.childNodes || [])].find(n => n.nodeType === 3 && n.data.trim())?.data || '';
const name = r => own(r) || own(r.firstElementChild) || own(r.querySelector('.open,.words'));
/* by the layout, so that something still on its way counts as where it is going */
const place = (e, g) => { const own = e.offsetParent === g; return { x: e.offsetLeft - (own ? 0 : g.offsetLeft), y: e.offsetTop - (own ? 0 : g.offsetTop), w: e.offsetWidth }; };

/* Where everything on the page is now. The same name twice in a list says nothing sure about either, so both stay out. */
function look() {
  const s = { title: box.querySelector('.title')?.textContent, rows: new Map(), on: new Map(), flips: new Map() }, twice = new Set();
  const add = (map, key, v) => { if (map.has(key)) twice.add([map, key]); else map.set(key, v); };
  for (const r of [...box.querySelectorAll('.row,.file:not(.head)')].slice(0, MOST)) {
    const n = name(r); if (!n) continue;
    const note = r.querySelector('small'); add(s.rows, n, { e: r, at: r.offsetTop - r.parentNode.scrollTop, list: r.parentNode.className, note, said: note?.textContent });
  }
  for (const g of box.querySelectorAll('.choices,.places')) { const on = g.querySelectorAll(':scope>.on'); if (on.length === 1) add(s.on, g.className + ' ' + (name(g.parentNode) || ''), { e: on[0], ...place(on[0], g) }); }
  for (const b of box.querySelectorAll('.switch')) add(s.flips, own(b), { e: b, on: b.classList.contains('on') });
  for (const [map, key] of twice) map.delete(key);
  s.tints = s.flips; return s;
}

/* The page is drawn anew more than once after a change: with your click, then with what the helper answers. A motion goes on where it was. */
function run(key, e, frames, time, more = {}) {
  going.set(key, { frames, time, more, from: performance.now() }); e.animate(frames, { duration: time, easing: EASE, ...more });
}
function goOn(s) {
  const now = performance.now();
  for (const [key, g] of going) {
    if (now - g.from >= g.time) { going.delete(key); continue; }
    const [kind, ...rest] = key.split('|'), to = s[kind].get(rest.join('|'))?.e;
    if (to && !to.getAnimations({ subtree: true }).some(a => a.effect.getTiming().duration === g.time && a.effect.pseudoElement === (g.more.pseudoElement || null))) to.animate(g.frames, { duration: g.time, easing: EASE, ...g.more }).currentTime = now - g.from;
  }
}

function changed() {
  if (!before) return; if (performance.now() - before.time > AFTER) { before = null; going.clear(); return; }
  const was = before, now = look(); before = { ...now, time: was.time };
  if (now.title !== was.title) { before = null; going.clear(); return; }
  goOn(now);
  for (const [k, n] of now.on) {
    const w = was.on.get(k); if (!w || Math.abs(w.x - n.x) + Math.abs(w.y - n.y) < 1) continue;
    run('on|' + k, n.e, [{ transform: `translate(${w.x - n.x}px,${w.y - n.y}px)`, width: w.w + 'px' }, { transform: 'none', width: n.w + 'px' }], MOVE, { pseudoElement: '::before' });
  }
  for (const [k, n] of now.flips) {
    const w = was.flips.get(k); if (!w || w.on === n.on) continue; const [a, b] = n.on ? [OFF, ON] : [ON, OFF];
    run('tints|' + k, n.e, [{ backgroundColor: a }, { backgroundColor: b }], MOVE); run('flips|' + k, n.e, [{ transform: `translateX(${w.on ? 24 : 0}px)` }, { transform: `translateX(${n.on ? 24 : 0}px)` }], MOVE, { pseudoElement: '::after' });
  }
  for (const [k, n] of now.rows) {
    const w = was.rows.get(k); if (!w) continue;
    const far = w.at - n.at; if (w.list === n.list && Math.abs(far) > 1 && Math.abs(far) < 900) run('rows|' + k, n.e, [{ transform: `translateY(${far}px)` }, { transform: 'none' }], MOVE);
    if (n.note && w.said != null && w.said !== n.said) n.note.animate([{ opacity: 0, filter: 'blur(2px)' }, {}], { duration: WORDS, easing: 'ease-in-out' });
  }
}

export function start(o) {
  box = o; const mark = e => {
    if (still.matches) { before = null; going.clear(); return; }
    if (e.type === 'keydown' && (e.target.matches('input,textarea') || !/^(Enter| )$/.test(e.key))) return;
    going.clear(); before = { ...look(), time: performance.now() };
  };
  for (const t of ['click', 'keydown']) o.addEventListener(t, mark, true);
  new MutationObserver(changed).observe(o, { childList: true, subtree: true });
}

/* New words where others stand: the old ones fade out while the new ones fade in, and the box finds its new width. */
export function words(e, text, shown) {
  const was = e.textContent; if (was === text) return; const a = e.offsetWidth; e.textContent = text; if (!shown || still.matches) return;
  const b = e.offsetWidth, t = document.createElement('span'); t.textContent = text; t.dataset.was = was; t.className = 'swap'; e.replaceChildren(t);
  if (a !== b) e.animate([{ width: a + 'px' }, { width: b + 'px' }], { duration: MOVE, easing: EASE });
  t.animate([{ color: 'transparent' }, {}], { duration: WORDS, easing: 'ease-in-out' });
  t.animate([{ opacity: 1, filter: 'blur(0)' }, { opacity: 0, filter: 'blur(2px)' }], { duration: WORDS, easing: 'ease-in-out', fill: 'forwards', pseudoElement: '::before' });
}

/* The clock: only the digits that changed turn, the old one up and out, the new one in from below. */
export function digits(e, text) {
  const was = e.textContent; if (was === text) return; e.textContent = text;
  if (still.matches || !was || was.length !== text.length || document.hidden) return;
  e.replaceChildren(...[...text].map((c, i) => { if (c === was[i]) return c; const s = document.createElement('span'); s.className = 'digit'; s.dataset.was = was[i]; const now = document.createElement('i'); now.textContent = c; s.append(now); return s; }));
  const turn = { duration: DIGIT, easing: EASE, fill: 'both' }, off = y => ({ transform: `translateY(${y}em)`, opacity: 0, filter: 'blur(.042em)' }), rest = { transform: 'none', opacity: 1, filter: 'blur(0)' };
  const all = [...e.querySelectorAll('.digit')].flatMap(s => [s.firstChild.animate([off(.14), rest], turn), s.animate([rest, off(-.14)], { ...turn, pseudoElement: '::before' })]);
  Promise.all(all.map(a => a.finished)).then(() => { if (e.textContent === text) e.textContent = text; }, () => {});
}
