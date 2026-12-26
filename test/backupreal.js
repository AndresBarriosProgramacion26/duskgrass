// Backup with the real program: save, lose, restore at the next start, take it back. A test copy with a data folder of its
// own: nothing of the person's is read or changed. node test/backupreal.js [Duskgrass-try.exe]
const { spawn } = require('child_process'), fs = require('fs'), os = require('os'), path = require('path');
const dir = path.join(__dirname, '..'), top = fs.mkdtempSync(path.join(os.tmpdir(), 'field-backup-')), keep = path.join(top, 'data'), copies = path.join(top, 'copies'), sleep = ms => new Promise(r => setTimeout(r, ms)), exe = path.resolve(dir, process.argv[2] || 'Duskgrass.exe');
const wine = process.platform !== 'win32', win = p => wine ? 'Z:' + p.replaceAll('/', '\\') : p;
let bad = 0, f = null; const check = (name, ok, more = '') => { if (!ok) bad++; console.log((ok ? 'ok    ' : 'WRONG ') + name, ok ? '' : more); };
const put = (name, text) => { fs.mkdirSync(path.dirname(path.join(keep, name)), { recursive: true }); fs.writeFileSync(path.join(keep, name), text); };
const read = name => { try { return fs.readFileSync(path.join(keep, name), 'utf8'); } catch { return null; } };
async function start() {
  const file = path.join(top, 'address'); fs.rmSync(file, { force: true });
  f = spawn(wine ? process.env.WINE || 'wine' : exe, [...(wine ? [exe] : []), '--apart', '--serve=' + win(file)], { stdio: 'ignore', env: { ...process.env, FIELD_KEEP: win(keep), FIELD_ME: win(path.join(keep, 'me')), WSLENV: 'FIELD_KEEP:FIELD_ME' } });
  for (let i = 0; i < 600 && !fs.existsSync(file); i++) await sleep(100);
  await sleep(500); const url = new URL(fs.readFileSync(file, 'utf8')), headers = { Cookie: 'k=' + url.searchParams.get('k'), 'X-Field': '1', 'Content-Type': 'application/json' };
  let asks = [], text = ''; const page = await fetch(url.origin + '/events', { headers });
  (async () => { for await (const c of page.body) { text += Buffer.from(c); let e; while ((e = text.indexOf('\n\n')) >= 0) { const k = /^event: asks\ndata: (.*)$/s.exec(text.slice(0, e)); text = text.slice(e + 2); if (k) asks = JSON.parse(k[1]) || []; } } })().catch(() => {});
  const post = async (at, b) => { const r = await fetch(url.origin + at, { method: 'POST', headers, body: JSON.stringify(b) }); return { status: r.status, text: await r.text() }; };
  const yes = async () => { for (let i = 0; i < 50 && !asks.length; i++) await sleep(100); const q = asks[0]; const r = await post('/answer', { id: q?.id, yes: true }); asks = []; return { q, ...r }; };
  return { post, yes, view: async () => (await fetch(url.origin + '/backup', { headers })).json() };
}
const stop = async () => { f.kill(); await sleep(1500); };
(async () => {
  const old = { 'settings.json': '{"plain":true}', 'learned.json': '{}', 'me/flow-test.json': 'a test list', 'me/areas.json': '{"made":"up"}', 'me/claude.json': '{}', 'claude/j1/work/made/report é.txt': 'made up', 'browser/cookie': 'secret' };
  for (const [n, s] of Object.entries(old)) put(n, s);
  let d = await start(); const pass = 'made up words', save = await d.post('/backup/save', { folder: win(copies), passphrase: pass });
  check('a copy is saved and read back', save.status === 200, save.text); const file = JSON.parse(save.text || '{}').file, made = path.join(copies, fs.readdirSync(copies)[0] || '');
  check('nothing in it is readable', !fs.readFileSync(made).includes('made up') && !fs.readFileSync(made).includes('settings'));
  fs.rmSync(keep, { recursive: true, force: true }); put('settings.json', '{"plain":false}'); put('year.json', 'newer'); put('lighter.json', 'now');
  check('a wrong passphrase changes nothing', (await d.post('/backup/restore', { file, passphrase: 'wrong words' })).status === 422);
  check('the right one asks first', (await d.post('/backup/restore', { file, passphrase: pass })).status === 200);
  check('nothing changes before the yes', read('settings.json') === '{"plain":false}' && read('me/areas.json') === null);
  const said = await d.yes(); check('yes', said.status === 200 && /Restore the copy/.test(said.q?.title), said.text);
  check('nor before the next start', read('me/areas.json') === null); await stop(); d = await start();
  check('after it, what was saved is back', ['settings.json', 'learned.json', 'me/areas.json', 'me/claude.json', 'claude/j1/work/made/report é.txt'].every(n => read(n) === old[n]), JSON.stringify(fs.readdirSync(keep, { recursive: true })));
  check('what was not saved stays away, and this Windows’ own notes are left alone', read('browser/cookie') === null && read('year.json') === null && read('lighter.json') === 'now');
  check('the page offers to take it back', !!(await d.view()).undo);
  await d.post('/backup/undo', {}); await d.yes(); await stop(); d = await start();
  check('and takes it back', read('settings.json') === '{"plain":false}' && read('year.json') === 'newer' && read('me/areas.json') === null, JSON.stringify(fs.readdirSync(keep, { recursive: true })));
})().catch(e => { bad++; console.log('FAILED', String(e)); }).finally(async () => { if (f) await stop(); fs.rmSync(top, { recursive: true, force: true }); console.log('BACKUP PASSED: ' + (bad ? 'False' : 'True')); process.exit(bad ? 1 : 0); });
