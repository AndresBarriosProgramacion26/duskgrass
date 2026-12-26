'use strict';
/* Sums and measures typed into the box. It reads them itself, so nothing that is typed is ever run. */
const round = n => Number(n.toPrecision(13));
const UNITS = [   // each kind of measure with its names and how many of the first they are
  { m: 1, metre: 1, metres: 1, meter: 1, meters: 1, km: 1000, kilometre: 1000, kilometres: 1000, kilometer: 1000, kilometers: 1000, cm: .01, mm: .001, mile: 1609.344, miles: 1609.344, mi: 1609.344, yard: .9144, yards: .9144, yd: .9144, foot: .3048, feet: .3048, ft: .3048, inch: .0254, inches: .0254, in: .0254 },
  { g: 1, gram: 1, grams: 1, kg: 1000, kilo: 1000, kilos: 1000, mg: .001, tonne: 1e6, tonnes: 1e6, lb: 453.59237, lbs: 453.59237, pound: 453.59237, pounds: 453.59237, oz: 28.349523125, ounce: 28.349523125, ounces: 28.349523125, stone: 6350.29318 },
  { l: 1, litre: 1, litres: 1, liter: 1, liters: 1, ml: .001, gallon: 3.785411784, gallons: 3.785411784, cup: .2365882365, cups: .2365882365, tbsp: .01478676478125, tsp: .00492892159375 },
  { sqm: 1, m2: 1, sqft: .09290304, ft2: .09290304, acre: 4046.8564224, acres: 4046.8564224, hectare: 1e4, hectares: 1e4, ha: 1e4, perch: 25.29285264, perches: 25.29285264 },
  { b: 1, byte: 1, bytes: 1, kb: 2 ** 10, mb: 2 ** 20, gb: 2 ** 30, tb: 2 ** 40 },
  { s: 1, sec: 1, second: 1, seconds: 1, min: 60, mins: 60, minute: 60, minutes: 60, h: 3600, hour: 3600, hours: 3600, day: 86400, days: 86400, week: 604800, weeks: 604800 },
  { kmh: 1, 'km/h': 1, kph: 1, mph: 1.609344, 'm/s': 3.6, knots: 1.852 },
];
const warm = { c: 'c', '°c': 'c', celsius: 'c', f: 'f', '°f': 'f', fahrenheit: 'f' };

/* Numbers, + - * / ^, brackets, square roots and per cent. 200 + 10% is 220, as on a calculator. */
function work(text) {
  const t = text.match(/\d+(?:\.\d+)?|\.\d+|sqrt|[-+*/^()%]/g) || []; let i = 0, deep = 0;
  const no = () => { throw 0; }, eat = x => t[i] === x && ++i;
  const one = () => { if (++deep > 200) no(); let v; if (eat('(')) { v = sum(); eat(')') || i >= t.length || no(); } else if (eat('sqrt')) v = Math.sqrt(one()); else if (/^[\d.]/.test(t[i] || '')) v = +t[i++]; else no(); return v; };
  const power = () => { const v = one(); return eat('^') ? v ** sign() : v; }, sign = () => { if (++deep > 200) no(); return eat('-') ? -sign() : eat('+') ? sign() : power(); };
  const cent = () => { const v = sign(); return eat('%') ? { v: v / 100, cent: true } : { v }; };
  const times = () => { let a = cent(); for (;;) { if (eat('*')) a = { v: a.v * cent().v }; else if (eat('/')) a = { v: a.v / cent().v }; else return a; } };
  const sum = () => { let v = times().v; for (;;) { const s = eat('+') ? 1 : eat('-') ? -1 : 0; if (!s) return v; const b = times(); v += s * (b.cent ? v * b.v : b.v); } };
  const v = sum(); if (i < t.length || !isFinite(v)) no(); return round(v);
}
const show = n => n && (Math.abs(n) >= 1e15 || Math.abs(n) < 1e-6) ? String(n) : n.toLocaleString('en-US', { maximumFractionDigits: 10 });

/* {name, value} for a sum or a measure, or null when q is something else */
export function sum(q) {
  let t = q.toLowerCase().trim().replace(/^(?:what(?:'|’)?s|what is|calculate|how much is)\s+/, '').replace(/[=?\s]+$/, ''); if (t.length > 200 || !/\d/.test(t)) return null;
  if (/^\+?\d[\d ]*$|^0\d|^\d{4}-\d\d?-\d\d?$|^\d\d?([/.-])\d\d?\1\d{2,4}$|\d-\d+-\d/.test(t)) return null;   // a phone number or a date
  t = t.replace(/(\d),(?=\d{2,3}(?:\D|$))/g, '$1').replace(/[×·]/g, '*').replace(/÷/g, '/').replace(/[−–]/g, '-').replace(/√/g, 'sqrt');
  const to = /^(.*?[\d)])\s*([a-z°][a-z°/2]*)\s+(?:to|in|as|into)\s+([a-z°][a-z°/2]*)$/.exec(t);
  try {
    if (to) {
      const [, n, a, b] = to; if (/[^-+*/^().\d\s]/.test(n)) return null; const v = work(n), kind = UNITS.find(u => Object.hasOwn(u, a) && Object.hasOwn(u, b)), own = Object.hasOwn(warm, a) && Object.hasOwn(warm, b);
      const r = own ? warm[a] === warm[b] ? v : warm[a] === 'c' ? v * 9 / 5 + 32 : (v - 32) * 5 / 9 : kind ? v * kind[a] / kind[b] : NaN; if (!isFinite(r)) return null;
      const s = Number(r.toPrecision(6)), exact = Math.abs(r) >= 1e6 ? Math.round(r) : s; return { name: `${show(exact)} ${own ? '°' + warm[b].toUpperCase() : q.trim().replace(/[=?\s]+$/, '').split(/\s+/).pop()}`, value: String(exact) };
    }
    t = t.replace(/%\s*of\b/g, '% *').replace(/(\d)\s*x\s*(?=[\d(.-])/g, '$1*').replace(/\bplus\b/g, '+').replace(/\bminus\b/g, '-').replace(/\btimes\b/g, '*').replace(/\bdivided by\b/g, '/');
    if (/[^-+*/^()%.\d\s]/.test(t.replace(/sqrt/g, '')) || /[\d.)]\s+[\d.(]|\d\(|\)\d|\.\d+\./.test(t) || !/sqrt|[\d)%]\s*[-+*/^]\s*[-+\d(.s]/.test(t)) return null;
    const v = work(t); return { name: show(v), value: String(v) };
  } catch { return null; }
}
