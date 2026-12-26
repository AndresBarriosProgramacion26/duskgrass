/* The parts that stand in for Windows' own programs. page.js hands over its tools once and calls receive for every message. */
import { looking } from './look.js';
import { terminals } from './term.js';
import { writing } from './pad.js';
import { recycled } from './bin.js';
import { running } from './running.js';
import { programs } from './programs.js';
import { mixing } from './mixer.js';
import { powering, joining } from './power.js';
import { lightening } from './lighter.js';
import { quieting } from './quiet.js';
import { lacking } from './missed.js';
import { profiling } from './you.js';
import { reporting } from './report.js';
import { learning } from './learned.js';
import { plugged } from './plugged.js';
import { wireless } from './bluetooth.js';
import { making } from './make.js';
import { doing } from './did.js';
import { yearly } from './year.js';
import { behind } from './program.js';
import { copied } from './copied.js';
import { filling } from './space.js';
import { checking } from './netcheck.js';
import { worlding } from './world.js';
import { arranging } from './layouts.js';
import { beaming } from './phone.js';
import { backingUp } from './backup.js';
import { moving } from './moving.js';
import { puttingBack } from './putback.js';
import { sharing } from './send.js';
import { asking } from './sheet.js';
import { skilled } from './skills.js';
import { diary } from './calendars.js';
import { goingBack } from './goback.js';
import { walking } from './atlas.js';
import { shelving } from './library.js';
import { tuning, allowing } from './tune.js';
export function parts(kit) {
  const { $, S, el, button, post, say, go } = kit;

  /* ---------- a press belongs to the button it began on ---------- */
  let down = false; const later = new Set(), up = () => { down = false; setTimeout(() => { if (down) return; const l = [...later]; later.clear(); l.forEach(f => f()); }); };
  addEventListener('pointerdown', () => { down = true; }, true); for (const e of ['pointerup', 'pointercancel']) addEventListener(e, up, true); addEventListener('blur', up);
  kit.held = draw => down && !!later.add(draw);   // a page that is drawn anew in the middle of a click would lose it, so it waits

  /* ---------- the question before anything that can't simply be taken back ---------- */
  let asks = [], shown = '', since = 0, before = null, busy = false;
  const box = $('asks');
  async function answer(q, yes) {
    if (busy) return; if (yes && Date.now() - since < 450) return box.firstChild.focus();   // a click that was meant for what lay under it is not an answer
    busy = true; const r = await post('answer', { id: q.id, yes }); busy = false;
    if (!r.ok) say((await r.text()).trim() || 'That didn’t happen'); else if (yes && q.done) say(q.done);
    asks = asks.filter(x => x.id !== q.id); drawAsk(); if (yes) setTimeout(() => { mine.again(); bin.again(); runs.again(); }, 60); power.again(); light.again(); move.again(); putback.again();  air.again(); setTimeout(() => { back.again(); missed.again(); year.again(); learned.again(); ais.again(); skills.again(); reports.again(); }, 60);
  }
  /* a file is shown by its name, with its folder under it: together that is the whole path */
  const line = l => { const m = l.match(/^([A-Z]:\\(?:.*\\)?)([^\\]+)$/); return m ? el('p', 'askfile', m[2], el('small', '', m[1])) : el('p', '', l); };
  function drawAsk() {
    const q = asks[0], key = q ? q.id + S.hide + asks.length : ''; if (key === shown) return;
    if (q && !shown) before = document.activeElement;
    if (q && !shown.startsWith(q.id)) since = Date.now();
    shown = key; box.hidden = !q; if (!q) { box.replaceChildren(); before?.focus?.(); before = null; return; }
    const card = el('div', 'askcard', null,
      q.from && (S.hide || !q.title.includes(`“${q.from}”`)) && el('div', 'askfrom', q.from + ' asks'), el('h2', '', S.hide ? 'Duskgrass has a question' : q.title),
      ...(S.hide ? [el('p', '', 'Details are hidden. Show them to read it')] : q.lines.map(line)),
      q.grave && !S.hide && el('p', 'need', "This can't be undone"),
      el('div', 'buttons', null, !S.hide && button('btn main', q.yes, () => answer(q, true)), button('btn', S.hide ? 'Not now' : 'Leave it', () => answer(q, false)), asks.length > 1 && el('span', 'quiet', asks.length - 1 + ' more after this')));
    card.setAttribute('role', 'alertdialog'); card.setAttribute('aria-modal', 'true'); card.setAttribute('aria-label', S.hide ? 'Duskgrass has a question' : q.title); card.tabIndex = -1;
    box.replaceChildren(card); card.focus();
  }
  box.addEventListener('click', e => e.stopPropagation());
  addEventListener('keydown', e => {   // while a question is open the keys belong to it
    if (box.hidden) return; e.stopPropagation();
    if (e.key === 'Escape') { e.preventDefault(); answer(asks[0], false); }
    if (e.key === 'Tab' || /^Arrow/.test(e.key)) { const l = [...box.querySelectorAll('button')], i = l.indexOf(document.activeElement), back = e.shiftKey || /Left|Up/.test(e.key); e.preventDefault(); l[i < 0 ? back ? l.length - 1 : 0 : (i + (back ? -1 : 1) + l.length) % l.length]?.focus(); }
  }, true);

  /* ---------- what is going on, what came of it, and Undo ---------- */
  kit.ended = j => { if (j.dir === 'programs') { progs.again(); back.again(); } else if (j.dir) kit.reread(); };
  const did = kit.did = doing(kit);

  const look = looking(kit), bin = recycled(kit), runs = running(kit), progs = programs(kit), mixer = mixing(kit), power = powering(kit), light = lightening(kit), wifi = joining(kit), quiet = quieting(kit), air = wireless(kit), missed = lacking(kit), learned = learning(kit), shell = terminals(kit), ais = plugged(kit), reports = reporting(kit), mine = profiling(kit); let quietly = null;
  async function archive(what, dir, names, password = '', tell = false) { const r = await post('archive', { what, dir, names, password }); const bad = r.ok ? '' : (await r.text()).trim() || 'That didn’t happen'; if (tell) return bad; if (bad) say(bad); return !bad; }
  const pad = writing(kit, look); look.writes = (dir, x) => pad.plain(x.name) && (pad.edit(dir, x), true);
  look.extras = (dir, x, v) => [...(sheets.reads(x.name) ? [button('btn', 'Ask about it', () => sheets.file(dir, x.name))] : []), ...(pad.can(x.name, v) ? [button('btn main', pad.has(dir, x) ? 'Go on writing' : 'Edit', () => pad.edit(dir, x))] : v.kind === 'archive' && !v.archive?.locked && v.archive?.files ? [button('btn main', 'Extract', () => archive('extract', dir, [x.name]))] : [])];
  look.unlock = (dir, x, password) => archive('extract', dir, [x.name], password);
  const make = making({ ...kit, archive }), year = yearly(kit), helpers = behind(kit), clips = copied(kit), disks = filling(kit), netcheck = checking(kit), world = worlding(kit), sheets = asking(kit), shelves = shelving(kit), layouts = arranging(kit), phone = beaming(kit), skills = skilled(kit), calendars = diary(kit), back = goingBack(kit), walk = walking(kit), backup = backingUp(kit), move = moving(kit), putback = puttingBack(kit), share = sharing(kit), tune = tuning(kit), may = allowing(kit);
  const sendPick = what => post('do', { what: 'send-pick', name: JSON.stringify(what) }).then(async r => { if (!r.ok) say((await r.text()).trim() || 'That did not work'); });
  kit.sendCopied = id => sendPick({ copied: id });
  return {
    held: kit.held, key: e => bin.key(e),
    did, make: make.words,
    maker: make.tools, year, startMaking: make.start,
    stopMaking: make.stop, step: () => bin.step(),   // Esc goes back one step before it leaves a page
    terminal: shell.start, look: look.look, large: look.large, files: look.files, plain: pad.plain, edit: pad.edit,
    kinds: ['asks', 'jobs', 'programs', 'quiet', 'behind', 'send'],   // the messages it listens to
    places: () => [button('', 'Recycle Bin', () => go('area', 'bin')), button('', 'Copied', () => go('area', 'copied')), button('', 'Send and receive', () => go('area', 'send'))],
    pages: { you: mine.fill, goback: back.fill, atlas: walk.fill, library: shelves.fill, bin: bin.fill, copied: clips.fill, space: disks.fill, netcheck: netcheck.fill, world: world.fill, layouts: layouts.fill, phone: phone.fill, backup: backup.fill, moving: move.fill, putback: putback.fill, send: share.fill, sheet: sheets.fill, running: runs.fill, earlier: runs.fill, programs: progs.fill, mixer: mixer.fill, power: power.fill, tune: tune.fill, mayuse: may.fill, lighter: light.fill, wifi: wifi.fill, quiet: quiet.fill, bluetooth: air.fill, missed: missed.fill, report: reports.fill, doing: reports.doing, year: () => year.fill(), learned: learned.fill, ais: ais.fill, skills: skills.fill, calendars: calendars.fill, behind: helpers.list, program: helpers.fill, terminal: shell.fill },   // the pages of the parts, by name
    from: { you: 'privacy', goback: 'pc', atlas: 'pc', library: 'games', bin: 'drive', copied: 'drive', space: 'pc', netcheck: 'pc', world: 'glance', layouts: 'pc', phone: 'drive', backup: 'settings', moving: 'settings', putback: 'settings', send: 'drive', sheet: 'drive', running: 'pc', earlier: 'pc', programs: 'pc', mixer: 'sound', power: 'settings', tune: 'settings', mayuse: 'settings', lighter: 'settings', wifi: 'sound', quiet: 'waiting', bluetooth: 'sound', missed: 'settings', report: 'settings', doing: 'settings', year: 'personal', learned: 'settings', ais: 'settings', skills: 'settings', calendars: 'settings', behind: 'pc', program: 'behind', terminal: 'pc' },   // where Back leads from them
    more: { waiting: () => [quietly = button('btn', quiet.state() || 'Quiet times', () => go('area', 'quiet'))], air: at => S.hide ? [] : [button('btn', 'Bluetooth', () => air.open(at))], personal: () => [button('btn', 'Your year', () => go('area', 'year'))], pc: () => [button('btn', 'Go back', () => go('area', 'goback')), button('btn', 'Map of everything', () => go('area', 'atlas')), button('btn', 'What is running', () => go('area', 'running')), button('btn', 'Programs', () => go('area', 'programs')), button('btn', 'What fills the disk', () => go('area', 'space')), button('btn', 'Network check', () => go('area', 'netcheck')), button('btn', 'Window layouts', () => go('area', 'layouts')), button('btn', 'Behind Duskgrass', () => go('area', 'behind')), ...(S.hide ? [] : [button('btn', 'Terminal', () => go('area', 'terminal'))])], sound: () => S.hide ? [] : [kit.row('Program volumes', 'How loud each one is, and the microphone', () => go('area', 'mixer'))], net: () => S.hide ? [] : [button('btn', 'Join a new network', () => go('area', 'wifi'))], settings: () => [kit.row('Seeing and hearing', 'Text size, reading aloud, captions and magnifier', () => kit.seeing()), kit.row('AI access', 'Who is let in, what they did, and Stop', () => go('area', 'ais')), kit.row('Skills', 'Ways of working made for other AI tools', () => go('area', 'skills')), kit.row('Your calendars', 'Google, Outlook or iCloud, read and never written to', () => go('area', 'calendars')), kit.row('Screen and power', 'Picture, brightness, sleep and shutting down', () => go('area', 'power')), kit.row('Everyday settings', 'Mouse, keyboard, dark or light, games and the time zone', () => go('area', 'tune')), kit.row('Camera and mic', 'Which programs may use them, and your location', () => go('area', 'mayuse')), kit.row('Backup', 'Save what Duskgrass remembers, bring it back, or move it to another PC', () => go('area', 'backup')), kit.row('Move in or out', 'Bring your bookmarks, or export everything as ordinary files', () => go('area', 'moving')), kit.row('Changes to this PC', 'What Duskgrass changed, each with its way back', () => go('area', 'putback')), kit.row('A lighter PC', 'Parts of Windows you can switch off, and bring back', () => go('area', 'lighter')), kit.row('Snags and misses', 'What bothered you, and requests that did not work', () => go('area', 'missed')), kit.row('Report a problem', 'Or an idea. You read it before you send it', () => go('area', 'report')), kit.row('How Duskgrass is doing', 'Faults, slow moments and what gets used', () => go('area', 'doing')), kit.row('What it has learned', 'Your habits and words, each one yours to remove', () => go('area', 'learned'))] },   // buttons on Duskgrass's own pages
    tools: (dir, names, done, redraw) => [   // for what is chosen in the list
      button('btn', 'Make…', () => { make.start(dir, names); redraw(); }),
      button('btn', 'Send to…', () => sendPick({ dir, names })),
      names.length === 1 && names[0].endsWith('.crdownload') && button('btn', 'Carry on downloading', () => { post('do', { what: 'download', name: names[0] }).then(async r => { if (!r.ok) say((await r.text()).trim() || 'That didn’t happen'); }); done(); }),
    ].filter(Boolean),
    helper: helpers.open, walkTo: walk.to, reports,
    paint() { look.paint(); shell.paint(); progs.leave(); if (S.hide || !year.here()) year.leave(); },
    receive(kind, d) {
      if (kind === 'asks') { asks = d || []; drawAsk(); }
      if (kind === 'programs') progs.show(d.find);
      if (kind === 'behind') helpers.again();
      if (kind === 'send') share.news();
      if (kind === 'quiet') { quiet.show(d); if (quietly) quietly.textContent = quiet.state() || 'Quiet times'; }
      if (kind === 'jobs') { did.receive(d || []); }
      if (kind === 'state') setTimeout(() => { drawAsk(); did.draw(); });   // details may have been hidden or shown
    },
  };
}
