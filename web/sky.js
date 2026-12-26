/* The sky over the field: how dark it is outside, and tonight's moon. Worked out from the clock alone, nothing is asked of anyone. */
const step = (a, b, v) => { const t = Math.max(0, Math.min(1, (v - a) / (b - a))); return t * t * (3 - 2 * t); };
const hours = t => { const d = new Date(t); return d.getHours() + d.getMinutes() / 60; };

/* 0 by day, 1 at night, slowly between them */
export const dark = t => { const h = hours(t); return h > 12 ? step(17.75, 19.5, h) : 1 - step(5.5, 6.75, h); };
/* fireflies are out from midnight until before dawn */
export const fireflies = t => hours(t) < 4.75;

/* The nights when the yearly showers of falling stars are at their best, as month and day of the evening. They return on the same dates, give or take one night. */
const SHOWERS = ['1-3', '4-21', '4-22', '5-5', '5-6', '8-11', '8-12', '8-13', '10-21', '11-17', '12-13', '12-14'];
/* true for the few minutes of such a night in which one falls: about one in nine, never the same from hour to hour */
export function fallingStar(t) {
  const h = hours(t); if (h >= 5 && h < 21) return false;
  const d = new Date(h < 5 ? t - 864e5 : t); if (!SHOWERS.includes(`${d.getMonth() + 1}-${d.getDate()}`)) return false;
  let n = Math.floor(t / 6e4); n = Math.imul(n ^ n >>> 15, 0x2c1b3c6d); n = Math.imul(n ^ n >>> 12, 0x297a2d39); return ((n ^ n >>> 15) >>> 0) % 9 === 0;
}

/* The angle between sun and moon in degrees: 0 new, 90 first quarter, 180 full. The main terms are within half a degree. */
export function phase(t) {
  const d = t / 864e5 - 10957.5, r = Math.PI / 180, s = v => Math.sin(v * r);   // days since 1 January 2000, noon
  const away = 297.8502 + 12.19074912 * d, sun = 357.5291 + .98560028 * d, moon = 134.9634 + 13.06499295 * d;
  return ((away + 6.289 * s(moon) - 2.1 * s(sun) + 1.274 * s(2 * away - moon) + .658 * s(2 * away)) % 360 + 360) % 360;
}
/* the four days that have a name of their own last about a day; the rest are what lies between */
export const phaseName = a => a < 6 || a > 354 ? 'New moon' : a < 84 ? 'Waxing crescent' : a < 96 ? 'First quarter' : a < 174 ? 'Waxing gibbous' : a < 186 ? 'Full moon' : a < 264 ? 'Waning gibbous' : a < 276 ? 'Last quarter' : 'Waning crescent';

/* the moon as it stands tonight, small enough to sit in a line of text */
export function moon(t) {
  const NS = 'http://www.w3.org/2000/svg', a = phase(t), r = 9, w = r * Math.cos(a * Math.PI / 180), right = a < 180, s = document.createElementNS(NS, 'svg');
  const add = (tag, p) => { const e = document.createElementNS(NS, tag); for (const k in p) e.setAttribute(k, p[k]); s.append(e); };
  s.setAttribute('viewBox', '-11 -11 22 22'); s.setAttribute('class', 'moon'); s.setAttribute('role', 'img'); s.setAttribute('aria-label', phaseName(a));
  add('circle', { r, class: 'unlit' });
  // the lit side is a half circle; the line between light and dark is half an ellipse
  add('path', { d: `M0 ${-r}A${r} ${r} 0 0 ${right ? 1 : 0} 0 ${r}A${Math.abs(w).toFixed(2)} ${r} 0 0 ${right === w > 0 ? 0 : 1} 0 ${-r}Z` });
  return s;
}

/* The season where this PC is, from the time zone it is set to: how hard the breeze blows and how bright the field is, both near 1. The colour never changes. */
const YEAR = { winter: [.85, .95], spring: [1.05, 1.02], summer: [.85, 1.06], autumn: [1.2, .98], monsoon: [1.35, .92], after: [1.1, 1], dry: [.9, 1.03] };
const months = (...l) => l.flatMap(([name, n]) => Array(n).fill(name));
const NORTH = months(['winter', 2], ['spring', 3], ['summer', 3], ['autumn', 3], ['winter', 1]);
const INDIA = months(['winter', 2], ['summer', 3], ['monsoon', 4], ['after', 2], ['winter', 1]);
const LANKA = months(['dry', 4], ['monsoon', 5], ['after', 2], ['dry', 1]);
const SOUTH = /^(Australia\/|Antarctica\/|Pacific\/(Auckland|Chatham|Fiji)|Africa\/(Johannesburg|Maputo|Windhoek|Harare)|America\/(Argentina\/|Buenos_Aires|Sao_Paulo|Santiago|Montevideo|Asuncion))/;
export function season(t, zone) {
  const m = new Date(t).getMonth(), name = /^Asia\/(Kolkata|Calcutta)$/.test(zone) ? INDIA[m] : zone === 'Asia/Colombo' ? LANKA[m] : NORTH[SOUTH.test(zone) ? (m + 6) % 12 : m];
  const [wind, light] = YEAR[name]; return { name, wind, light };
}
