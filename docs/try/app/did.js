'use strict';
import { timeLeft } from './eta.js';
/* What was just done, in one place for the whole OS: work that is going, what it made, what to do with that, and the one Undo.
   A line stays until it was in sight for a while. Ctrl+Z and "undo" in the box take back the last thing, whatever it was. */
const STAYS = 12000, MOST = 4, BACK = 50;
export function doing(kit) {
  const { $, S, el, button, post, say } = kit, strip = $('jobs');
  let jobs = [], lines = [], steps = [], n = 0, busy = false, shown = '';
  const going = j => j.state === 'runs' || j.state === 'waits';
  const over = new Set();

  /* one step that can be taken back. key is its number in the helper, for steps with files; run gives false when it did not work */
  function keep(what, run, key = 0) { steps.push({ id: ++n, what, run, key }); if (steps.length > BACK) steps.shift(); return n; }
  const files = (what, key) => keep(what, async () => { const r = await post('files', { what: 'undo', id: key }); if (!r.ok) say((await r.text()).trim() || 'That didn’t happen'); kit.reread(); return r.ok; }, key);
  function gone(step) { steps = steps.filter(s => s !== step); lines = lines.filter(l => l.step !== step.id); draw(); }
  async function undo(id) {   // without an id, the last one
    if (busy) return; const step = id ? steps.find(s => s.id === id) : steps.at(-1);
    busy = true; try {
      if (step) { gone(step); if (await step.run() !== false) say('Undone: ' + step.what); }
      else { const r = await post('files', { what: 'undo' }); say(r.ok ? 'Undone' : (await r.text()).trim() || 'That didn’t happen'); if (r.ok) kit.reread(); }   // from before this page was opened
    } finally { busy = false; }
  }
  /* a line for something that was done. does are the next things to do with it: [words, what happens] */
  function line(text, { step = 0, does = [], bad = false } = {}) { lines.push({ id: ++n, text, step, does, bad, seen: 0 }); if (lines.length > MOST) lines.shift(); draw(); }

  const held = l => { const e = strip.querySelector(`[data-line="${l.id}"]`); return e && (e.matches(':hover') || e.contains(document.activeElement)); };
  setInterval(() => {   // only time in sight counts, so what ends behind a game is still there afterwards
    if (!lines.length || document.hidden) return; const was = lines.length;
    for (const l of lines) if (!held(l)) l.seen += 500; lines = lines.filter(l => l.seen < STAYS); if (lines.length !== was) draw();
  }, 500);

  function draw() {
    const runs = jobs.filter(going), key = JSON.stringify([S.hide, runs.map(j => [j.id, j.state, j.note, j.stays]), lines.map(l => l.id)]);
    strip.hidden = !runs.length && !lines.length;
    if (key === shown) { renew(); return; }   // a click on Stop is not lost to a new number
    if (kit.held(draw)) return; shown = key;
    const at = document.activeElement?.closest?.('#jobs .job')?.dataset, word = at && document.activeElement.textContent;
    strip.replaceChildren(...runs.map(j => {
      const s = share(j), waits = j.state === 'waits', connection = waits && /connection/.test(j.note || ''), phased = waits && /your call|focus time|AI on this PC/.test(j.note || '');
      const does = [(connection || phased) && button('quiet', 'Now anyway', () => post('job', { now: j.id })), connection && button('quiet', 'Use this connection', () => post('job', { use: j.id, now: j.id })),
        !j.stays && button('quiet', waits ? 'Remove' : 'Stop', () => post('job', { stop: j.id }))].filter(Boolean);
      const e = el('div', waits ? 'job runs waits' : 'job runs', null, el('div', 'jobname', S.hide ? (waits ? 'Waiting' : 'Working') : j.title), el('span', 'quiet share', waits && !S.hide ? waiting(j) : s.words),
        ...(waits && does.length ? [el('div', 'jobdoes', null, ...does)] : does));   // what can be done with a waiting one is on its own line, and brighter than why it waits
      e.dataset.job = j.id; e.style.setProperty('--share', s.width); return e;
    }), ...lines.map(l => {
      const does = S.hide ? [] : [...l.does.map(([name, run]) => button('quiet', name, () => { l.seen = STAYS; run(); })), l.step && button('quiet', 'Undo', () => undo(l.step))].filter(Boolean);
      const e = el('div', 'job ' + (l.bad ? 'failed' : 'done'), null, el('div', 'jobname', S.hide ? (l.bad ? 'It did not work' : 'Done') : l.text), does.length ? el('div', 'jobdoes', null, ...does) : null); e.dataset.line = l.id; return e;
    }));
    if (at) [...strip.querySelectorAll(at.line ? `[data-line="${at.line}"] button` : `[data-job="${at.job}"] button`)].find(b => b.textContent === word)?.focus();
  }
  const share = j => { const p = j.total ? Math.min(100, Math.floor(j.done / j.total * 100)) : 0; return { width: p + '%', words: (j.state === 'runs' && timeLeft(j)) || (j.total ? p + '%' : j.done ? kit.size(j.done) : '') }; };
  const waiting = j => (j.note || 'Waiting') + (j.takes ? ' · then ' + timeLeft({ takes: j.takes }) : '');
  const renew = () => jobs.filter(going).forEach(j => { const e = strip.querySelector(`[data-job="${j.id}"]`), s = share(j); if (!e) return; e.style.setProperty('--share', s.width); if (j.state === 'runs') e.querySelector('.share').textContent = s.words; });
  setInterval(() => { if (!document.hidden) renew(); }, 1000);   // the time left counts down between reports

  let last = null;   // what was made last, for "it" and "this" in the box
  return {
    line, undo, keep, files, draw,
    drop(id) { const s = steps.find(s => s.id === id); if (s) gone(s); },   // it was taken back where it was done
    top: () => steps.at(-1)?.what || '',
    /* a file step that worked: r is the helper's answer */
    async filed(r, text, what) { const id = (await r.json?.().catch(() => null))?.undo; line(text, { step: id ? files(what || text, id) : 0 }); },
    /* the same step was taken back with the button on the Files page */
    async undoFile(key) { const s = steps.find(s => s.key === key); return s ? undo(s.id) : (async () => { const r = await post('files', { what: 'undo', id: key }); say(r.ok ? 'Undone' : (await r.text()).trim() || 'That didn’t happen'); kit.reread(); })(); },
    last: () => last && !S.hide && Date.now() - last.at < 6e5 ? last : null,
    forget() { lines = lines.filter(l => !l.text); steps = []; last = null; draw(); },   // when details are hidden
    receive(list) {
      jobs = list; for (const j of jobs) if (!going(j) && !over.has(j.id)) {
        over.add(j.id); const made = j.made || [], ok = j.state === 'done';
        if (ok && made.length) last = { dir: j.dir, names: made, at: Date.now() };
        if (S.hide) { line('', { bad: !ok }); kit.ended(j); continue; }   // nothing private is kept, not even unseen
        line(j.note || j.title, { bad: !ok, step: j.undo ? files(j.note || j.title, j.undo) : 0, does: ok && made.length ? kit.next(j.dir, made) : [] });
        kit.ended(j);
      }
      draw();
    },
  };
}
