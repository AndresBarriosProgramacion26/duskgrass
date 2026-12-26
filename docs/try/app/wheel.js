'use strict';
/* The wheel at the pointer. Eight places clockwise from the top; a whole wedge is the target, so only the direction counts.
   The program sends what is in each place and gets back only a number. It calls show(), release() and key(). */
const $ = id => document.getElementById(id), N = 8;
let wheel = null, path = [], at = -1;
const DEMO = new URLSearchParams(location.search).has('demo');
const post = (p, body) => DEMO ? (window.sent = [p, body]) : fetch(p, { method: 'POST', headers: { 'X-Field': '1', 'Content-Type': 'application/json' }, body: JSON.stringify(body) }).catch(() => {});

const ring = () => path.length ? path[path.length - 1].ring : wheel?.ring || [];
const point = (r, a) => `${220 + r * Math.sin(a)} ${220 - r * Math.cos(a)}`;
for (let i = 0; i < N; i++) {
  const a = (i - .5) * 2 * Math.PI / N, b = (i + .5) * 2 * Math.PI / N, p = document.createElementNS('http://www.w3.org/2000/svg', 'path');
  p.setAttribute('d', `M${point(76, a)}L${point(219, a)}A219 219 0 0 1 ${point(219, b)}L${point(76, b)}A76 76 0 0 0 ${point(76, a)}Z`);
  $('parts').append(p);
}

function draw() {
  const l = ring();
  $('ring').replaceChildren(...Array.from({ length: N }, (_, i) => {
    const s = l[i]; if (!s) return '';
    const b = document.createElement('button'), a = i * 2 * Math.PI / N, words = document.createElement('span');
    b.type = 'button'; b.className = 'slot' + (s.off ? ' off' : ''); b.setAttribute('role', 'menuitem'); if (s.off) b.setAttribute('aria-disabled', 'true'); if (s.ring) b.setAttribute('aria-haspopup', 'menu');
    b.style.left = 220 + 147 * Math.sin(a) + 'px'; b.style.top = 220 - 147 * Math.cos(a) + 'px';
    words.textContent = s.label; b.append(words);
    const more = document.createElement('i'); more.textContent = (i + 1) + (s.ring ? ' ›' : ''); b.append(more);
    b.addEventListener('click', e => { e.stopPropagation(); choose(i); }); b.addEventListener('focus', () => light(i));
    b.dataset.i = i; return b;
  }).filter(Boolean));
  light(-1);
}

/* the middle says where one is, and the keys that do the same without the wheel */
function light(i) {
  at = ring()[i] ? i : -1;
  [...$('parts').children].forEach((p, j) => p.classList.toggle('on', j === at));
  const s = ring()[at], here = path.length ? path[path.length - 1].label : wheel?.title || '';
  $('name').textContent = s ? s.label : here;
  $('hint').textContent = s ? s.hint || '' : path.length ? 'Back' : 'Close';
}

function choose(i) {
  const s = ring()[i]; if (!s || s.off) return light(i);
  if (s.ring) { path.push(s); draw(); return; }
  post('wheel/do', { id: s.id });
}
function back() { if (path.length) { path.pop(); draw(); } else post('wheel/close', {}); }

/* the wedge the pointer is in, or -1 in the middle */
function under(e) {
  const x = e.clientX - 220, y = e.clientY - 220;
  const r = Math.hypot(x, y);
  return r < 76 || r > 220 ? -1 : (Math.round(Math.atan2(x, -y) / (2 * Math.PI / N)) + N) % N;
}
addEventListener('mousemove', e => { const i = under(e); if (i !== at) light(i); });
addEventListener('mouseleave', () => light(-1));
addEventListener('click', e => { const i = under(e); i < 0 ? back() : choose(i); });   // the window is cut round, so outside the ring means the middle
addEventListener('contextmenu', e => { e.preventDefault(); back(); });

window.show = w => { wheel = w; path = []; document.body.classList.remove('anim'); void document.body.offsetWidth; document.body.classList.add('anim'); draw(); };
window.drag = (p, i) => {   // files are held over it; the program says which groups are open and what is under them
  path = []; for (const j of p) path.push(ring()[j]); draw(); light(i); if (i === -1) $('hint').textContent = path.length ? 'Rest here to go back' : 'Drop on a choice';
};
window.release = () => { if (at >= 0) choose(at); };
window.key = n => n ? choose(n - 1) : back();
if (!DEMO) fetch('wheel').then(r => r.json()).then(w => w && show(w)).catch(() => {});
