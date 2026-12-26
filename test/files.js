// Tries the file jobs in a folder of its own under Temp, through Duskgrass's own address, without a window. node test/files.js [Duskgrass-new.exe]
const { spawn } = require('child_process'), fs = require('fs'), os = require('os'), path = require('path');
const exe = path.join(__dirname, '..', process.argv[2] || 'Duskgrass.exe'), file = path.join(os.tmpdir(), 'field-files-' + process.pid), box = fs.mkdtempSync(path.join(os.tmpdir(), 'field-try-'));
const sleep = ms => new Promise(r => setTimeout(r, ms)), f = spawn(exe, ['--apart', '--serve=' + file], { stdio: 'ignore' });
const check = (n, ok, more = '') => console.log(ok ? 'ok   ' : 'WRONG', n, ok ? '' : more);
(async () => {
  for (let i = 0; i < 50 && !fs.existsSync(file); i++) await sleep(100);
  await sleep(200); const url = new URL(fs.readFileSync(file, 'utf8')), headers = { Cookie: 'k=' + url.searchParams.get('k'), 'X-Field': '1', 'Content-Type': 'application/json' };
  fetch(url.origin + '/events', { headers }).catch(() => {});   // keeps Duskgrass running
  const list = async d => { const r = await fetch(url.origin + '/files?dir=' + encodeURIComponent(d), { headers }); return r.ok ? r.json() : { error: r.status + ' ' + await r.text() }; };
  const job = async j => { const r = await fetch(url.origin + '/files', { method: 'POST', headers, body: JSON.stringify({ dir: box, ...j }) }); return r.ok ? '' : r.status + ' ' + (await r.text()).trim(); };
  const first = await list(''); if (/hidden/.test(first.error)) return console.log('Details are hidden in the settings, so nothing was tried'); console.log('places:', first.places?.map(p => p.name).join(', ')); check('starts in Downloads', /Downloads$/i.test(first.path), first.path);
  fs.writeFileSync(path.join(box, 'one.txt'), 'one'); fs.writeFileSync(path.join(box, 'two, ü.txt'), 'two');
  let e = await job({ what: 'new', to: 'sub' }); check('new folder', !e && fs.existsSync(path.join(box, 'sub')), e);
  e = await job({ what: 'copy', names: ['one.txt', 'two, ü.txt'], to: path.join(box, 'sub') }); check('copy two', !e && fs.readdirSync(path.join(box, 'sub')).length === 2 && fs.existsSync(path.join(box, 'one.txt')), e);
  e = await job({ what: 'copy', names: ['one.txt'], to: box }); check('copy beside itself keeps both', !e && fs.readdirSync(box).filter(n => /^one/.test(n)).length === 2, e + fs.readdirSync(box));
  e = await job({ what: 'rename', names: ['one.txt'], to: 'uno.txt' }); check('rename', !e && fs.existsSync(path.join(box, 'uno.txt')), e);
  e = await job({ what: 'rename', names: ['uno.txt'], to: 'two, ü.txt' }); check('a taken name is refused', !!e && fs.readFileSync(path.join(box, 'two, ü.txt'), 'utf8') === 'two', e);
  fs.mkdirSync(path.join(box, 'away')); e = await job({ what: 'move', names: ['uno.txt'], to: path.join(box, 'away') }); check('move', !e && fs.existsSync(path.join(box, 'away', 'uno.txt')) && !fs.existsSync(path.join(box, 'uno.txt')), e);
  for (const [n, j] of [['a path as a name', { what: 'delete', names: ['..\\x'] }], ['the folder above', { what: 'delete', names: ['..'] }], ['a folder into itself', { what: 'move', names: ['sub'], to: path.join(box, 'sub') }], ['a network folder', { what: 'show', dir: '\\\\server\\share' }], ['a new name with a slash', { what: 'new', to: 'a\\b' }]]) check('refused: ' + n, /^422/.test(await job(j)));
  const l = await list(box); check('the list shows them', l.items?.length === fs.readdirSync(box).length && l.items.some(i => i.name === 'two, ü.txt' && i.size === 3), JSON.stringify(l));
  e = await job({ what: 'delete', names: fs.readdirSync(box) }); check('to the Recycle Bin', !e && fs.readdirSync(box).length === 0, e);
})().catch(e => console.log('FAILED', String(e))).finally(() => { f.kill(); try { fs.unlinkSync(file); fs.rmdirSync(box); } catch {} process.exit(); });
