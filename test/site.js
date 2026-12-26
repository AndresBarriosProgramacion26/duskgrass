// The front page as a visitor uses it: cross the list off, follow it into the demo. node test/site.js <out folder>   (REPO in the pages is left as it is)
const { chromium } = require('playwright'), http = require('http'), fs = require('fs'), path = require('path'), os = require('os'), { execFileSync } = require('child_process');
const out = process.argv[2] || os.tmpdir(), site = fs.mkdtempSync(path.join(os.tmpdir(), 'site-')), root = path.join(__dirname, '..');
fs.cpSync(['release/public/docs', 'docs'].map(d => path.join(root, d)).find(d => fs.existsSync(path.join(d, 'site.css'))), site, { recursive: true });   // the public copy has it at docs/
execFileSync(process.platform === 'win32' ? 'python' : 'python3', ['-I', path.join(root, 'release/demo.py'), root, path.join(site, 'try')]);
const types = { '.html': 'text/html; charset=utf-8', '.js': 'text/javascript', '.css': 'text/css', '.woff2': 'font/woff2', '.jpg': 'image/jpeg', '.mp4': 'video/mp4' };
let bytes = 0;
const srv = http.createServer((q, r) => { let f = path.join(site, decodeURIComponent(q.url.split('?')[0])); if (q.url.split('?')[0].endsWith('/')) f = path.join(f, 'index.html');
  if (!f.startsWith(site) || !fs.existsSync(f)) { r.writeHead(404); return r.end(); } const b = fs.readFileSync(f); bytes += b.length; r.writeHead(200, { 'Content-Type': types[path.extname(f)] || 'application/octet-stream' }); r.end(b); }).listen(0);
let bad = 0; const check = (name, ok) => { if (!ok) bad++; console.log((ok ? 'ok    ' : 'WRONG ') + name); };
(async () => {
  const b = await chromium.launch({ executablePath: process.env.CHROME || (require('fs').existsSync('/usr/bin/google-chrome') ? '/usr/bin/google-chrome' : undefined), args: ['--use-angle=swiftshader', '--enable-unsafe-swiftshader', '--no-sandbox'] }), base = `http://127.0.0.1:${srv.address().port}`;
  for (const [name, w, h, motion] of [['desk', 1440, 900, 'no-preference'], ['phone', 390, 700, 'no-preference'], ['still', 390, 700, 'reduce']]) {
    const p = await b.newPage({ viewport: { width: w, height: h }, reducedMotion: motion }); p.setDefaultTimeout(60000);
    p.on('pageerror', e => check('no script error: ' + e.message, false)); p.on('console', m => m.type() === 'error' && check('no console error: ' + m.text().slice(0, 160), false));
    p.on('request', r => r.url().startsWith(base) || r.url().startsWith('data:') || check('nothing is asked of another site: ' + r.url(), false));
    bytes = 0; await p.goto(base + '/'); await p.evaluate(() => document.fonts.ready); await p.waitForTimeout(1500);
    if (name === 'phone') check(`the first screen is light (${Math.round(bytes / 1024)} KB before pictures lower down)`, bytes < 1.2e6);
    check(name + ': nothing is wider than the screen', await p.evaluate(() => document.documentElement.scrollWidth <= innerWidth));
    await p.screenshot({ path: path.join(out, `site-${name}.jpg`), type: 'jpeg', quality: 80 });
    for (let i = 0; i < 4; i++) { await p.locator('.job').nth(i).focus(); await p.keyboard.press('Enter'); }
    await p.locator('#till.out').waitFor(); await p.waitForTimeout(2200);
    await p.locator('#till').evaluate(e => Promise.all(e.getAnimations({ subtree: true }).map(a => a.finished.catch(() => {}))));   // a slow machine is still printing it
    const till = await p.locator('#till').boundingBox(); check(`${name}: the receipt fits the first screen (top ${Math.round(till.y)}, bottom ${Math.round(till.y + till.height)} of ${h})`, till.y >= 0 && till.y + till.height <= h);
    await p.screenshot({ path: path.join(out, `site-${name}-till.jpg`), type: 'jpeg', quality: 80 });
    await p.getByRole('link', { name: 'TRY THE REAL SCREEN' }).click(); await p.frameLocator('iframe').locator('#today .row').first().waitFor();
    check(name + ': the receipt leads into the demo', p.url().endsWith('/try/')); await p.screenshot({ path: path.join(out, `site-${name}-demo.jpg`), type: 'jpeg', quality: 80 });
    await p.getByRole('link', { name: 'Duskgrass, back to the start' }).click(); await p.getByRole('link', { name: 'try it ↓' }).click(); await p.waitForFunction(() => Math.abs(document.querySelector('#try').getBoundingClientRect().top) < 200, null, { timeout: 15000 }).catch(() => {});   // a slow machine scrolls slowly
    check(name + ': try it goes down to the ways to try', await p.locator('#try').evaluate(e => Math.abs(e.getBoundingClientRect().top) < 200));
    await p.screenshot({ path: path.join(out, `site-${name}-try.jpg`), type: 'jpeg', quality: 80 }); await p.close();
  }
  await b.close(); srv.close(); fs.rmSync(site, { recursive: true, force: true }); console.log('site PASSED:', !bad ? 'True' : 'False'); process.exit(bad ? 1 : 0);
})();
