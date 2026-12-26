// Notifications, screen brightness, Bluetooth and dictation tools, without a window and without a key press. Says numbers, no names. node test/more.js [Duskgrass-try.exe]
const { spawn } = require('child_process'), fs = require('fs'), os = require('os'), path = require('path');
const dir = path.join(__dirname, '..'), file = path.join(os.tmpdir(), 'field-more-' + process.pid), sleep = ms => new Promise(r => setTimeout(r, ms));
const f = spawn(path.join(dir, process.argv[2] || 'Duskgrass.exe'), ['--apart', '--serve=' + file], { stdio: ['ignore', 'ignore', 'pipe'] }); let broke = ''; f.stderr.on('data', b => { if (broke.length < 3000) broke += b; });
(async () => {
  for (let i = 0; i < 50 && !fs.existsSync(file); i++) await sleep(100);
  await sleep(200); const url = new URL(fs.readFileSync(file, 'utf8')), headers = { Cookie: 'k=' + url.searchParams.get('k'), 'X-Field': '1', 'Content-Type': 'application/json' };
  const got = {}; let text = ''; const seen = await fetch(url.origin + '/events', { headers });
  (async () => { for await (const c of seen.body) { text += Buffer.from(c); let e; while ((e = text.indexOf('\n\n')) >= 0) { const m = text.slice(0, e); text = text.slice(e + 2); const k = /^event: (\w+)\ndata: (.*)$/s.exec(m); if (k) got[k[1]] = JSON.parse(k[2]); } } })().catch(() => {});
  const post = async (p, b) => { const r = await fetch(url.origin + p, { method: 'POST', headers, body: JSON.stringify(b) }); return [r.status, await r.text()]; };
  await post('/look', { open: true }); await sleep(9000);
  const n = got.notices; if (n) n.list = (n.groups || []).flatMap(g => g.rows.map(r => ({ ...r, app: g.app, opens: g.opens }))); console.log('notifications may be read:', n?.can, '| found', n?.list.length, 'with a title', n?.list.filter(x => x.title).length, 'with a program', n?.list.filter(x => x.app).length, 'that can open', n?.list.filter(x => x.opens).length, 'times fit', n?.list.every(x => Math.abs(Date.now() - x.time) < 40 * 864e5));
  console.log('dictation tools:', (got.state?.talk || []).join(', ') || 'none'); console.log('listening is refused while Duskgrass is not in front:', (await post('/do', { what: 'talk', name: 'quick' }))[0] !== 200);
  const t = Date.now(), r = await fetch(url.origin + '/devices', { headers }), d = r.ok ? await r.json() : { controls: [] }, s = d.controls.find(c => c.id === 'screen.light'); console.log('devices after ms', Date.now() - t, '| controls', d.controls.length, '| brightness', s?.value, '| Bluetooth paired', d.wireless?.length, 'connected', d.wireless?.filter(w => w.on).length);
  if (s) console.log('setting the same brightness:', (await post('/device', { id: 'screen.light', value: s.value }))[0], '| too much is refused:', (await post('/device', { id: 'screen.light', value: 140 }))[0]);
})().catch(e => console.log('FAILED', String(e), e.cause ? String(e.cause.code || e.cause) : '')).finally(() => { if (broke) console.log(broke.split('\n').slice(0, 14).join('\n')); f.kill(); try { fs.unlinkSync(file); } catch {} process.exit(); });
