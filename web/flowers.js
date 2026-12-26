/* What was finished today stands in the day's grass as a flower, at the hour it was done. Only the hours are kept, for one day. */
const KEEP = 'field-flowers', dayOf = t => new Date(t).toDateString();
let now, day = '', list = [];
export function start(clock) { now = clock; }
function today() {
  const d = dayOf(now()); if (day === d) return; day = d; list = [];
  try { const k = JSON.parse(localStorage.getItem(KEEP)); if (k?.day === d) list = k.list.filter(f => typeof f.id === 'string' && f.at > 0).map(f => ({ ...f, old: true })); } catch { /* it starts with none */ }
}
const keep = () => { try { localStorage.setItem(KEEP, JSON.stringify({ day, list: list.map(({ id, at }) => ({ id, at })) })); } catch { /* then they last as long as the page */ } };
export function open(id) { today(); if (!list.some(f => f.id === id)) list.push({ id, at: now() }); keep(); }
export function close(id) { today(); list = list.filter(f => f.id !== id); keep(); }
/* where they stand: a little before their hour, so the blade of now stays free, and never one on the other */
export function places(x, zoom) {
  today(); let last = -1e9;
  return [...list].sort((a, b) => a.at - b.at).slice(-12).map(f => {
    const s = [...f.id].reduce((n, c) => (n * 31 + c.charCodeAt(0)) % 9973, 7) / 9973, at = Math.max(last + 40, x(f.at) - 34); last = at;
    return { id: f.id, old: f.old, x: at * zoom, y: 1092 * zoom, h: (112 + s * 46) * zoom, lean: (s - .5) * .7, w: 2.1 * zoom, size: (30 + (s * 7 % 1) * 8) * zoom, seed: s };
  });
}
