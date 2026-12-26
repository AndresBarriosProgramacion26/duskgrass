# Films the real interface, with made-up data, one shot at a time. python3 -I release/studio/capture.py <work> <shot>...
# It borrows the made-up helper and data from test/shots.js.
import json, os, subprocess, sys

work, shots = os.path.abspath(sys.argv[1]), sys.argv[2:]
here = os.path.dirname(os.path.abspath(__file__))
root = os.path.dirname(os.path.dirname(here))
board = json.load(open(os.path.join(here, 'storyboard.json')))
s = open(os.path.join(root, 'test/shots.js')).read()
s = s.replace("'/usr/bin/google-chrome'", "process.env.CHROME || '/opt/pw-browsers/chromium'")
hook = 'http.createServer((q, r) => {'
assert hook in s
year = r'''
  if (q.url === '/year') { let k = 7; const R = () => (k = k * 16807 % 2147483647) / 2147483647, days = [];
    const jobs = ['Price list', 'Stock count', 'Course notes', 'Website', 'Quotation', 'Study plan', 'Photos sorted', 'Invoices'];
    for (let i = 330; i >= 0; i--) { const d = new Date(Date.UTC(2026, 11, 23) - i * 864e5); if (R() < .1) continue;
      days.push({ day: d.toISOString().slice(0, 10), here: Math.round(3600 * (2 + R() * 8)), did: jobs.slice(0, Math.floor(R() * R() * 4.5)).map((t, j) => ({ id: i + '-' + j, text: t })) }); }
    r.writeHead(200, { 'Content-Type': 'application/json' }); return r.end(JSON.stringify({ on: true, days })); }'''
s = s.replace(hook, hook + year, 1)
# every file asked for is moved, so the numbers on screen agree
old = "moved: q.url === '/away/undo' ? 5 : 4, left: q.url === '/away/undo' ? [] : [{ name: 'sales 2026.csv', why: 'It changed after you saw the list' }]"
assert old in s
s = s.replace(old, "moved: 6, left: []")
a, b = s.index('  await bar();\n'), s.index('  await b.close(); srv.close();')
film = r'''
  const fs2 = require('fs'), WORK = %WORK%, BOARD = %BOARD%;
  const scales = BOARD.shots.reduce((m, x) => (m[x.id] = x.scale || 2, m), {});
  const ctx = await b.newContext({ viewport: { width: 1280, height: 720 }, deviceScaleFactor: scales[%SHOTS%[0]], timezoneId: 'Asia/Colombo' });
  await ctx.addInitScript(() => { window.__t = 0; const later = window.setTimeout.bind(window); window.setTimeout = (f, ms, ...a) => ms >= 30000 ? 0 : later(f, ms, ...a); window.setInterval = () => 0; performance.now = () => window.__t; window.requestAnimationFrame = cb => setTimeout(() => cb(window.__t), 20); window.cancelAnimationFrame = id => clearTimeout(id); });
  const load = async when => { const p = await ctx.newPage(); p.on('pageerror', e => console.log('ERROR', e.message));
    await p.goto(`http://127.0.0.1:${srv.address().port}/?step&demo=${encodeURIComponent(when)}`); await p.waitForFunction('window.receive'); await p.evaluate(([s, c]) => { receive('state', s); receive('pc', c); }, [state, pc]); return p; };
  for (const id of %SHOTS%) {
    const shot = BOARD.shots.find(x => x.id === id), total = Math.round(shot.secs * BOARD.fps), dir = `${WORK}/frames/${id}`;
    fs2.rmSync(dir, { recursive: true, force: true }); fs2.mkdirSync(dir, { recursive: true });
    const p = await load(id === 'end' ? '2026-12-23T21:40:00+05:30' : '2026-12-23T10:24:00+05:30');
    let n = 0; const rects = {};
    const step = (ms = 1000 / BOARD.fps) => p.evaluate(ms => { window.__t += ms; advance(ms / 1000); }, ms);
    const film = async count => { for (let i = 0; i < count && n < total; i++) { await step(); await p.screenshot({ path: `${dir}/${String(n++).padStart(4, '0')}.jpg`, type: 'jpeg', quality: 94 }); } };
    const settle = async (k = 8) => { for (let i = 0; i < k; i++) await step(100); await p.evaluate(() => document.getAnimations().forEach(a => a.finish())); };
    const rect = async (name, sel) => { const r = await p.evaluate(sel => { const all = [...document.querySelectorAll(sel)].map(e => e.getBoundingClientRect()).filter(r => r.width && r.height); if (!all.length) return null;
        const x = Math.min(...all.map(r => r.left)), y = Math.min(...all.map(r => r.top)); return [x, y, Math.max(...all.map(r => r.right)) - x, Math.max(...all.map(r => r.bottom)) - y]; }, sel); if (r) rects[name] = r; else console.log('MISSING', id, sel); };
    const fill = async words => { await p.fill('#find', words); await p.keyboard.press('Enter'); };
    const away = async () => { await fill('put my downloads away'); await p.waitForSelector('.awaylist .row'); await settle(); };
    await p.mouse.move(1276, 716); await settle();
    if (id === 'bloom' || id === 'year') { await fill('my year'); await p.waitForSelector('.meadow'); await p.evaluate(() => document.getAnimations().forEach(a => a.finish()));
      if (id === 'year') { await settle(32); } else { for (let i = 0; i < 9; i++) await step(100); }
      rects.meadow = [40, 380, 1200, 320]; await film(total); }
    if (id === 'home') { await rect('box', '#find'); await film(total); }
    if (id === 'type') { await p.locator('#find').focus(); for (const c of 'put my downloads away') { await p.keyboard.type(c); await film(3); } await film(total); await rect('results', '#find, #results button'); }
    if (id === 'list') { await away(); await rect('list', '.awaylist'); await rect('button', '#open .btn'); await film(total); }
    if (id === 'done') { await away(); await p.getByRole('button', { name: 'Move 6 files' }).click(); await p.waitForSelector('text=6 files put away'); await settle(); rects.done = [20, 20, 460, 270]; await film(total); }
    if (id === 'flower') { rects.blade = [150, 500, 420, 220]; await film(20); await fill('finished the price list'); await film(24); await fill('finished the course notes'); await film(24); await fill('finished the quotation'); await film(total); }
    if (id === 'end') { await fill('touch grass'); await settle(20); rects.meadow = [0, 0, 1280, 720]; await film(total); }
    fs2.writeFileSync(`${dir}/rects.json`, JSON.stringify(rects)); console.log('shot', id, n); await p.close();
  }
'''
film = film.replace('%WORK%', json.dumps(work)).replace('%BOARD%', json.dumps(board)).replace('%SHOTS%', json.dumps(shots))
js = os.path.join(root, 'test', '_studio_%s.js' % shots[0])
open(js, 'w').write(s[:a] + film + s[b:])
try:
    env = dict(os.environ)
    env.setdefault('NODE_PATH', subprocess.run(['npm', 'root', '-g'], capture_output=True, text=True).stdout.strip())
    sys.exit(subprocess.run(['node', js, work + '/unused'], cwd=root, env=env).returncode)
finally:
    os.remove(js)
