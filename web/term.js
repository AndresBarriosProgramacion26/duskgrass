'use strict';
/* A terminal inside Duskgrass, for this PC and for the person's own server. The helper runs the shell; this draws it.
   The drawing library is fetched only when the page is first opened. */
let lib = null;
const style = () => { if (document.getElementById('xtermcss')) return; const l = document.createElement('link'); l.id = 'xtermcss'; l.rel = 'stylesheet'; l.href = 'vendor/xterm.css'; document.head.append(l); };
const load = () => lib ||= (style(), Promise.all([import('./vendor/xterm.js'), import('./vendor/xterm-fit.js')]));

export function terminals(kit) {
  const { $, S, el, button, post, say, gone } = kit;
  let box = null, bar = null, screen = null, term = null, fit = null, stream = null, at = 0, list = [], server = false, starting = false, waiting = null, queue = Promise.resolve(), typed = '';
  const on = () => S.view === 'area' && S.area === 'terminal' && !S.hide;
  const tell = async job => { const r = await post('term', job); if (!r.ok) say((await r.text()).trim() || 'That didn’t happen'); return r.ok ? r.json() : null; };

  // keys go in the order they were pressed: one message at a time, with what piled up meanwhile
  function type(id, data) {
    if (typed) { typed += data; return; }
    typed = data;
    queue = queue.then(async () => { while (typed) { const part = typed.slice(0, 16000); await tell({ what: 'type', id, data: part }); typed = typed.slice(part.length); } }).catch(() => { typed = ''; });
  }
  function stop() { stream?.close(); stream = null; term?.dispose(); term = fit = null; at = 0; typed = ''; screen?.replaceChildren(); }
  function size() { if (!term || !screen.offsetWidth) return; fit.fit(); tell({ what: 'size', id: at, cols: term.cols, rows: term.rows }); }

  async function show(id) {
    if (at === id && term) return;
    stop(); at = id; drawBar();
    const [{ Terminal }, { FitAddon }] = await load(); if (at !== id || !on()) return;
    term = new Terminal({ fontFamily: '"Cascadia Mono",Consolas,monospace', fontSize: 15, lineHeight: 1.15, cursorBlink: false, scrollback: 3000, allowTransparency: false,
      theme: { background: '#12060a', foreground: '#e3d7db', cursor: '#d6605a', selectionBackground: 'rgba(168,31,36,.55)', black: '#2a1519', red: '#e06c64', green: '#a9c288', yellow: '#e3c07c', blue: '#8fa9d8', magenta: '#c79ac6', cyan: '#88c0c0', white: '#e3d7db', brightBlack: '#7d6a70', brightWhite: '#f8f2f4' } });
    fit = new FitAddon(); term.loadAddon(fit);
    // Ctrl+V pastes and Ctrl+C copies when something is chosen; otherwise the shell gets them
    term.attachCustomKeyEventHandler(e => !(e.ctrlKey && (e.key === 'v' || e.key === 'V' || e.key.toLowerCase() === 'c' && term.hasSelection())));
    term.open(screen); term.onData(d => type(id, d)); size(); term.focus();
    let got = false;
    stream = new EventSource('term/out?id=' + id);
    stream.onopen = () => { if (got) term?.reset(); got = true; };   // it sends everything again
    stream.onmessage = e => term?.write(Uint8Array.from(atob(e.data), c => c.charCodeAt(0)));
    stream.addEventListener('end', () => { stream.close(); term?.write('\r\n\x1b[90mThe shell has ended.\x1b[0m\r\n'); });
  }

  async function open(where, dir = '') {
    if (starting) return; starting = true;
    const d = await tell({ what: 'open', where, dir, cols: term?.cols || 120, rows: term?.rows || 30 }); starting = false;
    if (d) { await read(); if (on()) show(d.id); } else drawEmpty();
  }
  async function read() { const r = await fetch('term').catch(() => null); if (!r?.ok) return (r && (await r.text()).trim()) || gone; const d = await r.json(); list = d.list; server = d.server; drawBar(); return ''; }
  // a list that can't be read says why, where the terminal would be, and offers to try again
  async function enter() {
    const why = await read(); if (!on()) return;
    if (why) return screen.replaceChildren(el('div', 'lookempty', null, el('p', '', why), button('btn', 'Try again', enter)));
    screen.replaceChildren();
    const want = waiting; waiting = null;
    if (want) return open(...want);
    if (list.length) show(list.some(t => t.id === at) ? at : list.at(-1).id); else open('here');
  }
  async function close() { const id = at; stop(); await tell({ what: 'close', id }); await read(); if (list.length && on()) show(list.at(-1).id); else drawEmpty(); }
  const drawEmpty = () => { if (!list.length) screen.replaceChildren(el('div', 'lookempty', null, el('p', '', 'No terminal is open'))); };
  function drawBar() {
    if (!bar) return;
    bar.replaceChildren(...list.map((t, i) => { const b = button(t.id === at ? 'btn main' : 'btn', t.title + (list.filter(x => x.title === t.title).length > 1 ? ' ' + (i + 1) : ''), () => show(t.id)); b.setAttribute('aria-pressed', t.id === at); return b; }),
      button('quiet', 'New here', () => open('here')), ...(server ? [button('quiet', 'New on the server', () => open('server'))] : []), ...(at ? [button('quiet', 'Close this one', close)] : []));
  }

  function build() {
    bar = el('div', 'termbar buttons'); screen = el('div', 'termscreen'); box = el('div', 'termbox', null, bar, screen);
    // what is typed here is the shell's: the page's own keys stay out of it
    box.addEventListener('keydown', e => e.stopPropagation()); box.addEventListener('click', e => e.stopPropagation());
    new ResizeObserver(() => size()).observe(screen);
  }

  return {
    async fill() {
      if (!box) build();
      if (S.hide) { $('open').replaceChildren(el('div', 'title', 'Terminal'), el('div', 'under', 'Details are hidden'), button('quiet back', 'Back', kit.back)); return; }
      if (box.parentNode === $('open')) return;   // a new reading of the page leaves it alone
      $('open').replaceChildren(el('div', 'title', 'Terminal'), box, button('quiet back', 'Back', kit.back));
      await load(); await enter();
    },
    // asked from another page: a terminal there, or on the server
    start(where, dir) { waiting = [where, dir]; if (box) box.remove(); kit.go('area', 'terminal'); },
    paint() { if (!on() && (stream || term)) stop(); if (!on() && box) box.remove(); },
  };
}
