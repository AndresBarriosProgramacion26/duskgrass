// Start, the machine menu and the month. node test/start.js [out folder for pictures]
const { chromium } = require('playwright'), http = require('http'), fs = require('fs'), path = require('path');
const out = process.argv[2], web = path.join(__dirname, '../web'), types = { html: 'text/html', js: 'text/javascript', css: 'text/css' }, sent = [];
const srv = http.createServer((q, r) => {
  if (q.method === 'POST') { let b = ''; q.on('data', d => b += d).on('end', () => { sent.push([q.url.slice(1), JSON.parse(b || '{}')]); r.end(); }); return; }
  if (/^\/(apps|find)/.test(q.url)) { r.writeHead(200, { 'Content-Type': 'application/json' }); return r.end(q.url === '/apps' ? '["Calculator","Paint","Paint 3D","Zen"]' : '{"files":[],"whole":true}'); }
  const f = path.join(web, q.url.split('?')[0].replace(/^\/$/, '/index.html')); if (!fs.existsSync(f) || !types[f.split('.').pop()]) { r.writeHead(200, { 'Content-Type': 'application/json' }); return r.end('{}'); }
  r.writeHead(200, { 'Content-Type': types[f.split('.').pop()], 'Content-Security-Policy': "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:" }); r.end(fs.readFileSync(f));
}).listen(0);
const day = { written: '2026-12-23T06:00:00+05:30', needs: [], events: [{ title: 'Design work', start: '2026-12-23T19:00:00+05:30', end: '2026-12-23T21:00:00+05:30' }] };
const state = { areas: [], hide: false, name: 'EXAMPLE', day, options: {}, games: [], apps: ['Zen', 'Terminal', 'Steam'], modes: [] };
let bad = 0; const check = (name, ok) => { if (!ok) bad++; console.log((ok ? 'ok    ' : 'WRONG ') + name); };
(async () => {
  const b = await chromium.launch({ executablePath: process.env.CHROME || '/usr/bin/google-chrome', args: ['--use-angle=swiftshader', '--enable-unsafe-swiftshader', '--no-sandbox'] });
  const p = await b.newPage({ viewport: { width: 1920, height: 1080 }, timezoneId: 'Asia/Colombo' }); p.on('pageerror', e => { bad++; console.log('ERROR', e.message); });
  await p.goto(`http://127.0.0.1:${srv.address().port}/?step&real&demo=${encodeURIComponent('2026-12-23T10:24:00+05:30')}`); await p.waitForFunction('window.receive');
  await p.evaluate(s => { receive('state', s); receive('windows', [{ id: 'w1', title: 'Quotation', app: 'Zen' }, { id: 'w2', title: 'ssh, server', app: 'Terminal' }]); }, state);
  const shot = async name => { if (!out || process.env.QUICK) return; await p.evaluate(() => { cv.style.visibility = ''; cv.width /= 8; cv.height /= 8; advance(.8); size(); field.settle(); advance(1 / 60); const u = cv.toDataURL('image/jpeg', .92); cv.style.visibility = 'hidden'; document.body.style.background = `url(${u}) 0 0/100% 100%`; }); await p.waitForTimeout(900); await p.screenshot({ path: path.join(out, name + '.jpg'), type: 'jpeg', quality: 88 }); };
  const box = () => p.locator('#launch'), did = () => sent.filter(s => s[0] === 'do').map(s => [s[1].what, s[1].name].filter(Boolean).join(' ')), send = v => p.evaluate(v => receive('page', v), v);
  await send('start'); check('the Windows key shows Start, ready to type', await box().isVisible() && await p.evaluate(() => document.activeElement.closest('#launch') !== null));
  check('it offers usual apps and what is open', /Zen[\s\S]*Steam/.test(await box().innerText()) && /Quotation/.test(await box().innerText())); await shot('start');
  await p.waitForTimeout(100); await p.keyboard.type('pai'); check('typing finds any installed app', /Paint\nPaint 3D/.test(await box().innerText()));
  await p.keyboard.press('Enter'); await p.waitForTimeout(60); check('Enter opens the first', did().at(-1) === 'app Paint' && !await box().isVisible());
  await send('start'); await p.keyboard.type('what is the capital of Peru'); await p.keyboard.press('Enter'); check('words that are no app go to the box', await p.inputValue('#find') === 'what is the capital of Peru'); await p.fill('#find', ''); await p.keyboard.press('Escape');
  await send('start'); await p.keyboard.press('Escape'); await p.waitForTimeout(60); check('Esc closes and goes back where you were', !await box().isVisible() && did().at(-1) === 'away');
  await send('winkey'); check('the Windows key on the first screen shows Start', await box().isVisible()); await send('winkey'); await p.waitForTimeout(60); check('and pressed again closes it and goes back', !await box().isVisible() && did().at(-1) === 'away');
  await send('menu'); check('the machine menu has the map, programs and power', /PC map[\s\S]*Programs[\s\S]*Task Manager[\s\S]*Shut down/.test(await box().innerText())); await shot('menu');
  await p.getByRole('button', { name: 'Terminal', exact: true }).click(); await p.waitForTimeout(60); check('an item does its job', did().at(-1) === 'app Terminal');
  await send('calendar'); check('the month with today and what is coming', /December 2026[\s\S]*Design work[\s\S]*7 PM/.test(await box().innerText()) && await p.locator('#launch .today').innerText() === '23'); await shot('calendar');
  await p.getByRole('button', { name: '›' }).click(); check('the next month', /January 2027/.test(await box().innerText()));
  await p.mouse.click(600, 300); check('a click outside closes it', !await box().isVisible());
  await send('of:Zen'); check('right-click on the bar lists a program\'s windows', /Zen[\s\S]*Quotation[\s\S]*Close/.test(await box().innerText())); await p.getByRole('button', { name: 'Close Quotation' }).click(); await p.waitForTimeout(60); check('one can be closed', did().includes('close-window w1'));
  await send('start'); await box().getByRole('button', { name: 'Power', exact: true }).click(); check('Start has Power', await p.locator('#power').isVisible()); await p.keyboard.press('Escape');
  await send('sound'); await p.waitForTimeout(100); check('every page has a way home', await p.locator('#gohome').isVisible()); await p.click('#gohome'); check('which goes there', !await p.locator('#gohome').isVisible());
  const bar = await b.newPage({ viewport: { width: 1920, height: 48 } }); await bar.goto(`http://127.0.0.1:${srv.address().port}/bar.html?demo=${encodeURIComponent('2026-12-23T10:24:00+05:30')}`);
  await bar.evaluate(s => { receive('state', s); receive('windows', [{ id: 'w1', title: 'Quotation', app: 'Zen', front: true }, { id: 'w2', title: 'ssh', app: 'Terminal' }]); receive('sound', { level: 18 }); receive('notices', { groups: [] }); }, state);
  check('a calm bar: home, windows, sound and the time', (await bar.locator('body').innerText()).replace(/\s+/g, ' ').trim() === 'Terminal Zen Sound 18% 10:24' && await bar.locator('#home').isVisible());
  if (out && !process.env.QUICK) await bar.screenshot({ path: path.join(out, 'bar.jpg'), type: 'jpeg', quality: 92 });
  await p.evaluate(s => { receive('state', { ...s, trial: true, options: { ...s.options, bar: true, start: true } }); receive('page', 'settings'); }, state); await p.waitForTimeout(150);
  check('a window copy with the bar on offers to start it', /not running in this window/.test(await p.innerText('#open')) && await p.getByRole('button', { name: 'Start them now' }).isVisible());
  await b.close(); srv.close(); process.exit(bad ? 1 : 0);
})();
