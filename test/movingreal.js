// Moving in and out, and the page of changes, with the real program. A test copy with folders of its own: nothing of the
// person's is read or changed. node test/movingreal.js [Duskgrass-try.exe]
const { spawn } = require('child_process'), fs = require('fs'), os = require('os'), path = require('path');
const dir = path.join(__dirname, '..'), top = fs.mkdtempSync(path.join(os.tmpdir(), 'field-moving-')), keep = path.join(top, 'data'), theirs = path.join(top, 'theirs'), out = path.join(top, 'out'), sleep = ms => new Promise(r => setTimeout(r, ms)), exe = path.resolve(dir, process.argv[2] || 'Duskgrass.exe');
const wine = process.platform !== 'win32', win = p => wine ? 'Z:' + p.replaceAll('/', '\\') : p;
let bad = 0, f = null; const check = (name, ok, more = '') => { if (!ok) bad++; console.log((ok ? 'ok    ' : 'WRONG ') + name, ok ? '' : more); };
async function start() {
  const file = path.join(top, 'address'); fs.rmSync(file, { force: true });
  f = spawn(wine ? process.env.WINE || 'wine' : exe, [...(wine ? [exe] : []), '--apart', '--serve=' + win(file)], { stdio: 'ignore', env: { ...process.env, FIELD_KEEP: win(keep), FIELD_ME: win(path.join(keep, 'me')), FIELD_FROM: win(theirs), WSLENV: 'FIELD_KEEP:FIELD_ME:FIELD_FROM' } });
  for (let i = 0; i < 600 && !fs.existsSync(file); i++) await sleep(100);
  await sleep(500); const url = new URL(fs.readFileSync(file, 'utf8')), headers = { Cookie: 'k=' + url.searchParams.get('k'), 'X-Field': '1', 'Content-Type': 'application/json' };
  let asks = [], text = ''; const page = await fetch(url.origin + '/events', { headers });
  (async () => { for await (const c of page.body) { text += Buffer.from(c); let e; while ((e = text.indexOf('\n\n')) >= 0) { const k = /^event: asks\ndata: (.*)$/s.exec(text.slice(0, e)); text = text.slice(e + 2); if (k) asks = JSON.parse(k[1]) || []; } } })().catch(() => {});
  const post = async (at, b) => { const r = await fetch(url.origin + at, { method: 'POST', headers, body: JSON.stringify(b) }); return { status: r.status, text: await r.text() }; };
  const yes = async () => { for (let i = 0; i < 50 && !asks.length; i++) await sleep(100); const q = asks[0]; const r = await post('/answer', { id: q?.id, yes: true }); asks = []; return { q, ...r }; };
  return { post, yes, get: async at => (await fetch(url.origin + at, { headers })).json() };
}
const stop = async () => { f.kill(); await sleep(1500); };
(async () => {
  const marks = path.join(theirs, 'local', 'Google', 'Chrome', 'User Data', 'Default'); fs.mkdirSync(marks, { recursive: true }); fs.mkdirSync(keep, { recursive: true });
  fs.writeFileSync(path.join(marks, 'Bookmarks'), JSON.stringify({ roots: { bookmark_bar: { type: 'folder', children: [{ type: 'url', name: 'Example', url: 'https://example.com/' }] } } }));
  const d = await start(), favourites = path.join(keep, 'browser-favourites.json');
  const found = (await d.get('/moving')).found; check('a browser’s bookmarks are found', found.length === 1 && found[0].name === 'Chrome', JSON.stringify(found));
  check('asking first', (await d.post('/moving/in', { name: 'Chrome' })).status === 200 && !fs.existsSync(favourites));
  const said = await d.yes(); check('after the yes they are favourites', said.status === 200 && /Read the bookmarks of Chrome/.test(said.q?.title) && /example\.com/.test(fs.readFileSync(favourites, 'utf8')), said.text);
  check('it says what came in', /1 new address/.test((await d.get('/moving')).said));
  const made = await d.post('/moving/out', { folder: win(out) }), zip = fs.readdirSync(out)[0] || '';
  check('everything leaves in one ordinary zip', made.status === 200 && zip.endsWith('.zip') && fs.readFileSync(path.join(out, zip)).includes('favourites.html'), made.text);
  const changes = await d.get('/putback'); check('the changes are read from the PC', Array.isArray(changes.list) && changes.not.length > 0, JSON.stringify(changes));
  check('a change that is not there is not taken back', (await d.post('/putback', { id: 'nothing' })).status === 422);
})().catch(e => { bad++; console.log('FAILED', String(e)); }).finally(async () => { if (f) await stop(); fs.rmSync(top, { recursive: true, force: true }); console.log('MOVING PASSED: ' + (bad ? 'False' : 'True')); process.exit(bad ? 1 : 0); });
