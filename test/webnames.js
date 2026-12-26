// A web service is offered in the box by its name, only when no program here has it. node test/webnames.js
const { chromium } = require('playwright'), http = require('http'), fs = require('fs'), path = require('path');
const web = path.join(__dirname, '../web'), types = { html: 'text/html', js: 'text/javascript', css: 'text/css' }, sent = [];
const answers = { ai: { list: [] }, parts: { list: [] }, apps: ['Zoom Workplace'], webnames: [{ name: 'WhatsApp', url: 'https://web.whatsapp.com/' }, { name: 'Zoom', url: 'https://app.zoom.us/wc' }, { name: 'X', also: ['twitter'], url: 'https://x.com/' }] };
const srv = http.createServer((q, r) => { const name = new URL(q.url, 'http://x').pathname.slice(1) || 'index.html'; let b = '';
  q.on('data', d => b += d).on('end', () => { if (q.method === 'POST') { try { sent.push([name, JSON.parse(b || '{}')]); } catch {} }
    if (answers[name] !== undefined || q.method === 'POST') { r.writeHead(200, { 'Content-Type': 'application/json' }); return r.end(JSON.stringify(answers[name] ?? {})); }
    try { const f = fs.readFileSync(path.join(web, name)); r.writeHead(200, { 'Content-Type': types[name.split('.').pop()] }); r.end(f); } catch { r.writeHead(404); r.end(); } }); }).listen(0, '127.0.0.1');
let bad = 0; const check = (name, ok, more = '') => { if (!ok) bad++; console.log((ok ? 'ok    ' : 'WRONG ') + name, ok ? '' : more); };
(async () => {
  const b = await chromium.launch({ executablePath: process.env.CHROME || '/usr/bin/google-chrome', args: ['--use-angle=swiftshader', '--enable-unsafe-swiftshader', '--no-sandbox'] });
  const p = await b.newPage({ viewport: { width: 1920, height: 1080 } }); p.on('pageerror', e => { bad++; console.log('ERROR', e.message); });
  await p.goto(`http://127.0.0.1:${srv.address().port}/?step&real&demo=${encodeURIComponent('2026-12-23T10:24:00+05:30')}`); await p.waitForFunction('window.receive');
  await p.evaluate(() => receive('state', { areas: [], hide: false, options: {}, day: {}, apps: [], games: [], modes: [], drive: { letter: 'D' } }));
  const type = async q => { await p.fill('#find', ''); await p.fill('#find', q); await p.waitForTimeout(400); return p.locator('#results').innerText(); };
  await p.click('#find'); await type('a'); await p.waitForTimeout(400);
  check('a service is offered by its name', /WhatsApp\s+Web/.test(await type('whats')));
  check('and by another name people say', /(^|\n)X\s+Web/.test(await type('twitter')));
  check('not when a program here has the name', !/Zoom\s+Web/.test(await type('zoom')));
  await type('whatsapp'); await p.locator('#results button', { hasText: /^WhatsApp/ }).first().click(); await p.waitForTimeout(200);
  check('choosing it asks for the app by that name', sent.some(s => s[0] === 'do' && s[1].what === 'app' && s[1].name === 'WhatsApp'), JSON.stringify(sent));
  await b.close(); srv.close(); console.log(bad ? bad + ' wrong' : 'all right'); process.exit(bad ? 1 : 0);
})();
