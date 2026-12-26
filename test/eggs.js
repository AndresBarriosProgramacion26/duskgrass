// The quiet things to come across, and that they leave ordinary work alone. node test/eggs.js
const { chromium } = require('playwright'), http = require('http'), fs = require('fs'), path = require('path');
const web = path.join(__dirname, '../web'), types = { html: 'text/html', js: 'text/javascript', css: 'text/css' };
const srv = http.createServer((q, r) => {
  if (q.method === 'POST') { q.resume(); return q.on('end', () => r.end()); }
  if (q.url === '/year') { r.writeHead(200, { 'Content-Type': 'application/json' }); return r.end(JSON.stringify({ on: true, days: [{ day: '2025-12-24', did: [{ id: 'a', text: 'Price list' }] }] })); }
  if (/^\/(find|apps)/.test(q.url)) { r.writeHead(200, { 'Content-Type': 'application/json' }); return r.end(q.url === '/apps' ? '[]' : '{"files":[],"whole":true}'); }
  const f = path.join(web, q.url.split('?')[0].replace(/^\/$/, '/index.html')); if (!fs.existsSync(f) || !types[f.split('.').pop()]) { r.writeHead(204); return r.end(); }
  r.writeHead(200, { 'Content-Type': types[f.split('.').pop()] }); r.end(fs.readFileSync(f));
}).listen(0);
const state = { first: false, areas: [], hide: false, name: 'EXAMPLE', day: { written: '2026-12-24T06:00:00+05:30', needs: [], events: [] }, options: {}, games: [], apps: [], modes: [] };
let bad = 0; const check = (name, ok) => { if (!ok) bad++; console.log((ok ? 'ok    ' : 'WRONG ') + name); };
(async () => {
  const b = await chromium.launch({ executablePath: '/usr/bin/google-chrome', args: ['--use-angle=swiftshader', '--enable-unsafe-swiftshader', '--no-sandbox'] });
  const p = await b.newPage({ viewport: { width: 1920, height: 1080 }, timezoneId: 'Asia/Colombo' });
  p.on('pageerror', e => { bad++; console.log('ERROR', e.message); });
  await p.goto(`http://127.0.0.1:${srv.address().port}/?step&real&demo=${encodeURIComponent('2026-12-24T21:00:00+05:30')}`); await p.waitForFunction('window.receive');
  await p.evaluate(s => receive('state', s), state);
  const said = () => p.evaluate(() => document.querySelector('#say').textContent), rows = async q => { await p.fill('#find', q); return p.evaluate(() => [...document.querySelectorAll('#results button')].map(b => b.innerText.replace(/\s+/g, ' ').trim())); };
  check('a year ago is remembered', await p.waitForFunction(() => /A year ago today you finished Price list/.test(document.querySelector('#say').textContent), null, { timeout: 5000 }).then(() => true, () => false));
  for (const [q, want] of [['hello', /Good evening/], ['Thank you!', /You’re welcome/], ["what's the moon doing?", /Full (in \d+ days?|tonight)/], ['what season is it', /The dry season|The monsoon|After the rains/], ['make a wish', /Watch the sky/], ['what is duskgrass', /Grass at the end of the day/]]) check(q, want.test((await rows(q)).join()));
  for (const q of ['hello world', 'moon', 'thanks for the invoice', 'who are you']) check('left alone: ' + q, !/grass answers|welcome|Full|wish/i.test((await rows(q)).join()));
  await rows('make a wish'); await p.press('#find', 'Enter'); check('a wish is kept', /Kept between you and the field/.test(await said()));
  await p.evaluate(s => receive('state', { ...s, options: { plain: true } }), state);
  check('Small surprises off: nothing answers', !/grass answers|Watch the sky/.test((await rows('hello')).join() + (await rows('make a wish')).join()));
  await b.close(); srv.close(); process.exit(bad ? 1 : 0);
})();
