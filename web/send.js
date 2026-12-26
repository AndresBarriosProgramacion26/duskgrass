/* Send this to…: the phones, PCs and printers for what was chosen, and receiving from them. */
export function sharing(kit) {
  const { $, S, el, button, post, say, go } = kit;
  let timer = 0, seen = '';
  const here = () => S.view === 'area' && S.area === 'send' && !S.hide;
  async function act(what, name = '') { const r = await post('do', { what, name }).catch(() => null); if (!r?.ok) say((r && (await r.text()).trim()) || kit.gone); load(); }
  async function load() {
    clearTimeout(timer); if (!here()) return; const r = await fetch('send').catch(() => null), now = r?.ok ? await r.json() : null; if (!here()) return;
    const s = JSON.stringify(now); if (s !== seen || !$('open').querySelector('.sendpage')) { if (!(now && kit.held(load))) { seen = s; draw(now); } }
    clearTimeout(timer); timer = setTimeout(load, 1500);
  }
  const head = () => [el('div', 'title sendpage', 'Send this to'), button('quiet back', 'Back', () => go('area', 'drive'))];
  function draw(now) {
    const o = $('open'), key = document.activeElement?.closest('#open') && document.activeElement.dataset.key;
    if (!now) return o.replaceChildren(...head(), el('div', 'under', kit.gone));
    const has = now.names.length || now.text, what = now.text ? '“' + now.text + '”' : now.names.length === 1 ? now.names[0] : now.names.length + ' files';
    const row = (k, title, detail, run) => { const b = kit.row(title, detail, run); b.dataset.key = k; return b; };
    const note = t => el('div', 'row', t), left = [], right = [];
    if (has) {
      left.push(el('h3', '', 'Phones and PCs'), ...now.devices.map(d => row('d' + d.id, d.name, d.kind === 'phone' ? 'Phone' : 'Computer', () => act('send-to', d.id))),
        note(now.looking ? 'Looking…' : now.devices.length ? 'Not there? Open LocalSend on it' : 'None found. Open LocalSend on the phone or PC'));
      if (!now.looking) left.push(row('look', 'Look again', '', () => act('send-look')));
      if (now.path) left.push(row('code', 'A phone without the app', 'Shows a code its camera opens', () => act('phone-send', now.path)));
      right.push(el('h3', '', 'Printers'), ...now.printers.map(p => row('p' + p, p, p === now.usual ? 'Your usual printer' : '', () => act('send-print', p))));
      if (!now.printers.length) right.push(note('Windows lists no printer'));
      if (now.path) right.push(el('h3', '', 'This PC'), row('open', 'Another program', 'Windows asks which one', () => act('send-open')));
    }
    right.push(el('h3', '', 'To this PC'));
    if (now.until) right.push(note('Receiving until ' + new Date(now.until).toLocaleTimeString('en-US', { hour: 'numeric', minute: '2-digit' }) + '. In LocalSend there, pick Duskgrass'), row('off', 'Stop receiving', '', () => act('receive-off')));
    else right.push(row('on', 'Receive', 'From a phone or PC, for 10 minutes', () => act('receive-on')));
    right.push(...now.got.slice().reverse().map((g, i) => g.text ? note(g.from + ': ' + g.text) : row('g' + i, g.name, 'From ' + g.from, () => kit.showFile(g.path))));
    right.push(...Object.entries(now.known).map(([id, name]) => row('k' + id, 'Forget ' + name, 'It will ask again', () => act('receive-forget', id))));
    o.replaceChildren(...head(), el('div', 'under', now.status || (has ? what : 'Choose files on the Files page, or something on the Copied page, to send')), el('div', 'left sendcol', null, ...left), el('div', 'right sendcol', null, ...right));
    if (key) [...o.querySelectorAll('[data-key]')].find(b => b.dataset.key === key)?.focus({ preventScroll: true });
  }
  return {
    fill() { if (S.hide) { clearTimeout(timer); seen = ''; return $('open').replaceChildren(...head(), el('div', 'under', 'Details are hidden')); } if (!$('open').querySelector('.sendpage')) { seen = ''; load(); } },
    news() { if (here()) load(); },
  };
}
