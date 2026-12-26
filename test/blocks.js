// Draws panels of every kind over the page, with made-up words, and checks that nothing the AI wrote becomes markup.
// node test/blocks.js <folder for pictures>
const { chromium } = require('playwright'), http = require('http'), fs = require('fs'), path = require('path');
const out = process.argv[2], web = path.join(__dirname, '../web'), day = JSON.parse(fs.readFileSync(path.join(__dirname, 'day.json')));
const types = { html: 'text/html', js: 'text/javascript', css: 'text/css', jpg: 'image/jpeg' };
const sent = [];
let asks = 0;
const srv = http.createServer((q, r) => {
  if (q.method === 'POST') { let b = ''; q.on('data', d => b += d).on('end', () => { sent.push([q.url, b ? JSON.parse(b) : null]); r.writeHead(200, { 'Content-Type': 'application/json' }); r.end(q.url === '/ask' ? JSON.stringify({ action: 'show', id: 'p' + ++asks }) : '{}'); }); return; }
  const give = v => { r.writeHead(200, { 'Content-Type': 'application/json' }); r.end(JSON.stringify(v)); };
  if (q.url.startsWith('/find')) return give({ whole: true, files: [] });
  if (q.url === '/apps') return give([]);
  const f = path.join(web, q.url.split('?')[0].replace(/^\/$/, '/index.html'));
  if (!fs.existsSync(f)) { r.writeHead(204); return r.end(); }
  r.writeHead(200, { 'Content-Type': types[f.split('.').pop()], 'Content-Security-Policy': "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:" }); r.end(fs.readFileSync(f));
}).listen(0);
const state = { areas: [{ id: 'shop', name: 'Shop', words: [], day: ['business'] }, { id: 'study', name: 'Study', words: [], day: ['personal'] }], hide: false, name: 'EXAMPLE', boot: Date.parse('2026-12-22T09:00:00+05:30'), options: {}, day, drive: null, apps: ['Zen', 'Notepad'], games: [], modes: ['Work', 'Learn', 'Game', 'Relax'].map((name, i) => ({ name, on: !i, about: '' })) };
const panels = {
  table: ['SSD or hard disk for games', [{ type: 'table', columns: ['', 'SSD', 'Hard disk'], rows: [['Load times', 'Short', 'Long'], ['Price for 1 TB', 'Higher', 'Lower'], ['Noise', 'None', 'Some'], ['Good for', 'Games you play now', '<img src=x onerror=alert(1)>']] }]],
  chart: ['Monthly sales', [{ type: 'chart', kind: 'bar', unit: '', points: [{ label: 'January', value: 120 }, { label: 'February', value: 135 }, { label: 'March', value: 90 }, { label: 'April', value: 160 }] }, { type: 'chart', kind: 'line', unit: 'LKR', points: [{ label: '2023', value: 45000 }, { label: '2024', value: 50000 }, { label: '2025', value: 55000 }, { label: '2026', value: 62000 }] }]],
  form: ['A study session', [{ type: 'form', fields: [{ label: 'Subject', kind: 'text' }, { label: 'How long', kind: 'choice', options: ['25 min', '45 min', '1 hour'] }], submit: 'Plan it' }]],
  controls: ['Sound and disks', [{ type: 'control', what: 'volume', now: 35 }, { type: 'meter', what: 'disks', reading: [{ title: 'C: System', note: '345 of 465 GB used', part: 0.74 }, { title: 'E: Games', note: '910 of 931 GB used', part: 0.977 }] }]],
  choices: ['Start studying', [{ type: 'facts', pairs: [{ label: 'Next date', value: 'Exam in 12 days' }] }, { type: 'choice', text: 'What is tonight for?', options: ['Revise', 'Practise', 'Read ahead'] }, { type: 'buttons', buttons: [{ action: 'mode', name: 'Learn', label: 'Learn mode' }, { action: 'app', name: 'Notepad', label: 'Open Notepad' }, { action: 'page', name: 'waiting', label: 'Show waiting' }] }]],
};
let bad = 0; const check = (name, ok) => { if (!ok) bad++; console.log((ok ? 'ok    ' : 'WRONG ') + name); };
(async () => {
  const b = await chromium.launch({ executablePath: process.env.CHROME || '/usr/bin/google-chrome', args: ['--use-angle=swiftshader', '--enable-unsafe-swiftshader', '--no-sandbox'] });
  const p = await b.newPage({ viewport: { width: 1920, height: 1080 }, timezoneId: 'Asia/Colombo' });
  p.on('pageerror', e => { bad++; console.log('ERROR', e.message); }); p.on('dialog', d => { bad++; console.log('ERROR a dialog opened'); d.dismiss(); });
  await p.goto(`http://127.0.0.1:${srv.address().port}/?step&real&demo=2026-12-23T19:00:00`); await p.waitForFunction('window.receive');
  await p.evaluate(s => receive('state', s), state); await p.waitForTimeout(1500);
  const ask = async q => { await p.fill('#find', q); await p.evaluate(() => document.querySelector('#find').dispatchEvent(new Event('input'))); await p.getByRole('option', { name: new RegExp('^Ask: ') }).click(); await p.waitForTimeout(150); };
  const news = (title, blocks, done = true) => p.evaluate(d => receive('panel', d), { id: 'p' + asks, title, blocks, done, by: 'the AI on this PC' });
  for (const [name, [title, blocks]] of Object.entries(panels)) {
    await ask('show me the ' + name + ' please now'); await news(title, blocks.slice(0, 1), false); await news(title, blocks); await p.waitForTimeout(600);
    check(name + ': every block is drawn', await p.locator('#reply .panel .part').count() === blocks.length);
    check(name + ': no markup from the AI', await p.locator('#reply img, #reply script').count() === 0);
    const box = await p.locator('#reply').boundingBox();
    check(name + ': the card stays below the corner', box && box.y > 80);
    check(name + ': every block is tall enough to read', await p.locator('#reply .panel .part').evaluateAll(l => l.every(x => x.getBoundingClientRect().height > 30)));
    await p.screenshot({ path: path.join(out, 'panel-' + name + '.png') });
  }
  check('what the person typed is not marked', sent.some(([u, b]) => u === '/ask' && /^show me/.test(b.name) && !b.from));
  sent.length = 0; await p.getByRole('button', { name: 'Open Notepad' }).click(); await p.waitForTimeout(150);
  check('a button does what it says, by the usual way', sent.some(([u, b]) => u === '/do' && b.what === 'app' && b.name === 'Notepad'));
  sent.length = 0; await p.locator('#reply .choices button', { hasText: 'Revise' }).click(); await p.waitForTimeout(200);
  check('a choice is asked as the next request', sent.some(([u, b]) => u === '/ask' && b.name === 'Revise'));
  check('and it is marked as words an AI wrote', sent.some(([u, b]) => u === '/ask' && b.name === 'Revise' && b.from === 'panel'));
  await ask('show me a form to fill'); await news(...panels.form); sent.length = 0;
  await p.getByLabel('Subject').fill('Databases'); await p.getByRole('button', { name: '45 min' }).click(); await news(...panels.form);
  check('what is typed stays when more arrives', await p.getByLabel('Subject').inputValue() === 'Databases');
  await p.getByRole('button', { name: 'Plan it' }).click(); await p.waitForTimeout(200);
  check('a form is asked as the next request', sent.some(([u, b]) => u === '/ask' && b.name === 'Subject: Databases; How long: 45 min'));
  await ask('show me the sound slider now'); await news(...panels.controls); sent.length = 0;
  await p.locator('#reply input[type=range]').fill('60'); await p.waitForTimeout(400);
  check('the slider sets the sound', sent.some(([u, b]) => u === '/do' && b.what === 'volume' && b.name === '60'));
  await ask('one more panel please now'); await p.keyboard.press('Escape'); await news(...panels.table); await p.waitForTimeout(400);
  check('closed while drawing, it stays closed', await p.locator('#reply.on').count() === 0);
  console.log(bad ? bad + ' wrong' : 'all ok'); await b.close(); srv.close(); process.exit(bad ? 1 : 0);
})();
