// Opens the cards of the profile and asks the questions in data\me\questions.json, beside the running Duskgrass and without a window.
// Says right or wrong, times and graphics memory; the answers go only to data\me\answers.txt. node test/notes.js [Duskgrass-try.exe]
const { spawn, execFileSync } = require('child_process'), fs = require('fs'), os = require('os'), path = require('path');
const dir = path.join(__dirname, '..'), me = path.join(dir, 'data', 'me'), file = path.join(os.tmpdir(), 'field-notes-' + process.pid), sleep = ms => new Promise(r => setTimeout(r, ms));
const f = spawn(path.join(dir, process.argv[2] || 'Duskgrass.exe'), ['--apart', '--serve=' + file], { stdio: ['ignore', 'ignore', 'pipe'], env: { ...process.env, GOTRACEBACK: 'single' } }), said = []; let broke = '', began = Date.now(); f.stderr.on('data', b => { if (broke.length < 4000) broke += b; }); f.on('exit', (c, s) => { if (!s) console.log('the test copy ended by itself, code', c); });
const gpu = () => { try { return execFileSync('nvidia-smi', ['--query-gpu=memory.used', '--format=csv,noheader,nounits']).toString().trim() + ' MB'; } catch { return 'unknown'; } };
(async () => {
  for (let i = 0; i < 50 && !fs.existsSync(file); i++) await sleep(100);
  await sleep(200); const url = new URL(fs.readFileSync(file, 'utf8')), headers = { Cookie: 'k=' + url.searchParams.get('k'), 'X-Field': '1', 'Content-Type': 'application/json' };
  const page = await fetch(url.origin + '/events', { headers }); (async () => { for await (const _ of page.body); })().catch(() => {});   // read on: the test copy ends when its page has gone
  const areas = JSON.parse(fs.readFileSync(path.join(me, 'areas.json'), 'utf8')).areas;
  for (const pass of ['first', 'second']) for (const a of areas) { const t = Date.now(), r = await fetch(url.origin + '/card?area=' + a.id, { headers }), c = r.ok ? await r.json() : null; console.log(`${pass} card ${a.id}: ${r.status}, ${Date.now() - t} ms`, c ? `| notes ${c.notes}, changed ${c.changed.length}, windows ${c.places.length}, files ${c.files.length}, mode ${c.mode || 'none'}` : ''); }
  for (const id of ['people/_hub', 'people/x', 'shop/../inbox', 'log/x']) { const r = await fetch(url.origin + '/page?area=shop&id=' + encodeURIComponent(id), { headers }); if (r.ok) console.log('WRONG: opened', id); }
  console.log('graphics memory before:', gpu()); let right = 0;
  for (const [i, q] of JSON.parse(fs.readFileSync(path.join(me, 'questions.json'), 'utf8')).entries()) {
    const t = Date.now(), r = await fetch(url.origin + '/asknotes', { method: 'POST', headers, body: JSON.stringify({ what: q.area, name: q.q }) }), a = r.ok ? await r.json() : { why: await r.text() };
    const ok = q.want ? a.found && new RegExp(q.want, 'i').test(a.answer) : r.ok && !a.found; right += ok; said.push(`${q.q}\n  ${ok ? 'RIGHT' : 'WRONG'} ${a.found ? a.answer + ' [' + a.page.id + ']' : a.why + ' ' + (a.pages || []).map(p => p.id).join(', ')}`);
    console.log(`question ${i + 1}: ${ok ? 'right' : 'WRONG'}, ${a.found ? 'answered' : 'not answered (' + a.why + ')'}, ${((Date.now() - t) / 1000).toFixed(1)} s, graphics ${gpu()}`);
  }
  console.log('right:', right); fs.writeFileSync(path.join(me, 'answers.txt'), said.join('\n'));
})().catch(e => console.log('FAILED after s', (Date.now() - began) / 1000, String(e), e.cause ? String(e.cause.code || e.cause) : '', '\n' + broke.split('\n').filter(l => !/^goroutine|^\t/.test(l)).slice(0, 14).join('\n'))).finally(() => { f.kill(); try { fs.unlinkSync(file); } catch {} process.exit(); });
