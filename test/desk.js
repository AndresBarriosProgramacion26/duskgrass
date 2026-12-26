// Runs Duskgrass as the desktop for about 25 seconds and tries it with a real mouse click and real keys. node test/desk.js [Duskgrass-new.exe]
const { spawn, execFileSync } = require('child_process'), path = require('path'), fs = require('fs');
const exe = path.join(__dirname, '..', process.argv[2] || 'Duskgrass.exe'), PORT = 9377, sleep = ms => new Promise(r => setTimeout(r, ms));
const say = (k, v) => console.log(k + ':', typeof v === 'string' ? v : JSON.stringify(v));
const hand = (...a) => { try { return JSON.parse(execFileSync('pwsh', ['-NoProfile', '-File', path.join(__dirname, 'desk.ps1'), ...a.map(String)], { encoding: 'utf8', timeout: 15000 })); } catch (e) { return { error: String(e).slice(0, 300) }; } };
say('before', hand('state'));
const f = spawn(exe, ['--apart', '--wallpaper', `--browser=--remote-debugging-port=${PORT} --remote-debugging-address=127.0.0.1`], { stdio: 'ignore' });
const limit = setTimeout(() => { console.log('TIME LIMIT'); f.kill(); process.exit(2); }, 80000);
(async () => {
  let t; for (let i = 0; i < 40 && !t; i++) { await sleep(400); t = await fetch(`http://127.0.0.1:${PORT}/json`).then(r => r.json()).then(l => l.find(x => x.type === 'page')).catch(() => null); if (f.exitCode !== null) throw new Error('Duskgrass left with code ' + f.exitCode); }
  if (!t) throw new Error('no page');
  const ws = new WebSocket(t.webSocketDebuggerUrl); await new Promise((r, j) => { ws.onopen = r; ws.onerror = j; });
  let n = 0; const wait = {}, errs = [];
  ws.onmessage = m => { const d = JSON.parse(m.data); if (d.id) wait[d.id]?.(d); else if (d.method === 'Runtime.exceptionThrown') errs.push(d.params.exceptionDetails.exception?.description || d.params.exceptionDetails.text); };
  const send = (method, params = {}) => new Promise(r => { wait[++n] = r; ws.send(JSON.stringify({ id: n, method, params })); setTimeout(() => r({}), 9000); });
  const js = async e => { const r = (await send('Runtime.evaluate', { expression: e, returnByValue: true, awaitPromise: true })).result; return r?.exceptionDetails ? 'ERROR ' + r.exceptionDetails.exception?.description : r?.result?.value; };
  const pic = async name => { const r = await send('Page.captureScreenshot', { format: 'jpeg', quality: 85 }); if (r.result) fs.writeFileSync(path.join(__dirname, `on-pc-${name}.jpg`), Buffer.from(r.result.data, 'base64')); say('picture ' + name, r.result ? 'saved' : 'none'); };
  await send('Runtime.enable'); await sleep(1500);
  say('at rest, below the programs', hand('state'));
  spawn(exe, ['--apart'], { stdio: 'ignore' }); await sleep(1500);   // a second start brings it over whatever is open, as the key does
  say('lifted', hand('state')); say('page', await js(`({ hidden: document.hidden, size: innerWidth + 'x' + innerHeight, dpr: devicePixelRatio, windows: document.querySelectorAll('.win').length })`));
  say('frames a second', await js(`new Promise(r => { const a = frames, t = performance.now(); setTimeout(() => r(((frames - a) / (performance.now() - t) * 1000).toFixed(1)), 3000); })`)); await pic('home');
  const at = await js(`(() => { const b = document.querySelectorAll('.area')[3].getBoundingClientRect(); return { x: Math.round((b.left + 60) * devicePixelRatio), y: Math.round((b.top + 90) * devicePixelRatio) }; })()`);
  say('real click on This PC', hand('click', at.x, at.y)); await sleep(700); say('opened', await js(`document.querySelector('#open.on .title')?.textContent || 'nothing'`)); await pic('pc');
  say('real Esc', hand('type', 0, 0, '{ESC}')); await sleep(500); say('back on the first view', await js(`document.body.className`));
  say('real typing', hand('type', 0, 0, 'set')); await sleep(500); say('found', await js(`({ typed: document.querySelector('#find').value, first: document.querySelector('#results button')?.innerText })`));
  say('Esc twice', [hand('type', 0, 0, '{ESC}'), hand('type', 0, 0, '{ESC}')]); await sleep(800);
  say('lowered again', hand('state')); say('page errors', errs); say('key', await js(`new Promise(r => { const e = new EventSource('events'); e.addEventListener('state', m => { e.close(); r(JSON.parse(m.data).options.key || 'none'); }); })`));
  spawn(exe, ['--apart', '--quit'], { stdio: 'ignore' }); const t0 = Date.now(); while (f.exitCode === null && Date.now() - t0 < 9000) await sleep(100);
  say('stopped after ms', String(Date.now() - t0)); await sleep(700); say('after', hand('state'));
})().catch(e => say('FAILED', String(e))).finally(() => { if (f.exitCode === null) { say('note', 'Duskgrass had to be stopped by id'); f.kill(); } clearTimeout(limit); setTimeout(() => process.exit(), 300); });
