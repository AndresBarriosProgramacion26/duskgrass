'use strict';
/* The person's own server, read while its page is open. The page only draws; what is asked of the server is fixed in the helper. */
let f, d = null, turn = 0, open = false, timer = 0;
export function start(tools) { f = tools; }
async function look() {
  clearTimeout(timer); const me = ++turn, r = await fetch('server').catch(() => null); if (me !== turn || !open) return;
  d = r?.status === 200 ? await r.json() : { known: true, why: f.gone }; f.draw(); if (d.known) timer = setTimeout(() => document.hidden ? wait() : look(), 30000);
}
/* what the server's own program for apps says about one, in plain words */
const plain = n => { const ago = n.match(/\) (.+ ago)$/)?.[1].replace(/^About /, 'about ') || ''; return /^Exited/.test(n) ? ('Stopped with an error ' + ago).trim() : /unhealthy/.test(n) ? 'Running, but its own check fails' : /^Restarting/.test(n) ? 'It keeps restarting' : /^Dead/.test(n) ? 'Stopped, and it can’t start again' : n; };
const wait = () => { timer = setTimeout(() => document.hidden ? wait() : look(), 5000); };
export function paint() {   // for every new reading of the page
  const on = f.S.view === 'area' && f.S.area === 'server' && !f.S.hide; if (on === open) return; open = on; if (on) look(); else { clearTimeout(timer); turn++; d = null; }
}
export function now() {
  const { row, metered, button, act, gb } = f, left = [], right = [], tools = [], s = d?.state, need = (t, n) => { const r = row(t, n); r.querySelector('small')?.classList.add('need'); return r; };
  if (f.S.hide || d && !d.known) return { left, right, tools };
  if (!d) return { left: [row('Asking the server…', '')], right, tools, under: 'Reading…' };
  if (!s) left.push(row(d.why, 'Duskgrass asks again by itself while this page is open'));
  else {
    const bad = s.apps.filter(a => a.bad), on = s.apps.filter(a => a.on && !a.bad);
    const wrong = [...s.broken.map(b => need(b, 'Stopped with an error')), ...bad.map(a => need(a.name, plain(a.note)))]; left.push(...wrong.slice(0, 4)); if (wrong.length > 4) left.push(row('And ' + (wrong.length - 4) + ' more', wrong.slice(4).map(r => r.firstChild.data).join(', '))); if (s.restart) left.push(row('Wants a restart', 'To finish its updates. Nothing restarts by itself from here')); if (!left.length) left.push(row('All is well', 'Nothing has stopped, and no restart is waiting'));
    right.push(metered(row('Processor', s.load > 1 ? 'Fully busy, with more work waiting' : Math.round(s.load * 100) + '% busy'), s.load)); if (s.total) right.push(metered(row('Memory', gb(s.used) + ' of ' + gb(s.total) + ' in use'), s.used / s.total)); if (s.size) right.push(metered(row('Disk', gb(s.size - s.disk) + ' free of ' + gb(s.size)), s.disk / s.size));
    if (on.length) right.push(row(on.length + (on.length === 1 ? ' app is running' : ' apps are running'), on.map(a => a.name).join(', ')));
  }
  tools.push(button('btn', 'Terminal there', () => f.terminal('server'))); if (d.terminal) tools.push(button('btn', 'In its own window', () => act('server', 'terminal', 'Opening a terminal on the server'))); if (d.claude) tools.push(button('btn', 'Claude on the server (acts without asking)', () => act('server', 'claude', 'Opening Claude on the server')));
  return { left, right, tools, under: !s ? 'No reading right now' : [s.broken.length + bad1(s) ? 'Something there needs a look' : '', s.up && 'Running for ' + s.up].filter(Boolean).join('. ') };
}
const bad1 = s => s.apps.filter(a => a.bad).length;
