// Checks what is offered and what was learned, with a made-up helper. node test/learn.js <out folder>
const { chromium } = require('playwright'), http = require('http'), fs = require('fs'), path = require('path');
const out = process.argv[2], web = path.join(__dirname, '../web'), day = JSON.parse(fs.readFileSync(path.join(__dirname, 'day.json')));
const types = { html: 'text/html', js: 'text/javascript', css: 'text/css', jpg: 'image/jpeg' };
const jobs = [{ name: 'night', does: 'Work mode, then Open Zen' }];
let usual = [{ what: 'mode', name: 'Work' }, { what: 'mode', name: 'Learn' }, { what: 'app', name: 'Zen' }, { what: 'game', name: '359550' }], words = [{ said: 'my pad', what: 'app', name: 'Zen', on: true }, { said: 'desk time', what: 'mode', name: 'Work', then: [{ what: 'app', name: 'Zen' }], on: false }], functions = [{ id: '~fire up {} |app', before: 'fire up', after: '', what: 'app', from: ['fire up pad', 'fire up zen'], on: true }], sent = [], did = [];
const T = s => Date.parse('2026-12-' + s + ':00+05:30');
const srv = http.createServer((q, r) => { const u = new URL(q.url, 'http://x'), give = v => { r.writeHead(200, { 'Content-Type': 'application/json' }); r.end(JSON.stringify(v)); };
  if (u.pathname === '/apps') return give([]); if (u.pathname === '/flow/said') return give({}); if (u.pathname === '/usual') return give({ list: usual });
  if (u.pathname === '/learned') return give({ on: true, saved: 12, functions, words, jobs, usual: usual.slice(1), never: [], record: { offered: 20, right: 14 } });
  if (u.pathname.startsWith('/learned/') || u.pathname.startsWith('/kept/') || u.pathname === '/set' || u.pathname === '/do') { let b = ''; q.on('data', d => b += d); q.on('end', () => { (u.pathname === '/do' ? did : sent).push([u.pathname, JSON.parse(b || '{}')]); give({}); }); return; }
  const p = path.join(web, u.pathname.replace(/^\/$/, '/index.html')); if (!fs.existsSync(p)) { r.writeHead(204); return r.end(); }
  r.writeHead(200, { 'Content-Type': types[p.split('.').pop()], 'Content-Security-Policy': "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:" }); r.end(fs.readFileSync(p)); }).listen(0);
const state = { areas: [{ id: 'study', name: 'Study', words: ['course'], day: ['personal'] }], hide: false, name: 'EXAMPLE', boot: T('23T09:00'), capture: true, web: true, brief: true, options: { noChanged: true }, notes: true, day, drive: { letter: 'D' }, apps: ['Zen'], games: [{ id: '359550', name: "Tom Clancy's Rainbow Six® Siege X", size: 1 }], modes: ['Work', 'Learn'].map((name, i) => ({ name, on: !i, about: '' })) };
let bad = 0; const check = (name, ok) => { if (!ok) bad++; console.log((ok ? 'ok    ' : 'WRONG ') + name); };
(async () => {
  const b = await chromium.launch({ executablePath: process.env.CHROME || '/usr/bin/google-chrome', args: ['--use-angle=swiftshader', '--enable-unsafe-swiftshader', '--no-sandbox'] });
  const p = await b.newPage({ viewport: { width: 1920, height: 1080 }, timezoneId: 'Asia/Colombo' }); p.setDefaultTimeout(4000); p.on('pageerror', e => { bad++; console.log('ERROR', e.message); }); p.on('console', m => m.type() === 'error' && (bad++, console.log('ERROR', m.text().slice(0, 200))));
  await p.goto(`http://127.0.0.1:${srv.address().port}/?step&real&demo=${encodeURIComponent('2026-12-23T14:24:00+05:30')}`); await p.waitForFunction('window.receive');
  const now = (o = {}) => p.evaluate(s => receive('state', s), { ...state, ...o }), text = () => p.locator('#open').innerText(), list = () => p.locator('#results').innerText(), wait = ms => p.waitForTimeout(ms), by = n => p.getByRole('button', { name: n });
  fs.mkdirSync(out, { recursive: true }); await now(); await wait(150);
  await p.click('#find'); await wait(400);
  check('the empty box offers what is usual, without the mode already on', /Learn mode[\s\S]*Zen[\s\S]*Rainbow Six Siege X/.test(await list()) && !/Work mode/.test(await list()));
  await p.screenshot({ path: path.join(out, 'usual.png') });
  await p.keyboard.press('Escape'); await wait(200); check('Escape puts it away', !(await list()).trim());
  await p.click('#find'); await wait(400); await p.locator('#results button', { hasText: 'Zen' }).click(); await wait(400);
  check('a press opens it', did.some(([, b]) => b.what === 'app' && b.name === 'Zen'));
  await p.fill('#find', 'settings'); await p.keyboard.press('Enter'); await wait(1200);
  check('each record that is kept has a switch and a clear', await p.getByRole('button', { name: /^Clear / }).count() === 13 && await p.getByRole('switch', { name: 'What changed on this PC' }).getAttribute('aria-checked') === 'false');
  await p.screenshot({ path: path.join(out, 'kept.png') });
  await by('Clear Reminders and what waits').click(); await wait(200); await p.getByRole('switch', { name: 'Missed requests' }).click(); await wait(400);
  check('they are cleared and switched off the same way', sent.map(s => s[0] + ' ' + s[1].name + ' ' + (s[1].what || '')).join() === '/kept/clear waiting ,/set off misses'); sent.length = 0;
  await p.locator('#open .row', { hasText: 'What it has learned' }).click(); await wait(600);
  check('what was learned is shown', /14 of the last 20[\s\S]*Likely next[\s\S]*“my pad”[\s\S]*Means Zen/.test(await text()));
  await p.screenshot({ path: path.join(out, 'learned.png') });
  check('fixed functions are shown with what is on', /12 things done without the AI[\s\S]*“fire up …”[\s\S]*Any program. No AI needed[\s\S]*Work mode, then Zen. Off until you say yes/.test(await text()));
  check('a saved job is shown with its steps', /“night”[\s\S]*Saved job: Work mode, then Open Zen. No AI needed/.test(await text()));
  await p.locator('#open .row', { hasText: '“night”' }).getByRole('button', { name: 'Forget' }).click(); await wait(300);
  check('and can be forgotten', sent.map(s => s[0] + ' ' + s[1].name).join() === '/learned/job/forget,night'.replace(',', ' ')); sent = [];
  await by('Use it').click(); await wait(300); await by('Remove').click(); await wait(300);
  check('one is started by a yes and another taken away', sent.map(s => s[0] + ' ' + s[1].name).join() === '/learned/use =desk time,/learned/remove ~fire up {} |app'); sent = [];
  await p.locator('#open .row', { hasText: '“my pad”' }).getByRole('button', { name: 'Forget' }).click(); await wait(300); await by('Don’t offer').first().click(); await wait(300); await by('Forget it all').click(); await wait(300);
  check('each thing can be taken back', sent.map(s => s[0]).join() === '/learned/forget,/learned/never,/learned/clear' && sent[0][1].name === 'my pad' && sent[1][1].what === 'mode');
  await now({ hide: true }); await wait(400); check('hidden details hide it', !/my pad/.test(await text()));
  await p.getByRole('button', { name: 'Back' }).click(); await wait(600); await p.keyboard.press('Escape'); await wait(900); await p.click('#find'); await wait(400); check('hidden details offer nothing', !(await list()).trim());
  await b.close(); srv.close(); console.log(bad ? bad + ' wrong' : 'all right'); process.exit(bad ? 1 : 0);
})();
