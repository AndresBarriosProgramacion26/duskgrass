/* The code the phone's camera opens, and a way to close it at once. */
export function beaming(kit) {
  const { $, S, el, button, post, go } = kit;
  let timer = 0, seen = '';
  const here = () => S.view === 'area' && S.area === 'phone' && !S.hide;
  async function load() {
    clearTimeout(timer); if (!here()) return; const r = await fetch('phone').catch(() => null), now = r?.ok ? await r.json() : {}; if (!here()) return;
    const s = JSON.stringify(now); if (s !== seen || !$('open').querySelector('.phonepage')) { seen = s; draw(now); } timer = setTimeout(load, 2000);
  }
  function draw(now) {
    const o = $('open'), back = button('quiet back', 'Back', () => go('area', 'drive')), title = el('div', 'title phonepage', 'Send to phone');
    if (!now.url) return o.replaceChildren(title, el('div', 'under', 'Nothing is being offered. Choose a file on the Files page'), back);
    const img = el('img', 'phonecode'); img.src = 'data:image/png;base64,' + now.code; img.alt = 'Code for the phone camera';
    o.replaceChildren(title, el('div', 'under', `Point the phone's camera at the code. ${now.name} is offered until ${new Date(now.until).toLocaleTimeString('en-US', { hour: 'numeric', minute: '2-digit' })}` + (now.times ? `. Fetched ${now.times === 1 ? 'once' : now.times + ' times'}` : '')), back, img,
      el('div', 'phonestop', null, el('p', 'quiet', now.url), button('btn', 'Stop offering it', async () => { await post('do', { what: 'phone-stop', name: '' }); seen = ''; load(); })));
  }
  return { fill() { if (S.hide) { clearTimeout(timer); seen = ''; return $('open').replaceChildren(el('div', 'title', 'Send to phone'), button('quiet back', 'Back', () => go('area', 'drive')), el('div', 'under', 'Details are hidden')); } if (!$('open').querySelector('.phonepage')) { seen = ''; load(); } } };
}
