'use strict';
/* The demo's stand-in for the program on the PC. The page is Duskgrass's own, unchanged; this answers what it asks with
   made-up things. Nothing leaves the browser and nothing on the computer is read or changed. */
(() => {
  history.replaceState(null, '', location.pathname + '?demo=&real&public');
  const DAY_MS = 864e5, now = new Date(), GB = 2 ** 30;
  const at = (days, h, m = 0) => { const d = new Date(now); d.setDate(d.getDate() + days); d.setHours(h, m, 0, 0); return d.toISOString(); };
  const ymd = d => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, 0)}-${String(d.getDate()).padStart(2, 0)}`;
  const NOT = 'This demo has no PC behind it. Installed, Duskgrass does this with what is on yours.';

  /* ---------- the made-up day ---------- */
  const needs = [
    { id: 'n1', area: 'business', title: 'Check the till report', note: 'Two sales are missing from it' },
    { id: 'n2', area: 'business', title: 'Order wrapping paper', note: 'One box is left' },
    { id: 'n3', area: 'server', title: 'Set up the spare backup', note: 'The server has a check waiting' }];
  const events = [
    { area: 'business', title: 'Design work', start: at(0, 19), end: at(0, 21) },
    { area: 'personal', title: 'Evening class', start: at(1, 19), end: at(1, 20, 30) },
    { area: 'personal', title: 'Morning walk', start: at(2, 7, 30), end: at(2, 8) },
    { area: 'business', title: 'Weekly review', start: at(2, 16, 30), end: at(2, 17) },
    { area: 'personal', title: 'Reading', start: at(3, 19), end: at(3, 20) }];
  const day = {
    version: 1, written: now.toISOString(), needs, events, links: [],
    facts: [{ area: 'server', title: 'Backups ran last night', note: 'From this morning’s brief' }, { area: 'business', title: 'Shop backup', note: 'Ran fine last night' }],
    dates: [{ area: 'business', title: 'Stock count', on: at(3, 9) }, { area: 'business', title: 'New price list', short: 'new price list', on: at(9, 9), main: true }] };
  const state = {
    areas: [{ id: 'shop', name: 'Shop', words: ['store', 'bills'], day: ['business'] }, { id: 'study', name: 'Study', words: ['course'], day: ['personal'] }],
    hide: false, trial: false, name: 'DEMO', boot: now - 5 * 36e5, warmup: false, capture: false, talk: [], web: false, devices: false, brief: true,
    options: { start: false, startKey: false, canStart: false, wind: '18:00', later: '21:15', canSet: false, screen: false, key: 'Win + `' }, notes: true, day,
    drive: { letter: 'D', free: 71 * GB, size: 100 * GB }, apps: ['Browser', 'Terminal', 'Notepad', 'Spreadsheet', 'Music', 'Steam'],
    games: [['1', 'Lantern Drift', 40], ['2', 'Harbour Keep', 68], ['3', 'Paper Orbit', 12]].map(([id, name, s]) => ({ id, name, size: s * GB })), privacy: { line: 'Not on a VPN', needs: '', vpn: false },
    modes: ['Work', 'Research', 'Build', 'Business', 'Learn', 'Relax'].map((name, i) => ({ name, on: !i, about: '' })) };
  const pc = { cpu: 11, used: 12.5 * GB, total: 32 * GB, gpu: { load: 21, temp: 44, used: 2 * GB, total: 12 * GB },
    drives: [['C', 'System', 120, 465], ['E', 'Games', 610, 931]].map(([letter, label, f, s]) => ({ letter, label, free: f * GB, size: s * GB })) };
  const windows = [['Quotation, Shop', 'Browser'], ['price list, January', 'Spreadsheet'], ['Notes for Saturday', 'Notepad'], ['ssh, server', 'Terminal'], ['Library', 'Steam']]
    .map(([title, app], i) => ({ id: 'w' + i, title, app }));
  const sound = { level: 40, mute: false };

  /* ---------- reminders and what waits ---------- */
  const off = [], done = new Map(), reminders = [];
  const waiting = () => {
    const open = i => !done.has(i.id) && !off.some(o => o.id === i.id);
    return { now: needs.map(n => ({ id: n.id, kind: 'need', title: n.title, note: n.note, area: n.area })).concat(reminders).filter(open),
      today: [{ id: 'e1', kind: 'event', title: 'Design work', note: '7 to 9 PM', area: 'business' }].filter(open),
      soon: [{ id: 'd1', kind: 'date', title: 'Stock count', note: 'In 3 days', area: 'business' }].filter(open), whenever: [], off };
  };
  const remindOf = q => q.replace(/^(?:please\s+)?(?:can you\s+)?(?:remind me|reminder|don['’]?t let me forget)\b[\s:,]*(?:to|that|about)?\s*/i, '');

  /* ---------- the year ---------- */
  const things = ['Sent the quotation', 'Finished week 11 notes', 'Fixed the printer', 'Counted the stock', 'Cleared the inbox', 'Walked before work', 'Paid the glass bill', 'Backed up the photos'];
  const year = [];
  for (let k = 120, r = 7; k >= 0; k--) {
    r = (r * 48271) % 2147483647; const d = new Date(now - k * DAY_MS); if (r % 11 === 0) continue;
    year.push({ day: ymd(d), here: 3600 * (2 + r % 8), did: Array.from({ length: r % 5 === 0 ? 2 : r % 3 === 0 ? 1 : 0 }, (_, j) => ({ id: `y${k}-${j}`, text: things[(r + j * 3) % things.length] })) });
  }

  /* ---------- files, and putting them away ---------- */
  const folder = 'C:\\Users\\Example\\';
  const shelf = path => ({ path, up: folder, places: ['Desktop', 'Downloads', 'Documents', 'Pictures'].map(n => ({ name: n, path: folder + n })),
    items: [['Invoices', 1], ['Shop photos', 1], ['Quotation 1042.pdf', 0, 184e3], ['Credit limits.xlsx', 0, 52e3], ['Course notes, week 11.docx', 0, 91e4], ['Rental sheet.pdf', 0, 2.2e6], ['Meeting.m4a', 0, 2.8e7]]
      .map(([name, dir, size = 0], i) => ({ name, folder: !!dir, size, time: now - (i + 1) * 31e6 })) });
  const names = [['survey results.xlsx', 'data'], ['sales by month.csv', 'data'], ['Glass order.pdf', 'docs'], ['Course timetable.pdf', 'docs'], ['Bill December.pdf', 'docs'], ['model notes.gguf', 'ai'], ['scan0004.pdf', '']];
  const plan = () => ({ id: 'p1', from: 'Downloads', more: 0, undo: 0, places: [{ id: 'ai', name: 'AI', folder: 'F:\\Models' }, { id: 'data', name: 'Data and research', folder: 'E:\\Data' }, { id: 'docs', name: 'Documents', folder: folder + 'Documents' }],
    files: names.map(([name, place], i) => ({ name, place, size: 21e4 + i * 9e4, time: now - (i + 1) * 4e7 })) });
  let moved = 0;

  /* ---------- the shop's notes ---------- */
  const note = { id: 'shop/payments', title: 'How customers pay', summary: 'Cash, voucher and invoice at the till', status: 'verified', asOf: ymd(new Date(now - 3 * DAY_MS)), updated: ymd(new Date(now - DAY_MS)) };
  const card = { id: 'shop', since: now - 18 * 36e5, notes: true, changed: [note], mode: 'Work', links: [],
    places: [{ title: 'Quotation, Shop', app: 'Browser', id: 'w0' }, { title: 'Prices for January', app: 'Spreadsheet' }],
    files: [{ name: 'Price list January.xlsx', path: folder + 'Documents\\Price list January.xlsx', time: now - 36e5 }, { name: 'Glass order.pdf', path: folder + 'Documents\\Glass order.pdf', time: now - DAY_MS }] };
  const brief = '# Good morning\n\n## Needs you\n- **Check the till report**, two sales are missing\n- Order wrapping paper\n\n---\n## Today\nDesign work at 7 PM. The server is fine.';

  /* ---------- the helper ---------- */
  const ok = v => new Response(JSON.stringify(v ?? {}), { headers: { 'Content-Type': 'application/json' } });
  const no = (why = NOT, status = 422) => new Response(why, { status });
  const push = (kind, d) => window.receive?.(kind, d);
  const tell = () => push('state', { ...state, day: { ...day, needs: needs.filter(n => !done.has(n.id)) } });
  const get = {
    year: () => ok({ days: year, on: true }),
    'flow/waiting': () => ok(waiting()),
    'flow/said': q => /^(please |can you )?(remind|reminder|don)/i.test(q.get('q')) ? ok({ kind: 'remind', name: remindOf(q.get('q')), note: 'Kept in this tab' }) : ok({}),
    files: q => ok(shelf(q.get('dir') || folder + 'Downloads')),
    find: q => { const s = (q.get('q') || '').toLowerCase(); return ok({ whole: true, files: shelf(folder).items.filter(f => !f.folder && f.name.toLowerCase().includes(s)).map(f => ({ name: f.name, dir: folder + 'Documents', time: f.time })) }); },
    inside: () => ok({ files: [], done: true }),
    apps: () => ok(state.apps), usual: () => ok([]), card: () => ok(card),
    page: () => ok({ page: note, text: '# How customers pay\n\nCash, voucher or invoice at the till. A **gift wrap** adds 7.' }),
    brief: () => ok({ day: ymd(now), text: brief }),
    privacy: () => ok([['net', 'Connection', 'Straight to the internet, no VPN', ''], ['net', 'Tracker blocking', 'Strict', 'ok'], ['pc', 'Antivirus', 'On', 'ok'], ['pc', 'Firewall', 'On', 'ok'], ['pc', 'Memory integrity', 'Off', '']].map(([where, name, value, status]) => ({ where, name, value, status }))),
    links: () => ok({ sound, outputs: [{ id: 'a', name: 'Headphones', on: true }, { id: 'b', name: 'Speakers' }], hasWifi: true, range: true, wifi: [{ name: 'Home', on: true, near: true, signal: 80 }, { name: 'Phone hotspot', near: true, signal: 50 }] }),
  };
  const post = {
    'away/plan': () => ok(plan()),
    'away/do': b => { moved = b.names?.length || 0; return ok({ moved, left: [] }); },
    'away/undo': () => ok({ moved: moved || 6, left: [] }),
    asknotes: b => /pay|till|wrap|cost/i.test(b.name) ? ok({ found: true, answer: 'Customers pay by cash, voucher or invoice at the till. Gift wrap adds 7.', page: note }) : ok({ found: false, pages: [note], why: 'Your notes don’t say' }),
    ask: () => no('There is no AI in this demo. Installed, a question goes to a model on your own PC, or one you choose to let in.'),
    'flow/do': b => {
      if (b.what === 'remind') { reminders.push({ id: 'r' + reminders.length, kind: 'reminder', title: remindOf(b.name), note: 'Your reminder', area: 'waiting' }); return ok({ say: 'Kept until you close this tab' }); }
      if (b.what === 'done') done.set(b.id, true);
      else if (b.what === 'undo') { done.delete(b.id); const i = off.findIndex(o => o.id === b.id); if (i >= 0) off.splice(i, 1); }
      else if (b.what === 'later') { const w = waiting(), i = [...w.now, ...w.today, ...w.soon].find(x => x.id === b.id); if (i) off.push({ ...i, at: +new Date(at(1, 9)) }); }
      else return no();
      setTimeout(tell); return ok({ say: 'Back tomorrow' });
    },
    hide: b => { state.hide = !!b.hide; setTimeout(tell); return ok(); },
    set: b => { if (b.what === 'plain') { state.options.plain = b.name === 'on'; setTimeout(tell); return ok(); } return no(); },
    do: b => {
      if (b.what === 'finished') return ok();
      if (b.what === 'volume' || b.what === 'mute') { if (b.what === 'mute') sound.mute = !sound.mute; else sound.level = +b.name || sound.level; setTimeout(() => push('sound', sound)); return ok(); }
      if (b.what === 'mode') { state.modes.forEach(m => m.on = m.name === b.name); setTimeout(tell); return ok(); }
      return no();
    },
    note: () => no('This demo saves nothing. Installed, notes stay on your PC.'),
    look: () => ok(), health: () => ok(), 'lesson/stop': () => ok(),
  };
  const real = window.fetch.bind(window);
  window.fetch = (url, opts = {}) => {
    const u = new URL(url, location.href), path = u.pathname.slice(new URL('.', location.href).pathname.length);
    if (u.origin !== location.origin) return real(url, opts);
    if (opts.method === 'POST') { let b = {}; try { b = JSON.parse(opts.body); } catch {} return Promise.resolve((post[path] || (() => no()))(b)); }
    return Promise.resolve((get[path] || (() => no(NOT, 404)))(u.searchParams));
  };
  window.DEMO_HELPER = { state, pc, windows, sound, tell };
})();
