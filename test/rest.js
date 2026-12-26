// The grass rests when nobody is there: node test/rest.js
const { chromium } = require('playwright'), http = require('http'), fs = require('fs'), path = require('path');
const web = path.join(__dirname, '../web'), types = { html: 'text/html', js: 'text/javascript', css: 'text/css' };
const srv = http.createServer((q, r) => { const f = path.join(web, q.url.split('?')[0].replace(/^\/$/, '/index.html')); const t = types[f.split('.').pop()]; if (!t || !fs.existsSync(f)) return r.end('{}'); r.writeHead(200, { 'Content-Type': t }); r.end(fs.readFileSync(f)); }).listen(0);
let bad = 0; const check = (name, ok) => { if (!ok) bad++; console.log((ok ? 'ok    ' : 'WRONG ') + name); };
(async () => {
  const b = await chromium.launch({ executablePath: process.env.CHROME || '/usr/bin/google-chrome', args: ['--use-angle=swiftshader', '--enable-unsafe-swiftshader', '--no-sandbox'] });
  const p = await b.newPage({ viewport: { width: 640, height: 360 } }); p.on('pageerror', e => { bad++; console.log('ERROR', e.message); });
  await p.addInitScript(() => { window.draws = 0; const f = WebGL2RenderingContext.prototype.drawArraysInstanced; WebGL2RenderingContext.prototype.drawArraysInstanced = function (...a) { window.draws++; return f.apply(this, a); }; });
  await p.goto(`http://127.0.0.1:${srv.address().port}/?demo=1&real`);
  const drawn = async () => { const a = await p.evaluate(() => window.draws); await p.waitForTimeout(1500); return (await p.evaluate(() => window.draws)) - a; };
  await p.waitForFunction('window.draws > 0', null, { timeout: 60000 });
  // a busy machine draws slowly at first: wait until it has stopped, not a fixed time
  let still = false; for (let i = 0; i < 40 && !still; i++) still = await drawn() === 0;
  check('it stands still when nobody is there', still);
  // the page hands the grass something new every few seconds: that is one frame each, not a reason to move
  await p.evaluate(() => { window.told = setInterval(() => window.field.show(1, true), 700); });
  const one = await p.evaluate(() => new Promise(r => { const a = window.draws; window.field.show(1, true); setTimeout(() => r(window.draws - a), 250); }));
  const many = await drawn(); check('news alone does not set it going', many > 0 ? many <= Math.max(one, 1) * 6 : true); await p.evaluate(() => clearInterval(window.told));
  await p.mouse.move(100, 200); await p.mouse.move(200, 210); check('and moves again with the mouse', await drawn() > 0);
  await b.close(); srv.close(); process.exit(bad ? 1 : 0);
})();
