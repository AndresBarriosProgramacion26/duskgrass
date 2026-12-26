// Checks the page of AIs that are let in and what they did, with a made-up helper. node test/ais.js <out folder>
const { chromium } = require('playwright'), http = require('http'), fs = require('fs'), path = require('path');
const out = process.argv[2], web = path.join(__dirname, '../web'), day = JSON.parse(fs.readFileSync(path.join(__dirname, 'day.json')));
const types = { html: 'text/html', js: 'text/javascript', css: 'text/css', jpg: 'image/jpeg' };
let ais = { let: [{ name: 'Example AI', until: '2026-12-23T15:20:00+05:30' }], did: [{ at: '2026-12-23T14:21:00+05:30', who: 'Example AI', what: 'app', how: 'done' }, { at: '2026-12-23T14:20:00+05:30', who: 'Example AI', what: '', how: 'let in' }], whole: true }, sent = [];
const T = s => Date.parse('2026-12-' + s + ':00+05:30');
const srv = http.createServer((q, r) => { const u = new URL(q.url, 'http://x'), give = v => { r.writeHead(200, { 'Content-Type': 'application/json' }); r.end(JSON.stringify(v)); };
  if (u.pathname === '/apps' || u.pathname === '/usual') return give([]); if (u.pathname === '/flow/said') return give({}); if (u.pathname === '/ais') return give(ais);
  if (u.pathname.startsWith('/ais/')) { let b = ''; q.on('data', d => b += d); q.on('end', () => { sent.push([u.pathname, JSON.parse(b || '{}')]); if (u.pathname === '/ais/stop') ais = { ...ais, let: [] }; give({}); }); return; }
  const p = path.join(web, u.pathname.replace(/^\/$/, '/index.html')); if (!fs.existsSync(p)) { r.writeHead(204); return r.end(); }
  r.writeHead(200, { 'Content-Type': types[p.split('.').pop()], 'Content-Security-Policy': "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:" }); r.end(fs.readFileSync(p)); }).listen(0);
const state = { areas: [], hide: false, name: 'EXAMPLE', boot: T('23T09:00'), web: true, options: {}, day, apps: [], games: [], modes: [] };
let bad = 0; const check = (name, ok) => { if (!ok) bad++; console.log((ok ? 'ok    ' : 'WRONG ') + name); };
(async () => {
  const b = await chromium.launch({ executablePath: '/usr/bin/google-chrome', args: ['--no-sandbox'] });
  const p = await b.newPage({ viewport: { width: 1920, height: 1080 }, timezoneId: 'Asia/Colombo' }); p.setDefaultTimeout(4000); p.on('pageerror', e => { bad++; console.log('ERROR', e.message); }); p.on('console', m => m.type() === 'error' && (bad++, console.log('ERROR', m.text().slice(0, 200))));
  await p.goto(`http://127.0.0.1:${srv.address().port}/?step&real&demo=${encodeURIComponent('2026-12-23T14:24:00+05:30')}`); await p.waitForFunction('window.receive');
  const now = (o = {}) => p.evaluate(s => receive('state', s), { ...state, ...o }), text = () => p.locator('#open').innerText(), wait = ms => p.waitForTimeout(ms), by = n => p.getByRole('button', { name: n });
  fs.mkdirSync(out, { recursive: true }); await now(); await wait(150);
  await p.fill('#find', 'settings'); await p.keyboard.press('Enter'); await wait(1200);
  await p.locator('#open .row', { hasText: 'Who is let in' }).click(); await wait(800);
  check('who is let in and what they did are shown', /Example AI[\s\S]*Let in until[\s\S]*Example AI · app[\s\S]*done/.test(await text()) && !/changed outside/.test(await text()));
  await p.screenshot({ path: path.join(out, 'ais.png') });
  await by('Stop Example AI').click(); await wait(400);
  check('Stop goes to the helper and the AI leaves the list', sent[0]?.[0] === '/ais/stop' && sent[0][1].name === 'Example AI' && /No AI is let in/.test(await text()));
  ais = { ...ais, whole: false }; await by('Clear the list').click(); await wait(400);
  check('clearing is asked of the helper', sent[1]?.[0] === '/ais/clear');
  check('a list changed from outside says so', /was changed outside Duskgrass/.test(await text()));
  await now({ hide: true }); await wait(400); check('hidden details hide it', !/Example AI/.test(await text()));
  await b.close(); srv.close(); console.log(bad ? bad + ' wrong' : 'all right'); process.exit(bad ? 1 : 0);
})();
