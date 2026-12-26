/* Programs that run behind Duskgrass with no window of their own, and what each one says, in Duskgrass's look. */
export function behind(kit) {
  const { $, S, el, button, row, post, say, go } = kit;
  let id = '', list = null, card = null, error = '', turn = 0, busy = false, hid = false;
  const here = a => S.view === 'area' && S.area === a;
  const read = async url => { const r = await fetch(url).catch(() => null), d = r?.ok ? await r.json() : null; return { d, why: d ? '' : (r && (await r.text()).trim()) || kit.gone }; };
  async function load() {
    const me = ++turn, area = S.area, { d, why } = await read(area === 'program' ? 'program?do=' + encodeURIComponent(id) : 'program');
    if (me !== turn) return; area === 'program' ? card = d : list = d?.list ?? null; error = why; draw();
  }
  const open = what => { if (id !== what) card = null, error = ''; id = what; if (!here('program')) return go('area', 'program'); draw(); load(); };
  async function press(b) {
    if (b.reads) return open(b.do);
    if (busy) return; busy = true; const r = await post('do', { what: b.do, name: b.name || '' }); busy = false;
    if (!r.ok) say((await r.text()).trim() || 'That didn’t happen'); else setTimeout(load, 300);   // a player needs a moment to be on the next song
  }
  const press1 = b => button(b.do.endsWith('-connect') ? 'btn main' : 'btn', b.label, () => press(b));
  function draw() {
    if (kit.held(draw) || !here('program') && !here('behind')) return;
    const one = here('program'), shown = S.hide ? null : one ? card : list;
    const title = one ? shown?.program || 'Behind Duskgrass' : 'Behind Duskgrass';
    const under = S.hide ? 'Details are hidden' : error || (!shown ? 'Reading…' : one ? [card.title, card.note].filter(Boolean).join(' · ') : 'Programs that work for Duskgrass with no window of their own');
    const rows = !shown ? [] : one ? card.rows.map(r => el('div', 'row', r.name, el('small', '', r.detail || ''), r.buttons && el('div', 'buttons', null, ...r.buttons.map(press1))))
      : list.map(p => p.here ? row(p.name, p.running ? p.about + ' · running now' : p.about, () => open(p.do)) : el('div', 'row', p.name, el('small', '', p.about + ' · not on this PC')));
    const under2 = !S.hide && one ? [...(card?.buttons || []).map(press1), button('btn', 'Look again', load)] : [];
    $('open').replaceChildren(el('div', one ? 'title programpage' : 'title behindpage', title), el('div', 'under', under), el('div', 'left cardlist setlist', null, ...rows), el('div', 'awaydo buttons', null, ...under2), button('quiet back', 'Back', () => go('area', one ? 'behind' : 'pc')));
  }
  return {
    open,   // from the box or an AI: show this card
    list() { if ($('open').querySelector('.behindpage') && list && hid === S.hide) return; hid = S.hide; list = null; error = ''; draw(); load(); },
    fill() { if ($('open').querySelector('.programpage') && card && hid === S.hide) return; hid = S.hide; error = ''; draw(); load(); },
    again() { if (!S.hide && (here('program') || here('behind'))) load(); },
  };
}
