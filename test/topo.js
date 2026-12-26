// The PC map in the grass, with a made-up reading. node test/topo.js <out folder>
const { chromium } = require('playwright'), http = require('http'), fs = require('fs'), path = require('path');
const out = process.argv[2], web = path.join(__dirname, '../web'), types = { html: 'text/html', js: 'text/javascript', css: 'text/css' };
const GB = 2 ** 30, app = (id, title, mem, cpu = 0, more = {}) => ({ id, title, mem: mem * GB, cpu, gpu: 0, io: 0, kind: 'app', pids: [1], ...more });
const slow = { machine: { cpu: 'Example 12-core', sticks: [], gpus: [] }, devices: [], displays: [], settings: [], startup: [], services: [], library: [], extra: { desktops: [], modes: [{ name: 'Work', on: true, apps: ['Zen', 'Terminal'] }] },
  volumes: [['C', 'System', 120, 465, 0], ['E', 'Games', 610, 931, 1], ['V', 'VPS', 60, 100, -1]].map(([letter, label, free, size, disk]) => ({ letter, label, free: free * GB, size: size * GB, disk, remote: disk < 0, folders: [] })) };
const fast = { cpu: 34, cores: [], sensors: [], listen: [], audio: { play: [], listen: [], peak: 0 }, mem: { used: 19 * GB, total: 32 * GB }, gpu: { name: 'Example graphics', load: 61, temp: 63, used: 6 * GB, total: 12 * GB },
  disks: [{ n: 0, name: 'Example SSD', read: 4e7, write: 1e7 }, { n: 1, name: 'Example HDD', read: 0, write: 0 }], nets: [{ id: 'e', name: 'Ethernet', up: true, in: 2.4e6, out: 1e5, desc: 'Example adapter' }],
  apps: [app('zen', 'Zen', 3.1, 9, { focus: true }), app('claude', 'Claude', 1.8, 4), app('windowsterminal', 'Terminal', .3, 1), app('ssh', 'ssh', .1), app('steam', 'Steam', .9, 2, { io: 3e7, path: 'E:\\x\\steam.exe' }), app('render', 'A very long program name that goes on and on', 2.2, 22, { gpu: 48 })],
  conns: [{ app: 'zen', to: 'internet', n: 22 }, { app: 'ssh', to: 'tailnet', n: 2 }, { app: 'claude', to: 'internet', n: 6 }] };
let streams = 0, opened = 0;
const kb = { rev: 'a', topics: [{ id: 'shop', title: 'Shop', notes: 12 }, { id: 'home', title: 'Home', notes: 3 }], notes: [{ id: 'shop/paper', title: 'Paper order', topic: 'shop' }, { id: 'home/lease', title: 'Lease', topic: 'home' }], links: [[0, 1]] };
const srv = http.createServer((q, r) => {
  if (q.url.startsWith('/kb/map')) { if (q.url.endsWith('rev=a')) { r.writeHead(204); return r.end(); } r.writeHead(200, { 'Content-Type': 'application/json' }); return r.end(JSON.stringify(kb)); }
  if (/^\/(kb|files)(\?|$)/.test(q.url)) { r.writeHead(422); return r.end('Not in this test'); }
  if (q.url === '/map/events') { streams++; opened++; r.on('close', () => streams--); r.writeHead(200, { 'Content-Type': 'text/event-stream' }); for (const [k, v] of [['slow', slow], ['fast', fast]]) r.write(`event: ${k}\ndata: ${JSON.stringify(v)}\n\n`); return; }
  const f = q.url.startsWith('/map/') ? path.join(__dirname, '../pcmap/web', q.url.slice(5).split(/[?#]/)[0] || 'index.html') : path.join(web, q.url.split('?')[0].replace(/^\/$/, '/index.html'));
  if (!fs.existsSync(f)) { r.writeHead(204); return r.end(); }
  r.writeHead(200, { 'Content-Type': types[f.split('.').pop()] || 'application/octet-stream', 'Content-Security-Policy': "default-src 'self'; style-src 'self' 'unsafe-inline'; frame-ancestors 'self'; img-src 'self' data:" }); r.end(fs.readFileSync(f));
}).listen(0);
const state = { areas: [], hide: false, name: 'EXAMPLE', boot: Date.parse('2026-12-22T09:00:00+05:30'), options: {}, day: {}, drive: {}, apps: [], games: [], modes: [] };
let bad = 0; const check = (name, ok) => { if (!ok) bad++; console.log((ok ? 'ok    ' : 'WRONG ') + name); };
const wait = async f => { for (let i = 0; i < 100 && !await f(); i++) await new Promise(r => setTimeout(r, 50)); return f(); };
(async () => {
  const b = await chromium.launch({ executablePath: process.env.CHROME || (fs.existsSync('/usr/bin/google-chrome') ? '/usr/bin/google-chrome' : undefined), args: ['--use-angle=swiftshader', '--enable-unsafe-swiftshader', '--no-sandbox'] });
  const p = await b.newPage({ viewport: { width: 1920, height: 1080 } });
  p.on('pageerror', e => { bad++; console.log('ERROR', e.message); });
  await p.goto(`http://127.0.0.1:${srv.address().port}/?step&demo=${encodeURIComponent('2026-12-23T14:24:00+05:30')}`); await p.waitForFunction('window.receive'); await p.evaluate(s => receive('state', s), state);
  check('nothing is read on the first screen', opened === 0);
  await p.click('#pcmap'); await p.locator('.hill').first().waitFor();
  const names = await p.locator('.hill span').allInnerTexts();
  for (const n of ['Processor', 'Memory', 'Graphics', 'Zen', 'Claude', 'System (C:)', 'Internet', 'Ethernet', 'Work', 'Shop', 'Home']) check('there is a hill for ' + n, names.includes(n));
  await p.locator('.hill:has-text("Shop")').waitFor();
  const boxes = await p.locator('.hill').evaluateAll(l => l.map(e => e.getBoundingClientRect()).map(r => [r.left, r.top, r.right, r.bottom]));
  check('every hill is on the screen', boxes.every(([l, t, r, bt]) => l >= 0 && t >= 0 && r <= 1920 && bt <= 1080));
  check('no two names lie over each other', boxes.every((a, i) => boxes.every((c, j) => i >= j || a[2] <= c[0] || c[2] <= a[0] || a[3] <= c[1] || c[3] <= a[1])));
  check('lines are drawn', await p.evaluate(() => { const c = document.querySelector('#map canvas'), d = c.getContext('2d').getImageData(0, 0, c.width, c.height).data; let n = 0; for (let i = 3; i < d.length; i += 4) if (d[i]) n++; return n > 20000; }));
  // the grass under it, for the picture (drawn small and laid behind, as test/shots.js does)
  if (out) await p.evaluate(() => { const g = document.querySelector('body > canvas'), w = g.width; g.width /= 4; g.height /= 4; advance(.8); size(); field.settle(); advance(1 / 60); const u = g.toDataURL('image/jpeg', .92); g.style.visibility = 'hidden'; document.body.style.background = `url(${u}) 0 0/100% 100%`; });
  if (out) { await p.waitForTimeout(900); await p.screenshot({ path: path.join(out, 'topo.jpg'), quality: 90, type: 'jpeg' }); }
  await p.hover('.hill:has-text("Shop")'); check('a topic says its notes and what they link to', /Paper order[\s\S]*Home \(linked in your notes\)/.test(await p.locator('.hillcard').innerText()));
  await p.click('.hill:has-text("Zen")'); const card = await p.locator('.hillcard').innerText();
  check('a hill says what it is joined to', /Zen/.test(card) && /Internet/.test(card) && /set by the mode/.test(card));
  if (out) await p.screenshot({ path: path.join(out, 'topo-chosen.jpg'), quality: 90, type: 'jpeg' });
  await p.click('.hillcard .walk'); check('and leads to what depends on it, on the map of everything', await wait(() => p.evaluate(() => !document.querySelector('.topo') && /Map of everything/.test(document.querySelector('#open').innerText))));
  await p.keyboard.press('Escape'); await p.keyboard.press('Escape'); await p.click('#pcmap'); await p.locator('.hill').first().waitFor(); await p.click('.hill:has-text("Zen")');
  await p.click('.full'); await p.locator('#map iframe').waitFor(); check('every part and process opens the full map', await p.locator('.topo').count() === 0);
  await p.click('#map .back'); await p.locator('.hill').first().waitFor(); check('Back from the full map returns to the hills', await p.locator('#map iframe').count() === 0);
  await p.click('#map .back'); check('Back from the hills returns to the first screen', await wait(() => p.evaluate(() => document.body.className === 'at-glance away' && !document.querySelector('.topo'))));
  check('and the reading stops', await wait(() => streams === 0));
  await p.click('#pcmap'); await p.locator('.hill').first().waitFor(); await p.keyboard.press('Escape'); check('Esc leaves it too', await wait(() => p.evaluate(() => !document.querySelector('.topo'))));
  await p.click('#pcmap'); await p.click('.hill:has-text("Shop")'); check('a topic opens its notes', await wait(() => p.evaluate(() => !document.querySelector('.topo') && !!document.querySelector('#open').children.length)));
  await p.keyboard.press('Escape'); await p.keyboard.press('Escape');
  await p.click('#pcmap'); await p.click('.hill:has-text("Games")'); check('a drive opens in files', await wait(() => p.evaluate(() => !document.querySelector('.topo'))));
  await p.keyboard.press('Escape'); await p.keyboard.press('Escape'); check('and the reading stops again', await wait(() => streams === 0));
  await p.evaluate(s => receive('state', { ...s, hide: true }), state); await p.click('#pcmap'); await p.waitForTimeout(300); check('with details hidden nothing is read or shown', await p.locator('.hill').count() === 0 && streams === 0);
  console.log(bad ? bad + ' WRONG' : 'all ok'); await b.close(); srv.close(); process.exit(bad ? 1 : 0);
})();
