// Runs Duskgrass behind the desktop icons for about a minute, reads it over the web view's own debugging port, and stops it. Sends no mouse or key. node test/behind.js [window]
const { spawn, execFileSync } = require('child_process'), path = require('path'), fs = require('fs');
const dir = path.join(__dirname, '..'), exe = path.join(dir, 'Duskgrass.exe'), PORT = 9377, sleep = ms => new Promise(r => setTimeout(r, ms));
const log = (k, v) => console.log(k + ':', typeof v === 'string' ? v : JSON.stringify(v));
const windows = () => { try { return JSON.parse(execFileSync('pwsh', ['-NoProfile', '-File', path.join(__dirname, 'behind.ps1')], { encoding: 'utf8', timeout: 15000 })); } catch (e) { return String(e).slice(0, 300); } };
log('before', windows());
const f = spawn(exe, ['--wallpaper', `--browser=--remote-debugging-port=${PORT} --remote-debugging-address=127.0.0.1`], { stdio: 'ignore' });
const limit = setTimeout(() => { console.log('TIME LIMIT'); f.kill(); process.exit(2); }, 85000);
(async () => {
  let t; for (let i = 0; i < 20 && !t; i++) { await sleep(1000); t = await fetch(`http://127.0.0.1:${PORT}/json`).then(r => r.json()).then(l => l.find(x => x.type === 'page')).catch(() => null); if (f.exitCode !== null) throw new Error('Duskgrass left with code ' + f.exitCode); }
  if (!t) throw new Error('no page on the debugging port');
  const ws = new WebSocket(t.webSocketDebuggerUrl); await new Promise((r, j) => { ws.onopen = r; ws.onerror = j; });
  let n = 0; const wait = {}, errs = [];
  ws.onmessage = m => { const d = JSON.parse(m.data); if (d.id) wait[d.id]?.(d); else if (d.method === 'Runtime.exceptionThrown') errs.push(d.params.exceptionDetails.exception?.description || d.params.exceptionDetails.text); else if (d.method === 'Log.entryAdded' && d.params.entry.level === 'error') errs.push(d.params.entry.text); };
  const send = (method, params = {}) => new Promise(r => { wait[++n] = r; ws.send(JSON.stringify({ id: n, method, params })); setTimeout(() => r({}), 9000); });
  const js = async e => { const r = (await send('Runtime.evaluate', { expression: e, returnByValue: true, awaitPromise: true })).result; return r?.exceptionDetails ? 'ERROR ' + r.exceptionDetails.exception?.description : r?.result?.value; };
  const pic = async name => { const r = await send('Page.captureScreenshot', { format: 'png' }); if (r.result) fs.writeFileSync(path.join(__dirname, `on-pc-${name}.png`), Buffer.from(r.result.data, 'base64')); log('picture ' + name, r.result ? 'saved' : 'none'); };
  await send('Runtime.enable'); await send('Log.enable');
  log('page', await js(`({ size: innerWidth + 'x' + innerHeight, dpr: devicePixelRatio, hidden: document.hidden, text: document.body.innerText.length })`));
  log('frames a second', await js(`new Promise(r => { const a = frames, t = performance.now(); setTimeout(() => r(((frames - a) / (performance.now() - t) * 1000).toFixed(1)), 4000); })`));
  log('windows', windows()); await pic('behind-calm');
  const press = l => js(`(() => { const b = [...document.querySelectorAll('button')].find(b => b.innerText.includes(${JSON.stringify(l)})); b?.click(); return !!b; })()`);
  await js('document.body.click()'); await sleep(2500); await pic('behind-glance');
  log('This PC', await press('This PC')); await sleep(2500);
  log('devices', await js(`fetch('devices').then(async r => r.status + ' ' + (await r.text()).slice(0, 4000))`));
  log('map', await press('Open the PC map')); await sleep(6000); await pic('behind-map-hills'); log('every part', await press('Every part and process')); await sleep(8000); await pic('behind-map');
  log('map in the page', await js(`(() => { const d = document.querySelector('#map iframe')?.contentDocument; return d && { waiting: !d.getElementById('off').hidden, side: d.getElementById('side').innerText.length }; })()`));
  await js(`document.querySelector('#map .back')?.click()`); await sleep(500); await js(`document.querySelector('#map .back')?.click()`); await sleep(500); await js(`document.querySelector('#open .back')?.click()`); await sleep(300); await js('document.body.click()'); await sleep(4000);
  log('back to calm', await js('document.body.className === ""')); log('windows and memory', windows()); log('page errors', errs);
  spawn(exe, ['--quit'], { stdio: 'ignore' }); const t0 = Date.now(); while (f.exitCode === null && Date.now() - t0 < 9000) await sleep(100);
  log('stopped after ms', String(Date.now() - t0)); await sleep(2000); log('after', windows());
})().catch(e => log('FAILED', String(e))).finally(() => { if (f.exitCode === null) { log('note', 'Duskgrass had to be stopped by id'); f.kill(); } clearTimeout(limit); setTimeout(() => process.exit(), 300); });
