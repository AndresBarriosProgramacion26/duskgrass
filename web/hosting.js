'use strict';
/* Services of one's own, on the Server page: each a line that opens into what can be done with it. The page only draws and
   says "what where which"; every change is asked about by the helper first. */
let f, d = null, turn = 0, open = false, timer = 0, picked = '', pass = null;
export function start(tools) { f = tools; }
async function look() {
  clearTimeout(timer); const me = ++turn, r = await fetch('services').catch(() => null); if (me !== turn || !open) return;
  d = r?.status === 200 ? await r.json() : null; f.draw(); timer = setTimeout(() => document.hidden ? wait() : look(), 8000);
}
const wait = () => { timer = setTimeout(() => document.hidden ? wait() : look(), 5000); };
export function paint() {   // for every new reading of the page
  const on = f.S.view === 'area' && f.S.area === 'server' && !f.S.hide; if (on === open) return; open = on; if (on) look(); else { clearTimeout(timer); turn++; d = null; picked = ''; pass = null; }
}
// a server's backup is named by UTC, this PC's by its own clock
const when = (n, utc) => { const m = n.match(/^(\d{4})(\d\d)(\d\d)-(\d\d)(\d\d)/); if (!m) return n; const at = utc ? new Date(Date.UTC(+m[1], m[2] - 1, +m[3], +m[4], +m[5])) : new Date(+m[1], m[2] - 1, +m[3], +m[4], +m[5]); return at.toLocaleDateString('en-GB', { day: 'numeric', month: 'long' }) + ' at ' + at.toLocaleTimeString('en-GB', { hour: '2-digit', minute: '2-digit' }); };
const STATE = { none: 'Not added', kept: 'Removed, what it kept is still there', running: 'Running', exited: 'Stopped', created: 'Stopped', restarting: 'It keeps restarting', paused: 'Paused', dead: 'It can’t start' };
async function password(where, id) {
  const r = await f.post('services/password', { where, id }); if (!r.ok) return f.say((await r.text()).trim() || 'That didn’t happen');
  pass = { key: where + id, text: (await r.json()).password }; f.draw();
}
/* one service: its line, and when picked, what can be done with it */
function line(where, s, st, backups, copy = {}) {
  const key = where + s.id, on = picked === key, { el, button } = f, state = st.state, run = what => () => f.act('service', what, 'Asking first');
  const bad = st.timed && ['nospace', 'nopack', 'damaged', 'busy'].includes(st.night), night = !st.timed || where === 'pc' ? '' : bad ? '. Last night’s backup failed' : st.night === 'ok' ? '. Backed up ' + when(st.nightAt, true) : '. Backs up tonight';
  const copied = copy.newest ? '. Copy here from ' + when(copy.newest, true) : copy.on ? '. No copy here yet' + (copy.wait ? ': ' + copy.wait[0].toLowerCase() + copy.wait.slice(1) : '') : '';
  const note = state === 'none' ? s.about + copied : (STATE[state] || state) + night + copied;
  const b = button('row' + (on ? ' on' : ''), s.name + (where === 'pc' ? ' on this PC' : ''), () => { picked = on ? '' : key; pass = null; f.draw(); }, el('small', bad || ['restarting', 'dead'].includes(state) ? 'need' : '', note));
  b.setAttribute('aria-expanded', on); if (!on) return [b];
  const at = `${where} ${s.id}`, do_ = (label, verb, more = '') => button('', label, run(`${verb} ${at}${more}`)), has = [];
  if (state === 'none' || state === 'kept') { has.push(do_(state === 'none' ? 'Add' : 'Add again', 'add')); if (state === 'kept') has.push(do_('Delete what it kept', 'delete')); if (where === 'server' && copy.newest && !backups.length) has.push(do_('Put this PC’s copy back', 'putback')); }
  else {
    if (state === 'running') { has.push(button('', 'Open', () => f.act('service-open', at, 'Opening ' + s.name))); if (s.password) has.push(button('', 'Sign-in password', () => password(where, s.id))); has.push(do_('Stop', 'stop')); } else has.push(do_('Start', 'start'));
    has.push(do_('Back up', 'backup'), do_(st.timed ? (where === 'pc' ? 'Stop daily backups' : 'Stop nightly backups') : where === 'pc' ? 'Back up every day' : 'Back up every night', st.timed ? 'untimed' : 'timed'));
    if (backups[0]) has.push(do_('Go back to ' + when(backups[0], where === 'server'), 'restore', ' ' + backups[0]));
    // the one before a change is made just before it, so the night's own has a button too
    const nightly = backups.find(n => n.includes('-timed')); if (nightly && nightly !== backups[0]) has.push(do_('Go back to the night of ' + when(nightly, where === 'server'), 'restore', ' ' + nightly));
    if (backups[0] && where === 'server') has.push(do_('Copy that backup here', 'fetch', ' ' + backups[0]), do_('Copy all backups here now', 'copy'));
    has.push(do_('Update', 'update')); if (s.sync) has.push(do_(st.reach ? 'Stop letting devices sync' : 'Let my devices sync', st.reach ? 'unreach' : 'reach'));
    if (where === 'server') has.push(do_('Remove', 'remove')); else has.push(do_('Forget on this PC', 'delete'));
  }
  const more = el('div', 'row', el('small', '', s.about), el('div', 'choices', null, ...has));
  return pass?.key === key ? [b, more, el('div', 'row', pass.text, el('small', '', s.id === 'files' ? 'Sign in as admin with this' : 'Sign in as duskgrass with this'))] : [b, more];
}
export function now() {
  const left = [];
  if (f.S.hide || !d) return { left };
  const sync = d.catalog.find(s => s.id === 'sync'), pc = d.pc;
  left.push(...line('pc', sync, { state: !pc.added ? 'none' : pc.on ? 'running' : 'exited', reach: pc.reach, timed: pc.timed }, pc.backups));
  if (d.why) left.push(f.row('Your own services', d.why));
  else for (const s of d.catalog) { const st = d.server?.find(x => x.id === s.id); if (st) left.push(...line('server', s, st, st.backups, d.copies?.[s.id])); }
  if (!d.server && !d.why) left.push(f.row('Services on your own server', 'Name your server in data\\me\\server.json to add files, notes, media and Office there'));
  return { left };
}
