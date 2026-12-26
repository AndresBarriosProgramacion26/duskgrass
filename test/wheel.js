// The wheel at the pointer, with a made-up ring: where a click and a letting go land, and what goes back. node test/wheel.js [folder for pictures]
const { chromium } = require('playwright'), http = require('http'), fs = require('fs'), path = require('path');
const out = process.argv[2], web = path.join(__dirname, '../web'), model = JSON.parse(fs.readFileSync(path.join(__dirname, 'wheel.json'))), files = JSON.parse(fs.readFileSync(path.join(__dirname, 'wheel-drag.json')));
const types = { html: 'text/html', js: 'text/javascript', css: 'text/css' };
const srv = http.createServer((q, r) => { const f = path.join(web, q.url.split('?')[0]); if (!fs.existsSync(f)) { r.writeHead(204); return r.end(); }
  r.writeHead(200, { 'Content-Type': types[f.split('.').pop()], 'Content-Security-Policy': "default-src 'self'; style-src 'self' 'unsafe-inline'" }); r.end(fs.readFileSync(f)); }).listen(0);
(async () => {
  const b = await chromium.launch({ executablePath: process.env.CHROME || (require('fs').existsSync('/usr/bin/google-chrome') ? '/usr/bin/google-chrome' : undefined) }), p = await b.newPage({ viewport: { width: 440, height: 440 }, deviceScaleFactor: 2 });
  let bad = 0; const is = (what, got, want) => { if (JSON.stringify(got) !== JSON.stringify(want)) { bad++; console.log('WRONG', what, 'gives', JSON.stringify(got), 'not', JSON.stringify(want)); } };
  p.on('pageerror', e => { bad++; console.log('ERROR', String(e)); }); p.on('console', m => { if (m.type() === 'error') { bad++; console.log('ERROR', m.text()); } });
  await p.goto(`http://127.0.0.1:${srv.address().port}/wheel.html?demo`); await p.evaluate(w => show(w), model);
  const spot = (i, r = 150) => [220 + r * Math.sin(i * Math.PI / 4), 220 - r * Math.cos(i * Math.PI / 4)];
  const text = id => p.textContent(id), sent = () => p.evaluate(() => { const s = window.sent; window.sent = null; return s; }), slots = () => p.$$eval('.slot span', l => l.map(e => e.textContent));
  const snap = async n => { if (out) { await p.waitForTimeout(250); await p.screenshot({ path: path.join(out, n + '.png') }); } };
  is('first ring', await slots(), ['Code', 'My day', 'Copied', 'My jobs', 'Tools', 'Open', 'Window', 'Modes']);
  is('middle', [await text('#name'), await text('#hint')], ['Code', 'Close']);
  await snap('1-first');
  await p.mouse.move(...spot(0)); await p.mouse.click(...spot(0)); is('a group opens', (await slots())[0], 'Previous file');
  await p.mouse.move(...spot(1)); is('the middle names it and its key', [await text('#name'), await text('#hint')], ['Next file', 'Alt+D']); await snap('2-program');
  await p.mouse.click(...spot(1, 215)); is('the whole wedge counts', await sent(), ['wheel/do', { id: model.ring[0].ring[1].id }]);
  await p.mouse.click(220, 220); is('the middle goes back', (await slots())[0], 'Code'); is('and nothing was sent', await sent(), null);
  await p.mouse.move(...spot(6)); await p.evaluate(() => release()); is('letting go over a group opens it', (await slots())[6], 'Large, left'); await snap('3-window');
  await p.mouse.move(...spot(6)); await p.evaluate(() => release()); is('letting go over a choice takes it', await sent(), ['wheel/do', { id: model.ring[6].ring[6].id }]);
  await p.mouse.move(220, 220); await p.evaluate(() => release()); is('letting go in the middle takes nothing', await sent(), null);
  await p.evaluate(() => { key(0); key(3); }); is('the number 3 is the third place', (await slots())[0], 'Search the web'); await snap('4-copied');
  await p.evaluate(() => key(1)); is('the number 1 takes the first', await sent(), ['wheel/do', { id: model.ring[2].ring[0].id }]);
  await p.evaluate(() => { key(0); key(0); }); is('esc on the first ring closes', await sent(), ['wheel/close', {}]);
  await p.evaluate(w => show(w), { title: 'This program', ring: model.ring.map((s, i) => i === 2 ? { label: 'Copied', hint: 'Copy words or files first', off: true } : s) });
  await p.mouse.move(...spot(2)); await p.mouse.click(...spot(2)); is('an empty place says why and does nothing', [await text('#hint'), await sent()], ['Copy words or files first', null]); await snap('5-empty');
  await p.evaluate(w => show(w), files); is('files over it', (await slots()).slice(0, 2), ['Join into one PDF', 'To PDF']);
  await p.evaluate(() => drag([], 0)); is('the middle says what dropping does', await text('#name'), 'Join into one PDF'); await snap('6-drag');
  await p.evaluate(() => drag([5], 0)); is('a group opened by resting', (await slots())[0], 'Business'); is('and what is under the files', await text('#name'), 'Business'); await snap('7-drag-move');
  await p.evaluate(() => drag([], -1)); is('back again', (await slots())[0], 'Join into one PDF');
  console.log(bad ? bad + ' wrong' : 'all right'); await b.close(); srv.close(); process.exit(bad ? 1 : 0);
})();
