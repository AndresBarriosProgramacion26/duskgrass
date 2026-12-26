// Builds the in-browser demo and uses it as a visitor would, on a PC's screen and a phone's. node test/demo.js <out folder for pictures>
const { chromium } = require('playwright'), http = require('http'), fs = require('fs'), path = require('path'), os = require('os'), { execFileSync } = require('child_process');
const out = process.argv[2] || os.tmpdir(), site = fs.mkdtempSync(path.join(os.tmpdir(), 'demo-'));
fs.cpSync(['../release/public/docs', '../docs'].map(d => path.join(__dirname, d)).find(d => fs.existsSync(path.join(d, 'site.css'))), site, { recursive: true });   // the demo page takes its letters from the site
execFileSync(process.platform === 'win32' ? 'python' : 'python3', ['-I', path.join(__dirname, '../release/demo.py'), path.join(__dirname, '..'), path.join(site, 'try')]);
const types = { '.html': 'text/html; charset=utf-8', '.js': 'text/javascript; charset=utf-8', '.css': 'text/css; charset=utf-8', '.woff2': 'font/woff2', '.svg': 'image/svg+xml' };
const srv = http.createServer((q, r) => { let f = path.join(site, decodeURIComponent(q.url.split('?')[0])); if (f.endsWith(path.sep) || f.endsWith('/')) f += 'index.html';
  if (!f.startsWith(site) || !fs.existsSync(f)) { r.writeHead(404); return r.end(); } r.writeHead(200, { 'Content-Type': types[path.extname(f)] || 'application/octet-stream' }); r.end(fs.readFileSync(f)); }).listen(0);
let bad = 0; const check = (name, ok) => { if (!ok) bad++; console.log((ok ? 'ok    ' : 'WRONG ') + name); };
(async () => {
  const b = await chromium.launch({ executablePath: process.env.CHROME || (require('fs').existsSync('/usr/bin/google-chrome') ? '/usr/bin/google-chrome' : undefined), args: ['--use-angle=swiftshader', '--enable-unsafe-swiftshader', '--no-sandbox'] });
  const base = `http://127.0.0.1:${srv.address().port}`;
  const open = async (w, h) => { const p = await b.newPage({ viewport: { width: w, height: h } }); p.setDefaultTimeout(60000);
    p.on('pageerror', e => check('no script error: ' + e.message, false)); p.on('console', m => m.type() === 'error' && check('no console error: ' + m.text().slice(0, 160), false));
    p.on('request', r => r.url().startsWith(base) || r.url().startsWith('data:') || check('nothing is asked of another site: ' + r.url(), false));
    await p.goto(base + '/try/'); const f = p.frameLocator('iframe'); await f.locator('#areas .area').first().waitFor(); await f.locator('#today .row').first().waitFor(); return { p, f }; };
  const shot = (p, n) => p.screenshot({ path: path.join(out, n + '.jpg'), type: 'jpeg', quality: 80 });
  const ask = async (p, f, i) => { await p.locator('.tries button').nth(i).click(); await f.locator('#results button').first().waitFor(); await f.locator('#find').press('Enter'); };
  const has = (f, sel, re) => f.locator(sel).filter({ hasText: re }).first().waitFor({ timeout: 20000 }).then(() => true, () => false);
  for (const [name, w, h] of [['desk', 1440, 900], ['phone', 390, 844]]) {
    const { p, f } = await open(w, h); const box = await f.locator('#find').boundingBox();
    check(name + ': the box is on the first screen', box && box.y + box.height < h && box.x >= 0 && box.x + box.width <= w); await shot(p, name + '-home');
    check(name + ': nothing is wider than the screen', await f.locator('body').evaluate(e => e.ownerDocument.documentElement.scrollWidth <= innerWidth));
    await ask(p, f, 0); check(name + ': put away lists first', await has(f, '#open', /Nothing has moved yet/)); await shot(p, name + '-away');
    await f.getByRole('button', { name: 'Move 6 files' }).click(); check(name + ': then moves', await has(f, '#open', /6 files put away/));
    await f.getByRole('button', { name: 'Undo' }).click(); check(name + ': and Undo brings them back', await has(f, '#open', /brought back/));
    await ask(p, f, 1); check(name + ': what is waiting', await has(f, '#open', /Waiting on you[\s\S]*till report/));
    await f.getByRole('button', { name: 'Done: Check the till report' }).click(); check(name + ': one is done', await has(f, '#open .row.gone', /Done/));
    await ask(p, f, 2); check(name + ': the year', await has(f, '#open', /things finished/)); await shot(p, name + '-year');
    await ask(p, f, 3); check(name + ': a reminder is kept', await has(f, '#reply, #say', /Kept until/));
    await p.close(); }
  { const { p, f } = await open(1440, 900); const seen = [];
    for (let i = 0; i < 45; i++) { await p.keyboard.press('Tab'); seen.push(await p.evaluate(() => { let e = document.activeElement; if (e.tagName === 'IFRAME') e = e.contentDocument.activeElement; return (e.getAttribute('aria-label') || e.textContent || e.tagName).trim().slice(0, 40); })); }
    check('the keyboard alone reaches the suggestions and then the box', seen.includes('put my downloads away') && seen.includes('Ask, find or open anything'));
    await f.locator('#find').fill('settings'); await f.locator('#find').press('Enter'); check('settings open', await has(f, '#open', /Settings/)); await f.locator('#open .title').press('Escape').catch(() => p.keyboard.press('Escape'));
    await p.locator('#music').click(); check('music starts and says so', await p.locator('#music').getAttribute('aria-pressed') === 'true'); await p.locator('#music').click();
    await p.close(); }
  { const p = await b.newPage({ viewport: { width: 1440, height: 900 }, reducedMotion: 'reduce' }); await p.goto(base + '/try/'); await p.frameLocator('iframe').locator('#areas .area').first().waitFor(); await p.waitForTimeout(2500);
    const before = await p.screenshot({ clip: { x: 0, y: 780, width: 1440, height: 120 } }); await p.waitForTimeout(1500);
    check('with less motion asked for, the field is still', before.equals(await p.screenshot({ clip: { x: 0, y: 780, width: 1440, height: 120 } }))); await p.close(); }
  await b.close(); srv.close(); fs.rmSync(site, { recursive: true, force: true }); console.log('demo PASSED:', !bad ? 'True' : 'False'); process.exit(bad ? 1 : 0);
})();
