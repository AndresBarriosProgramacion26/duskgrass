// The Power menu, the welcome back and the good night. node test/system.js [out folder for pictures]
const { chromium } = require('playwright'), http = require('http'), fs = require('fs'), path = require('path');
const out = process.argv[2], web = path.join(__dirname, '../web'), types = { html: 'text/html', js: 'text/javascript', css: 'text/css', woff2: 'font/woff2' }, sent = [];
const srv = http.createServer((q, r) => {
  if (q.method === 'POST') { let b = ''; q.on('data', d => b += d).on('end', () => { sent.push([q.url.slice(1), JSON.parse(b || '{}')]); r.end(); }); return; }
  if (q.url === '/links') { r.writeHead(200, { 'Content-Type': 'application/json' }); return r.end('{"sound":{"level":18},"outputs":[],"wifi":[]}'); }
  if (q.url === '/year') { r.writeHead(200, { 'Content-Type': 'application/json' }); return r.end(JSON.stringify({ on: true, days: [{ day: '2026-12-23', did: [{ id: 'a', text: 'Price list' }, { id: 'b', text: 'Website live' }] }] })); }
  if (/^\/(find|apps)/.test(q.url)) { r.writeHead(200, { 'Content-Type': 'application/json' }); return r.end(q.url === '/apps' ? '[]' : '{"files":[],"whole":true}'); }
  const f = path.join(web, q.url.split('?')[0].replace(/^\/$/, '/index.html')); if (!fs.existsSync(f) || !types[f.split('.').pop()]) { r.writeHead(204); return r.end(); }
  r.writeHead(200, { 'Content-Type': types[f.split('.').pop()], 'Content-Security-Policy': "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:" }); r.end(fs.readFileSync(f));
}).listen(0);
const day = { written: '2026-12-23T06:00:00+05:30', needs: [{ area: 'shop', title: 'Answer the paper supplier', note: 'By Thursday' }, { area: 'shop', title: 'Order wrapping paper', note: 'One box is left' }], events: [{ title: 'Design work', start: '2026-12-23T19:00:00+05:30', end: '2026-12-23T21:00:00+05:30', area: 'study' }] };
const state = { first: false, areas: [], hide: false, trial: true, name: 'EXAMPLE', day, options: {}, games: [], apps: [], modes: [] };
let bad = 0; const check = (name, ok) => { if (!ok) bad++; console.log((ok ? 'ok    ' : 'WRONG ') + name); };
(async () => {
  const b = await chromium.launch({ executablePath: process.env.CHROME || '/usr/bin/google-chrome', args: ['--use-angle=swiftshader', '--enable-unsafe-swiftshader', '--no-sandbox'] });
  const p = await b.newPage({ viewport: { width: 1920, height: 1080 }, timezoneId: 'Asia/Colombo' });
  p.on('pageerror', e => { bad++; console.log('ERROR', e.message); });
  await p.goto(`http://127.0.0.1:${srv.address().port}/?step&real&demo=${encodeURIComponent('2026-12-23T08:10:00+05:30')}`); await p.waitForFunction('window.receive');
  await p.evaluate(s => receive('state', s), state);
  const shot = async name => { if (!out) return; await p.evaluate(() => { cv.style.visibility = ''; cv.width /= 8; cv.height /= 8; advance(.8); size(); field.settle(); advance(1 / 60); const u = cv.toDataURL('image/jpeg', .92); cv.style.visibility = 'hidden'; document.body.style.background = `url(${u}) 0 0/100% 100%`; }); await p.waitForTimeout(900); await p.screenshot({ path: path.join(out, name + '.jpg'), type: 'jpeg', quality: 88 }); };
  const menu = () => p.locator('#power'), did = () => sent.filter(s => s[0] === 'do').map(s => s[1].what);
  await p.click('#leave'); check('Power opens a menu', await menu().isVisible() && /Shut down[\s\S]*Close Duskgrass/.test(await menu().innerText())); await shot('power');
  await p.keyboard.press('ArrowDown'); check('arrows move in it', /^Sleep/.test(await p.evaluate(() => document.activeElement.innerText)));
  await p.keyboard.press('Escape'); check('Esc closes it', !await menu().isVisible() && !did().length);
  await p.click('#leave'); await p.mouse.click(400, 700); check('a click outside closes it', !await menu().isVisible());
  await p.click('#leave'); await p.getByRole('menuitem', { name: /Restart/ }).click(); await p.waitForTimeout(100); check('Restart goes to the helper, which asks', did().join() === 'restart' && !await menu().isVisible());
  const since = Date.parse('2026-12-22T23:40:00+05:30');
  await p.evaluate(t => receive('back', { since: t }), since);
  const box = () => p.locator('#sys');
  check('welcome says what waits', /Good morning[\s\S]*Away since yesterday at 11:40 PM[\s\S]*2 things need you[\s\S]*Design work/.test(await box().innerText())); await shot('welcome');
  await p.keyboard.press('Escape'); check('Esc leaves it', !await box().isVisible() && !sent.some(s => s[1].what === 'away'));
  await p.evaluate(t => receive('back', { since: t }), since); await p.keyboard.type('s'); check('typing goes straight to the box', !await box().isVisible() && await p.inputValue('#find') === 's'); await p.fill('#find', '');
  await p.evaluate(([s, t]) => { receive('state', { ...s, hide: true }); receive('back', { since: t }); }, [state, since]); check('hidden details stay hidden', !/need|supplier|Design/.test(await box().innerText()));
  await p.getByRole('button', { name: 'Carry on' }).click(); check('Carry on leaves it', !await box().isVisible());
  await p.evaluate(s => { receive('state', s); receive('leaving', { what: 'shut-down' }); }, state); check('a good night before shutting down', /Good night/.test(await box().innerText()));
  check('which prints what was finished', await p.waitForFunction(() => /TODAY[\s\S]*Price list[\s\S]*Website live[\s\S]*2 FLOWERS[\s\S]*CHANGE DUE\s*THE NIGHT/.test(document.querySelector('#sys').innerText), null, { timeout: 5000 }).then(() => true, () => false)); await shot('night');
  await p.keyboard.press('Escape'); await p.evaluate(s => { receive('state', { ...s, hide: true }); receive('leaving', { what: 'shut-down' }); }, state); await p.waitForTimeout(300); check('hidden details keep the good night to two words', !/inished|Price/.test(await box().innerText())); await p.keyboard.press('Escape'); await p.evaluate(s => receive('state', s), state);
  await p.evaluate(s => receive('state', { ...s, first: true, trial: true }), state); check('a new PC gets the first evening', /This is your field[\s\S]*Close Duskgrass/.test(await box().innerText()) && await p.evaluate(() => M.to[3] === 1 && M.lists[3].length === 1)); await shot('first');
  await box().getByRole('button', { name: /^Done: Open Duskgrass/ }).click(); check('the first thing is crossed off and grows a flower', await box().locator('.struck').count() === 1 && /flower is waiting in the field/.test(await box().innerText()) && await p.evaluate(() => JSON.parse(localStorage.getItem('field-flowers')).list.some(f => f.id === 'first run')) && await box().isVisible()); await p.waitForTimeout(500); await shot('crossed');
  await p.getByRole('button', { name: 'Begin' }).click(); check('Begin goes to the box', !await box().isVisible() && await p.evaluate(() => document.activeElement.id === 'find')); await p.waitForTimeout(3500); await shot('begun');
  await p.evaluate(s => receive('state', { ...s, first: true, trial: true }), state); check('only once', !await box().isVisible()); await p.fill('#find', '');
  await p.goto(`http://127.0.0.1:${srv.address().port}/?step&real&demo=${encodeURIComponent('2026-12-23T23:30:00+05:30')}`); await p.waitForFunction('window.receive'); await p.evaluate(([s, t]) => { receive('state', s); receive('back', { since: t }); }, [state, since]);
  check('late at night the welcome holds back what can wait', /Welcome back/.test(await box().innerText()) && !/need you|Design work/.test(await box().innerText())); await p.keyboard.press('Escape');
  await p.evaluate(() => receive('page', 'sound')); const inFrame = () => p.evaluate(() => document.querySelector('#finder').parentNode.id);
  check('an inner page has the same box to ask in', await inFrame() === 'stage' && await p.locator('#find').isVisible());
  await p.evaluate(s => { receive('state', { ...s, options: { bar: true, startKey: true, canStart: true } }); receive('page', 'settings'); }, state); const note = () => p.getByRole('button', { name: 'Start them now' });
  check('in a window copy a switch that needs the desktop copy says so', await note().count() === 1); await shot('needs-start');
  await p.evaluate(s => receive('state', { ...s, trial: false, options: { bar: true, startKey: true, canStart: true } }), state); check('and no longer in the desktop copy', await note().count() === 0);
  await p.keyboard.type('z'); check('typing stays on the page', await p.inputValue('#find') === 'z' && await p.locator('#open').isVisible());
  await p.keyboard.press('Escape'); await p.keyboard.press('Escape'); check('and the box goes home with you', await inFrame() === 'glance');
  await b.close(); srv.close(); process.exit(bad ? 1 : 0);
})();
