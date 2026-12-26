// The bar changes its buttons in place: one made anew under the pointer would lose the click. node test/barkeep.js <out folder>
const { chromium } = require('playwright'), http = require('http'), fs = require('fs'), path = require('path');
const web = path.join(__dirname, '../web'), types = { html: 'text/html', js: 'text/javascript', css: 'text/css' };
const srv = http.createServer((q, r) => { const f = path.join(web, path.basename(q.url.split('?')[0])); if (!fs.existsSync(f)) { r.writeHead(204); return r.end(); } r.writeHead(200, { 'Content-Type': types[path.extname(f).slice(1)] }); r.end(fs.readFileSync(f)); });
let bad = 0; const check = (n, ok, more = '') => { if (!ok) bad++; console.log(ok ? 'ok   ' : 'WRONG', n, ok ? '' : more); };
srv.listen(0, '127.0.0.1', async () => {
  const b = await chromium.launch({ executablePath: process.env.CHROME || '/usr/bin/google-chrome' }), p = await b.newPage({ viewport: { width: 1920, height: 48 } }), errors = []; p.on('pageerror', e => errors.push(String(e)));
  await p.goto(`http://127.0.0.1:${srv.address().port}/bar.html?demo=2026-12-24T10:00:00`);
  const windows = (title, front) => [{ id: 'a', app: 'Zen', title, front }, { id: 'b', app: 'Claude', title: 'Claude', front: !front }];
  const icon = look => [{ id: '1', tip: 'Mail', look, src: 'data:,' + look }];
  await p.evaluate(([w, t]) => { receive('windows', w); receive('tray', t); window.was = [...document.querySelectorAll('#open button, #icons button, #icons img')]; }, [windows('One page', true), icon(1)]);
  const at = await p.locator('#open button', { hasText: 'Zen' }).boundingBox(); await p.mouse.move(at.x + at.width / 2, 24); await p.mouse.down();
  await p.evaluate(([w, t]) => { receive('windows', w); receive('tray', t); window.clicked = false; document.querySelectorAll('#open button')[1].addEventListener('click', () => window.clicked = true); }, [windows('Another page', false), icon(2)]);
  await p.mouse.up();
  check('the same buttons after a title, the front window and an icon changed', await p.evaluate(() => [...document.querySelectorAll('#open button, #icons button, #icons img')].every((e, i) => e === was[i])));
  check('a press that spans the change still clicks', await p.evaluate(() => window.clicked));
  check('what changed is shown', await p.evaluate(() => document.querySelector('#open .on').innerText === 'Claude' && document.querySelectorAll('#open button')[1].title === 'Another page' && document.querySelector('#icons img').getAttribute('src') === 'data:,2'));
  await p.evaluate(() => { receive('windows', [{ id: 'c', app: 'Excel', title: 'x', front: true }, { id: 'a', app: 'Zen', title: 'y', front: false }]); receive('tray', []); });
  check('programs that come and go keep their order', await p.evaluate(() => [...document.querySelectorAll('#open button')].map(e => e.innerText).join() === 'Excel,Zen' && !document.querySelector('#icons button')));
  check('no errors on the page', !errors.length, errors.join('; '));
  await b.close(); srv.close(); process.exit(bad ? 1 : 0);
});
