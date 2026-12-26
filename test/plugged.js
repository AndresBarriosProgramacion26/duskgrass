// Checks the parts rows in Settings, with a made-up helper. node test/plugged.js
const { chromium } = require('playwright'), http = require('http'), fs = require('fs'), path = require('path');
const web = path.join(__dirname, '../web'), day = JSON.parse(fs.readFileSync(path.join(__dirname, 'day.json')));
const types = { html: 'text/html', js: 'text/javascript', css: 'text/css', jpg: 'image/jpeg' }, sent = [];
let on = true;
const list = () => ({ list: [{ id: 'music', name: 'Music', on, touches: ['reads your music folder', 'starts mpv'] }, { id: 'claude', name: 'claude', on: true, fixed: true, touches: [] }], refused: [{ file: 'x.json', why: 'its address is not on this PC' }] });
const srv = http.createServer((q, r) => { const u = new URL(q.url, 'http://x'), give = v => { r.writeHead(200, { 'Content-Type': 'application/json' }); r.end(JSON.stringify(v)); };
  if (u.pathname === '/parts') return give(list());
  if (u.pathname === '/parts/use') { let b = ''; return q.on('data', d => b += d).on('end', () => { b = JSON.parse(b); sent.push(b); on = b.on; give({}); }); }
  if (u.pathname === "/apps") return give([]); if (u.pathname === "/find") return give({ files: [], whole: true });
  const p = path.join(web, u.pathname.replace(/^\/$/, '/index.html')); if (!fs.existsSync(p)) { r.writeHead(204); return r.end(); }
  r.writeHead(200, { 'Content-Type': types[p.split('.').pop()], 'Content-Security-Policy': "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:" }); r.end(fs.readFileSync(p)); }).listen(0);
let bad = 0; const check = (name, ok) => { if (!ok) bad++; console.log((ok ? 'ok    ' : 'WRONG ') + name); };
(async () => {
  const b = await chromium.launch({ executablePath: process.env.CHROME || '/usr/bin/google-chrome', args: ['--use-angle=swiftshader', '--enable-unsafe-swiftshader', '--no-sandbox'] });
  const p = await b.newPage({ viewport: { width: 1920, height: 1080 } }); p.setDefaultTimeout(8000); p.on('pageerror', e => { bad++; console.log('ERROR', e.message); });
  await p.goto(`http://127.0.0.1:${srv.address().port}/?step&demo=2026-12-23T14:24:00%2B05:30&real`); await p.waitForFunction(() => window.receive);
  await p.evaluate(s => receive('state', s), { areas: [], hide: false, name: 'EXAMPLE', boot: Date.now(), options: {}, day, apps: [], games: [], modes: [] });
  await p.fill('#find', 'settings'); await p.keyboard.press('Enter');
  const row = p.getByRole('switch', { name: 'Music' });
  await row.waitFor().catch(() => {}); const open = () => p.locator('#open').innerText();
  check('a part says what it touches', /Reads your music folder · starts mpv/.test(await open()));
  check('a file that was refused says why', /x\.json was not plugged in[\s\S]*not on this PC/.test(await open()));
  check('one chosen elsewhere has no switch', await p.getByRole('switch', { name: 'claude' }).count() === 0);
  await row.click(); await p.waitForFunction(() => document.querySelector('[role=switch][aria-label=Music]')?.getAttribute('aria-checked') === 'false').catch(() => {});
  check('switching it off says so to the helper', sent.length === 1 && sent[0].id === 'music' && sent[0].on === false);
  check('and shows it off', await row.getAttribute('aria-checked') === 'false');
  console.log(bad ? bad + ' wrong' : 'all right'); await b.close(); srv.close(); process.exit(bad ? 1 : 0);
})();
