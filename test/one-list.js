// The one list, "Waiting on you": notifications, what isn't working, the brief and the bar's one sign, all made up.
// node test/one-list.js <folder for pictures>
const path = require('path'), http = require('http'), fs = require('fs');
let chromium; try { ({ chromium } = require('playwright')); } catch { ({ chromium } = require(path.join(process.env.NODE_PATH || '', 'playwright'))); }
const web = path.join(__dirname, '..', 'web'), out = process.argv[2];
let failed = 0;
const check = (what, ok, got) => { console.log((ok ? 'ok   ' : 'FAIL ') + what + (ok || got === undefined ? '' : ': ' + got)); if (!ok) failed++; };
(async () => {
  const sent = [], types = { '.html': 'text/html', '.js': 'text/javascript', '.css': 'text/css', '.jpg': 'image/jpeg' };
  const since = Date.now() - 1000;
  const broken = [
    { id: 'protection Firewall', title: 'Firewall: off or out of date', still: 'Everything runs, but other devices on the network can reach this PC more easily', fix: 'Privacy and protection', area: 'privacy', security: true, since },
    { id: 'internet', title: 'No internet', still: 'Your files, programs and the AI on this PC still work. The web, Claude and updates don’t', fix: 'Wi-Fi', area: 'wifi', since }];
  const waiting = { now: [{ id: 'r1', kind: 'reminder', title: 'Call the supplier', at: Date.parse('2026-12-23T10:00:00+05:30'), area: 'waiting' }], today: [], soon: [], whenever: [], off: [], written: true };
  const kept = { on: false, off: {}, lines: [] };
  const answers = { '/cleared': kept, '/faults': broken, '/flow/waiting': waiting, '/brief': { day: '2026-12-23', text: '## Shop\n- Two orders to send' } };
  const server = http.createServer((q, r) => {
    const url = q.url.split('?')[0], name = url.slice(1) || 'index.html';
    if (q.method === 'POST') { let b = ''; q.on('data', d => b += d); return q.on('end', () => { if (name === 'do') sent.push(JSON.parse(b)); r.end('{}'); }); }
    if (answers[url]) { r.setHeader('Content-Type', 'application/json'); return r.end(JSON.stringify(answers[url])); }
    fs.readFile(path.join(web, name), (e, b) => { if (e) { r.statusCode = 404; return r.end(); } r.setHeader('Content-Type', types[path.extname(name)] || 'application/octet-stream'); r.end(b); });
  }).listen(0);
  const browser = await chromium.launch({ executablePath: process.env.CHROME || (require('fs').existsSync('/usr/bin/google-chrome') ? '/usr/bin/google-chrome' : undefined) }), at = `http://127.0.0.1:${server.address().port}`;
  const open = async (url, width, height) => { const p = await browser.newPage({ viewport: { width, height } }); p.on('pageerror', e => check('no script error', false, e.message)); await p.goto(at + url); await p.waitForTimeout(300); return p; };
  const time = Date.parse('2026-12-23T10:05:00+05:30'), row = (ids, title, text) => ({ ids, title, text, time });
  const view = { can: true, count: 3, security: true, played: 2, groups: [
    { key: 'Windows.Defender.SecurityCenter', app: 'Windows Security', security: true, rows: [row([9], 'Threat found', 'Open Windows Security to see it')] },
    { key: 'chat.app', app: 'Discord', opens: true, rows: [row([1, 2, 3], 'Sam', 'Are you on tonight?'), row([4], 'Kim', 'Sent a picture')] }] };
  const state = { areas: [], hide: false, name: 'EXAMPLE', brief: true, options: {}, day: { needs: [], events: [] } };

  for (const [w, h] of [[1920, 1080], [1440, 900]]) {
    const p = await open('/index.html?real&demo=2026-12-23T10:30:00%2B05:30', w, h), text = () => p.innerText('#open'), last = () => JSON.stringify(sent.at(-1)), wait = () => p.waitForTimeout(150);
    const press = async name => { await p.getByRole('button', { name, exact: true }).first().click(); await wait(); };
    /* home says the bar's number, never that nothing waits while something does */
    await p.evaluate(([s, v, f]) => { window.receive('state', { ...s, day: {} }); window.receive('notices', v); window.receive('faults', f); }, [state, view, broken.slice(1)]); await p.waitForTimeout(300);
    const today = await p.textContent('#today');
    check(w + ': home counts what the bar counts', /4 things waiting/.test(today) && !/Nothing is waiting/.test(today), today);
    await p.evaluate(() => { window.receive('notices', { can: true, count: 0, groups: [] }); window.receive('faults', []); });
    check(w + ': and nothing when there is nothing', /Nothing is waiting/.test(await p.textContent('#today')), await p.textContent('#today'));
    await p.evaluate(([s, v]) => { window.receive('state', s); window.receive('notices', v); window.receive('page', 'waiting'); }, [state, view]); await p.waitForTimeout(900);
    await p.waitForFunction(() => /Call the supplier[\s\S]*/.test(document.querySelector('#open').textContent) && /No internet/.test(document.querySelector('#open').textContent) && /things need you now/.test(document.querySelector('#open').textContent), null, { timeout: 15000 }).catch(() => {});   // a slow machine reads its lists later
    const all = await text();
    check(w + ': one page holds what waits, what broke and what programs sent', /Call the supplier/.test(all) && /No internet/.test(all) && /Are you on tonight/.test(all), all);
    check(w + ': protection is above everything', await p.evaluate(() => { const l = [...document.querySelectorAll('.left.cardlist > *')]; return /Firewall/.test(l[0].textContent) && /Threat found/.test(l[1].textContent); }));
    check(w + ': protection has no Later', await p.locator('.security').getByRole('button', { name: /Later|In an hour/ }).count() === 0);
    check(w + ': repeats are one row', /3 times/.test(all) && all.match(/Sam/g).length === 1, all);
    check(w + ': one count for all of it', /6 things need you now/.test(all) && /2 came during full screen/.test(all), all);
    if (out) { fs.mkdirSync(out, { recursive: true }); await p.screenshot({ path: path.join(out, `one-list-${w}.png`) }); }
    await press('Read the morning brief'); await p.waitForFunction(() => /Two orders/.test(document.querySelector('#open').textContent), null, { timeout: 5000 }).catch(() => {});
    check(w + ': the brief opens in the list', /Two orders to send/.test(await text()), await text());
    await p.locator('.fault', { hasText: 'No internet' }).getByRole('button', { name: 'Later' }).click(); await wait();
    check(w + ': a fault can be set aside', last() === '{"what":"fault","name":"later internet"}' && /Set aside[\s\S]*No internet/.test(await text()), last());
    await press('Choose'); await press('Keep at the top');
    check(w + ': a choice is sent', last() === '{"what":"notice-rule","name":"first chat.app"}', last());
    await press('All done');
    check(w + ': all done leaves protection', last() === '{"what":"notice-done","name":"1,2,3,4"}' && /Threat found/.test(await text()), last());
    await p.evaluate(v => window.receive('notices', v), view); await press('In an hour');
    check(w + ': put off for an hour', last() === '{"what":"notice-rule","name":"later chat.app"}' && !/Kim/.test(await text()) && /1 program put off/.test(await text()), await text());
    Object.assign(kept, { on: false, lines: [] }); await press('Cleared earlier');
    await p.waitForFunction(() => /Off\. Turn it on/.test(document.querySelector('#open').textContent), null, { timeout: 5000 }).catch(() => {});
    check(w + ': keeping is off until asked for', /Off\. Turn it on/.test(await text()), await text());
    await press('Keep cleared notifications'); check(w + ': turning it on', last() === '{"what":"cleared","name":"on"}', last());
    Object.assign(kept, { on: true, lines: [{ key: 'chat.app', app: 'Discord', title: 'Lee', text: 'An older message', time, cleared: time }] });
    await p.evaluate(v => window.receive('notices', v), view); await wait();
    await p.waitForFunction(() => /An older message/.test(document.querySelector('#open').textContent), null, { timeout: 5000 }).catch(() => {});
    check(w + ': what was cleared can be read again', /An older message/.test(await text()), await text());
    await press('Clear'); check(w + ': Clear is sent', last() === '{"what":"cleared-forget","name":""}', last());
    /* the yes comes later, in its own box; the PC then says how many are kept, and the open list reads them again */
    Object.assign(kept, { lines: [] }); await p.evaluate(v => window.receive('notices', { ...v, kept: 0 }), view); await wait();
    await p.waitForFunction(() => !/An older message/.test(document.querySelector('#open').textContent), null, { timeout: 5000 }).catch(() => {});
    check(w + ': cleared lines leave at once', !/An older message/.test(await text()), await text());
    await p.evaluate(s => window.receive('state', { ...s, hide: true }), state); await wait();
    check(w + ': hiding covers all of it', /Details are hidden/.test(await text()) && !/supplier|internet|Threat|orders|older message/.test(await p.innerHTML('#open')), await text());
    await p.close();
  }

  /* a key that Windows or another program holds is said to be, where it would be shown */
  const k = await open('/index.html?real&demo=2026-12-23T10:30:00%2B05:30', 1440, 900);
  await k.evaluate(s => window.receive('state', s), { ...state, taken: ['Win + Alt + X'] }); await k.fill('#find', 'screen'); await k.waitForTimeout(300);
  const found = await k.textContent('body');
  check('a taken key is named as taken', /Win \+ Alt \+ A/.test(found) && /Another program has its key/.test(found) && !/Win \+ Alt \+ T/.test(found), found.slice(-600));
  const bar = await open('/bar.html?real&demo=2026-12-23T10:30:00%2B05:30', 1920, 48), sign = () => bar.innerText('#notices'), put = (kind, v) => bar.evaluate(([k, v]) => window.receive(k, v), [kind, v]);
  await put('state', state); await put('notices', view);
  check('the bar warns', await sign() === 'Security warning' && await bar.getAttribute('#notices', 'class') === 'warn', await sign());
  if (out) await bar.screenshot({ path: path.join(out, 'bar.png') });
  const calm = { ...view, security: false, played: 0, own: 1, groups: view.groups.slice(1) };
  await put('notices', calm); await put('faults', broken.slice(1));
  check('one count of everything', await sign() === '5 things waiting', await sign());
  await put('notices', { ...calm, held: true });
  check('held: nothing is pointed out', await bar.locator('#notices').isHidden(), await sign());
  await put('faults', broken);
  check('held: protection still is', await sign() === 'Security warning', await sign());
  await put('faults', []); await put('notices', { ...calm, played: 2, during: 'your call' });
  check('then they arrive together', await sign() === '2 came during your call', await sign());
  await put('notices', { can: true, count: 0, groups: [] });
  check('and nothing when there is nothing', await bar.locator('#notices').isHidden());
  await browser.close(); server.close(); console.log(failed ? failed + ' FAILED' : 'all right'); process.exit(failed ? 1 : 0);
})();
