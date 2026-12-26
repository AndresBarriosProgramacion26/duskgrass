/* The person's calendars: added by the address each service publishes, read and never written. The address is a secret,
   so it is typed or pasted here, sent once, and never shown again. */
export function diary(kit) {
  const { $, S, el, button, post, say, go, when } = kit;
  let now = null, error = '', busy = false, area = 'personal', asked = 0;
  const here = () => S.view === 'area' && S.area === 'calendars' && !S.hide;
  const reason = async r => (r && (await r.text()).trim()) || kit.gone;
  const box = (label, type) => { const i = el('input', 'name calbox'); i.type = type; i.autocomplete = 'off'; i.spellcheck = false; i.placeholder = label; i.setAttribute('aria-label', label); return i; };
  /* made once, so that what is typed stays while the page is drawn again */
  const address = box('The calendar’s address', 'password'), name = box('A name for it, such as Work', 'text');
  address.maxLength = 2000; name.maxLength = 40;
  for (const i of [address, name]) i.addEventListener('keydown', e => { e.stopPropagation(); if (e.key === 'Enter') add(); });
  async function load() {
    asked = Date.now();
    const r = await fetch('calendars').catch(() => null), bad = r?.ok ? '' : await reason(r), v = r?.ok ? await r.json() : null;
    if (!here()) return;
    error = bad; now = Array.isArray(v) ? v : null; draw();
  }
  async function change(path, body, done) {
    if (busy) return; busy = true; draw();
    const r = await post(path, body); busy = false;
    if (r?.ok) { now = await r.json().catch(() => now); error = ''; done?.(); } else say(await reason(r));
    draw();
  }
  function add() {
    if (!address.value.trim()) return say('Paste the calendar’s address first');
    change('calendars/add', { address: address.value, name: name.value, area }, () => { address.value = name.value = ''; say('Added'); });
  }
  const state = c => c.problem ? c.problem : !c.read ? 'Not read yet' : (c.count === 1 ? '1 thing coming' : c.count + ' things coming') + ', read ' + when(c.read) + (c.left ? '. ' + c.left + ' could not be worked out' : '');
  const HOW = [['Google Calendar', 'On the web: Settings, pick the calendar, Integrate calendar, then copy “Secret address in iCal format”'],
    ['Outlook', 'On the web: Settings, Calendar, Shared calendars, Publish a calendar, then copy the ICS link'],
    ['iCloud', 'In Calendar: share the calendar as a public calendar, then copy its link. Anyone who has that link can read it']];
  function draw() {
    if (!here()) return; const o = $('open'), ys = [...o.querySelectorAll('.setlist')].map(x => x.scrollTop), at = document.activeElement;
    const added = (now || []).map(c => {
      const x = button('quiet', 'Remove', () => change('calendars/remove', { id: c.id }, () => say('Removed. To have it back, add its address again')));
      x.setAttribute('aria-label', 'Remove ' + c.name);
      return el('div', 'row gear', null, el('div', '', c.name, el('small', '', (c.area === 'business' ? 'Business. ' : 'Personal. ') + state(c))), x);
    });
    const pick = el('div', 'choices', null, ...[['personal', 'Personal'], ['business', 'Business']].map(([v, n]) => { const b = button(v === area ? 'on' : '', n, () => { area = v; draw(); }); b.setAttribute('aria-pressed', v === area); return b; }));
    const go_ = button('btn main', busy ? 'Reading…' : 'Add', add); go_.disabled = busy;
    const again = added.length ? button('btn', 'Read again now', () => change('calendars/read', {})) : '';
    o.replaceChildren(el('div', 'title calpage', 'Your calendars'), button('quiet back', 'Back', () => go('area', 'settings')),
      el('div', 'under', error || (!now ? 'Reading…' : 'Read from their published address, never written to. What is on them stays on this PC unless you say to send it')),
      el('div', 'left cardlist setlist', null, el('div', 'row', 'Added'), ...(added.length ? added : [el('div', 'row', 'None yet')]), again),
      el('div', 'right cardlist setlist', null, el('div', 'row', 'Add one', el('small', '', 'Its address is a secret: whoever has it can read the calendar. It is locked to you on this PC')), address, name, pick, go_,
        ...HOW.map(([n, h]) => el('div', 'row', n, el('small', '', h)))));
    o.querySelectorAll('.setlist').forEach((x, i) => { x.scrollTop = ys[i] || 0; });
    if (at === address || at === name) at.focus();
  }
  return {
    fill() {   // runs again and again while the page is up
      if (S.hide) { address.value = ''; now = null; return $('open').replaceChildren(el('div', 'title', 'Your calendars'), button('quiet back', 'Back', () => go('area', 'settings')), el('div', 'under', 'Details are hidden')); }
      if (!$('open').querySelector('.calpage')) { address.value = name.value = ''; now = null; error = ''; draw(); load(); } else if (Date.now() - asked > 5000) load();
    },
  };
}
