// Report a problem, How Duskgrass is doing, and pointing at a hill on the map, with a made-up helper. node test/report.js <out folder>
const { chromium } = require('playwright'), http = require('http'), fs = require('fs'), path = require('path');
const out = process.argv[2], web = path.join(__dirname, '../web'), types = { html: 'text/html', js: 'text/javascript', css: 'text/css', jpg: 'image/jpeg' };
const GB = 2 ** 30;
const slow = { machine: { cpu: 'Example 12-core', sticks: [], gpus: [] }, devices: [], displays: [], settings: [], startup: [], services: [], library: [], extra: { desktops: [], modes: [] }, volumes: [{ letter: 'C', label: 'Private drive name', free: 120 * GB, size: 465 * GB, disk: 0, folders: [] }] };
const fast = { cpu: 34, cores: [], sensors: [], listen: [], audio: { play: [], listen: [], peak: 0 }, mem: { used: 19 * GB, total: 32 * GB }, disks: [], nets: [], conns: [], apps: [] };
const record = { days: 6, used: [{ name: 'open.settings', n: 14 }, { name: 'open.drive', n: 9 }, { name: 'do.lock', n: 4 }], faults: [{ name: 'page:page.js:120', n: 3 }, { name: 'do.phone-send', n: 1 }], times: [{ name: 'start.page', n: 8, slow: 2, maxMs: 2300 }, { name: 'do.lock', n: 4, slow: 0, maxMs: 90 }] };
let issues = '', to = '', sharing = false; const asked = [], sets = [];
const srv = http.createServer((q, r) => {
  const u = new URL(q.url, 'http://x'), give = v => { r.writeHead(200, { 'Content-Type': 'application/json' }); r.end(JSON.stringify(v)); }, body = f => { let b = ''; q.on('data', d => b += d); q.on('end', () => f(JSON.parse(b))); };
  if (u.pathname === '/apps') return give([]); if (u.pathname === '/flow/said') return give({});
  if (u.pathname === '/doing') return give({ record, kept: true, upSeconds: 9000, snags: 2, to, sharing, sent: '', next: to && JSON.stringify({ days: 6, used: record.used.slice(0, 2) }, null, 1) });
  if (u.pathname === '/report/preview') return body(b => { asked.push(b); give({ text: `Duskgrass: ${b.idea ? 'Idea' : 'Problem'}\n\n${b.words}\n\nBuild: 0a1b2c3d\nWindows 11, build 26100\n${b.place ? 'Pointed at on the map: a ' + b.place + '\n' : ''}`, issues }); });
  if (u.pathname === '/do') return body(b => { sets.push(b); give({}); });
  if (u.pathname === '/set') return body(b => { sets.push(b); give({}); });
  if (u.pathname === '/map/events') { r.writeHead(200, { 'Content-Type': 'text/event-stream' }); for (const [k, v] of [['slow', slow], ['fast', fast]]) r.write(`event: ${k}\ndata: ${JSON.stringify(v)}\n\n`); return; }
  const f = path.join(web, u.pathname.replace(/^\/$/, '/index.html')); if (!fs.existsSync(f)) { r.writeHead(204); return r.end(); }
  r.writeHead(200, { 'Content-Type': types[f.split('.').pop()] || 'application/octet-stream', 'Content-Security-Policy': "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:" }); r.end(fs.readFileSync(f));
}).listen(0);
const state = { areas: [], hide: false, name: 'EXAMPLE', boot: Date.parse('2026-12-23T09:00:00+05:30'), options: {}, day: {}, drive: {}, apps: [], games: [], modes: [] };
let bad = 0; const check = (name, ok) => { if (!ok) bad++; console.log((ok ? 'ok    ' : 'WRONG ') + name); };
(async () => {
  const b = await chromium.launch({ executablePath: process.env.CHROME || (fs.existsSync('/usr/bin/google-chrome') ? '/usr/bin/google-chrome' : undefined), args: ['--use-angle=swiftshader', '--enable-unsafe-swiftshader', '--no-sandbox'] });
  const c = await b.newContext({ viewport: { width: 1920, height: 1080 }, permissions: ['clipboard-read', 'clipboard-write'] }), p = await c.newPage(); p.setDefaultTimeout(6000);
  p.on('pageerror', e => { bad++; console.log('ERROR', e.message); });
  await p.goto(`http://127.0.0.1:${srv.address().port}/?step&real&demo=${encodeURIComponent('2026-12-23T14:24:00+05:30')}`); await p.waitForFunction('window.receive');
  const now = () => p.evaluate(s => receive('state', s), state), text = () => p.locator('#open').innerText(), wait = ms => p.waitForTimeout(ms), by = n => p.getByRole('button', { name: n });
  const shot = async n => { if (!out) return; fs.mkdirSync(out, { recursive: true }); await wait(900); await p.screenshot({ path: path.join(out, n + '.jpg'), type: 'jpeg', quality: 90 }); };
  await now(); await wait(150);
  await p.fill('#find', 'feedback'); await p.keyboard.press('Enter'); await wait(700);
  check('asking for feedback in the box opens the report', /Report a problem/.test(await text()));
  check('nothing to copy before there are words', await by('Copy the report').isDisabled() && !asked.length);
  await p.fill('.reportwords', 'The drive page stops answering when I go back'); await wait(700);
  check('the report is shown whole', /Duskgrass: Problem[\s\S]*stops answering[\s\S]*build 26100/.test(await text()));
  check('hardware is left out until chosen, faults are in', asked.at(-1).hardware === false && asked.at(-1).record === true);
  await p.getByRole('button', { name: /Show where on the PC map/ }).click(); await p.locator('.hill').first().waitFor();
  check('the map waits for a hill to be pressed', /Press the hill/.test(await p.locator('.topokey').innerText()));
  await shot('report-map');
  await p.click('.hill:has-text("Private drive name")'); await wait(900);
  check('pressing a hill brings back the report with its kind', asked.at(-1).place === 'drive' && /Pointed at a drive/.test(await text()));
  check('never its name, and the words are still there', !JSON.stringify(asked).includes('Private') && /stops answering/.test(await p.inputValue('.reportwords')));
  await shot('report');
  await by('Copy the report').click(); await wait(200);
  check('what is copied is what was shown', (await p.evaluate(() => navigator.clipboard.readText())).trim() === (await p.locator('.reporttext').innerText()).trim());
  check('no GitHub button while there is no public repository', !await by('Copy and open GitHub').isVisible());
  issues = 'https://github.com/example/duskgrass/issues/new'; await p.fill('.reportwords', 'It stops answering'); await wait(700);
  await by('Copy and open GitHub').click(); await wait(300);
  check('with one, the report is copied and the issue page opens empty', sets.at(-1)?.what === 'address' && sets.at(-1).name === issues && /stops answering/.test(await p.evaluate(() => navigator.clipboard.readText())));
  await by('Back').click(); await wait(700); await p.locator('#open .row', { hasText: 'How Duskgrass is doing' }).click(); await wait(900);
  check('faults, slow things and use are shown', /page\.js:120[\s\S]*3 times[\s\S]*starting[\s\S]*2 of 8 slow[\s\S]*settings page[\s\S]*14 times/.test(await text()));
  check('no sharing switch while there is nowhere to send', !/Share how you use it/.test(await text()));
  await shot('doing');
  to = 'https://usage.example/duskgrass'; await by('Back').click(); await wait(700); await p.locator('#open .row', { hasText: 'How Duskgrass is doing' }).click(); await wait(900);
  const sw = p.getByRole('switch', { name: 'Share how you use it' });
  check('with somewhere to send, the switch is there and off', await sw.getAttribute('aria-checked') === 'false' && /Would be sent/.test(await text()));
  await sw.click(); await wait(400); check('switching it on goes to the helper, which asks first', sets.at(-1)?.what === 'share-usage' && sets.at(-1).name === 'on');
  await shot('doing-sharing');
  await b.close(); srv.close(); console.log(bad ? bad + ' wrong' : 'all right'); process.exit(bad ? 1 : 0);
})();
