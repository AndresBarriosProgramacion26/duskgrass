// Checks the list of what couldn't be done, with a made-up helper. node test/missed.js <out folder>
const { chromium } = require('playwright'), http = require('http'), fs = require('fs'), path = require('path');
const out = process.argv[2], web = path.join(__dirname, '../web'), day = JSON.parse(fs.readFileSync(path.join(__dirname, 'day.json')));
const types = { html: 'text/html', js: 'text/javascript', css: 'text/css', jpg: 'image/jpeg' };
let list = [{ at: '2026-12-23T11:00:00+05:30', asked: 'book a table for two', why: 'Nothing here does that' }], asked = 0, sent = [];
const T = s => Date.parse('2026-12-' + s + ':00+05:30');
const srv = http.createServer((q, r) => { const u = new URL(q.url, 'http://x'), give = v => { r.writeHead(200, { 'Content-Type': 'application/json' }); r.end(JSON.stringify(v)); };
  if (u.pathname === '/apps') return give([]); if (u.pathname === '/flow/said') return give({}); if (u.pathname === '/missed') return give({ list }); if (u.pathname === '/missed/snag' || u.pathname === '/missed/drop') { let b = ''; q.on('data', d => b += d); q.on('end', () => { sent.push([u.pathname, JSON.parse(b).name]); give({}); }); return; } if (u.pathname === '/missed/clear') { asked++; return give({ asked: true }); }
  const p = path.join(web, u.pathname.replace(/^\/$/, '/index.html')); if (!fs.existsSync(p)) { r.writeHead(204); return r.end(); }
  r.writeHead(200, { 'Content-Type': types[p.split('.').pop()], 'Content-Security-Policy': "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:" }); r.end(fs.readFileSync(p)); }).listen(0);
const state = { areas: [{ id: 'study', name: 'Study', words: ['course'], day: ['personal'] }], hide: false, name: 'EXAMPLE', boot: T('23T09:00'), capture: true, web: true, brief: true, options: {}, notes: true, day, drive: { letter: 'D' }, apps: ['Zen'], games: [{ id: '359550', name: "Tom Clancy's Rainbow Six® Siege X", size: 1 }], modes: ['Work', 'Learn'].map((name, i) => ({ name, on: !i, about: '' })) };
let bad = 0; const check = (name, ok) => { if (!ok) bad++; console.log((ok ? 'ok    ' : 'WRONG ') + name); };
(async () => {
  const b = await chromium.launch({ executablePath: process.env.CHROME || '/usr/bin/google-chrome', args: ['--use-angle=swiftshader', '--enable-unsafe-swiftshader', '--no-sandbox'] });
  const p = await b.newPage({ viewport: { width: 1920, height: 1080 }, timezoneId: 'Asia/Colombo' }); p.setDefaultTimeout(4000); p.on('pageerror', e => { bad++; console.log('ERROR', e.message); }); p.on('console', m => m.type() === 'error' && !/422/.test(m.text()) && (bad++, console.log('ERROR', m.text().slice(0, 200))));
  await p.goto(`http://127.0.0.1:${srv.address().port}/?step&real&demo=${encodeURIComponent('2026-12-23T14:24:00+05:30')}`); await p.waitForFunction('window.receive');
  const now = (o = {}) => p.evaluate(s => receive('state', s), { ...state, ...o }), text = () => p.locator('#open').innerText(), wait = ms => p.waitForTimeout(ms), by = n => p.getByRole('button', { name: n });
  fs.mkdirSync(out, { recursive: true }); await now(); await wait(150);
  await p.fill('#find', 'snag: the clock jumps'); await p.keyboard.press('Enter'); await wait(300); check('a snag is noted from the box', sent[0]?.[0] === '/missed/snag' && sent[0][1] === 'the clock jumps');
  await p.fill('#find', 'settings'); await p.keyboard.press('Enter'); await wait(1200); await p.locator('#open .row', { hasText: 'Snags and misses' }).click(); await wait(600);
  check('the list is shown', /book a table for two[\s\S]*Nothing here does that/.test(await text()));
  await p.screenshot({ path: path.join(out, 'missed.png') });
  await by('Drop').click(); await wait(300); check('one entry can be taken off', sent[1]?.[0] === '/missed/drop' && sent[1][1] === 'book a table for two');
  await now({ hide: true }); await wait(400); check('hiding details empties the open page', !/book a table/.test(await text())); await now(); await wait(600); check('and showing them brings it back', /book a table/.test(await text()));
  await by('Clear the list').click(); await wait(300); check('clearing is asked for', asked === 1);
  list = []; await by('Back').click(); await wait(600); await p.locator('#open .row', { hasText: 'Snags and misses' }).click(); await wait(600); check('an empty list says so', /Nothing yet/.test(await text()) && !/Clear the list/.test(await text()));
  await b.close(); srv.close(); console.log(bad ? bad + ' wrong' : 'all right'); process.exit(bad ? 1 : 0);
})();
