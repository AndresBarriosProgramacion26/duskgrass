// Checks the switch between AIs in the box, with a made-up helper. node test/ai.js <out folder>
const { chromium } = require('playwright'), http = require('http'), fs = require('fs'), path = require('path');
const out = process.argv[2], web = path.join(__dirname, '../web'), day = JSON.parse(fs.readFileSync(path.join(__dirname, 'day.json')));
const types = { html: 'text/html', js: 'text/javascript', css: 'text/css', jpg: 'image/jpeg' };
const T = s => Date.parse('2026-12-' + s + ':00+05:30'), sent = [];
let use = ''; const list = [{ name: 'local', cloud: false, ms: 0 }, { name: 'claude', cloud: true, ms: 4100 }];
const srv = http.createServer((q, r) => { const u = new URL(q.url, 'http://x'), give = v => { r.writeHead(200, { 'Content-Type': 'application/json' }); r.end(JSON.stringify(v)); };
  if (u.pathname === '/apps') return give([]); if (u.pathname === '/flow/said') return give({}); if (u.pathname === '/find') return give({ files: [], whole: true }); if (u.pathname === '/claude') return give({ ready: true, local: true, list: [] });
  if (u.pathname === '/ai') return give({ list, use, box: 'local', jobs: 'claude' });
  if (u.pathname === '/ai/use') { let b = ''; return q.on('data', d => b += d).on('end', () => { b = JSON.parse(b); sent.push(b); use = b.name; give({ asked: false }); }); }
  const p = path.join(web, u.pathname.replace(/^\/$/, '/index.html')); if (!fs.existsSync(p)) { r.writeHead(204); return r.end(); }
  r.writeHead(200, { 'Content-Type': types[p.split('.').pop()], 'Content-Security-Policy': "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:" }); r.end(fs.readFileSync(p)); }).listen(0);
const state = { areas: [{ id: 'study', name: 'Study', words: ['course'], day: ['personal'] }], hide: false, name: 'EXAMPLE', boot: T('23T09:00'), capture: true, web: true, brief: true, options: {}, notes: true, day, drive: { letter: 'D' }, apps: ['Zen'], games: [{ id: '359550', name: "Tom Clancy's Rainbow Six® Siege X", size: 1 }], modes: ['Work', 'Learn'].map((name, i) => ({ name, on: !i, about: '' })) };
let bad = 0; const check = (name, ok) => { if (!ok) bad++; console.log((ok ? 'ok    ' : 'WRONG ') + name); };
(async () => {
  const b = await chromium.launch({ executablePath: process.env.CHROME || '/usr/bin/google-chrome', args: ['--use-angle=swiftshader', '--enable-unsafe-swiftshader', '--no-sandbox'] });
  const p = await b.newPage({ viewport: { width: 1920, height: 1080 }, timezoneId: 'Asia/Colombo' }); p.setDefaultTimeout(4000); p.on('pageerror', e => { bad++; console.log('ERROR', e.message); }); p.on('console', m => m.type() === 'error' && !/422/.test(m.text()) && (bad++, console.log('ERROR', m.text().slice(0, 200))));
  await p.goto(`http://127.0.0.1:${srv.address().port}/?step&real&demo=${encodeURIComponent('2026-12-23T14:24:00+05:30')}`); await p.waitForFunction('window.receive');
  const now = () => p.evaluate(s => receive('state', s), state), text = () => p.locator('#results').innerText(), wait = ms => p.waitForTimeout(ms), type = async q => { await p.fill('#find', q); await wait(250); };
  fs.mkdirSync(out, { recursive: true }); await now(); await wait(150);
  await type('which printer should I buy for the shop'); check('by default the box stays here and a job goes to Claude', /AI on this PC/.test(await text()) && /Give to Claude:/.test(await text()));
  await type('ai'); check('both are offered', /Use local[\s\S]*Use claude[\s\S]*4\.1 s[\s\S]*Use auto/.test(await text()));
  await type('use claude'); await p.keyboard.press('Enter'); await wait(400); check('one Enter switches', sent.length === 1 && sent[0].name === 'claude');
  await type('which printer should I buy for the shop'); check('the box then says it leaves', /claude · leaves this PC/.test(await text()));
  await type('use local'); await p.keyboard.press('Enter'); await wait(400);
  await type('which printer should I buy for the shop'); check('and a job stays here', /Give to the AI on this PC:/.test(await text()) && !/Give to Claude/.test(await text()));
  await p.screenshot({ path: path.join(out, 'ai.png') });
  await b.close(); srv.close(); console.log(bad ? bad + ' wrong' : 'all right'); process.exit(bad ? 1 : 0);
})();
