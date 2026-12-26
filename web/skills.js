/* Skills made for other AI tools: the ones added here, and the ones found on this PC that could be. */
export function skilled(kit) {
  const { $, S, el, button, post, say, go } = kit;
  let now = null, error = '';
  const here = () => S.view === 'area' && S.area === 'skills' && !S.hide;
  async function ask(what, name) { const r = await post('do', { what, name }).catch(() => null); if (!r?.ok) say((r && (await r.text()).trim()) || kit.gone); await load(); }
  async function load() {
    const r = await fetch('skills').catch(() => null); if (!here()) return;
    error = r?.ok ? '' : (r && (await r.text()).trim()) || kit.gone; now = r?.ok ? await r.json() : null; draw();
  }
  const skill = (s, note, label, run) => { const x = button(label === 'Remove' ? 'quiet' : 'btn', label, run); x.setAttribute('aria-label', label + ' ' + s.name); return el('div', 'row gear', null, el('div', '', s.name, el('small', '', s.about), el('small', '', note)), x); };
  function draw() {
    if (kit.held(draw) || !here()) return; const o = $('open'), ys = [...o.querySelectorAll('.setlist')].map(x => x.scrollTop);
    const added = (now?.added || []).map(s => skill(s, s.changed ? 'The original has changed. The copy you added is still used until you add it again' : 'Start a request with /' + s.name + ' to use it', 'Remove', () => ask('skill-remove', s.name)));
    const found = (now?.found || []).map(s => skill(s, s.dir + (s.runs ? '. Its scripts are never run' : ''), 'Add', () => ask('skill-add', s.dir)));
    o.replaceChildren(el('div', 'title', 'Skills'), button('quiet back', 'Back', () => go('area', 'settings')), el('div', 'under', error || (!now ? 'Reading…' : 'Ways of working made for other AI tools. An added one only shapes an answer')),
      el('div', 'left cardlist setlist', null, el('div', 'row', 'Added'), ...(added.length ? added : [el('div', 'row', 'None yet')])),
      el('div', 'right cardlist setlist', null, el('div', 'row', 'Found on this PC'), ...(found.length ? found : [el('div', 'row', 'No others', el('small', '', now ? 'Put a skill’s folder in ' + now.folder : ''))])));
    o.querySelectorAll('.setlist').forEach((x, i) => { x.scrollTop = ys[i] || 0; });
  }
  return {
    again() { if (here()) load(); },
    fill() {
      if (S.hide) { now = null; return $('open').replaceChildren(el('div', 'title', 'Skills'), button('quiet back', 'Back', () => go('area', 'settings')), el('div', 'under', 'Details are hidden')); }
      now = null; error = ''; draw(); load();
    },
  };
}
