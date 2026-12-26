/* The moments that make it a system: the first evening, the Power menu, the welcome back, and the good night before the PC goes. */
import { strikes } from './flow.js';
export function system(kit) {
  const { $, S, el, button, row, go, post, say, paint, clock, dayName, daysFrom, nowMs, needs, events, gone, grow } = kit;
  let shown = '', timer;
  const box = el('div'); box.id = 'sys'; box.hidden = true; $('stage').append(box);
  const menu = el('div'); menu.id = 'power'; menu.hidden = true; menu.setAttribute('role', 'menu'); menu.setAttribute('aria-label', 'Power'); $('stage').append(menu);
  const opener = $('leave');

  function shut() { menu.hidden = true; opener.setAttribute('aria-expanded', false); }
  async function ask(what) { shut(); const r = await post('do', { what }); if (!r.ok) say((await r.text()).trim() || gone); }
  function open() {
    const item = (title, note, what) => { const b = row(title, note, () => ask(what)); b.setAttribute('role', 'menuitem'); return b; };
    menu.replaceChildren(item('Lock', '', 'lock'), item('Sleep', 'Everything stays open', 'sleep'), item('Restart', 'Asks first', 'restart'), item('Shut down', 'Asks first', 'shut-down'), item('Sign out', 'Asks first', 'sign-out'),
      ...(S.state?.trial ? [item('Close Duskgrass', 'Back to plain Windows', 'close')] : []));
    menu.hidden = false; opener.setAttribute('aria-expanded', true); menu.firstChild.focus();
  }
  opener.addEventListener('click', e => { e.stopPropagation(); menu.hidden ? open() : shut(); });

  function end() { if (!shown) return; shown = ''; S.sys = false; paint(); clearTimeout(timer); box.hidden = true; $('stage').classList.remove('sys'); }
  function show(kind, ...kids) {
    shut(); end(); go('glance'); shown = kind; box.className = kind; box.replaceChildren(...kids); box.hidden = false; $('stage').classList.add('sys');
    S.sys = kind; paint();   // the marks in the grass belong to the screen underneath
  }
  const when = t => { const n = daysFrom(t); return n === 0 ? '' : n === -1 ? 'yesterday at ' : new Date(t).toLocaleDateString('en-GB', { weekday: 'long' }) + ' at '; };
  /* what the year has for today, in one sentence. Nothing finished says nothing: a good night never lists what was not done. */
  async function finished(from) {
    if (S.hide || S.state?.options?.noYear) return [];
    const r = await fetch('year').catch(() => null), d = r?.ok ? await r.json().catch(() => null) : null, now = new Date(nowMs());
    const key = `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, 0)}-${String(now.getDate()).padStart(2, 0)}`, did = (from ? d?.days?.flatMap(x => x.did || []).filter(f => f.at >= from) : d?.days?.find(x => x.day === key)?.did) || [];   // from: a session's start, which may be yesterday
    return S.hide ? [] : did;
  }
  async function today() {
    const did = await finished();
    return !did.length ? '' : did.length > 2 ? did.length + ' things finished today' : 'Finished today: ' + did.map(f => f.text).join(' and ');
  }
  /* a day or a session as a till would print it: what was finished, and what is left over, when that is true */
  function slip(did, head = 'TODAY', due = 'THE NIGHT') {
    const line = (cls, ...kids) => el('div', cls, null, ...kids), pair = (a, b) => line('slip-pair', el('span', '', a), el('span', '', b));
    return line('slip', line('slip-name', 'DUSKGRASS'), line('slip-mid', head + ' · THIS PC'), line('slip-cut'),
      ...did.slice(-6).map(f => pair('1 ' + f.text, '✿')), ...(did.length > 6 ? [pair('and ' + (did.length - 6) + ' more', '✿')] : []),
      line('slip-cut'), pair('TOTAL', did.length === 1 ? '1 FLOWER' : did.length + ' FLOWERS'), ...(due ? [line('slip-cut'), line('slip-mid', 'CHANGE DUE'), line('slip-due', due)] : []));
  }
  /* a focus session has ended. Nothing finished in it prints nothing. */
  async function session(name, from) {
    const did = await finished(from), h = new Date(nowMs()).getHours();
    if (!did.length || shown) return;
    const carry = button('btn main', 'Carry on', end);
    show('session', el('h1', '', 'Session over'), el('p', '', name), slip(did, 'THIS SESSION', h >= 17 && h < 22 ? 'YOUR EVENING' : null), el('div', 'buttons', null, carry));
    carry.focus();
  }
  /* the first time Duskgrass is ever opened: one blade, and two lines */
  function first() {
    const begin = button('btn main', 'Begin', () => { end(); $('find').focus(); });
    /* the first thing to cross off is true already: it is open */
    const task = 'Open Duskgrass for the first time', words = el('div', 'words', task, el('small', '', 'Press Done, or draw a line through it'));
    const done = button('soft', 'Done', () => cross()), job = el('div', 'row wait', null, words, done);
    done.setAttribute('aria-label', 'Done: ' + task);
    const cross = () => { if (!done.isConnected) return; words.replaceChildren(el('span', 'struck now', task), el('small', '', 'Done. Its flower is waiting in the field')); done.remove(); grow('first run'); begin.focus(); };
    strikes(words, cross);
    show('first', el('h1', '', 'This is your field'), el('p', '', 'Ask for anything in the box. What you finish grows here.'),
      el('p', '', 'Your programs, games and files are found for you. AI is optional.'),
      S.state?.trial ? el('p', '', 'Esc goes back. Close Duskgrass is under Power, and Windows stays as it was.') : '', el('div', 'rows', null, job), el('div', 'buttons', null, begin));
    begin.focus();
  }
  /* since: when they were last here */
  function welcome(since) {
    const h = new Date(nowMs()).getHours(), rows = [];
    if (!S.hide) {
      const late = h >= 22 || h < 5, n = late ? [] : needs(), soon = events()[0], next = late && soon && Date.parse(soon.start) - nowMs() > 36e6 ? null : soon;   // late at night only what starts within ten hours
      if (n.length) rows.push(row(n.length === 1 ? '1 thing needs you' : n.length + ' things need you', n.length === 1 ? n[0].title : 'The first: ' + n[0].title));
      if (next) rows.push(row(next.title, dayName(Date.parse(next.start)) + ', ' + clock(Date.parse(next.start))));
    }
    const carry = button('btn main', 'Carry on', end), more = button('btn', 'Everything waiting on me', () => { end(); go('area', 'waiting'); });
    show('welcome', el('h1', '', h >= 5 && h < 12 ? 'Good morning' : h >= 12 && h < 17 ? 'Good afternoon' : h >= 17 && h < 22 ? 'Good evening' : 'Welcome back'),
      el('p', '', 'Away since ' + when(since) + clock(since)), el('div', 'rows', null, ...rows), el('div', 'buttons', null, carry, ...(S.hide ? [] : [more])));
    carry.focus();
  }
  /* Windows is closing programs now. One with unsaved work can stop it, so this steps aside by itself. */
  function leaving(what) {
    show('night', el('h1', '', what === 'restart' ? 'Back in a moment' : 'Good night'), el('p', '', what === 'restart' ? 'Restarting' : what === 'sign-out' ? 'Signing out' : 'Shutting down'));
    timer = setTimeout(end, 2e4);
    const night = box.firstChild;
    if (what !== 'restart') finished().then(did => { if (did.length && shown === 'night' && box.firstChild === night) box.append(slip(did)); });
  }
  for (const k of ['keydown', 'pointerdown']) addEventListener(k, e => {
    if (!menu.hidden) {
      if (k === 'pointerdown') { if (!menu.contains(e.target) && e.target !== opener) shut(); return; }
      const all = [...menu.children], at = all.indexOf(document.activeElement);
      if (e.key === 'Escape') { shut(); opener.focus(); } else if (e.key === 'ArrowDown' || e.key === 'ArrowUp') all[(at + (e.key === 'ArrowDown' ? 1 : -1) + all.length) % all.length].focus(); else return;
      e.preventDefault(); e.stopImmediatePropagation(); return;
    }
    if (!shown || box.contains(e.target) && (k === 'pointerdown' || e.key === 'Enter' || e.key === ' ' || e.key === 'Tab')) return;
    const esc = e.key === 'Escape'; end();   // any other key goes on to do what it does
    if (esc) { e.preventDefault(); e.stopImmediatePropagation(); }
  }, true);
  return { welcome, leaving, first, today, end, session };
}
