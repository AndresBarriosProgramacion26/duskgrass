// Projects and phone or Android apps said outright in the box go to their own action, with no AI set up. node test/guestwords.js
const { chromium } = require('playwright'), http = require('http'), fs = require('fs'), path = require('path');
const web = path.join(__dirname, '../web'), types = { html: 'text/html', js: 'text/javascript', css: 'text/css' }, sent = [];
const answers = { ai: { ready: false, list: [] }, parts: { list: [] }, apps: [], webnames: [] }, missing = 'Projects need WSL, and it is not set up on this PC';
const srv = http.createServer((q, r) => { const name = new URL(q.url, 'http://x').pathname.slice(1) || 'index.html'; let b = '';
  q.on('data', d => b += d).on('end', () => { if (q.method === 'POST') { try { sent.push([name, JSON.parse(b || '{}')]); } catch {} }
    if (name === 'do') { r.writeHead(400, { 'Content-Type': 'text/plain' }); return r.end(missing); }
    if (answers[name] !== undefined || q.method === 'POST') { r.writeHead(200, { 'Content-Type': 'application/json' }); return r.end(JSON.stringify(answers[name] ?? {})); }
    try { const f = fs.readFileSync(path.join(web, name)); r.writeHead(200, { 'Content-Type': types[name.split('.').pop()] }); r.end(f); } catch { r.writeHead(404); r.end(); } }); }).listen(0, '127.0.0.1');
let bad = 0; const check = (name, ok, more = '') => { if (!ok) bad++; console.log((ok ? 'ok    ' : 'WRONG ') + name, ok ? '' : more); };
(async () => {
  const b = await chromium.launch({ executablePath: process.env.CHROME || '/usr/bin/google-chrome', args: ['--use-angle=swiftshader', '--enable-unsafe-swiftshader', '--no-sandbox'] });
  const p = await b.newPage({ viewport: { width: 1920, height: 1080 } }); p.on('pageerror', e => { bad++; console.log('ERROR', e.message); });
  await p.goto(`http://127.0.0.1:${srv.address().port}/?step&real&demo=${encodeURIComponent('2026-12-23T10:24:00+05:30')}`); await p.waitForFunction('window.receive');
  await p.evaluate(() => receive('state', { areas: [], hide: false, options: {}, day: {}, apps: [], games: [], modes: [], drive: { letter: 'D' } }));
  for (const [said, what, name] of [['start the project proof', 'project', 'proof'], ['stop the project proof', 'project-stop', 'proof'], ['open calculator on my phone', 'phone', 'calculator'], ['open Settings on Android', 'android', 'Settings']]) {
    sent.length = 0; await p.click('#find'); await p.fill('#find', said); await p.waitForTimeout(400); await p.press('#find', 'Enter'); await p.waitForTimeout(400);
    check(said, sent.some(s => s[0] === 'do' && s[1].what === what && s[1].name === name), JSON.stringify(sent));
    check('and what is missing is said', (await p.locator('body').innerText()).includes(missing));
  }
  await b.close(); srv.close(); console.log(bad ? bad + ' wrong' : 'all right'); process.exit(bad ? 1 : 0);
})();
