// Saves one test note through Duskgrass, for this PC only, looks at the file and removes that one file again. node test/note.js [Duskgrass-new.exe]
const { spawn } = require('child_process'), fs = require('fs'), os = require('os'), path = require('path');
const dir = path.join(__dirname, '..'), file = path.join(os.tmpdir(), 'field-note-' + process.pid), sleep = ms => new Promise(r => setTimeout(r, ms));
const text = 'Duskgrass test note ü ' + process.pid + '\nsecond line "quoted"', now = new Date(), home = path.join(os.homedir(), 'Documents', 'Captures', String(now.getFullYear()), String(now.getMonth() + 1).padStart(2, '0'));
const list = () => { try { return fs.readdirSync(home); } catch { return []; } }, f = spawn(path.join(dir, process.argv[2] || 'Duskgrass.exe'), ['--apart', '--serve=' + file], { stdio: 'ignore' });
(async () => {
  for (let i = 0; i < 50 && !fs.existsSync(file); i++) await sleep(100);
  await sleep(200); const url = new URL(fs.readFileSync(file, 'utf8')), headers = { Cookie: 'k=' + url.searchParams.get('k'), 'X-Field': '1', 'Content-Type': 'application/json' };
  fetch(url.origin + '/events', { headers }).catch(() => {}); const before = list(), t = Date.now();
  const r = await fetch(url.origin + '/do', { method: 'POST', headers, body: JSON.stringify({ what: 'note-here', name: text }) }); console.log('answer', r.status, (await r.text()).trim(), 'after ms', Date.now() - t);
  const mine = list().filter(n => !before.includes(n) && n.endsWith('.md') && fs.readFileSync(path.join(home, n), 'utf8').includes('Duskgrass test note ü ' + process.pid));
  const body = mine[0] ? fs.readFileSync(path.join(home, mine[0]), 'utf8') : ''; console.log('one file:', mine.length === 1, '| words unchanged:', body.endsWith(text + '\n'), '| this PC only:', /pc_only: yes/.test(body));
  await sleep(6000); for (const n of mine) fs.unlinkSync(path.join(home, n)); console.log('test note removed, text files left behind:', fs.readdirSync(path.join(dir, 'data')).filter(n => /^note-/.test(n)).length);
})().catch(e => console.log('FAILED', String(e))).finally(() => { f.kill(); try { fs.unlinkSync(file); } catch {} process.exit(); });
