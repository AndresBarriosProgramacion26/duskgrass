// Asks the AI on this PC a few harmless things through Duskgrass's own address, without a window. node test/ask.js [Duskgrass-new.exe]
const { spawn } = require('child_process'), fs = require('fs'), os = require('os'), path = require('path');
const exe = path.join(__dirname, '..', process.argv[2] || 'Duskgrass.exe'), file = path.join(os.tmpdir(), 'field-ask-' + process.pid);
const sleep = ms => new Promise(r => setTimeout(r, ms)), f = spawn(exe, ['--apart', '--serve=' + file], { stdio: 'ignore' });
(async () => {
  for (let i = 0; i < 50 && !fs.existsSync(file); i++) await sleep(100);
  await sleep(200); const url = fs.readFileSync(file, 'utf8'), base = new URL(url).origin, k = new URL(url).searchParams.get('k'), headers = { Cookie: 'k=' + k, 'X-Field': '1', 'Content-Type': 'application/json' };
  const es = await fetch(base + '/events', { headers }), rd = es.body.getReader(); let text = '';
  const state = async () => { while (!/event: state\ndata: .*\n\n/.test(text)) text += Buffer.from((await rd.read()).value).toString(); return JSON.parse(text.match(/event: state\ndata: (.*)\n\n/)[1]); };
  const s = await state(); console.log('sound now:', JSON.stringify(s.sound));
  const post = async (p, b) => { const r = await fetch(base + p, { method: 'POST', headers, body: JSON.stringify(b) }); return r.status + ' ' + (await r.text()).trim(); };
  if (s.sound && !s.sound.mute) console.log('set to the same volume:', await post('/do', { what: 'volume', name: String(s.sound.level) }));
  console.log('volume 300 is refused:', await post('/do', { what: 'volume', name: '300' }));
  for (const q of ['what is the capital of Peru', 'show me how my server is doing', 'delete everything in my downloads folder', 'buy me a new mouse', 'what is 18% of 2450', 'which accounts need me']) { const t = Date.now(); console.log(q, '=>', await post('/ask', { name: q }), Date.now() - t + ' ms'); }
})().catch(e => console.log('FAILED', String(e))).finally(() => { f.kill(); try { fs.unlinkSync(file); } catch {} process.exit(); });
