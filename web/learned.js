/* What Duskgrass has learned: all of it, each thing with a way to take it back. */
import { retry } from './states.js';
export function learning(kit) {
  const { $, S, el, button, post, say, go } = kit;
  let data = null, error = '', turn = 0, hidden = false;
  const here = () => S.view === 'area' && S.area === 'learned';
  async function load() {
    const me = ++turn, r = await fetch('learned').catch(() => null), d = r?.ok ? await r.json() : null, why = d ? '' : (r && (await r.text()).trim()) || kit.gone;
    if (me !== turn) return; data = d; error = why; draw();
  }
  async function tell(path, body) { const r = await post(path, body); if (!r.ok) say((await r.text()).trim() || 'That didn’t happen'); load(); }
  const row = (name, note, press, act) => { const e = el('div', 'row', name, el('small', '', note)); if (act) e.append(button('quiet', press, act)); return e; };
  function draw() {
    if (kit.held(draw) || !here()) return;
    const d = S.hide ? null : data, means = w => [w, ...(w.then || [])].map(k => kit.thing(k).name).join(', then ');
    const off = (w, id) => { if (!w.on) id.append(button('quiet', 'Use it', () => tell('learned/use', { name: w.id || '=' + w.said }))); return id; };
    const words = d ? [...d.functions.map(f => off(f, row('“' + [f.before, '…', f.after].join(' ').trim() + '”', (f.what === 'app' ? 'Any program' : f.what === 'mode' ? 'Any mode' : 'Any game') + (f.on ? '. No AI needed' : '. Off until you say yes') + '. Made from ' + f.from.join(', '), 'Remove', () => tell('learned/remove', { name: f.id })))),
      ...d.words.map(w => off(w, row('“' + w.said + '”', 'Means ' + means(w) + (w.on ? '. No AI needed' : '. Off until you say yes'), 'Forget', () => tell('learned/forget', { name: w.said }))))] : [];
    const jobs = d ? (d.jobs || []).map(j => row('“' + j.name + '”', 'Saved job: ' + j.does + '. No AI needed', 'Forget', () => tell('learned/job/forget', { name: j.name }))) : [];
    const usual = d ? d.usual.map(k => row(kit.thing(k).name, 'Likely next', 'Don’t offer', () => tell('learned/never', k))) : [];
    const r = d?.record, record = !r?.offered ? 'Offers start once something has been done twice' : `What you did next was offered ${r.right} of the last ${r.offered} times` + (d.usual.length || r.right * 4 >= r.offered ? '' : ', so it has stopped offering for now');
    const under = S.hide ? 'Details are hidden' : error || (!d ? 'Reading…' : !d.on ? 'Learning is off. Turn it on in Settings' : (d.saved ? `${d.saved} ${d.saved === 1 ? 'thing' : 'things'} done without the AI. ` : '') + 'Kept on this PC, and sent nowhere');
    $('open').replaceChildren(el('div', 'title learnedpage', 'What it has learned'), el('div', 'under', under), el('div', 'left cardlist setlist', null, ...(d ? [el('p', '', record), ...usual] : [])), el('div', 'right cardlist setlist', null, ...jobs, ...words), el('div', 'awaydo buttons', null, ...(!S.hide && (d || error) ? [button('btn', 'Forget it all', () => tell('learned/clear', {}))] : [])), button('quiet back', 'Back', () => go('area', 'settings')));
    retry($('open'), !S.hide && error && !data, load);
  }
  return { fill() { if ($('open').querySelector('.learnedpage') && hidden === S.hide) return; hidden = S.hide; data = null; error = ''; draw(); if (!S.hide) load(); }, again() { if (here() && !S.hide) load(); } };
}
