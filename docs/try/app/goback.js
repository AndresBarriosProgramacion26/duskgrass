/* Go back: one place to take back an update or a change made to the PC, or to bring back a file as it was. */
export function goingBack(kit) {
  const { $, S, el, button, post, say, go } = kit;
  let asked = [], files = null, made = null, changed = null, q = '', picked = '', everyday = false, error = '', wait = 0, turn = 0, next = 0, seen = '';
  const here = () => S.view === 'area' && S.area === 'goback' && !S.hide;
  const get = async path => { const r = await fetch(path).catch(() => null); if (!r?.ok) throw Error(r && (await r.text()).trim() || kit.gone); return r.json(); };
  async function load() {
    const me = ++turn, l = await get('filehistory?q=' + encodeURIComponent(q.trim())).catch(e => { error = e.message; return null; });
    if (me !== turn) return; if (l) { files = l; error = ''; } draw();
    asked = await get('asked').catch(() => []); made = await get('updatehistory').catch(() => []); if (me !== turn) return; draw();
    changed = await get('changes?look=1').catch(e => ({ on: true, list: [], error: e.message })); if (me === turn) { seen = JSON.stringify([files, made, changed, asked]); draw(); soon(); }
  }
  function soon() {   // a copy made while the page is open shows by itself; it is drawn anew only when something is different
    clearTimeout(next); next = setTimeout(async () => {
      if (!here()) return; const me = turn, l = await Promise.all([get('filehistory?q=' + encodeURIComponent(q.trim())), get('updatehistory'), get('changes'), get('asked')]).catch(() => null);
      if (me !== turn) return; if (l && JSON.stringify(l) !== seen) { seen = JSON.stringify(l); [files, made, changed, asked] = l; draw(); } soon();
    }, 4000);
  }
  async function act(what, name) { const r = await post('do', { what, name }); if (!r.ok) say((await r.text()).trim() || 'That didn’t happen'); }
  const head = (t, more) => el('h2', '', t, more && el('small', '', more));
  const line = (name, note) => el('div', 'file', null, el('div', 'row', name, note && el('small', '', note)), el('span', ''));
  function row(key, name, note, buttons) {
    const on = picked === key, b = button('open', name, () => { picked = on ? '' : key; draw(); }, el('small', '', note)); b.setAttribute('aria-expanded', on); b.dataset.id = key;
    return el('div', 'file' + (on ? ' at' : ''), null, b, on ? el('div', 'buttons', null, ...buttons()) : el('span', ''));
  }
  const file = (f, at) => row(at + f.folder + f.name, f.name, [f.gone && 'No longer there', f.folder, f.versions[0]?.when].filter(Boolean).join(', '),
    () => f.versions.map(v => button('btn', v.when + ', ' + v.size, () => act('file-back', v.id))));
  function rows() {
    if (!files) return [el('div', 'row', error || 'Reading…')];
    const out = [];
    if (files.stopped && files.last?.length) out.push(head('The PC stopped without shutting down', 'Noted when it started on ' + files.stopped + '. These were saved last before that. Work that was not saved is lost'), ...files.last.map(f => file(f, 'stop ')));
    const done = (asked || []).filter(c => c.what.toLowerCase().includes(q.trim().toLowerCase()));
    const jobs = [...new Set(done.map(c => c.job).filter(Boolean))].map(job => ({ job, list: done.filter(c => c.job === job) })).filter(j => j.list.length > 1);
    if (done.length) out.push(head('Done from the box', 'Until Duskgrass is closed'), ...jobs.map(j => row('j' + j.job, 'All ' + j.list.length + ' changes of one ask', j.list[j.list.length - 1].when, () => [button('btn main', 'Take back all', async () => { const r = await post('asked/undo-job', { job: j.job }); if (!r.ok) return say((await r.text()).trim() || 'That didn’t happen'); const d = await r.json(); say(d.left?.length ? d.done + ' taken back. Left: ' + d.left.join('. ') : 'All taken back'); load(); })])), ...done.map(c => row('a' + c.id, c.what, c.when, () => [button('btn main', 'Undo', async () => { const r = await post('asked/undo', { id: c.id }); if (!r.ok) say((await r.text()).trim() || 'That didn’t happen'); load(); })])));
    const updates = (made || []).filter(c => c.name.toLowerCase().includes(q.trim().toLowerCase()));
    if (updates.length) out.push(head('Updates'), ...updates.map(c => c.back ? row('u' + c.id, c.name, c.what, () => [button('btn main', 'Go back', () => act('go-back', c.id))]) : line(c.name, [c.what, c.noway || 'Nothing to go back to'].join('. '))));
    const found = (changed?.list || []).filter(c => c.name.toLowerCase().includes(q.trim().toLowerCase())), routine = q.trim() ? 0 : found.filter(c => c.routine).length, moved = everyday || !routine ? found : found.filter(c => !c.routine);   // a search looks through all of them
    if (changed && !changed.on) out.push(head('What changed on this PC', 'Noting what changes is switched off in Settings'));
    else if (changed && (found.length || !q.trim())) out.push(head('What changed on this PC', changed.error || (found.length ? '' : 'Nothing has changed since Duskgrass began looking')), ...moved.map(c => c.back ? row('c' + c.id, c.name, [c.what, c.when, c.who].join('. '), () => [button('btn main', c.back, () => act('change-back', c.id))]) : line(c.name, [c.what, c.when, c.who, c.why].filter(Boolean).join('. '))));
    if (routine) { const b = button('btn', everyday ? 'Hide routine changes' : 'Show them', () => { everyday = !everyday; draw(); }); b.dataset.id = 'routine'; out.push(el('div', 'file', null, el('div', 'row', everyday ? 'Routine changes are shown' : routine + (routine === 1 ? ' routine change is hidden' : ' routine changes are hidden'), el('small', '', 'Sound device, power plan and antivirus definitions')), b)); }
    if (files.checks?.length && !q.trim()) out.push(head('You and AI', 'How often you stepped in'), ...files.checks.map(c => line(c)));
    out.push(head('Files', files.on ? files.note : 'Earlier versions are not being kept, so a file that is changed now has no way back from here'));
    out.push(...files.files.map(f => file(f, '')));
    if (files.on && !files.files.length) out.push(line(q ? 'No kept file has that in its name' : 'Nothing is kept yet'));
    return out;
  }
  function draw() {
    if (kit.held(draw)) return;
    if (!here()) return; const o = $('open'), old = o.querySelector('.backlist'), y = old?.scrollTop || 0, key = document.activeElement?.closest('#open') && document.activeElement.dataset.id;
    if (!old) {
      const f = el('input', 'name'); f.placeholder = 'Find a file, a program or a setting'; f.setAttribute('aria-label', f.placeholder); f.addEventListener('input', () => { q = f.value; picked = ''; clearTimeout(wait); wait = setTimeout(load, 250); });
      o.replaceChildren(el('div', 'title', 'Go back'), button('quiet back', 'Back', () => go('area', 'pc')), el('div', 'under'), el('div', 'buttons filetools', null, f, el('span', 'versions')), el('div', 'files backlist'));
      f.focus({ preventScroll: true });
    }
    o.querySelector('.under').textContent = files && error || 'Undo what was done, take back an update or a change, or bring a file back as it was';
    o.querySelector('.versions').replaceChildren(...(files ? [files.on ? button('btn', 'Stop keeping versions', () => act('versions-off', '')) : button('btn main', 'Keep earlier versions of my files', () => act('versions-on', ''))] : []));
    const l = o.querySelector('.backlist'); l.replaceChildren(...rows()); l.scrollTop = y; if (key) [...l.querySelectorAll('.open')].find(b => b.dataset.id === key)?.focus({ preventScroll: true });
  }
  return {
    fill() {
      if (S.hide) { clearTimeout(wait); clearTimeout(next); turn++; files = made = changed = null; q = picked = ''; everyday = false; return $('open').replaceChildren(el('div', 'title', 'Go back'), button('quiet back', 'Back', () => go('area', 'pc')), el('div', 'under', 'Details are hidden')); }
      if ($('open').querySelector('.backlist')) return;
      picked = error = ''; files = made = changed = null; draw(); load();
    },
    again() { if (here()) load(); },
  };
}
