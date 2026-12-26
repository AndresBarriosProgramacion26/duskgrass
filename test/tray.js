// Takes the small icons of the running programs for a few seconds and hands them back. Says numbers, no names. node test/tray.js [Duskgrass-try.exe]
const { spawn } = require('child_process'), fs = require('fs'), os = require('os'), path = require('path');
const dir = path.join(__dirname, '..'), file = path.join(os.tmpdir(), 'field-tray-' + process.pid), sleep = ms => new Promise(r => setTimeout(r, ms));
const f = spawn(path.join(dir, process.argv[2] || 'Duskgrass.exe'), ['--apart', '--serve=' + file], { stdio: 'ignore' });
(async () => {
  for (let i = 0; i < 50 && !fs.existsSync(file); i++) await sleep(100);
  await sleep(200); const url = new URL(fs.readFileSync(file, 'utf8')), headers = { Cookie: 'k=' + url.searchParams.get('k'), 'X-Field': '1', 'Content-Type': 'application/json' };
  let list = [], text = ''; const seen = await fetch(url.origin + '/events', { headers });
  (async () => { for await (const c of seen.body) { text += Buffer.from(c); let e; while ((e = text.indexOf('\n\n')) >= 0) { const m = text.slice(0, e); text = text.slice(e + 2); if (m.startsWith('event: tray\n')) list = JSON.parse(m.slice(m.indexOf('data: ') + 6)); } } })().catch(() => {});
  const set = async v => { const r = await fetch(url.origin + '/set', { method: 'POST', headers, body: JSON.stringify({ what: 'tray', name: v }) }); return r.status; };
  console.log('on:', await set('on')); await sleep(8000); const l = list; let good = 0;
  for (const i of l) { const r = await fetch(`${url.origin}/trayicon?id=${i.id}`, { headers }), b = Buffer.from(await r.arrayBuffer()); if (r.ok && b.readUInt32BE(0) === 0x89504e47 && b.length > 100) good++; }
  console.log('icons', l.length, '| with a name', l.filter(i => i.tip).length, '| with a picture', good);
  const t = Date.now(), off = await set('off'); console.log('off:', off, 'after ms', Date.now() - t); await sleep(500); console.log('left:', list.length, l.length && good === l.length ? '| PASSED' : '| FAILED');
})().catch(e => console.log('FAILED', String(e))).finally(() => { f.kill(); try { fs.unlinkSync(file); } catch {} process.exit(); });
