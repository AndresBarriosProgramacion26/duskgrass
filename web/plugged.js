/* The AIs that are let in, each with a Stop, and what AIs did. The helper says whether that list was changed by something else. */
import { retry } from './states.js';
export function plugged(kit) {
  const { $, S, el, button, post, say, go } = kit;
  let d = null, error = '', turn = 0, hidden = false;
  const here = () => S.view === 'area' && S.area === 'ais', time = t => new Date(t).toLocaleTimeString('en-GB', { hour: '2-digit', minute: '2-digit' }), day = t => new Date(t).toLocaleDateString('en-GB', { day: 'numeric', month: 'short' });
  async function load() {
    const me = ++turn, r = await fetch('ais').catch(() => null), v = r?.ok ? await r.json() : null, why = v ? '' : (r && (await r.text()).trim()) || kit.gone;
    if (me !== turn) return; d = v; error = why; draw();
  }
  const send = async (path, body) => { const r = await post(path, body); if (!r.ok) say((await r.text()).trim() || 'That did not work'); load(); };
  function draw() {
    if (kit.held(draw) || !here()) return;
    const now = S.hide || !d ? [] : d.let.map(a => { const r = el('div', 'row', a.name, el('small', '', 'Let in until ' + time(a.until))), b = button('btn', 'Stop', () => send('ais/stop', { name: a.name })); b.setAttribute('aria-label', 'Stop ' + a.name); r.append(b); return r; });
    const did = S.hide || !d ? [] : d.did.map(e => el('div', 'row', e.who + (e.what ? ' · ' + e.what : ''), el('small', '', [day(e.at), time(e.at), e.how].join(' · '))));
    const under = S.hide ? 'Details are hidden' : error || (!d ? 'Reading…' : !d.whole ? 'The list of what AIs did was changed outside Duskgrass' : 'Kept on this PC. It says who and which tool, never what was asked or found');
    const none = text => el('div', 'row quiet', text);
    const y = $('open').querySelector('.aidid')?.scrollTop || 0;
    $('open').replaceChildren(el('div', 'title aipage', 'AI access'), el('div', 'under' + (d && !d.whole && !S.hide ? ' need' : ''), under), el('div', 'left cardlist setlist', null, ...(d && !S.hide && !now.length ? [none('No AI is let in')] : now)), el('div', 'right cardlist setlist aidid', null, ...(d && !S.hide && !did.length ? [none('Nothing yet')] : did)), el('div', 'awaydo buttons', null, ...(did.length || (d && !d.whole && !S.hide) ? [button('btn', 'Clear the list', () => send('ais/clear', {}))] : [])), button('quiet back', 'Back', () => go('area', 'settings')));
    retry($('open'), !S.hide && error && !d, load);
    $('open').querySelector('.aidid').scrollTop = y;
  }
  return { fill() { if ($('open').querySelector('.aipage') && hidden === S.hide) return; hidden = S.hide; d = null; error = ''; draw(); if (!S.hide) load(); }, again() { if (here() && !S.hide) load(); } };
}
