# Takes the real pages, with made-up data, in each state the clip shows. python3 -I release/studio/changed/capture.py <work> [tall]
# It borrows the made-up helper and data from test/shots.js. The answers below have the words changeswatch.go gives.
import json, os, subprocess, sys

tall = sys.argv[2:] == ['tall']   # a narrow window, for the list on a tall screen
work = os.path.abspath(sys.argv[1]); os.makedirs(work, exist_ok=True)
here = os.path.dirname(os.path.abspath(__file__))
root = os.path.dirname(os.path.dirname(os.path.dirname(here)))
s = open(os.path.join(root, 'test/shots.js')).read()
s = s.replace("'/usr/bin/google-chrome'", "process.env.CHROME || '/opt/pw-browsers/chromium'")
hook = 'http.createServer((q, r) => {'
assert hook in s
answers = r'''
  const give2 = v => { r.writeHead(200, { 'Content-Type': 'application/json' }); r.end(JSON.stringify(v)); };
  const who = 'Windows does not record who', row = (id, name, what, when, more) => Object.assign({ id, name, what, when, who }, more);
  const printer = row('#1', 'Default printer', 'Office printer → Label printer', '23 Dec, between 10:00 and 10:10', { back: 'Put it back' });
  const rest = [row('#2', 'Name lookups (DNS) of Ethernet', 'automatic → 203.0.113.9', '22 Dec, between 18:20 and 18:30', { back: 'Put it back' }),
    row('#3', 'Example Updater starting with Windows', 'New: on', '22 Dec, between 14:00 and 14:10', { back: 'Stop it starting' }),
    row('#4', 'Example Graphics', '31.0.1 → 32.0.2', '21 Dec, between 08:00 and 08:10', { why: 'Windows keeps the old driver: Device Manager, Roll back driver, where the driver has it' })];
  if (q.url.startsWith('/changes')) return give2({ on: true, list: global.done ? [row('#5', 'Default printer', 'Label printer → Office printer', '23 Dec, between 10:20 and 10:24', { who: 'You, through Duskgrass', back: 'Put it back' }),
    Object.assign({}, printer, { back: '', why: 'It changed again later. Use the newer line' }), ...rest] : [printer, ...rest] });
  if (q.url.startsWith('/filehistory')) return give2({ on: false, files: [] });
  if (q.url === '/asked' || q.url === '/updatehistory') return give2([]);
  if (q.url === '/answer') return give2({ ok: true });
  if (q.url === '/do') return give2({ ok: true });'''
s = s.replace(hook, hook + answers, 1)
a, b = s.index('  await bar();\n'), s.index('  await b.close(); srv.close();')
states = r'''
  const fs2 = require('fs'), WORK = %WORK%, rects = {};
  const ctx = await b.newContext({ viewport: { width: %W%, height: %H% }, deviceScaleFactor: 2, timezoneId: 'Asia/Colombo' });
  await ctx.addInitScript(() => { window.__t = 0; const later = window.setTimeout.bind(window); window.setTimeout = (f, ms, ...a) => ms >= 4000 ? 0 : later(f, ms, ...a); window.setInterval = () => 0; performance.now = () => window.__t; window.requestAnimationFrame = cb => setTimeout(() => cb(window.__t), 20); window.cancelAnimationFrame = id => clearTimeout(id); });
  const p = await ctx.newPage(); p.on('pageerror', e => console.log('ERROR', e.message)); 
  await p.goto(`http://127.0.0.1:${srv.address().port}/?step&demo=${encodeURIComponent('2026-12-23T10:24:00+05:30')}`); await p.waitForFunction('window.receive');
  await p.evaluate(([s, c]) => { receive('state', s); receive('pc', c); }, [state, pc]);
  const settle = async (k = 10) => { for (let i = 0; i < k; i++) await p.evaluate(() => { window.__t += 100; advance(.1); }); await p.waitForTimeout(400); await p.evaluate(() => document.getAnimations().forEach(a => a.finish())); };
  const rect = async (name, l) => { const r = await l.first().boundingBox(); rects[name] = [r.x, r.y, r.width, r.height]; };
  const snap = async name => { await p.screenshot({ path: `${WORK}/${name}.jpg`, type: 'jpeg', quality: 95, timeout: 0 }); console.log('state', name); };
  await p.mouse.move(%W% - 4, %H% - 4); await settle(20);
  const area = p.getByRole('button', { name: /^This PC/ }); await rect('area', area); await snap('home'); await area.first().evaluate(e => e.click()); await p.mouse.move(%W% - 4, %H% - 4); await settle();
  const back = p.getByRole('button', { name: 'Go back', exact: true }); await rect('goback', back); await snap('pc'); await back.evaluate(e => e.click()); await p.mouse.move(%W% - 4, %H% - 4); await p.waitForSelector('text=Label printer'); await settle();
  const printer = p.getByRole('button', { name: /^Default printer/ }); await rect('row', printer); await rect('head', p.getByText('What changed on this PC')); await rect('driver', p.getByText(/Roll back driver/)); await snap('list');
  await printer.click(); await p.mouse.move(%W% - 4, %H% - 4); await settle(); const put = p.locator('.backlist').getByRole('button', { name: 'Put it back' }); await rect('put', put); await snap('open');
  await put.click(); await p.evaluate(() => receive('asks', [{ id: 'q', title: 'Put Default printer back to Office printer?', lines: ['It is Label printer now'], yes: 'Put it back', done: 'Default printer is back to Office printer' }]));
  await p.mouse.move(%W% - 4, %H% - 4); await settle(); await rect('card', p.locator('.askcard')); await rect('yes', p.locator('.askcard .main')); await snap('ask');
  await p.waitForTimeout(600); global.done = true; await p.locator('.askcard .main').click(); await p.mouse.move(%W% - 4, %H% - 4); await p.waitForSelector('text=You, through Duskgrass', { timeout: 8000 }); await p.waitForTimeout(700);
  await rect('new', p.getByRole('button', { name: /You, through Duskgrass|^Default printer/ })); await rect('said', p.getByText('Default printer is back to Office printer')); await snap('done');
  fs2.writeFileSync(`${WORK}/rects.json`, JSON.stringify(rects));
'''
js = os.path.join(root, 'test', '_studio_changed.js')
open(js, 'w').write(s[:a] + states.replace('%WORK%', json.dumps(work)).replace('%W%', '640' if tall else '1280').replace('%H%', '738' if tall else '720') + s[b:])
try:
    env = dict(os.environ)
    env.setdefault('NODE_PATH', subprocess.run(['npm', 'root', '-g'], capture_output=True, text=True).stdout.strip())
    sys.exit(subprocess.run(['node', js, work + '/unused'], cwd=root, env=env, timeout=500).returncode)
finally:
    os.remove(js)
