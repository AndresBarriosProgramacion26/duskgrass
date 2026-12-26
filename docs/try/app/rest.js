/* The rest of the one list, "Waiting on you": what programs sent, what isn't working, and the morning brief. flow.js keeps
   what waits and draws the page; this gives it the other blocks. Windows' own protection comes before everything. */
export function rest(kit) {
  const { $, S, el, button, post, say, go, act, when, written, load: redraw } = kit;
  let sent = { can: true, groups: [] }, out = [], brief = null, reading = false, choosing = '', history = null, looking = false;

  const block = (cls, name, parts) => { const d = el('div', cls, null, ...parts.filter(Boolean)); d.setAttribute('role', 'group'); d.setAttribute('aria-label', name); return d; };
  const buttons = (...l) => el('div', 'buttons', null, ...l.filter(Boolean));

  /* ---------- what programs sent ---------- */
  const group = g => block(g.security ? 'notice security' : g.quiet ? 'notice hushed' : 'notice', g.app || 'A program', [
    el('small', '', [g.app, g.first && 'kept at the top', g.quiet && 'not counted'].filter(Boolean).join(', ')),
    ...g.rows.map(r => el('div', 'said', null, r.title && el('b', '', r.title), r.text && el('p', '', r.text), buttons(el('small', '', (r.ids.length > 1 ? r.ids.length + ' times, ' : '') + when(r.time)), button('quiet', 'Done', () => dropNotice(r.ids))))),
    buttons(g.opens && button('btn', 'Open ' + g.app, () => act('notice', String(g.rows[0].ids[0]), 'Opening ' + g.app)), !g.security && button('btn', 'In an hour', () => ruleNotice('later', g.key)), !g.security && button('quiet', 'Choose', () => { choosing = choosing === g.key ? '' : g.key; redraw(); })),
    choosing === g.key && history?.on && buttons(history.off?.[g.key] === undefined ? button('btn', 'Don’t keep these once cleared', () => setKept('skip ' + g.key)) : button('btn', 'Keep these once cleared', () => setKept('keep ' + g.key))),
    choosing === g.key && buttons(...(g.first || g.quiet ? [button('btn', 'As usual', () => ruleNotice('usual', g.key))] : [button('btn', 'Keep at the top', () => ruleNotice('first', g.key)), button('btn', 'Don’t count these', () => ruleNotice('quiet', g.key))]))]);
  /* what was done shows at once; the next reading from the PC says the same or puts it right */
  function dropNotice(ids) {
    const gone = new Set(ids), groups = (sent.groups || []).map(g => ({ ...g, rows: g.rows.map(r => ({ ...r, ids: r.ids.filter(i => !gone.has(i)) })).filter(r => r.ids.length) })).filter(g => g.rows.length);
    sent = { ...sent, groups, count: groups.filter(g => !g.quiet).reduce((n, g) => n + g.rows.length, 0) }; redraw(); act('notice-done', ids.join(','), '');
  }
  function ruleNotice(what, key) {
    choosing = ''; if (what === 'later') sent = { ...sent, away: (sent.away || 0) + 1, groups: sent.groups.filter(g => g.key !== key), count: sent.count - (sent.groups.find(g => g.key === key && !g.quiet)?.rows.length || 0) };
    redraw(); act('notice-rule', what + ' ' + key, '');
  }

  /* ---------- what was cleared, when the person has asked for that to be kept ---------- */
  async function loadKept() { const r = await fetch('cleared').catch(() => null); if (r?.ok) history = await r.json().catch(() => history); redraw(); }
  async function setKept(words) {
    const r = await post('do', { what: 'cleared', name: words }).catch(() => null);
    if (!r?.ok) say((r && (await r.text()).trim()) || kit.gone); else await loadKept();
  }
  function keptBlock() {
    if (!looking) return null;
    const lines = history?.lines || [], skipped = Object.entries(history?.off || {});
    return block('morning cleared', 'Cleared earlier', [el('h3', '', 'Cleared earlier'),
      el('p', '', !history ? 'Reading…' : history.on ? 'Kept on this PC for 7 days' + (lines.length ? '' : '. Nothing yet') : 'Off. Turn it on to keep what you clear for 7 days, on this PC only'),
      history && buttons(button('btn', history.on ? 'Stop keeping them' : 'Keep cleared notifications', () => setKept(history.on ? 'off' : 'on')), lines.length && button('quiet', 'Clear', () => act('cleared-forget', '', ''))),
      ...skipped.map(([key, name]) => buttons(el('small', '', name + ' is not kept'), button('quiet', 'Keep again', () => setKept('keep ' + key)))),
      ...lines.map(x => el('div', 'said', null, el('small', '', x.app + ', ' + when(x.time)), x.title && el('b', '', x.title), x.text && el('p', '', x.text)))]);
  }

  /* ---------- what isn't working ---------- */
  const since = t => { const d = new Date(t), m = d.getMinutes(), at = (d.getHours() % 12 || 12) + (m ? ':' + String(m).padStart(2, '0') : '') + (d.getHours() < 12 ? ' AM' : ' PM'); return 'Since ' + (d.toDateString() === new Date().toDateString() ? at : d.toLocaleDateString('en-GB', { day: 'numeric', month: 'long' })); };
  async function setAside(f, later) {
    const r = await post('do', { what: 'fault', name: (later ? 'later ' : 'again ') + f.id }).catch(() => null);
    if (!r?.ok) say((r && (await r.text()).trim()) || kit.gone); else { f.later = later; redraw(); }
  }
  const fault = f => block(f.security ? 'notice security fault' : 'notice fault', f.title, [el('b', '', f.title), el('p', '', [f.still, since(f.since)].filter(Boolean).join('. ')),
    buttons(f.area && button('btn', f.fix || 'Show', () => go('area', f.area)), !f.security && button('quiet', f.later ? 'Back on the list' : 'Later', () => setAside(f, !f.later)))]);

  /* ---------- the morning brief ---------- */
  async function readBrief() {
    reading = true; redraw();
    const r = await fetch('brief').catch(() => null); brief = r?.ok ? await r.json().catch(() => null) : { text: '', why: (r && (await r.text()).trim()) || kit.gone }; brief ||= { text: '', why: kit.gone }; redraw();
  }
  function briefBlock() {
    if (!reading) return null;
    const d = brief?.day && Date.parse(brief.day + 'T12:00:00'), n = d && kit.daysFrom(d);
    return block('morning', 'Morning brief', [el('h3', '', 'Morning brief' + (!d ? '' : n === 0 ? ', today' : n === -1 ? ', yesterday' : ', ' + kit.dayName(d))), ...(!brief ? [el('p', '', 'Reading…')] : brief.text ? written(brief.text) : [el('p', '', brief.why), button('btn', 'Try again', readBrief)])]);
  }

  return {
    sent(v) { sent = v; if (looking) loadKept(); }, faults(v) { out = v || []; }, readBrief,
    async load() { loadKept(); const r = await fetch('faults').catch(() => null); if (r?.ok) { out = await r.json().catch(() => out); redraw(); } },
    forget() { brief = history = null; reading = looking = false; choosing = ''; },
    blocks() {
      const groups = sent.groups || [], now = out.filter(f => !f.later), later = out.filter(f => f.later), all = groups.filter(g => !g.security).flatMap(g => g.rows.flatMap(r => r.ids));
      return {
        count: (sent.count || 0) + now.length,
        under: [!sent.can && 'Windows does not let Duskgrass read notifications', sent.played && sent.played + ' came during ' + (sent.during || 'full screen'), sent.away && sent.away + (sent.away === 1 ? ' program' : ' programs') + ' put off'],
        first: [...now.filter(f => f.security).map(fault), ...groups.filter(g => g.security).map(group)],
        broken: now.filter(f => !f.security).map(fault), programs: groups.filter(g => !g.security).map(group), aside: later.map(fault), brief: briefBlock(), kept: keptBlock(),
        foot: [all.length > 1 && button('btn', 'All done', () => dropNotice(all)), sent.away && button('btn', 'Show what was put off', () => ruleNotice('back', 'all')), kit.state().brief && !reading && button('btn', 'Read the morning brief', readBrief), !looking && button('btn', 'Cleared earlier', () => { looking = true; redraw(); loadKept(); }), ...kit.more(), button('quiet', 'Show the Windows list', () => act('notices', 'windows', ''))].filter(Boolean),
      };
    },
  };
}
