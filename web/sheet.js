/* Asking about a spreadsheet: drop one on Duskgrass, ask in plain words, and see the answer with its working.
   It and the question stay on this PC. */
export function asking(kit) {
  const { $, S, el, button, post, say, go, gone } = kit;
  const reads = name => /\.(csv|tsv|xlsx|xlsm)$/i.test(name);
  let now = null, told = [], typed = '', busy = '', turn = 0;
  const here = () => S.view === 'area' && S.area === 'sheet' && !S.hide;
  const why = async r => (await r.text?.().catch(() => ''))?.trim() || 'That didn’t happen';

  /* one file takes the place of another, and the answers about the last one go with it */
  async function open(name, send) {
    const me = ++turn; busy = 'Reading ' + name + '…'; now = { engine: true }; told = []; typed = ''; go('area', 'sheet'); draw();
    const r = await send().catch(() => null); if (me !== turn) return;
    busy = '';
    if (r?.ok) { now = await r.json(); draw(); here() && $('open').querySelector('.sheetask input')?.focus(); }
    else { say(r ? await why(r) : gone); load(); }
  }
  async function load() {
    const me = ++turn, r = await fetch('sheet').catch(() => null); if (me !== turn) return;
    now = r?.ok ? await r.json() : { engine: true }; if (!r?.ok) say(r ? await why(r) : gone); draw();
  }
  async function ask() {
    const q = typed.trim(); if (!q || busy) return;
    const me = turn; busy = 'Working it out two ways…'; draw();
    const r = await post('sheet/ask', { q }); if (me !== turn) return;
    busy = '';
    if (r.ok) { told.unshift({ q, ...await r.json() }); typed = ''; } else told.unshift({ q, failed: await why(r) });
    draw(); here() && $('open').querySelector('.sheetask input')?.focus();
  }
  const close = () => { turn++; now = { engine: now?.engine }; told = []; typed = busy = ''; post('sheet/close', {}); draw(); };

  const number = c => /^-?\d+(\.\d+)?(e[+-]?\d+)?$/i.test(c);
  const format = new Intl.NumberFormat();
  const digit = new Intl.NumberFormat(undefined, { useGrouping: false });
  const decimal = format.formatToParts(1.1).find(p => p.type === 'decimal').value;
  const pretty = c => {
    if (/ 00:00:00$/.test(c)) return c.slice(0, -9);
    if (!number(c) || /e/i.test(c) || /^-?0\d/.test(c)) return c;
    const [whole, fraction = ''] = c.split('.');
    // Keep the exact digits DuckDB returned, even beyond the safe range of Number.
    const tail = fraction.replace(/0+$/, '');
    const head = format.format(whole === '-0' ? -0 : BigInt(whole));
    return head + (tail ? decimal + tail.replace(/\d/g, n => digit.format(Number(n))) : '');
  };
  /* a figure in doubt is not shown as an answer: why comes first, and the figure only when asked for, small */
  function doubtful(a) {
    return el('div', 'sheetdoubt', null, el('p', 'need', 'No sure answer'), ...a.doubt.map(d => el('p', '', d)),
      button('quiet', a.seen ? 'Hide what it worked out' : 'See what it worked out', () => { a.seen = !a.seen; draw(); }),
      a.seen && el('div', 'unsure', null, el('small', 'quiet', a.other ? 'The first way: ' + a.said : a.said), result({ ...a, doubt: null }),
        a.other && el('small', 'quiet', 'The second way: ' + a.other.said), a.other && result(a.other)));
  }
  function result(a) {
    if (a.failed) return el('p', 'need', a.failed);
    if (a.missing) return el('p', '', 'This file can’t answer that. It records nothing on: ' + a.missing.join('; '));
    if (a.doubt) return doubtful(a);
    if (!a.query) return el('p', '', a.said || 'That cannot be answered from this file');
    if (!a.rows.length) return el('p', '', 'Nothing in the file matches');
    if (a.rows.length === 1 && a.cols.length === 1) return el('div', 'sheetone', null, el('b', '', a.rows[0][0] === '' ? 'Nothing' : pretty(a.rows[0][0])), el('small', '', a.cols[0]));
    const t = el('table'); t.append(el('tr', '', null, ...a.cols.map(c => el('th', '', c))), ...a.rows.map(r => el('tr', '', null, ...r.map(c => el('td', number(c) ? 'n' : '', pretty(c))))));
    return el('div', 'lookin table', null, t, a.more && el('p', 'quiet cut', `Only the first ${a.rows.length} rows are shown`));
  }
  /* what the figure leaves unsaid: a tie, and rows the file calls off */
  const unsaid = a => a.doubt ? [] : [a.tie && el('p', 'working', 'It is a tie, so every one that ties is shown'),
    ...(a.counted ? [el('p', 'working', a.counted), button('quiet', a.less ? 'Hide the figure without them' : 'See it without them', () => { a.less = !a.less; draw(); }),
      a.less && el('div', 'unsure', null, el('small', 'quiet', 'Without them'), result({ ...a, ...a.without, more: a.without.more }))] : [])];
  const answer = a => el('article', 'sheetanswer', null, el('h3', '', a.q), result(a), ...unsaid(a),
    a.query && !a.doubt && el('p', 'working', 'How the AI says it worked this out: ' + a.said),
    ...(a.query ? [button('quiet', a.open ? 'Hide the query' : 'The query that was run', () => { a.open = !a.open; draw(); }), a.open && el('pre', '', a.query)] : []));

  function draw() {
    if (kit.held(draw) || !here() || !now) return; const o = $('open');
    const had = o.contains(document.activeElement) && document.activeElement.matches('.sheetask input');
    const head = [el('div', 'title sheetpage', 'Ask a spreadsheet'), button('quiet back', 'Back', () => go('area', 'drive'))];
    let under, body = [];
    if (!now.engine) {
      under = 'This needs DuckDB, a free program of about 20 MB that reads the spreadsheet on this PC';
      body = [el('div', 'buttons', null, button('btn main', 'Get DuckDB', async () => { say('Looking for it'); const r = await post('do', { what: 'install', name: 'DuckDB.cli' }); if (!r.ok) say(await why(r)); }), button('btn', 'Look again', load))];
    } else if (!now.name) {
      const pick = el('input'); pick.type = 'file'; pick.accept = '.csv,.tsv,.xlsx,.xlsm'; pick.hidden = true; pick.addEventListener('change', () => pick.files[0] && take(pick.files[0]));
      under = busy || 'Drop a CSV or Excel file anywhere here. It stays on this PC';
      body = busy ? [] : [el('div', 'buttons', null, pick, button('btn main', 'Choose a file', () => pick.click()))];
    } else {
      under = `${now.name}, ${format.format(now.rows)} ${now.rows === 1 ? 'row' : 'rows'}`;
      const i = el('input', 'name'); i.value = typed; i.placeholder = 'Ask about it, such as total amount for each month'; i.setAttribute('aria-label', 'Question about the spreadsheet'); i.maxLength = 2000;
      i.addEventListener('input', () => { typed = i.value; });
      i.addEventListener('keydown', e => { e.stopPropagation(); if (e.key === 'Enter') ask(); if (e.key === 'Escape') i.blur(); });
      const answers = el('div', 'sheetbody', null, busy && el('p', 'quiet', busy), ...told.map(answer),
          el('p', 'quiet', 'Columns: ' + now.cols.join(', ')), ...(now.notes || []).map(n => el('p', 'quiet', n)),
          el('p', 'quiet', 'A small AI on this PC writes each query. Two ways have to agree before a figure is shown as the answer, and it can still misread a question. Check the working before you rely on one'));
      answers.addEventListener('click', e => e.stopPropagation());   // a click beside an answer is not a way back
      body = [el('div', 'buttons sheetask', null, i, button('btn main', 'Ask', ask), button('btn', 'Close the file', close)), answers];
    }
    o.replaceChildren(...head, el('div', 'under', under), ...body);
    if (had) o.querySelector('.sheetask input')?.focus({ preventScroll: true });
  }

  function take(file) {
    if (!reads(file.name)) return say('Only CSV, TSV and Excel (.xlsx) files can be asked about');
    if (file.size > 50 << 20) return say('This file is over 50 MB, which is too large for this yet');
    open(file.name, () => fetch('sheet/drop?name=' + encodeURIComponent(file.name), { method: 'POST', headers: { 'X-Field': '1' }, body: file }));
  }
  /* a file dropped anywhere on Duskgrass: without this the window would leave the page to show it */
  const carried = e => e.dataTransfer?.types.includes('Files');
  addEventListener('dragover', e => { if (!carried(e)) return; e.preventDefault(); e.dataTransfer.dropEffect = S.hide ? 'none' : 'copy'; });
  addEventListener('drop', e => { if (!carried(e)) return; e.preventDefault(); if (S.hide) return say('Show details first'); const f = e.dataTransfer.files[0]; if (f) take(f); });

  return {
    reads,
    file: (dir, name) => open(name, () => post('sheet/file', { dir, name })),
    fill() {
      if (S.hide) { turn++; now = null; told = []; typed = busy = ''; return $('open').replaceChildren(el('div', 'title', 'Ask a spreadsheet'), button('quiet back', 'Back', () => go('area', 'drive')), el('div', 'under', 'Details are hidden')); }
      if ($('open').querySelector('.sheetpage')) return; draw(); if (!busy) load();
    },
  };
}
