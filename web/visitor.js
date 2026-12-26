'use strict';
/* Somebody small lives in this grass and crosses the bar now and then. Not told in Settings on purpose. It walks behind the words, touches nothing, makes no
   sound, and is gone with the other small surprises. Between two visits only one timer waits. */
const visitor = (() => {
  const NS = 'http://www.w3.org/2000/svg', make = (tag, p, ...kids) => { const e = document.createElementNS(NS, tag); for (const k in p) e.setAttribute(k, p[k]); e.append(...kids); return e; };
  function drawn() {
    const leg = (x, far, n) => make('path', { d: `M${x} 17.5c.3 3-.5 5-.2 9.6l2 .4`, class: 'leg n' + n + (far ? ' far' : '') });
    return make('svg', { viewBox: '0 0 66 30', class: 'visitor', 'aria-hidden': 'true' },
      leg(22.5, 1, 1), leg(41, 1, 2),
      make('g', { class: 'tail' }, make('path', { d: 'M20 13C15 9.5 9 10.5 5.5 14 3 16.4 1.4 18.6.6 21.6c3.6.4 6.9-.2 10-1.6 4-1.8 7.4-3 10-3.2z' }), make('path', { class: 'pale', d: 'M4 15.7C2.3 17.4 1.2 19.4.6 21.6c2.2.2 4.2.1 6.1-.4C6 19 5.1 17.2 4 15.7z' })),
      make('path', { d: 'M18.5 14.5c1.5-3 5-3.9 9-3.6 4.5.4 9 .3 12.5-1.4l6 2.5c.2 3.5-1.5 7-5 7.8-3 .6-5.5-.6-9-.5-3.7.1-6 1.5-9.5 1-3-.5-4.8-3-4-5.8z' }),
      make('g', { class: 'head' }, make('path', { d: 'M39.5 12c1-3 2.6-5.3 5-6.3L44.9.8l3.5 3.3c1 .1 1.9.4 2.7.9L53.3 1.5l.6 4.9c1.3 1.7 3.3 2.8 6.1 3.5.3 1-.3 1.7-1.4 2-2.4.6-4.2 1.8-6.6 2.3-2.5.5-4.5 1.3-6.5 2.8z' }), make('path', { class: 'pale', d: 'M60 9.9c.3 1-.3 1.7-1.4 2-2.4.6-4.2 1.8-6.6 2.3-1.5.3-2.8.7-4 1.3 1.2-2.6 3.3-3.5 5.7-3.7 2.2-.2 4.3-.6 6.3-1.9z' })),
      leg(25.5, 0, 3), leg(43.5, 0, 4));
  }
  let timer = 0, here = null, allowed = () => false;
  const still = matchMedia('(prefers-reduced-motion: reduce)'), wait = () => { clearTimeout(timer); timer = setTimeout(come, (50 + Math.random() * 110) * 6e4); };
  /* across the bar in about half a minute, with one stop on the way to look around */
  function come() {
    wait(); if (here || document.hidden || still.matches || !allowed()) return; const e = here = drawn(), back = Math.random() < .5, w = innerWidth, stop = .25 + Math.random() * .5, at = x => `translateX(${back ? w + 80 - x * (w + 160) : x * (w + 160) - 80}px) scaleX(${back ? -1 : 1})`, whole = w / 62 * 1000 + 3600, rest = 3600 / whole, go = 1 - rest;
    document.querySelector('canvas').after(e); const walk = e.animate([{ transform: at(0), offset: 0 }, { transform: at(stop), offset: stop * go }, { transform: at(stop), offset: stop * go + rest }, { transform: at(1), offset: 1 }], { duration: whole });
    const a = setTimeout(() => e.classList.add('rests'), stop * go * whole), b = setTimeout(() => e.classList.remove('rests'), (stop * go + rest) * whole);
    walk.finished.catch(() => {}).then(() => { clearTimeout(a); clearTimeout(b); e.remove(); here = null; });
  }
  return { start(may) { allowed = may; wait(); }, leave() { here?.getAnimations().forEach(a => a.cancel()); }, come, drawn };
})();
