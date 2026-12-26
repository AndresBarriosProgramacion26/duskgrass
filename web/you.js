/* Your digital profile: the accounts you have, the ones at risk, leaving the ones you don't want, and cleaning what you
   hand on. It is kept on this PC, and the last press that sends anything is always yours. */
import { retry } from './states.js';
export function profiling(kit) {
  const { $, S, el, button, post, say, go } = kit;
  let v = null, error = '', turn = 0, hidden = false, find = '', path = '';
  const MOST = 60, here = () => S.view === 'area' && S.area === 'you';
  const day = t => new Date(t).toLocaleDateString('en-GB', { day: 'numeric', month: 'short', year: 'numeric' });
  async function load() {
    const me = ++turn, r = await fetch('you').catch(() => null), d = r?.ok ? await r.json() : null, why = d ? '' : (r && (await r.text()).trim()) || kit.gone;
    if (me !== turn) return; v = d; error = why; draw();
  }
  async function act(what, name) { const r = await post('do', { what, name }); if (!r.ok) say((await r.text()).trim() || 'That didn’t happen'); setTimeout(load, 300); return r.ok; }
  const press = (label, what, name) => button('quiet', label, () => act(what, name));
  const wrong = a => [a.breached && `That site lost passwords on ${day(a.breached)}: change yours there`, a.shared && `Its password is also used on ${a.shared} other ${a.shared === 1 ? 'site' : 'sites'}`, a.weak && 'Its password is weak'].filter(Boolean).join(' · ');
  function account(a) {
    const under = [a.login, a.state === 'gone' ? 'Closed' : a.state === 'leave' ? 'You want it gone' : '', wrong(a), a.hard === 'impossible' && 'The site offers no way to close it'].filter(Boolean).join(' · ');
    const r = el('div', 'row', a.name, el('small', wrong(a) && a.state !== 'gone' ? 'need' : '', under || a.site || ''));
    if (a.state !== 'gone') { if (a.page) r.append(press('Close it on their page', 'you-close', a.id)); if (a.mail) r.append(press('Write to them', 'you-write', a.id + ' erasure'), press('Ask what they hold', 'you-write', a.id + ' access')); }
    if (a.state === 'leave') r.append(press('It is closed', 'you-set', a.id + ' gone'), press('Keep it after all', 'you-set', a.id + ' keep'));
    r.append(press('Take off this list', 'you-set', a.id + ' forget'));
    return r;
  }
  function request(q) {
    const under = q.done ? 'Done' : !q.sent ? 'Written, not yet marked as sent' : q.late ? `No answer by ${day(q.due)}` : `Sent. An answer is due by ${day(q.due)}`;
    const r = el('div', 'row', `${q.kind === 'access' ? 'What ' : 'Delete at '}${q.name}${q.kind === 'access' ? ' holds' : ''}`, el('small', q.late ? 'need' : '', under));
    if (!q.sent) r.append(press('I sent it', 'you-mark', q.id + ' sent')); if (q.sent && !q.done) r.append(press('They answered', 'you-mark', q.id + ' done'));
    r.append(press('Drop', 'you-mark', q.id + ' drop'));
    return r;
  }
  function field(label, value, keep) { const i = el('input'); i.type = 'text'; i.value = value; i.placeholder = label; i.setAttribute('aria-label', label); i.addEventListener('input', () => keep(i.value)); i.addEventListener('keydown', e => e.stopPropagation()); return i; }
  function draw() {
    if (kit.held(draw) || !here()) return;
    const seen = !S.hide && v, all = seen ? v.accounts : [], q = find.trim().toLowerCase();
    const list = el('div', 'youlist'), fill = () => { const q = find.trim().toLowerCase(), m = all.filter(a => !q || [a.name, a.site, a.login].some(x => x?.toLowerCase().includes(q))); list.replaceChildren(...m.slice(0, MOST).map(account), ...(m.length > MOST ? [el('p', 'quiet', `${m.length - MOST} more. Type a name to find one`)] : [])); };
    fill();
    const risky = all.filter(a => a.state !== 'gone' && (a.breached || a.shared || a.weak)).length;
    const under = S.hide ? 'Details are hidden' : error || (!v ? 'Reading…' : !all.length ? 'Kept on this PC. Start by exporting your saved passwords from your browser into Downloads' : `${all.length} ${all.length === 1 ? 'account' : 'accounts'}${risky ? `, ${risky} at risk` : ''}. Kept on this PC, and nothing is sent by itself`);
    const tools = seen ? [...v.files.map(f => button('btn main', 'Read ' + f.split('\\').pop(), () => act('you-import', f))), ...(all.length ? [button('btn', 'Check for known leaks', () => act('you-leaks', ''))] : []), button('btn', 'Clean the copied link', async () => { if (await act('you-link', '')) say('The link is clean. Paste it where you want'); })] : [];
    const photo = seen ? el('div', 'row', 'Clean a photo before you share it', el('small', '', 'A copy is made without the place, time and camera. Paste its path (Copy as path)'), field('Path of a picture', path, x => { path = x; }), button('quiet', 'Make a clean copy', async () => { if (await act('you-photo', path)) { path = ''; say('The clean copy is beside it'); draw(); } })) : null;
    const search = seen && all.length > 8 ? field('Find an account', find, x => { find = x; fill(); }) : null;
    $('open').replaceChildren(el('div', 'title youpage', 'Your digital profile'), el('div', 'under', under), el('div', 'left cardlist setlist', null, ...[search, list].filter(Boolean)),
      el('div', 'right', null, ...(seen ? v.requests.map(request) : []), ...[photo].filter(Boolean), el('div', 'buttons', null, ...tools)), button('quiet back', 'Back', () => go('area', 'privacy')));
    retry($('open'), !S.hide && error && !v, load);
  }
  return { fill() { if ($('open').querySelector('.youpage') && hidden === S.hide) return; hidden = S.hide; v = null; error = ''; draw(); if (!S.hide) load(); }, again() { if (here() && !S.hide) load(); } };
}
