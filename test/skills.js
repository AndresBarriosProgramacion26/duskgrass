// Skills in the real program: found, added only after a yes, followed by the box from the copy that was kept, and removed. For a
// computer without Windows: Wine runs the program, and the AI on this PC is made up. Needs go, wine, Xvfb and a free 127.0.0.1:11434.
// node test/skills.js [Duskgrass-try.exe, else it is built]
const { spawn, execFileSync } = require('child_process'), fs = require('fs'), http = require('http'), os = require('os'), path = require('path');
const dir = path.join(__dirname, '..'), top = fs.mkdtempSync(path.join(os.tmpdir(), 'field-skills-')), at = (...p) => path.join(top, ...p), win = p => 'Z:' + p.replaceAll('/', '\\'), sleep = ms => new Promise(r => setTimeout(r, ms));
const wine = process.env.WINE || (fs.existsSync('/usr/lib/wine/wine64') ? '/usr/lib/wine/wine64' : 'wine');
let bad = 0; const check = (name, ok, more = '') => { if (!ok) bad++; console.log((ok ? 'ok    ' : 'WRONG ') + name, ok ? '' : more); };
const put = (p, v) => { fs.mkdirSync(path.dirname(p), { recursive: true }); fs.writeFileSync(p, v); };
const heard = [], ai = http.createServer((q, r) => { let b = ''; q.on('data', d => b += d).on('end', () => {
  let reply = {}; if (q.url === '/api/tags') reply = { models: [{ name: 'qwen3.5:9b', size: 6e9 }] };
  if (q.url === '/api/chat') { const c = JSON.parse(b), system = c.messages[0].content, words = c.messages.at(-1).content; heard.push({ system, words });
    const content = /following the skill below/.test(system) ? { say: 'By the skill: ' + words } : /price/.test(words) ? { steps: [{ action: 'skill', name: 'quotes' }], say: '' } : { steps: [{ action: 'answer', name: '' }], say: 'plain' };
    reply = { message: { content: JSON.stringify(content) } }; }
  r.setHeader('Content-Type', 'application/json'); r.end(JSON.stringify(reply)); }); });
let f, x, env;
const run1 = (...a) => execFileSync(wine, a, { env, stdio: 'ignore' }), until = async (what, ms = 8000) => { for (const end = Date.now() + ms; Date.now() < end; await sleep(100)) { const v = await what(); if (v) return v; } return null; };
(async () => {
  if (process.argv[2]) { fs.mkdirSync(at('field')); fs.copyFileSync(process.argv[2], at('field', 'Duskgrass.exe')); } else execFileSync('go', ['build', '-trimpath', '-ldflags', '-H windowsgui', '-o', at('field', 'Duskgrass.exe'), '.'], { cwd: dir, env: { ...process.env, GOOS: 'windows' }, stdio: 'inherit' });
  put(at('skills', 'quotes', 'SKILL.md'), '---\nname: quotes\ndescription: Write a price quote for a customer\n---\nList each item with its price.\n');
  await new Promise((ok, no) => ai.on('error', no).listen(11434, '127.0.0.1', ok));
  x = spawn('Xvfb', ['-displayfd', '1', '-screen', '0', '1280x800x24', '-nolisten', 'tcp'], { stdio: ['ignore', 'pipe', 'ignore'] }); const display = await new Promise(ok => x.stdout.once('data', d => ok(':' + String(d).trim())));
  env = { PATH: process.env.PATH, HOME: process.env.HOME, DISPLAY: display, WINEPREFIX: at('wine'), WINEDEBUG: '-all', WINEDLLOVERRIDES: 'mscoree,mshtml=', FIELD_ME: win(at('me')), FIELD_SKILLS: win(at('skills')) };
  run1('wineboot', '-i');
  f = spawn(wine, [at('field', 'Duskgrass.exe'), '--apart', '--windows', '--serve=' + win(at('address'))], { env, stdio: 'ignore' });
  const address = await until(() => fs.existsSync(at('address')) && fs.readFileSync(at('address'), 'utf8'), 60000);
  const url = new URL(address), headers = { Cookie: 'k=' + url.searchParams.get('k'), 'X-Field': '1' };
  let said = '', asks = []; const events = await fetch(url.origin + '/events', { headers });
  (async () => { for await (const c of events.body) { said += Buffer.from(c); let e; while ((e = said.indexOf('\n\n')) >= 0) { const k = /^event: asks\ndata: (.*)$/s.exec(said.slice(0, e)); said = said.slice(e + 2); if (k) asks = JSON.parse(k[1]) || []; } } })().catch(() => {});
  const get = async p => (await fetch(url.origin + '/' + p, { headers })).json();
  const post = async (p, v) => { const r = await fetch(url.origin + '/' + p, { method: 'POST', headers: { ...headers, 'Content-Type': 'application/json' }, body: JSON.stringify(v) }); const t = await r.text(); try { return { ok: r.ok, ...JSON.parse(t) }; } catch { return { ok: r.ok, text: t }; } };
  const ask = q => post('ask', { name: q, from: 'typed' });

  let s = await get('skills'); check('the skill on this PC is found, not added', s.found.map(k => k.name).join() === 'quotes' && !s.added.length, JSON.stringify(s));
  let a = await ask('/quotes ten boxes'); check('before the yes it is not followed', !/By the skill/.test(a.say || ''), JSON.stringify(a)); check('nor offered to the AI', !/quotes/.test(heard.at(-1)?.system || ''));
  let r = await post('do', { what: 'skill-add', name: s.found[0].dir }); const q = await until(() => asks[0]);
  check('adding asks, and says what it means', r.ok && q?.title === 'Add the skill quotes?' && q.lines.some(l => /cloud AI/.test(l)), JSON.stringify([r, q]));
  check('nothing is added before the yes', !(await get('skills')).added.length);
  await post('answer', { id: q.id, yes: true }); s = await get('skills'); check('after the yes it is added', s.added.length === 1 && !s.added[0].changed && !s.found.length, JSON.stringify(s));
  check('it is a part with the rest', (await get('parts')).list.some(p => p.id === 'added-skill-quotes' && p.on));
  a = await ask('/quotes ten boxes'); check('by its name it is followed', a.say === 'By the skill: ten boxes', JSON.stringify(a)); check('with its instructions', /List each item with its price/.test(heard.at(-1).system));
  a = await ask('what price do I give them'); check('the AI picks it for its kind of work', a.say === 'By the skill: what price do I give them', JSON.stringify(a));
  await post('parts/use', { id: 'added-skill-quotes', on: false }); a = await ask('/quotes ten boxes'); check('switched off it is not followed', !/By the skill/.test(a.say || ''), JSON.stringify(a)); await post('parts/use', { id: 'added-skill-quotes', on: true });
  fs.appendFileSync(at('skills', 'quotes', 'SKILL.md'), 'Also send it to them.\n'); await ask('/quotes ten boxes'); check('a change to the original is not followed without a new yes', !/send it to them/.test(heard.at(-1).system), heard.at(-1).system);
  s = await get('skills'); check('and the new one is offered', s.added[0].changed && s.found.length === 1, JSON.stringify(s));
  await post('do', { what: 'skill-remove', name: 'quotes' }); check('removed, it is gone from the list', !(await get('skills')).added.length); check('and from the parts', !(await get('parts')).list.some(p => p.id === 'added-skill-quotes'));
})().catch(e => { bad++; console.log('WRONG stopped:', e.stack); }).finally(() => { try { execFileSync(process.env.WINESERVER || (fs.existsSync('/usr/lib/wine/wineserver64') ? '/usr/lib/wine/wineserver64' : 'wineserver'), ['-k'], { env, stdio: 'ignore' }); } catch {} x?.kill(); f?.kill(); ai.close(); fs.rmSync(top, { recursive: true, force: true }); console.log(bad ? bad + ' wrong' : 'all right'); process.exit(bad ? 1 : 0); });
