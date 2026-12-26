/* The last year as a meadow. Every day is a tuft, as tall as the day was long; what was finished stands in it as a flower.
   The grass is drawn by the field; here is where each blade stands, and the words for the day under the pointer. */
import { retry } from './states.js';
const FOOT = 1000, SIDE = 110, LEAST = 56, MOST = 365, LONG = 11 * 3600, still = matchMedia('(prefers-reduced-motion: reduce)');
const seeded = seed => () => (seed = seed * 16807 % 2147483647) / 2147483647, ease = v => { v = Math.max(0, Math.min(1, v)); return v * v * (3 - 2 * v); };
const MONTHS = ['January', 'February', 'March', 'April', 'May', 'June', 'July', 'August', 'September', 'October', 'November', 'December'], WEEK = ['Sunday', 'Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday'];
export function yearly(kit) {
  const { $, S, el, button, post, say, field, nowMs, space } = kit, GROUP = 2;   // it stands where an area's dates stand
  let data = null, error = '', turn = 0, days = [], n = LEAST, grown = 0, raf = 0, at = -1, held = false, box = null;
  const here = () => S.view === 'area' && S.area === 'year', noon = k => { const d = new Date(nowMs()); return new Date(d.getFullYear(), d.getMonth(), d.getDate() - k, 12); };
  const key = d => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, 0)}-${String(d.getDate()).padStart(2, 0)}`, many = (c, one, more) => c + ' ' + (c === 1 ? one : more), date = d => d.getDate() + ' ' + MONTHS[d.getMonth()];
  const x = i => SIDE + i / (n - 1) * (space().W - 2 * SIDE);

  async function load() {
    const me = ++turn, r = await fetch('year').catch(() => null), d = r?.ok ? await r.json() : null, why = d ? '' : (r && (await r.text()).trim()) || kit.gone;
    if (me !== turn) return; const first = !data; data = d; error = why; lay(); draw(); if (first && data && here()) grow();
  }
  /* the days from the first one on, at least eight weeks, so a young year doesn't look like a mistake */
  function lay() {
    const had = new Map((data?.days || []).map(d => [d.day, d])); n = LEAST;
    for (let k = MOST - 1; k >= LEAST; k--) if (had.has(key(noon(k)))) { n = k + 1; break; }
    days = Array.from({ length: n }, (_, i) => { const d = noon(n - 1 - i); return { on: d, ...had.get(key(d)) }; });
  }
  function grow() {
    cancelAnimationFrame(raf); if (still.matches) { grown = 1; return plant(); }
    const from = performance.now(); grown = 0;
    (function step(t) { if (!here() || S.hide) return; grown = Math.min(1, Math.max(0, t - from) / 2400); plant(); if (grown < 1) raf = requestAnimationFrame(step); })(from);
  }
  /* blades and flowers, put into the field */
  function plant() {
    if (!here() || S.hide || !data) return field.set(GROUP, []), field.flowers([], GROUP);
    const { zoom, W } = space(), R = seeded(4711), list = [], heads = [], per = Math.max(2, Math.min(9, Math.round(720 / n))), gap = (W - 2 * SIDE) / (n - 1), front = ease(grown) * (n + n * .12);
    days.forEach((d, i) => {
      const up = ease((front - i) / (n * .12)), full = Math.min(1, (d.here || 0) / LONG), today = i === n - 1;
      for (let j = 0; j < per; j++) {
        const u = R() - .5, z = R(), l = R(), w = R(), s = R(), q = R(); if (!d.here && !d.did || !up) continue;
        list.push({ x: (x(i) + u * gap * 1.15) * zoom, y: FOOT * zoom, h: (30 + full * 330 * (.48 + .52 * z)) * (j ? 1 - Math.abs(u) * .5 : 1) * up * zoom, lean: (l - .45) * .6 + u * .3, w: (2 + w * 2.2) * zoom, pale: 0, shade: .15 + full * .55 + .3 * s, seed: q, id: i, wind: .5 });
      }
      if (today && up) for (let j = 0; j < 3; j++) list.push({ x: (x(i) + j * 8 - 8) * zoom, y: FOOT * zoom, h: [118, 172, 104][j] * up * zoom, lean: [-.1, .1, .36][j], w: 4 * zoom, pale: 1, shade: 1, seed: .2 + j * .3, wind: .45 });
      (d.did || []).slice(0, 4).forEach((f, j, all) => {
        const s = [...f.id].reduce((m, c) => (m * 31 + c.charCodeAt(0)) % 9973, 7) / 9973;
        if (up > .5) heads.push({ id: d.day + f.id, x: (x(i) + (j - (all.length - 1) / 2) * Math.max(9, gap * .5)) * zoom, y: FOOT * zoom, h: (170 + full * 130 + s * 90) * zoom, lean: (s - .5) * .5, w: 2.1 * zoom, size: (n > 200 ? 26 : 32) * zoom, seed: s, old: still.matches });
      });
    });
    field.set(GROUP, list); field.flowers(heads, GROUP); field.hot(at);
  }

  /* the day in words */
  function hours(d) { const h = d.here / 3600, t = h < 1 ? 'less than an hour' : many(Math.round(h), 'hour', 'hours'); return !d.here ? '' : d.rough ? 'The PC was on for ' + (h < 1 ? t : 'about ' + t) : t[0].toUpperCase() + t.slice(1) + ' here'; }
  const words = d => [WEEK[d.on.getDay()] + ' ' + date(d.on), ...(d.did || []).map(f => f.text), hours(d) || (d.did ? '' : 'Nothing written down')].filter(Boolean);
  function point(i, keep = false) {
    if (held && !keep) return; held = keep && i >= 0; at = i; field.hot(i); box?.setAttribute('aria-valuenow', i + 1); box?.setAttribute('aria-valuetext', i < 0 ? '' : words(days[i]).join(', '));
    const tip = $('open').querySelector('.daytip'); if (!tip) return; tip.classList.toggle('on', i >= 0); if (i < 0) return;
    const d = days[i], all = d.did || [], W = space().W;
    tip.replaceChildren(...[el('div', 'dayname', words(d)[0]), ...all.slice(0, 6).map(f => el('div', 'did', null, el('span', '', f.text), held && button('soft', 'Take it off', () => take(d, f)))), all.length > 6 && el('div', 'dayhours', all.length - 6 + ' more'), el('div', 'dayhours', hours(d) || (all.length ? '' : 'Nothing written down'))].filter(Boolean));
    const w = tip.offsetWidth; tip.classList.toggle('held', held); tip.style.left = Math.max(84, Math.min(W - 84 - w, x(i) - w / 2)) + 'px';
  }
  async function take(d, f) { const r = await post('do', { what: 'not-finished', name: f.id }); if (!r.ok) return say((await r.text()).trim() || 'That didn’t happen'); held = false; at = -1; kit.unfinished(f); say('Taken off your year'); load(); }

  /* a click in it is not a click beside everything, which would go back */
  const tip = () => { const e = el('div', 'daytip'); e.addEventListener('click', e => e.stopPropagation()); return e; };
  function draw() {
    if (kit.held(draw) || !here()) return; const l = data?.days || [], done = l.reduce((m, d) => m + (d.did?.length || 0), 0), first = l[0] && days.find(d => d.day);
    const under = S.hide ? 'Details are hidden' : error || (!data ? 'Reading…' : !l.length ? 'It starts today. Each day becomes grass, and what you finish becomes a flower' : `${l.length < 2 ? 'The first day' : l.length + ' days since ' + date(first.on) + (first.on.getFullYear() === new Date(nowMs()).getFullYear() ? '' : ' ' + first.on.getFullYear())}${done ? ', ' + many(done, 'thing', 'things') + ' finished' : ''}`);
    const more = !S.hide && data && (!data.on ? 'Your days are not being written down. Settings turns it on again' : !done ? 'Type “finished” and what it was, or mark something as done' : ''), had = document.activeElement === box;
    box = null; const kids = [el('div', 'title yearpage', 'Your year'), el('div', 'under', under, more && el('small', 'yearmore', more))];
    if (!S.hide && data && l.length) {
      box = el('div', 'meadow'); box.tabIndex = 0; for (const [k, v] of Object.entries({ role: 'slider', 'aria-label': 'Your days', 'aria-valuemin': 1, 'aria-valuemax': n, 'aria-valuenow': at + 1 })) box.setAttribute(k, v);
      const near = e => { const { zoom, W } = space(); return Math.max(0, Math.min(n - 1, Math.round((e.clientX / zoom - SIDE) / (W - 2 * SIDE) * (n - 1)))); };
      box.addEventListener('pointermove', e => point(near(e))); box.addEventListener('pointerleave', () => point(-1)); box.addEventListener('click', e => { e.stopPropagation(); const i = near(e); held && i === at ? point(-1, true) : point(i, true); });
      box.addEventListener('focus', () => { if (box.matches(':focus-visible') && at < 0) point(n - 1, true); });
      box.addEventListener('keydown', e => {
        const to = { ArrowLeft: at - 1, ArrowRight: at + 1, ArrowDown: at - 7, ArrowUp: at + 7, Home: 0, End: n - 1 }[e.key]; if (e.key === 'Escape' && held) { e.stopPropagation(); return point(-1, true); }
        if (to === undefined) return; e.preventDefault(); e.stopPropagation(); point(at < 0 ? n - 1 : Math.max(0, Math.min(n - 1, to)), true);
      });
      kids.push(box, tip(), button('quiet yearempty', 'Empty it', () => post('do', { what: 'year-forget' }).then(async r => { if (!r.ok) say((await r.text()).trim() || 'That didn’t happen'); })));
    }
    $('open').replaceChildren(...kids, button('quiet back', 'Back', () => kit.back())); if (had) box?.focus();
    retry($('open'), !S.hide && error && !data, load);
    if (at >= n) { at = -1; held = false; } if (at >= 0) point(at, held); plant(); kit.relabel();
  }
  return {
    here,
    fill() { if ($('open').querySelector('.yearpage') && !!data !== S.hide) return plant(); if (S.hide) this.leave(); draw(); if (!S.hide) load(); },
    again() { if (here() && !S.hide) load(); },
    leave() { if (!data && !raf) return; turn++; cancelAnimationFrame(raf); raf = 0; data = null; error = ''; days = []; at = -1; held = false; grown = 0; field.set(GROUP, []); field.flowers([], GROUP); field.hot(-1); },
    /* the months under the grass */
    labels() { return S.hide || !data?.days.length ? [] : days.flatMap((d, i) => d.on.getDate() === 1 && x(n - 1) - x(i) > 60 ? [[x(i), FOOT + 14, d.on.getMonth() ? MONTHS[d.on.getMonth()].slice(0, 3) : String(d.on.getFullYear()), '']] : []).concat([[x(n - 1), FOOT + 14, 'Today', '']]); },
  };
}
