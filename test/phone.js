// The page a phone opens, run in a real browser: the file arrives locked, opens there and is saved as it was.
const { chromium } = require('playwright'), { spawn, execFileSync } = require('child_process'), fs = require('fs'), os = require('os'), path = require('path'), crypto = require('crypto');
let bad = 0; const check = (name, ok, more = '') => { if (!ok) bad++; console.log((ok ? 'ok    ' : 'WRONG ') + name, ok ? '' : more); };
(async () => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'phone-')), file = path.join(dir, 'Holiday photo é.jpg'), want = crypto.randomBytes(3 * 1024 * 1024 + 17), exe = path.join(dir, 'serve');
  fs.writeFileSync(file, want);
  execFileSync('go', ['build', '-o', exe, './test/beamserve'], { cwd: path.join(__dirname, '..'), stdio: 'inherit' });
  const server = spawn(exe, [file], { stdio: ['pipe', 'pipe', 'inherit'] });
  const url = await new Promise(r => server.stdout.once('data', d => r(String(d).trim())));
  const b = await chromium.launch({ executablePath: process.env.CHROME || '/usr/bin/google-chrome', args: ['--no-sandbox'] });
  try {
    const p = await b.newPage({ acceptDownloads: true }), seen = []; p.on('request', r => seen.push(r.url())); p.on('pageerror', e => check('no error on the page', false, e.message));
    await p.goto(url); await p.locator('#save').waitFor({ state: 'visible', timeout: 30000 });
    check('it names the file', await p.innerText('#save') === 'Save Holiday photo é.jpg', await p.innerText('#save'));
    const [d] = await Promise.all([p.waitForEvent('download'), p.click('#save')]);
    check('what is saved is what was offered', fs.readFileSync(await d.path()).equals(want));
    check('the key never goes over the network', seen.filter(u => u.startsWith('http')).every(u => !u.split('#')[1] || u === url) && seen.length >= 4, seen.join(' '));
    const q = await b.newPage(); await q.goto(url.split('#')[0] + '#' + 'A'.repeat(43)); await q.waitForFunction(() => /did not arrive as it was sent/.test(document.body.innerText), null, { timeout: 30000 }).then(() => check('a wrong key opens nothing', true), () => check('a wrong key opens nothing', false));
  } catch (e) { check('the page finished', false, e.message.split('\n')[0]); }
  await b.close(); server.stdin.end(); server.kill(); fs.rmSync(dir, { recursive: true, force: true });
  console.log(bad ? bad + ' wrong' : 'all right'); process.exit(bad ? 1 : 0);
})();
