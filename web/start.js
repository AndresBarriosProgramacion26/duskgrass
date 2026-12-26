/* What the Windows key, the bar and Win+X would give: Start, the menu for the machine, and the month. */
// a program's name on the bar and in the list of installed programs can differ by the maker's name in front
const same = (a, b) => { a = a.toLowerCase(); b = b.toLowerCase(); return a === b || a.endsWith(' ' + b) || b.endsWith(' ' + a); };
export function starting(kit) {
  const { $, S, el, button, post, say, go, clock, nowMs, events, wholeDays, gone, ask, openFound } = kit;
  const box = el('div'); box.id = 'launch'; box.hidden = true; $('stage').append(box);
  let kind = '', apps = [], month = 0;
  async function act(what, name = '') { const r = await post('do', { what, name }); if (!r.ok) say((await r.text()).trim() || gone); }
  function end() { if (!kind) return; kind = ''; box.hidden = true; box.replaceChildren(); }
  function open(k, ...kids) { end(); go('glance'); kind = k; box.className = k; box.setAttribute('role', 'dialog'); box.setAttribute('aria-label', { start: 'Start', machine: 'Machine menu', calendar: 'Calendar' }[k]); box.replaceChildren(...kids); box.hidden = false; }
  const item = (name, run, note) => button('item', name, () => { end(); run(); }, ...(note ? [el('small', '', note)] : []));
  // a program in Start: a right click, or the menu key, offers to keep it on the bar
  const program = a => { const b = item(a, () => act('app', a)); b.addEventListener('contextmenu', () => of(a)); return b; };
  const pinOf = name => (S.state?.options?.pins || []).find(p => same(p, name));
  const page = (name, id) => item(name, () => go('area', id));
  const windows = () => S.hide ? [] : (S.windows || []).slice(0, 8).map(w => item(w.title || w.app, () => act('window', w.id), w.app));

  function start() {
    const find = el('input', 'name'), list = el('div', 'list'), usual = S.state?.apps || [];
    find.placeholder = 'Open an app, or ask'; find.setAttribute('aria-label', find.placeholder);
    const found = () => { const q = find.value.trim().toLowerCase(), all = [...new Set([...usual, ...apps])]; return q ? all.filter(a => a.toLowerCase().includes(q)).sort((a, b) => b.toLowerCase().startsWith(q) - a.toLowerCase().startsWith(q)).slice(0, 14) : usual; };
    const draw = () => list.replaceChildren(el('h3', '', find.value ? 'Apps' : 'Usual'), ...found().map(program), ...(find.value && !found().length ? [el('p', '', 'Enter asks for it')] : []));
    let files = [], wait = 0;
    const lookUp = () => { clearTimeout(wait); files = []; const q = find.value.trim(); if (S.hide || q.length < 3) return; wait = setTimeout(async () => { const r = await fetch('find?q=' + encodeURIComponent(q)).catch(() => null), d = r?.ok && await r.json().catch(() => null); if (!d || kind !== 'start' || find.value.trim() !== q) return; files = (d.files || []).slice(0, 6); if (files.length) { draw(); list.append(el('h3', '', 'Files'), ...files.map(f => item(f.name, () => openFound(f), f.dir))); } }, 140); };
    find.addEventListener('input', () => { draw(); lookUp(); });
    find.addEventListener('keydown', e => { if (e.key !== 'Enter') return; e.preventDefault(); e.stopPropagation(); const a = found()[0], q = find.value.trim(); if (!q) return; end(); if (a) act('app', a); else if (files[0]) openFound(files[0]); else ask(q); });
    const w = windows();
    open('start', find, el('div', 'cols', null, list, el('div', 'list', null, ...(w.length ? [el('h3', '', 'Open now'), ...w] : []))),
      el('div', 'foot', null, page('Files', 'drive'), page('Settings', 'settings'), page('Waiting', 'waiting'), item('Machine menu', menu), item('Power', () => $('leave').click()), button('item', 'All apps', () => list.replaceChildren(el('h3', '', 'All apps'), ...apps.map(program)))));
    draw(); find.focus();
    fetch('apps').then(r => r.json()).then(l => { apps = l; if (kind === 'start' && find.value) draw(); }).catch(() => {});
  }
  function menu() {
    open('machine', page('PC map', 'map'), page('Programs', 'programs'), page('What fills the disk', 'space'), page('Window layouts', 'layouts'), page('What is running', 'running'), item('Task Manager', () => act('app', 'Task Manager')), item('Terminal', () => act('app', 'Terminal')), el('hr'),
      page('Sound and network', 'sound'), page('Bluetooth', 'bluetooth'), page('Screen and power', 'power'), page('Devices', 'devices'), page('Files', 'drive'), page('Settings', 'settings'), el('hr'),
      // what is on the bar, for the keyboard: the bar itself never takes it
      item('Seeing and hearing', seeing), item('Calendar', () => { month = 0; calendar(); }), item('Waiting on you', () => act('notices')), ...(!S.hide && S.state?.options?.tray && S.tray?.length ? [item('Programs beside the clock', beside)] : []),
      item('Windows taskbar, for a moment', () => act('tray')), item('Lock', () => act('lock')), item('Sleep', () => act('sleep')), item('Restart', () => act('restart'), 'Asks first'), item('Shut down', () => act('shut-down'), 'Asks first'));
    box.querySelector('button').focus();
  }
  function seeing() {
    const words = kit.voice.words(), size = S.state?.options?.textSize || 100;   // the words of the page, before this covers it
    open('machine', el('h3', '', 'Seeing and hearing'),
      item('Read this page aloud', () => kit.voice.say(words), 'Ctrl + Shift + U, again to stop'),
      item('Live captions', () => act('captions'), 'Writes what the PC plays'),
      item('Magnifier', () => act('magnifier'), 'Windows + Esc closes it'),
      item('Text size and more', () => act('easy-access'), `Windows' settings. Text is at ${size}%`));
    box.classList.add('seeing'); box.querySelector('button').focus();
  }
  function beside() {
    open('machine', el('h3', '', 'Beside the clock'), ...S.tray.map(t => { const name = (t.tip || 'Program').split('\n')[0]; return el('div', 'one', null, item(name, () => act('tray-icon', t.id + ' left')), button('item shut', '⋯', () => { end(); act('tray-icon', t.id + ' right'); })); }));
    [...box.querySelectorAll('.shut')].forEach(b => b.setAttribute('aria-label', 'Menu of ' + b.previousSibling.textContent));
    box.querySelector('button').focus();
  }
  /* one program's windows: go to one, or close it; and whether it stays on the bar */
  function of(name) {
    const l = S.hide ? [] : (S.windows || []).filter(w => (w.app || w.title) === name), pin = pinOf(name); if (S.hide) return;
    open('machine', el('h3', '', name), ...l.map(w => { const x = button('item shut', '✕', () => { act('close-window', w.id); end(); act('away'); }); x.setAttribute('aria-label', 'Close ' + (w.title || name)); return el('div', 'one', null, item(w.title || name, () => act('window', w.id)), x); }), el('hr'),
      l.length ? item(l.length > 1 ? 'Close all of them' : 'Close', () => { act('close-program', name); act('away'); }) : item('Open', () => act('app', pin || name)),
      item(pin ? 'Take off the bar' : 'Keep on the bar', () => act(pin ? 'unpin' : 'pin', pin || name)));
    box.querySelector('button').focus();
  }
  function calendar() {
    const today = new Date(nowMs()), first = new Date(today.getFullYear(), today.getMonth() + month, 1), days = new Date(first.getFullYear(), first.getMonth() + 1, 0).getDate();
    const whole = S.hide ? [] : wholeDays(), busy = new Set((S.hide ? [] : events()).map(e => new Date(e.start).toDateString()));
    for (const d of whole) for (let t = new Date(d.start), i = 0; t < Date.parse(d.end) && i < 100; t.setDate(t.getDate() + 1), i++) busy.add(t.toDateString());
    const cells = ['Mo', 'Tu', 'We', 'Th', 'Fr', 'Sa', 'Su'].map(d => el('b', '', d));
    for (let i = 0; i < (first.getDay() + 6) % 7; i++) cells.push(el('span'));
    for (let d = 1; d <= days; d++) { const t = new Date(first.getFullYear(), first.getMonth(), d).toDateString(); cells.push(el('span', (t === today.toDateString() ? 'today' : '') + (busy.has(t) ? ' busy' : ''), String(d))); }
    const turn = n => () => { month += n; calendar(); };
    const coming = [...(S.hide ? [] : events()).map(e => [e, Date.parse(e.start)]), ...whole.map(d => [d, Math.max(Date.parse(d.start), nowMs()), 'all day'])].sort((a, b) => a[1] - b[1]);
    const next = coming.slice(0, 4).map(([e, t, all]) => el('div', 'row', e.title, el('small', '', new Date(t).toLocaleDateString('en-GB', { weekday: 'long', day: 'numeric', month: 'long' }) + ', ' + (all || clock(t)))));
    if (!S.hide) next.push(item('Add a calendar', () => { end(); go('area', 'calendars'); }));
    open('calendar', el('div', 'when', null, button('item', '‹', turn(-1)), el('h2', '', first.toLocaleDateString('en-GB', { month: 'long', year: 'numeric' })), button('item', '›', turn(1))), el('div', 'month', null, ...cells), ...next);
  }
  for (const k of ['keydown', 'pointerdown']) addEventListener(k, e => {
    if (!kind) return;
    if (k === 'pointerdown') { if (!box.contains(e.target)) end(); return; }
    if (e.key === 'Escape') { e.preventDefault(); e.stopImmediatePropagation(); end(); act('away'); return; }   // back to where you were
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') { const all = [...box.querySelectorAll('button')], at = all.indexOf(document.activeElement); all[(at + (e.key === 'ArrowDown' ? 1 : -1) + all.length) % all.length]?.focus(); e.preventDefault(); e.stopImmediatePropagation(); return; }
    if (box.contains(e.target)) return;
    end();
  }, true);
  return { start, menu, of, seeing, showing: () => kind, calendar: () => { month = 0; calendar(); }, end };
}
