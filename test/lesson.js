// Checks a lesson in the box, with a made-up helper. node test/lesson.js <out folder>
const { chromium } = require('playwright'), http = require('http'), fs = require('fs'), path = require('path');
const out = process.argv[2], web = path.join(__dirname, '../web'), day = JSON.parse(fs.readFileSync(path.join(__dirname, 'day.json')));
const types = { html: 'text/html', js: 'text/javascript', css: 'text/css', jpg: 'image/jpeg' };
let asked = [], stops = 0, fail = false;
const says = { 'quiz me on lanterns': 'Type your answer.\n\nHow many lanterns in an hour?', '3': 'Not yet. Read the first line.\n\nHow many lanterns in an hour?' };
const srv = http.createServer((q, r) => { const u = new URL(q.url, 'http://x'), give = v => { r.writeHead(200, { 'Content-Type': 'application/json' }); r.end(JSON.stringify(v)); };
  if (u.pathname === '/apps') return give([]); if (u.pathname === '/find') return give({ found: [] }); if (u.pathname === '/flow/said') return give({}); if (u.pathname === '/usual') return give({ list: [] });
  if (u.pathname === '/lesson/stop') { stops++; return give({}); }
  if (u.pathname === '/ask') { let b = ''; q.on('data', d => b += d); q.on('end', () => { const name = JSON.parse(b).name; asked.push(name); if (fail) { r.writeHead(422); return r.end('The AI on this PC is not running'); } give({ action: 'lesson', say: says[name] || 'Stopped.', going: !!says[name] }); }); return; }
  if (q.method === 'POST') return give({});
  const p = path.join(web, u.pathname.replace(/^\/$/, '/index.html')); if (!fs.existsSync(p)) { r.writeHead(204); return r.end(); }
  r.writeHead(200, { 'Content-Type': types[p.split('.').pop()], 'Content-Security-Policy': "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:" }); r.end(fs.readFileSync(p)); }).listen(0);
const state = { areas: [{ id: 'study', name: 'Study', words: ['course'], day: ['personal'] }], hide: false, name: 'EXAMPLE', boot: Date.parse('2026-12-23T09:00:00+05:30'), day, drive: { letter: 'D' }, apps: [], games: [], modes: [] };
let bad = 0; const check = (name, ok, got) => { if (!ok) bad++; console.log((ok ? 'ok    ' : 'WRONG ') + name + (ok || !got ? '' : ': ' + got)); };
(async () => {
  const b = await chromium.launch({ executablePath: '/usr/bin/google-chrome', args: ['--use-angle=swiftshader', '--enable-unsafe-swiftshader', '--no-sandbox'] });
  const p = await b.newPage({ viewport: { width: 1920, height: 1080 }, timezoneId: 'Asia/Colombo' }); p.setDefaultTimeout(4000); p.on('pageerror', e => { bad++; console.log('ERROR', e.message, (e.stack || '').split('\n').slice(1, 4).join(' ')); });
  await p.goto(`http://127.0.0.1:${srv.address().port}/?step&real&demo=${encodeURIComponent('2026-12-23T14:24:00+05:30')}`); await p.waitForFunction('window.receive');
  const wait = ms => p.waitForTimeout(ms), reply = () => p.locator('#reply').innerText(), shown = () => p.locator('#reply.on').count(), type = async t => { await p.fill('#find', t); await wait(150); }, enter = async () => { await p.keyboard.press('Enter'); await wait(500); };
  fs.mkdirSync(out, { recursive: true }); await p.evaluate(s => receive('state', s), state); await wait(150);
  await type('quiz me on lanterns'); const pick = p.locator('#results button', { hasText: /AI on this PC/ }).first(); if (await pick.count()) { await pick.click(); await wait(500); } else await enter();
  check('the question is shown, on its own lines', /Type your answer\.\n+How many lanterns/.test(await reply()), await reply());
  await type('3'); check('it stays while the answer is typed', await shown() === 1 && /How many/.test(await reply()));
  check('what is typed is only an answer', (await p.locator('#results button').allInnerTexts()).join('|').replace(/\s+/g, ' ') === '3 Your answer');
  await p.screenshot({ path: path.join(out, 'lesson.png') });
  await enter(); check('the answer goes to the lesson', asked.at(-1) === '3' && /Not yet/.test(await reply()), await reply());
  fail = true; await type('7'); await enter(); check('a failure keeps the question', /not running[\s\S]*How many/.test(await reply()), await reply()); fail = false;
  await p.keyboard.press('Escape'); await wait(400); check('Esc ends it', await shown() === 0 && stops === 1, stops);
  await type('3'); check('and what is typed is searched again', !/Your answer/.test((await p.locator('#results').innerText())));
  await b.close(); srv.close(); console.log(bad ? bad + ' wrong' : 'all right'); process.exit(bad ? 1 : 0);
})();
