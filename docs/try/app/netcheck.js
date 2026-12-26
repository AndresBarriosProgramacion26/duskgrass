/* The network in plain words: why it is slow, whether it is safe, what uses it, who is on it, and whether a machine can
   be reached. Reading changes nothing. */
export function checking(kit) {
  const { $, S, el, button, row, go, post, say, gone } = kit;
  const act = async what => { const r = await post('do', { what, name: '' }); if (!r.ok) say((await r.text()).trim() || gone); };
  let now = null, error = '', reached = null, to = '', turn = 0;
  const here = () => S.view === 'area' && S.area === 'netcheck' && !S.hide;
  const ask = async url => { const r = await fetch(url).catch(() => null); return r?.ok ? [await r.json(), ''] : [null, (r && (await r.text()).trim()) || gone]; };
  async function load() { const me = ++turn; now = null; error = ''; draw(); const [d, e] = await ask('netcheck'); if (me !== turn) return; now = d; error = e; draw(); }
  async function reach() { if (!to.trim()) return; reached = [{ name: to, note: 'Trying…' }]; draw(); const [d, e] = await ask('netcheck/reach?to=' + encodeURIComponent(to)); reached = d || [{ name: to, note: e, bad: true }]; draw(); }
  const lines = (title, l) => l?.length ? [el('h3', '', title), ...l.map(x => { const r = row(x.name, x.note); if (x.bad) r.querySelector('small')?.classList.add('need'); return r; })] : [];
  function draw() {
    if (kit.held(draw) || !here()) return;
    const box = el('input'); box.className = 'reachbox'; box.placeholder = 'Can I reach… a name or address'; box.setAttribute('aria-label', 'Machine to reach'); box.value = to; box.spellcheck = false;
    box.oninput = () => to = box.value; box.onkeydown = e => { e.stopPropagation(); if (e.key === 'Enter') reach(); if (e.key === 'Escape') go('area', 'pc'); };
    const typing = document.activeElement?.getAttribute?.('aria-label') === 'Machine to reach';
    $('open').replaceChildren(el('div', 'title', 'Network check'), el('div', 'under', error || (now ? 'Read just now' : 'Reading…')),
      el('div', 'left', null, ...lines('Why is it slow?', now?.slow), ...lines('Is this network safe?', now?.safe)),
      el('div', 'right', null, el('div', 'row', null, box), ...lines('Can I reach it?', reached), ...lines('What is using it', now?.using), ...lines('On this network', now && !now.near?.length ? [{ name: 'No other device heard yet', note: 'One shows here once this PC has talked to it' }] : now?.near),
        el('div', 'buttons', null, button('btn main', error ? 'Try again' : 'Check again', load), ...(now?.restart ? [button('btn', 'Restart the network card', () => act('net-restart'))] : []), button('btn', 'Forget looked-up addresses', () => act('net-forget-lookups')))),
      button('quiet back', 'Back', () => go('area', 'pc')));
    if (typing) box.focus({ preventScroll: true });
  }
  return {
    fill() {
      if (S.hide) { turn++; now = reached = null; to = ''; return $('open').replaceChildren(el('div', 'title', 'Network check'), el('div', 'under', 'Details are hidden'), button('quiet back', 'Back', () => go('area', 'pc'))); }
      if ($('open').querySelector('[aria-label="Machine to reach"]')) return; reached = null; load();
    },
  };
}
