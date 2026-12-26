// Puts a made-up folder away and brings it back, in the temporary folder only. Needs the AI on this PC for the names. node test/away.js [Duskgrass-try.exe]
const { spawn } = require('child_process'), fs = require('fs'), os = require('os'), path = require('path');
const dir = path.join(__dirname, '..'), top = fs.mkdtempSync(path.join(os.tmpdir(), 'field-away-')), file = path.join(top, 'address'), from = path.join(top, 'in'), sleep = ms => new Promise(r => setTimeout(r, ms));
const want = { 'tiny-model-q4.gguf': 'ai', 'llama fine-tuning guide.pdf': 'ai', 'prompt engineering notes.docx': 'ai', 'sales dataset 2026.csv': 'data', 'survey results raw.xlsx': 'data', 'research paper on glass coatings.pdf': 'data', 'Dungeon Quest mod pack.zip': 'fun', 'concert recording.mp4': 'fun', 'electricity bill December.pdf': 'docs', 'Course timetable.pdf': 'docs', 'IMG_0004.pdf': '', 'untitled.bin': '' };
fs.mkdirSync(from); const old = new Date(Date.now() - 3600e3); for (const n in want) { const p = path.join(from, n); fs.writeFileSync(p, 'made up ' + n); fs.utimesSync(p, old, old); }
fs.writeFileSync(path.join(top, 'places.json'), JSON.stringify([['ai', 'AI', 'AI models, and guides or notes about AI', ['.gguf', '.safetensors']], ['data', 'Data', 'data sets, raw results and research papers'], ['fun', 'Fun', 'games, mods, films and music'], ['docs', 'Papers', 'bills, letters, timetables and other personal or business documents']].map(([id, name, what, ends]) => ({ id, name, what, ends, folder: path.join(top, id) }))));
const f = spawn(path.join(dir, process.argv[2] || 'Duskgrass.exe'), ['--apart', '--serve=' + file], { stdio: 'ignore', env: { ...process.env, FIELD_ME: top, FIELD_FROM: from } });
(async () => {
  for (let i = 0; i < 50 && !fs.existsSync(file); i++) await sleep(100);
  await sleep(200); const url = new URL(fs.readFileSync(file, 'utf8')), headers = { Cookie: 'k=' + url.searchParams.get('k'), 'X-Field': '1', 'Content-Type': 'application/json' };
  const post = async (p, b) => { const r = await fetch(url.origin + '/away/' + p, { method: 'POST', headers, body: JSON.stringify(b) }); if (!r.ok) throw new Error((await r.text()).trim()); return r.json(); };
  const t = Date.now(), plan = await post('plan', { name: 'downloads' }); if (path.resolve(plan.from) !== path.resolve(from)) throw new Error('wrong folder, nothing was moved');
  let right = 0, wrong = 0, stayed = 0; for (const x of plan.files) x.place === want[x.name] ? right++ : x.place ? (wrong++, console.log('  wrong:', x.name, x.place)) : stayed++;
  console.log('list after ms', Date.now() - t, '| right', right, 'wrong place', wrong, 'left as unclear', stayed); console.log('nothing moved yet:', fs.readdirSync(from).length === plan.files.length);
  const names = plan.files.filter(x => x.place).map(x => x.name); fs.appendFileSync(path.join(from, names[0]), ' changed'); // must stay
  const did = await post('do', { id: plan.id, names }); console.log('moved', did.moved, 'of', names.length, '| the changed one stayed:', did.left.length === 1 && did.moved === names.length - 1);
  const back = await post('undo', {}); console.log('brought back', back.moved, '| all there:', fs.readdirSync(from).length === Object.keys(want).length, back.moved === did.moved ? '| PASSED' : '| FAILED');
})().catch(e => console.log('FAILED', String(e))).finally(async () => { f.kill(); await sleep(500); fs.rmSync(top, { recursive: true, force: true }); process.exit(); });
