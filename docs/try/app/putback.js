/* What Duskgrass changed on this PC, each with its way back, and what has none. */
export function puttingBack(kit) {
  const { $, S, el, button, post, say, go } = kit;
  let now = null, error = '', turn = 0;
  const here = () => S.view === 'area' && S.area === 'putback', reason = async r => (r && (await r.text()).trim()) || kit.gone;
  async function load() { const me = ++turn, r = await fetch('putback').catch(() => null), bad = r?.ok ? '' : await reason(r), v = r?.ok ? await r.json() : null; if (me !== turn || !here()) return; error = bad; now = v; draw(); }
  const again = () => { for (const ms of [300, 3000]) setTimeout(() => here() && load(), ms); };
  function draw() {
    if (kit.held(draw) || !here()) return;
    const top = [el('div', 'title putbackpage', 'Changes to this PC'), button('quiet back', 'Back', () => go('area', 'settings'))];
    if (!now) return $('open').replaceChildren(...top, el('div', 'under', error || 'Reading…'), ...(error ? [el('div', 'left', null, button('btn', 'Try again', () => { error = ''; draw(); load(); }))] : []));
    const rows = now.list.map(c => { const b = button('btn', c.button, async () => { const r = await post('putback', { id: c.id }); if (!r.ok) say(await reason(r)); again(); }); b.setAttribute('aria-label', `${c.button}: ${c.title}`);
      return el('div', 'row', c.title, el('small', '', c.now + (c.removal ? '' : '. Removing Duskgrass leaves this as it is')), el('div', 'buttons', null, b)); });
    const left = rows.length ? rows : [el('div', 'row', 'Nothing to take back', el('small', '', 'Duskgrass has not changed how Windows is set up'))];
    const right = [el('div', 'row', 'No button takes these back', el('small', '', 'So that nobody counts on one')), ...now.not.map(t => el('div', 'row', null, el('small', '', t))), ...(now.unsure || []).map(t => el('div', 'row need', t))];
    $('open').replaceChildren(...top, el('div', 'under', rows.length ? `${rows.length} ${rows.length === 1 ? 'thing is' : 'things are'} different. Each can go back` : 'Read from how this PC is now'), el('div', 'left cardlist setlist', null, ...left), el('div', 'right cardlist setlist', null, ...right));
  }
  return { fill() { if (S.hide) { turn++; now = null; return $('open').replaceChildren(el('div', 'title', 'Changes to this PC'), button('quiet back', 'Back', () => go('area', 'settings')), el('div', 'under', 'Details are hidden')); } if (!$('open').querySelector('.putbackpage')) { now = null; error = ''; draw(); load(); } }, again() { if (here()) again(); } };
}
