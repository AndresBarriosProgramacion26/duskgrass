// Reminders and what waits, through a test copy's own address: no window, no key press, no mode, no game, a list of its own. Says no names. node test/flowreal.js [Duskgrass-try.exe]
const { spawn } = require('child_process'), fs = require('fs'), os = require('os'), path = require('path');
const dir = path.join(__dirname, '..'), me = fs.mkdtempSync(path.join(os.tmpdir(), 'field-flow-')), file = path.join(me, 'address'), sleep = ms => new Promise(r => setTimeout(r, ms)), exe = path.resolve(dir, process.argv[2] || 'Duskgrass.exe');
const wine = process.platform !== 'win32', win = p => wine ? 'Z:' + p.replaceAll('/', '\\') : p;
const f = spawn(wine ? process.env.WINE || 'wine' : exe, [...(wine ? [exe] : []), '--apart', '--serve=' + win(file)], { stdio: 'ignore', env: { ...process.env, FIELD_ME: win(me) } });
let bad = 0; const check = (name, ok) => { if (!ok) bad++; console.log((ok ? 'ok    ' : 'WRONG ') + name); };
(async () => {
  for (let i = 0; i < 400 && !fs.existsSync(file); i++) await sleep(100);
  await sleep(300); const url = new URL(fs.readFileSync(file, 'utf8')), headers = { Cookie: 'k=' + url.searchParams.get('k'), 'X-Field': '1', 'Content-Type': 'application/json' };
  let day = null, text = ''; const page = await fetch(url.origin + '/events', { headers });
  (async () => { for await (const c of page.body) { text += Buffer.from(c); let e; while ((e = text.indexOf('\n\n')) >= 0) { const k = /^event: state\ndata: (.*)$/s.exec(text.slice(0, e)); text = text.slice(e + 2); if (k) day = JSON.parse(k[1]).day; } } })().catch(() => {});
  const post = async b => { const r = await fetch(url.origin + '/flow/do', { method: 'POST', headers, body: JSON.stringify(b) }); return { status: r.status, text: await r.text() }; }, list = async () => (await fetch(url.origin + '/flow/waiting', { headers })).json(), said = async q => (await fetch(url.origin + '/flow/said?q=' + encodeURIComponent(q), { headers })).json();
  check('a sentence is read before anything happens', (await said('remind me in 20 minutes to try this')).kind === 'remind' && !(await list()).today.concat((await list()).soon).some(i => i.id));
  const r = await post({ what: 'remind', name: 'remind me in 20 minutes to try this' }); check('a reminder is set', r.status === 200 && /: Try this/.test(r.text));
  check('one without a time too', (await post({ what: 'remind', name: 'remind me to read' })).status === 200);
  let l = await list(), mine = [...l.today, ...l.soon].find(i => i.title === 'Try this'); check('both are on the list', !!mine && l.whenever.some(i => i.title === 'Read'));
  check('done', (await post({ what: 'done', id: mine?.id })).status === 200 && !JSON.stringify(await list()).includes('Try this')); check('undo', (await post({ what: 'undo', id: mine?.id })).status === 200 && JSON.stringify(await list()).includes('Try this'));
  check('later', /Back tomorrow at 9 AM/.test((await post({ what: 'later', id: mine?.id, name: 'tomorrow' })).text)); check('an unknown one is refused', (await post({ what: 'done', id: 'rnone' })).status === 422);
  check('something unknown is not started', (await post({ what: 'session', name: 'no such thing for an hour' })).status === 422); check('nothing to bring back is said', (await post({ what: 'back' })).status === 422);
  const area = process.env.FIELD_AREA; if (area) {   // only where an area without a mode is known, so that nothing starts
    const b = await post({ what: 'session', name: area + ' for 45 minutes' }); await sleep(3500); check('an area for a while', b.status === 200 && /until/.test(b.text) && !!day?.session && !!(await list()).session); check('longer', /Until/.test((await post({ what: 'more', name: '15 minutes' })).text));
    const e = await post({ what: 'back' }); check('and back', e.status === 200 && /still open|Coming back/.test(e.text) && !(await list()).session); }
  await post({ what: 'remind', name: 'remind me in 1 minute to ring' }); for (let i = 0; i < 66 && !day?.needs?.some(n => n.due); i++) await sleep(1500);
  check('a reminder that is due reaches the page by itself', day?.needs?.[0]?.due === true && day.needs[0].title === 'Ring');
  await page.body.cancel?.().catch(() => {});
})().catch(e => { bad++; console.log('FAILED', String(e)); }).finally(() => { f.kill(); setTimeout(() => { fs.rmSync(me, { recursive: true, force: true }); console.log('WHAT WAITS PASSED: ' + (bad ? 'False' : 'True')); process.exit(bad ? 1 : 0); }, 800); });
