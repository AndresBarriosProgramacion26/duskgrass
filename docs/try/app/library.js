/* The Library: the games Steam has here and the installed programs, on shelves. Hiding only leaves a thing off the page.
   A game has a Details page, where its missing details can be filled in from the lookup, each with where it is from, and
   taken out again. */
export function shelving(kit) {
  const { $, S, el, button, post, say, go, gone } = kit;
  const MOST_ON = 6;
  let data = null, error = '', tab = 'all', typed = '', turn = 0;
  let found = {}, waiting = 0, asked = 0, picked = '', seen = 0, since = 0;   // what the lookup gave, and the game whose details are open
  const FIELDS = [['year', 'Came out'], ['developer', 'Made by'], ['publisher', 'Published by'], ['genre', 'Kind'], ['series', 'Series']], SLOW = 90000;
  const options = () => S.state?.options || {}, filled = key => data.filled?.includes(key);
  const here = () => S.view === 'area' && S.area === 'library' && !S.hide, why = async r => (r && (await r.text()).trim()) || gone;
  const count = (n, one) => `${n} ${n === 1 ? one : one + 's'}`;
  const words = () => error || (!data ? 'Reading…' : [data.games.length && count(data.games.length, 'game'), data.apps.length && count(data.apps.length, 'app')].filter(Boolean).join(' and ') || 'Games and apps on this PC');
  const tidy = n => n.replace(/^Tom Clancy's /, '').replace(/[®™]/g, '');
  async function load() { const me = ++turn, r = await fetch('library').catch(() => null); if (me !== turn || !here()) return; error = r?.ok ? '' : await why(r); if (r?.ok) data = await r.json(); draw(); look(); }
  const again = () => { error = ''; draw(); load(); };
  // what the person had filled in is asked for again from what is kept on this PC; only what is not there goes out
  async function look() {
    const me = ++asked; seen = options().arrived || 0;
    const items = options().details && data?.filled?.length ? data.filled.map(key => ({ key, kind: 'game', have: { steam: key.slice(5) } })) : [];
    if (!items.length) { found = {}; waiting = 0; return fillShelves(); }
    const r = await post('details', { items }).catch(() => null);
    if (me !== asked || !here()) return;
    if (!r?.ok) return say(await why(r));
    const a = await r.json(); found = a.found || {}; waiting = a.waiting || 0; fillShelves();
  }
  async function fillIn(x) {
    if (!options().details) {   // the button says what goes out, so pressing it is the yes
      const r = await post('set', { what: 'details', name: 'on' }).catch(() => null); if (!r?.ok) return say(await why(r));
      if (S.state) S.state.options = { ...options(), details: true };
    }
    const r = await keep('fill', x.key); if (!r?.ok) return say(await why(r));
    if (!filled(x.key)) (data.filled ||= []).push(x.key);
    since = Date.now(); setTimeout(() => here() && picked === x.key && fillShelves(), SLOW);
    fillShelves(); look();
  }
  async function undo(x) {
    const r = await keep('unfill', x.key); if (!r?.ok) return say(await why(r));
    data.filled = data.filled.filter(k => k !== x.key); delete found[x.key]; asked++; say(`The details are out of ${x.name} again`); look();
  }
  const source = async link => { const r = await post('details/source', { link }).catch(() => null); if (!r?.ok) say(await why(r)); };
  const openDetails = x => { picked = x.key; since = 0; fillShelves(); $('open').querySelector('.libshelves').scrollTop = 0; };
  function detail(x) {
    const got = found[x.key]?.fields || {}, rows = FIELDS.filter(([k]) => got[k]).map(([k, name]) => {
      const from = button('quiet', got[k].source, () => source(got[k].link)); from.setAttribute('aria-label', `Where "${name}" is from: ${got[k].source}`); from.dataset.key = 'from' + k;
      return el('div', 'row gear', null, el('div', '', got[k].value, el('small', '', name)), from);
    });
    const back = button('btn', 'Back to the shelves', () => { picked = ''; fillShelves(); }), act = [back]; back.dataset.key = 'shelves';
    let note = '';
    if (!filled(x.key)) {
      const b = button('btn main', options().details ? 'Fill in missing details' : 'Turn on lookups and fill in', () => fillIn(x)); b.dataset.key = 'fill'; act.unshift(b);
      note = 'Sends this game’s Steam number to Wikidata, a public database. Nothing else';
    } else {
      const b = button('btn', 'Undo', () => undo(x)); b.dataset.key = 'undo'; act.unshift(b);
      if (!options().details) note = 'Lookups are switched off in Settings';
      else if (!rows.length) note = waiting ? (Date.now() - since < SLOW ? 'Looking it up…' : 'Wikidata has not answered. Open this again later') : 'Nothing sure was found, so nothing was filled in';
    }
    return [el('h3', '', x.name), el('div', 'libdetail', null, ...rows, note && el('p', 'quiet', note), el('div', 'buttons libact', null, ...act))];
  }
  const keep = (what, key) => post('library', { what, key }).catch(() => null);
  async function open(x) {
    say('Opening ' + x.name); const r = await post('do', { what: x.kind, name: x.id }).catch(() => null);
    if (!r?.ok) return say(await why(r));
    await keep('opened', x.key); load();
  }
  async function hide(x, off) { const r = await keep(off ? 'hide' : 'show', x.key); if (!r?.ok) return say(await why(r)); say(off ? `${x.name} is off the Library. It stays installed` : `${x.name} is back`); load(); }
  const things = () => {
    const at = k => data.opened[k] || 0, vpn = S.state?.privacy?.vpn;
    const games = data.games.map(g => ({ kind: 'game', id: g.id, key: 'game:' + g.id, name: tidy(g.name), cover: g.cover, at: Math.max(g.played || 0, at('game:' + g.id)), note: g.id === '359550' && vpn ? 'Turn your VPN off first' : 'Steam' }));
    const apps = data.apps.map(a => ({ kind: 'app', id: a, key: 'app:' + a, name: a, at: at('app:' + a), note: 'App' }));
    return [...games.sort((a, b) => a.name.localeCompare(b.name)), ...apps];
  };
  function tile(x, off, shelf) {
    const art = x.kind === 'app' || x.cover ? el('img', 'art') : el('span', 'art');
    if (art.tagName === 'IMG') { art.alt = ''; art.loading = 'lazy'; art.src = x.kind === 'game' ? 'library/cover?id=' + x.id : 'appicon?name=' + encodeURIComponent(x.id); art.addEventListener('error', () => { art.style.visibility = 'hidden'; }); }
    const b = button('open', null, () => open(x), art, el('b', '', x.name), el('small', '', x.note)); b.title = x.name; b.dataset.key = shelf + x.key;
    const more = x.kind === 'game' ? button('put more', 'Details', () => openDetails(x)) : null; if (more) { more.setAttribute('aria-label', 'Details of ' + x.name); more.dataset.key = shelf + 'more' + x.key; }
    const put = button('put', off ? 'Put back' : 'Hide', () => hide(x, !off)); put.setAttribute('aria-label', (off ? 'Put back ' : 'Hide ') + x.name); put.dataset.key = shelf + 'put' + x.key;
    return el('div', 'tile of-' + x.kind, null, b, more, put);
  }
  const shelf = (title, list, off, id) => list.length ? [el('h3', '', title), el('div', 'tiles' + (list[0].kind === 'app' && id !== 'on' ? ' apps' : ''), null, ...list.map(x => tile(x, off, id)))] : [];
  function shelves() {
    if (!data) return [];
    const off = new Set(data.hidden), want = typed.trim().toLowerCase(), found = x => !want || x.name.toLowerCase().includes(want), all = things().filter(found);
    if (tab === 'hidden') return shelf('Hidden', all.filter(x => off.has(x.key)), true, 'hidden');
    const on = all.filter(x => !off.has(x.key)), games = on.filter(x => x.kind === 'game'), apps = on.filter(x => x.kind === 'app');
    const last = tab === 'all' && !want ? on.filter(x => x.at).sort((a, b) => b.at - a.at).slice(0, MOST_ON) : [];
    return [...shelf('Go on with', last, false, 'on'), ...(tab !== 'apps' ? shelf('Games', games, false, 'games') : []), ...(tab !== 'games' ? shelf('Apps', apps, false, 'apps') : [])];
  }
  // what a shelf says when it has nothing: what is not there, and how something gets there
  const bare = () => typed.trim() ? ['Nothing has that name', 'Try fewer letters'] : tab === 'hidden' ? ['Nothing is hidden', 'Hide on a game or app puts it here'] : tab === 'games' ? ['No games yet', 'What you install in Steam shows up here by itself'] : tab === 'apps' ? ['No apps yet', 'What you install shows up here by itself'] : ['Nothing on the shelves yet', 'What you install, in Steam or in Windows, shows up here by itself'];
  const nothing = () => !data ? [] : [el('div', 'row', bare()[0], el('small', '', bare()[1]))];
  function fillShelves() {
    const box = $('open').querySelector('.libshelves'); if (!box) return;
    const one = picked && data && things().find(x => x.key === picked);
    const y = box.scrollTop, key = box.contains(document.activeElement) ? document.activeElement.dataset.key : '', list = one ? detail(one) : shelves();
    box.replaceChildren(...(list.length ? list : nothing())); box.scrollTop = y;
    if (key) [...box.querySelectorAll('button')].find(b => b.dataset.key === key)?.focus({ preventScroll: true });
  }
  function draw() {
    if (kit.held(draw) || !here()) return;
    const o = $('open'), under = o.querySelector('.under'), retry = error ? el('div', 'buttons libretry', null, button('btn', 'Try again', again)) : null;
    o.querySelector('.libretry')?.remove();
    if (o.querySelector('.libshelves')) { under.textContent = words(); if (retry) under.after(retry); return fillShelves(); }   // the box keeps what is being typed
    const tabs = [['all', 'Everything'], ['games', 'Games'], ['apps', 'Apps'], ['hidden', 'Hidden']].map(([id, name]) => { const b = button('quiet' + (tab === id ? ' on' : ''), name, () => { tab = id; picked = ''; for (const t of tabs) { t.classList.toggle('on', t === b); t.setAttribute('aria-pressed', t === b); } o.querySelector('.libshelves').scrollTop = 0; fillShelves(); }); b.setAttribute('aria-pressed', tab === id); return b; });
    const i = el('input', 'name'); i.value = typed; i.placeholder = 'Find in your library'; i.setAttribute('aria-label', 'Find in your library'); i.maxLength = 80;
    i.addEventListener('input', () => { typed = i.value; picked = ''; fillShelves(); }); i.addEventListener('keydown', e => { e.stopPropagation(); if (e.key === 'Escape') { if (typed) { typed = i.value = ''; fillShelves(); } else i.blur(); } });
    o.replaceChildren(el('div', 'title', 'Library'), el('div', 'under', words()), ...(retry ? [retry] : []), button('quiet back', 'Back', () => go('area', 'games')), el('div', 'buttons filetools libtools', null, ...tabs, i), el('div', 'libshelves'));
    fillShelves();
  }
  return {
    fill() {
      if (S.hide) { turn++; asked++; data = null; typed = picked = ''; found = {}; return $('open').replaceChildren(el('div', 'title', 'Library'), button('quiet back', 'Back', () => go('glance')), el('div', 'under', 'Details are hidden')); }
      if ($('open').querySelector('.libshelves')) { if (data && (options().arrived || 0) !== seen) look(); return; }
      tab = 'all'; typed = picked = ''; data = null; error = ''; found = {}; draw(); load();
    },
  };
}
