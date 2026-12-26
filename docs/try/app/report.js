/* Report a problem, and How Duskgrass is doing. A report is made by the helper on this PC and shown whole; it leaves only
   when the person copies it and hands it on. */
export function reporting(kit) {
  const { $, S, el, button, row, flip, post, say, go } = kit;
  const PLACES = { cpu: 'the processor', memory: 'memory', gpu: 'graphics', drive: 'a drive', network: 'a network', online: 'the internet', program: 'a program', mode: 'a mode', notes: 'notes' };
  const draft = { words: '', idea: false, place: '', record: true, hardware: false };
  let text = '', issues = '', turn = 0, later, marking = false, doing = null, asked = 0;
  const here = area => S.view === 'area' && S.area === area, gone = async r => (await r.text?.().catch(() => ''))?.trim() || kit.gone;

  async function preview() {
    const me = ++turn, out = $('open').querySelector('.reporttext'), copy = $('open').querySelector('.reportcopy'), hub = $('open').querySelector('.reporthub');
    if (!out) return;
    text = ''; copy.disabled = hub.disabled = true;
    if (!draft.words.trim()) return out.textContent = 'What you would send is shown here, whole, before anything leaves.';
    const r = await post('report/preview', draft), d = r.ok ? await r.json?.().catch(() => null) : null;
    if (me !== turn || !here('report')) return;
    text = d?.text || ''; issues = d?.issues || issues; copy.disabled = hub.disabled = !text; hub.hidden = !issues; out.textContent = text || await gone(r);
  }
  const soon = () => { clearTimeout(later); later = setTimeout(preview, 250); };
  function fill() {
    if ($('open').querySelector('.reportpage')) return;
    draw();
  }
  function draw() {
    if (!here('report')) return;
    const box = el('textarea', 'reportwords'); box.value = draft.words; box.maxLength = 2000; box.setAttribute('aria-label', 'What happened'); box.placeholder = draft.idea ? 'What would make it better?' : 'What happened, and what did you expect?';
    box.addEventListener('input', () => { draft.words = box.value; soon(); });
    const kind = el('div', 'choices', null, ...[['Problem', false], ['Idea', true]].map(([name, idea]) => { const b = button(draft.idea === idea ? 'on' : '', name, () => { draft.idea = idea; draw(); }); b.setAttribute('aria-pressed', draft.idea === idea); return b; }));
    const where = S.hide ? [] : [draft.place ? row('Pointed at ' + PLACES[draft.place], 'Press to take it off', () => { draft.place = ''; draw(); }) : row('Show where on the PC map', 'Only the kind of part goes in, never its name', () => { marking = true; go('area', 'map'); })];
    const add = (key, title, note) => flip(title, note, draft[key], () => { draft[key] = !draft[key]; draw(); });
    const copy = button('btn main reportcopy', 'Copy the report', () => navigator.clipboard.writeText(text).then(() => say('Copied. Paste it where you send it'), () => say('It could not be copied')));
    /* the page for a new issue opens empty: nothing goes with the address, the person pastes the report there */
    const hub = button('btn reporthub', 'Copy and open GitHub', () => navigator.clipboard.writeText(text).then(async () => { say('Copied. Paste it into the new issue'); const r = await post('do', { what: 'address', name: issues }); if (!r.ok) say(await gone(r)); }, () => say('It could not be copied'))); hub.hidden = !issues;
    $('open').replaceChildren(el('div', 'title reportpage', 'Report a problem'), el('div', 'under', 'Made on this PC. You read it, then send it yourself'),
      el('div', 'left cardlist setlist', null, kind, box, ...where, add('record', 'Add recent faults', 'Places in Duskgrass’s own code, and what was slow'), add('hardware', 'Add your hardware', 'Processor, graphics, memory and screens, by model')),
      el('div', 'right cardlist setlist', null, el('pre', 'reporttext')), el('div', 'awaydo buttons', null, copy, hub), button('quiet back', 'Back', () => go('area', 'settings')));
    preview();
  }

  /* ---------- how Duskgrass is doing ---------- */
  const words = name => name.startsWith('open.') ? name.slice(5) + ' page' : name.startsWith('do.') ? name.slice(3).replaceAll('-', ' ') : ({ 'page.stall': 'the page stood still', 'bar.stall': 'the bar stood still', 'start.page': 'starting', 'bar.switch': 'the bar changing over', 'sheet.ask': 'asking about a table' })[name] || name;
  const span = s => s < 3600 ? Math.max(1, Math.round(s / 60)) + ' min' : s < 172800 ? Math.round(s / 3600) + ' hours' : Math.round(s / 86400) + ' days';
  const ms = n => n < 1000 ? n + ' ms' : (n / 1000).toFixed(1) + ' s';
  async function load() {
    const me = ++asked, r = await fetch('doing').catch(() => null), d = r?.ok ? await r.json().catch(() => null) : null;
    if (me !== asked || !here('doing')) return;
    doing = d; drawDoing(d ? '' : kit.gone);
  }
  function drawDoing(error = '') {
    if (kit.held(drawDoing) || !here('doing')) return;
    const d = doing, rec = d?.record, slow = rec?.times.filter(t => t.slow) || [];
    const head = t => el('h3', 'doinghead', t), none = t => el('div', 'row', t);
    const left = !rec ? [] : [head('What went wrong'), ...(rec.faults.length ? rec.faults.slice(0, 12).map(f => row(words(f.name), f.n + (f.n === 1 ? ' time' : ' times'))) : [none(d.kept ? 'Nothing' : 'Not written down: Timings and errors is off')]),
      head('What was slow'), ...(slow.length ? slow.slice(0, 8).map(t => row(words(t.name), `${t.slow} of ${t.n} slow, longest ${ms(t.maxMs)}`)) : [none('Nothing')])];
    const right = !rec ? [] : [head('Most used'), ...(rec.used.length ? rec.used.slice(0, 8).map(u => row(words(u.name), u.n + (u.n === 1 ? ' time' : ' times'))) : [none('Nothing yet')]),
      head('Now'), row('Running for', span(d.upSeconds)), row('Snags and misses', d.snags ? d.snags + ' on the list' : 'None', () => go('area', 'missed'))];
    if (d?.to) {   // nothing to switch while there is nowhere to send to
      right.push(head('Sharing'), flip('Share how you use it', d.sharing ? 'Weekly counts and times, never names or words' : 'Off. Nothing leaves this PC', d.sharing, async () => { const r = await post('set', { what: 'share-usage', name: d.sharing ? 'off' : 'on' }); if (!r.ok) say(await gone(r)); load(); }));
      right.push(el('pre', 'reporttext', d.sent ? 'Last sent\n' + d.sent : 'Would be sent\n' + d.next));
    }
    $('open').replaceChildren(el('div', 'title doingpage', 'How it’s doing'), el('div', 'under', error || (!rec ? 'Reading…' : `The last ${rec.days} day${rec.days === 1 ? '' : 's'} with a record, kept on this PC`)),
      el('div', 'left cardlist setlist', null, ...left), el('div', 'right cardlist setlist', null, ...right), el('div', 'awaydo buttons', null, button('btn', 'Report a problem', () => go('area', 'report'))), button('quiet back', 'Back', () => go('area', 'settings')));
  }

  return {
    fill, again() { if (here('doing')) load(); },
    doing() { if ($('open').querySelector('.doingpage')) return; doing = null; drawDoing(); load(); },
    /* the map is opened to point at something */
    marking() { const m = marking; marking = false; return m; },
    point(place) { draft.place = PLACES[place] ? place : ''; $('open').querySelector('.reportpage')?.remove(); go('area', 'report'); },
  };
}
