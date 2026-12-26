/* The snags the person noted and what was asked for and could not be done: one list, kept on this PC. */
import { retry } from './states.js';
export function lacking(kit) {
  const { $, S, el, button, post, say, go } = kit;
  let list = null, error = '', turn = 0, hidden = false;
  const here = () => S.view === 'area' && S.area === 'missed', day = t => new Date(t).toLocaleDateString('en-GB', { day: 'numeric', month: 'short' });
  async function load() {
    const me = ++turn, r = await fetch('missed').catch(() => null), d = r?.ok ? await r.json() : null, why = d ? '' : (r && (await r.text()).trim()) || kit.gone;
    if (me !== turn) return; list = d?.list ?? null; error = why; draw();
  }
  async function clear() { const r = await post('missed/clear', {}); if (!r.ok) say((await r.text()).trim() || 'That didn’t happen'); }
  async function drop(e) { const r = await post('missed/drop', { name: e.asked }); if (!r.ok) say((await r.text()).trim() || 'That didn’t happen'); load(); }
  const copy = () => navigator.clipboard.writeText(list.map(e => (e.snag ? 'Snag: ' : 'Could not: ') + e.asked + (e.why ? ' (' + e.why + ')' : '')).join('\n')).then(() => say('Copied'), () => say('It could not be copied'));
  function draw() {
    if (kit.held(draw) || !here()) return;
    const rows = S.hide || !list ? [] : list.map(e => { const r = el('div', 'row', e.asked, el('small', '', [e.snag && 'Snag', day(e.at), e.why].filter(Boolean).join(' · '))); r.append(button('quiet', e.snag ? 'Done with it' : 'Drop', () => drop(e))); return r; });
    const under = S.hide ? 'Details are hidden' : error || (!list ? 'Reading…' : list.length ? 'Kept on this PC, and sent nowhere. Requests go after 30 days, snags stay' : 'Nothing yet. Type “snag:” and what bothers you into the box');
    $('open').replaceChildren(el('div', 'title missedpage', 'Snags and misses'), el('div', 'under', under), el('div', 'left cardlist setlist', null, ...rows), el('div', 'awaydo buttons', null, ...(rows.length ? [button('btn', 'Copy the list', copy)] : []), ...(rows.length || (error && !S.hide) ? [button('btn', 'Clear the list', clear)] : [])), button('quiet back', 'Back', () => go('area', 'settings')));
    retry($('open'), !S.hide && error && !list, load);
  }
  return { fill() { if ($('open').querySelector('.missedpage') && hidden === S.hide) return; hidden = S.hide; list = null; error = ''; draw(); if (!S.hide) load(); }, again() { if (here() && !S.hide) load(); } };
}
