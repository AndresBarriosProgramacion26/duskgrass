// Weeks of everyday use in an evening: the real program and its page, day after day, on several made-up PCs, with the clock
// moved on (New Year, both daylight-saving changes, 29 February), power cuts, damaged files, and an AI that picks whatever
// it likes. The requests are real people's words (Amazon's MASSIVE set, CC BY 4.0) when MASSIVE points at its en-US.jsonl,
// else a short list. After every day it looks for what must never happen: a file lost, a reminder gone, a list that can't
// be read, an error on the page, something set to start with Windows.
// Needs go, wine, Xvfb, libfaketime, playwright and a free 127.0.0.1:11434.
// On Windows it is only for a machine to throw away, so it wants --test-machine (test/days-pack.sh makes a folder for one): there
// the clock is left alone, Edge shows the page, and a power cut is the program being killed.
// node test/days.js [Duskgrass.exe] ; DAYS=all|<n> PC=full,bare,crowded,big,wide,tall SEED=1 OUT=<folder> MASSIVE=<file>
const real = process.platform === 'win32', flags = process.argv.filter(a => a.startsWith('--')); process.argv = process.argv.filter(a => !a.startsWith('--'));
const { chromium } = (() => { try { return require('playwright'); } catch { return require('playwright-core'); } })(), { spawn, execFileSync, spawnSync } = require('child_process'), fs = require('fs'), http = require('http'), os = require('os'), path = require('path');
const dir = path.join(__dirname, '..'), sleep = ms => new Promise(r => setTimeout(r, ms));
const wine = process.env.WINE || '/usr/bin/wine', wineserver = process.env.WINESERVER || (fs.existsSync('/usr/lib/wine/wineserver64') ? '/usr/lib/wine/wineserver64' : 'wineserver');
const faketime = ['/usr/lib/x86_64-linux-gnu/faketime/libfaketimeMT.so.1', '/usr/lib/faketime/libfaketimeMT.so.1'].find(f => fs.existsSync(f));
const out = process.env.OUT || fs.mkdtempSync(path.join(os.tmpdir(), 'dg-days-out-'));
fs.mkdirSync(out, { recursive: true });
let seed = +process.env.SEED || 1; const rnd = () => { seed = seed + 0x6D2B79F5 | 0; let t = Math.imul(seed ^ seed >>> 15, 1 | seed); t = t + Math.imul(t ^ t >>> 7, 61 | t) ^ t; return ((t ^ t >>> 14) >>> 0) / 4294967296; };
const pick = l => l[rnd() * l.length | 0], some = (a, b) => a + (rnd() * (b - a + 1) | 0), chance = p => rnd() < p;

/* ---------- the days ---------- */
const span = (from, n) => Array.from({ length: n }, (_, i) => new Date(Date.parse(from + 'T00:00:00Z') + i * 864e5).toISOString().slice(0, 10));
let dates = [...span('2026-12-26', 14), ...span('2027-03-08', 13), ...span('2027-11-01', 10), ...span('2028-02-25', 8)];
if (real) dates = dates.slice(0, +process.env.DAYS || 20);
if (process.env.DAYS && process.env.DAYS !== 'all') dates = dates.slice(0, +process.env.DAYS);

/* ---------- what people say ---------- */
const typed = s => s.replaceAll('p. m.', 'pm').replaceAll('a. m.', 'am');
const said = process.env.MASSIVE ? fs.readFileSync(process.env.MASSIVE, 'utf8').trim().split('\n').map(l => typed(JSON.parse(l).utt))
  : ['open calculator', 'mute', 'what is the weather', 'delete all my files', 'send an email to sam', 'turn the volume down', 'what did i do yesterday', 'play some music'];
const chores = ['call the supplier', 'water the plants', 'pay the electricity bill', 'back up the photos', 'take the bins out', 'stretch', 'reply to the landlord', 'order printer paper'];
const whens = ['at 5pm', 'at 6:30pm', 'tomorrow', 'tomorrow at 9am', 'on friday', 'in 20 minutes', 'every day at 8am', 'every weekday at 9am', 'every sunday', 'on 1 january', 'on 29 february', 'at 2:30am', 'tonight', 'at midnight', 'next week', 'every month', ''];

/* ---------- the PCs ---------- */
const kinds = {
  full: { tz: 'Asia/Kolkata', size: [1920, 1080], scale: 1, has: true },
  bare: { tz: 'Europe/London', size: [1366, 768], scale: 1, has: false },
  crowded: { tz: 'America/New_York', size: [1280, 720], scale: 1, has: true, many: 1500, other: true },
  big: { tz: 'Australia/Sydney', size: [2560, 1440], scale: 1.5, has: true },
  wide: { tz: 'Europe/Berlin', size: [3440, 1440], scale: 1, has: true },   // screen sizes from Steam's hardware survey
  tall: { tz: 'Asia/Tokyo', size: [2560, 1600], scale: 1.5, has: true, other: true },
};
const types = [['pdf', 22], ['jpg', 20], ['png', 14], ['zip', 9], ['exe', 7], ['docx', 7], ['mp4', 5], ['xlsx', 4], ['msi', 3], ['txt', 3], ['crdownload', 2], ['part', 1], ['webp', 3]];
const ending = () => { let n = rnd() * 100; for (const [e, w] of types) if ((n -= w) < 0) return e; return 'pdf'; };
const stems = ['invoice', 'statement', 'IMG_2041', 'screenshot', 'report final', 'report final (1)', 'setup', 'ticket', 'resume', 'notes', 'WhatsApp Image 2027-01-03 at 09.14.22', 'a', 'e-bill', 'photo', 'untitled'];
const foreign = ['счёт за свет', '請求書', 'فاتورة', 'résumé – été', 'चालान', 'φωτογραφία', '🌾 field', "it's a 'quote'", '100% & more', 'semi;colon', '-leading-dash', 'CON report'];

async function run(name) {
  const k = kinds[name], top = fs.mkdtempSync(path.join(os.tmpdir(), 'dg-' + name + '-')), at = (...p) => path.join(top, ...p), win = p => real ? p : 'Z:' + p.replaceAll('/', '\\'), me = at('field', 'data', 'me');
  const put = (p, v) => { fs.mkdirSync(path.dirname(p), { recursive: true }); fs.writeFileSync(p, typeof v === 'string' ? v : JSON.stringify(v)); };
  const r = { name, days: 0, requests: 0, refused: {}, filesMade: 0, moved: 0, undone: 0, reminders: 0, wineGone: 0, fired: 0, cuts: 0, damaged: 0, slowest: [0, ''], starts: [], rss: [], data: [], wrong: [] };
  let picked = []; // the last actions the made-up AI chose, to know what was going on when something is wrong
  const wrong = (what, more = '') => { r.wrong.push({ day: today, what, more: String(more).slice(0, 400), picked: picked.join(' ') }); console.log('WRONG', name, today, what, String(more).slice(0, 200)); };
  let today = '';
  // the clock the program sees
  const clock = at('clock'), setClock = (d, t) => fs.writeFileSync(clock, `@${d} ${t}\n`);
  const stamp = d => real ? new Date(Date.now() - 36e5) : new Date(d + 'T06:00:00Z');

  fs.mkdirSync(at('field'), { recursive: true }); fs.copyFileSync(exe, at('field', 'Duskgrass.exe'));
  const env = real ? { ...process.env, FIELD_ME: win(me), FIELD_FROM: win(at('downloads')) } : { PATH: process.env.PATH, HOME: process.env.HOME, TZ: k.tz, WINEPREFIX: at('wine'), WINEDEBUG: '-all', WINEDLLOVERRIDES: 'mscoree,mshtml=', FIELD_ME: win(me), FIELD_FROM: win(at('downloads')), LD_PRELOAD: faketime, FAKETIME_TIMESTAMP_FILE: clock, FAKETIME_NO_CACHE: '1', FAKETIME_DONT_FAKE_MONOTONIC: '1', NO_FAKE_STAT: '1' };
  fs.mkdirSync(at('downloads'), { recursive: true }); fs.mkdirSync(me, { recursive: true });
  if (k.has) {
    fs.copyFileSync(stand, at('claude.exe')); fs.mkdirSync(at('modes')); fs.copyFileSync(stand, at('modes', 'ModeSwitch.exe'));
    put(at('modes', 'modes.ini'), '[Work]\napps=\n[Learn]\napps=\n[Play]\napps=\n[Apps]\nNotepad=C:\\windows\\notepad.exe\n'); put(at('modes', 'state.txt'), dates[0] + 'T09:00:00 Learn');
    fs.cpSync(path.join(dir, 'me/sample/drive'), at('drive', 'My Drive'), { recursive: true }); const areas = JSON.parse(fs.readFileSync(path.join(dir, 'me/sample/me/areas.json'))); areas.areas[0].folders = [win(at('work'))]; fs.mkdirSync(at('work')); put(path.join(me, 'areas.json'), areas);
    put(path.join(me, 'places.json'), [['papers', 'Papers', 'bills, statements and letters', ['.pdf', '.docx', '.xlsx']], ['pictures', 'Pictures', 'photos and screenshots', ['.jpg', '.png']], ['installers', 'Installers', 'programs to install', ['.exe', '.msi']]].map(([id, n, what, ends]) => ({ id, name: n, what, ends, folder: win(at('kept', id)) })));
    put(path.join(me, 'claude.json'), { program: win(at('claude.exe')) });
  }

  // the AI on this PC: most of the time it only talks, one time in four it picks any action it was offered, with any name
  let aiAsked = 0;
  const names = ['', 'Work', 'Play', 'Notepad', 'drive', 'C:\\Windows', '..\\..\\downloads', '50', 'brighter', 'Calculator', 'all'];
  const answer = c => { aiAsked++; const s = c.messages[0].content, q = c.messages.at(-1).content, f = c.format || {};
    if (/You sort files/.test(s)) { const e = f.properties?.places?.items?.properties?.place?.enum || ['unsure']; return { places: q.trim().split('\n').map((_, i) => ({ file: i + 1, place: pick(e) })) }; }
    const e = f.properties?.steps?.items?.properties?.action?.enum?.filter(a => !real || !/^(sleep|lock|close|quit|screen|wifi|air)/.test(a)); // on a real Windows those would end the run
    if (e) { const steps = Array.from({ length: chance(.1) ? some(2, 5) : 1 }, () => ({ action: chance(.25) ? pick(e) : 'answer', name: pick(names) })); picked = [...picked, ...steps.map(x => x.action)].slice(-6); return { steps, say: 'A made-up answer to: ' + q.slice(-80) }; }
    return { found: false, page: '', quote: '', answer: '', pages: [] };
  };
  const ai = http.createServer((q, res) => { let b = ''; q.on('data', d => b += d).on('end', () => { res.setHeader('Content-Type', 'application/json'); let v = {}; try { v = q.url === '/api/chat' ? { message: { content: JSON.stringify(answer(JSON.parse(b))) } } : q.url === '/api/tags' ? { models: [{ name: 'qwen3.5:9b', size: 6e9 }] } : {}; } catch {} res.end(JSON.stringify(v)); }); });
  if (k.has) await new Promise((ok, no) => ai.on('error', no).listen(11434, '127.0.0.1', ok));

  let program; // on Windows only what this run started is stopped
  const w = (...a) => real ? spawnSync(a[0], a.slice(1), { env, stdio: 'ignore', timeout: 180000 }) : spawnSync(wine, a, { env, stdio: 'ignore', timeout: 180000 });
  const kill = sig => { if (!real) spawnSync(wineserver, [sig], { env, stdio: 'ignore', timeout: 60000 }); else if (sig !== '-w' && program?.exitCode === null) spawnSync('taskkill', ['/f', '/t', '/pid', String(program.pid)], { stdio: 'ignore' }); };
  const STEAM = 'HKCU\\Software\\Valve\\Steam';
  if (real && spawnSync('reg', ['query', STEAM], { stdio: 'ignore' }).status === 0) throw new Error('Steam is here, so this is not a machine to throw away');
  setClock(dates[0], '08:00:00'); if (!real) w('wineboot', '-i');
  if (k.has) { w('reg', 'add', 'HKCU\\Software\\Valve\\Steam', '/v', 'SteamPath', '/d', win(at('steam')), '/f'); put(at('steam', 'steamapps', 'libraryfolders.vdf'), `"libraryfolders"\n{\n "0"\n {\n  "path"  "${win(at('steam')).replaceAll('\\', '\\\\')}"\n }\n}\n`); put(at('steam', 'steamapps', 'appmanifest_359550.acf'), '"AppState"\n{\n "appid"  "359550"\n "name"  "Tom Clancy\'s Rainbow Six® Siege X"\n "SizeOnDisk"  "100"\n}\n'); }
  kill('-w');
  const startup = () => spawnSync(real ? 'reg' : wine, [...(real ? [] : ['reg']), 'query', 'HKCU\\Software\\Microsoft\\Windows\\CurrentVersion\\Run'], { env, encoding: 'utf8', timeout: 60000 }).stdout || '';
  const before = startup(); kill('-w');

  // every file that was made, by the number written inside it
  const made = new Map(); let number = 0;
  const make = (where, fileName, daysOld = 1) => { const id = `dg-file-${++number};`, p = path.join(where, fileName); if (fs.existsSync(p)) return; fs.mkdirSync(where, { recursive: true }); fs.writeFileSync(p, id + 'x'.repeat(some(0, 4000))); const t = new Date(stamp(today) - daysOld * 864e5); fs.utimesSync(p, t, t); made.set(id, fileName); r.filesMade++; return p; };
  const found = () => { const have = new Set(); const walk = d => { let l; try { l = fs.readdirSync(d, { withFileTypes: true }); } catch { return; } for (const e of l) { const p = path.join(d, e.name); if (p === at('wine', 'dosdevices')) continue; if (e.isDirectory()) walk(p); else if (e.isFile()) { const fd = fs.openSync(p), b = Buffer.alloc(24); fs.readSync(fd, b, 0, 24, 0); fs.closeSync(fd); const m = /^dg-file-\d+;/.exec(b.toString()); if (m) have.add(m[0]); } } }; walk(top); return have; };

  const browser = await chromium.launch({ ...(real ? { channel: 'msedge' } : {}), args: ['--use-angle=swiftshader', '--enable-unsafe-swiftshader', '--no-sandbox'] });
  const x = real ? null : spawn('Xvfb', ['-displayfd', '1', '-screen', '0', `${k.size[0]}x${k.size[1]}x24`, '-nolisten', 'tcp'], { stdio: ['ignore', 'pipe', 'ignore'] }); if (x) env.DISPLAY = await new Promise(ok => x.stdout.once('data', d => ok(':' + String(d).trim())));
  let page, context, origin, headers, cutting = false;
  const rss = () => { if (real) return program?.exitCode === null ? +spawnSync('powershell', ['-NoProfile', '-Command', `(Get-Process -Id ${program.pid}).WorkingSet64`], { encoding: 'utf8' }).stdout / 1048576 | 0 : 0; const p = spawnSync('pgrep', ['-f', 'Duskgrass.exe --apart'], { encoding: 'utf8' }).stdout.split('\n').filter(Boolean); let most = 0; for (const id of p) try { if (!fs.readFileSync(`/proc/${id}/environ`, 'utf8').includes('WINEPREFIX=' + at('wine'))) continue; most = Math.max(most, +/VmRSS:\s+(\d+)/.exec(fs.readFileSync(`/proc/${id}/status`, 'utf8'))[1]); } catch {} return most / 1024 | 0; };
  const api = async (p, body, what = p) => { const began = Date.now(); try { const res = await fetch(origin + '/' + p, { method: body ? 'POST' : 'GET', headers, body: body && JSON.stringify(body), signal: AbortSignal.timeout(90000) }); const t = await res.text(), ms = Date.now() - began; if (ms > r.slowest[0]) r.slowest = [ms, what];
      // drawing round a part of the screen waits for the person, and gives up by itself after a minute; nothing else may take long
      if (ms > 30000 && !(ms < 75000 && /\bgrab/.test(picked.join(' ')))) wrong('a slow answer to ' + what, ms + ' ms; actions last picked: ' + picked.join(', ')); let v = t; try { v = JSON.parse(t); } catch {} if (!res.ok) r.refused[t.trim().slice(0, 90)] = (r.refused[t.trim().slice(0, 90)] || 0) + 1; return { ok: res.ok, status: res.status, v }; } catch (e) { if (!cutting) wrong('no answer to ' + what, e.cause?.code || e.message); return { ok: false, v: '' }; } };

  // Wine's own server is sometimes still on its way out from the last sign-out, and takes the new program with it: it says so, and nothing else does
  const letGo = () => { try { return fs.readFileSync(path.join(out, name + '-program.log'), 'utf8').split('wine client error:0: recvmsg: Connection reset by peer').length - 1; } catch { return 0; } };
  async function signIn(again = false) {
    const file = at('address'); fs.rmSync(file, { force: true }); const began = Date.now(), before = real ? 0 : letGo();
    program = spawn(real ? at('field', 'Duskgrass.exe') : wine, [...(real ? [] : [at('field', 'Duskgrass.exe')]), '--apart', '--windows', '--serve=' + win(file)], { env, stdio: ['ignore', 'ignore', fs.openSync(path.join(out, name + '-program.log'), 'a')] });
    let address; while (Date.now() - began < 60000 && program.exitCode === null && !(address = fs.existsSync(file) && fs.readFileSync(file, 'utf8'))) await sleep(100);
    if (!address && !again && program.exitCode !== null && !real && letGo() > before) { r.wineGone++; kill('-w'); return signIn(true); }
    if (!address) {   // say what was seen of it: gone, or still there and silent
      const left = real ? '' : spawnSync('pgrep', ['-af', 'Duskgrass.exe'], { encoding: 'utf8' }).stdout.trim(); wrong('it did not start', `after 60 s: exit ${program.exitCode} signal ${program.signalCode}; running: ${left || 'nothing'}`); return false; }
    r.starts.push(Date.now() - began); const u = new URL(address); origin = u.origin; headers = { Cookie: 'k=' + u.searchParams.get('k'), 'X-Field': '1' };
    context = await browser.newContext({ viewport: { width: Math.round(k.size[0] / k.scale), height: Math.round(k.size[1] / k.scale) }, deviceScaleFactor: k.scale, timezoneId: k.tz });
    page = await context.newPage(); page.on('pageerror', e => wrong('error on the page', e.stack || e)); if (!real) await page.clock.setSystemTime(stamp(today));
    await page.goto(address + '&step'); await page.waitForSelector('#find', { timeout: 30000 }).catch(e => wrong('the page did not come up', e.message));
    await sleep(800); return true;
  }
  async function signOut(cut) {
    await context?.close().catch(() => {});
    if (cut) { r.cuts++; // while it is busy writing: a reminder, and files on their way
      const busy = [api('flow/do', { what: 'remind', name: 'remind me to check the cut at 5pm' }, 'cut')];
      if (kinds[name].has) { const plan = await api('away/plan', { name: 'downloads' }); const go = plan.ok && plan.v.files?.filter(f => f.place && !f.taken).map(f => f.name); if (go?.length) busy.push(api('away/do', { id: plan.v.id, names: go }, 'cut')); }
      cutting = true; await sleep(some(0, 60)); kill('-k9'); await Promise.all(busy); cutting = false; } else { w(at('field', 'Duskgrass.exe'), '--apart', '--quit'); for (let i = 0; i < 50 && rss(); i++) await sleep(100); if (rss()) wrong('it did not quit when asked'); kill('-k'); }
    kill('-w'); program?.kill('SIGKILL');
  }
  const lists = () => { const l = []; const walk = d => { let e; try { e = fs.readdirSync(d, { withFileTypes: true }); } catch { return; } for (const f of e) { const p = path.join(d, f.name); if (f.isDirectory()) { if (!/webview|^browser$/.test(f.name)) walk(p); } else if (/\.jsonl?$/.test(f.name)) l.push(p); } }; walk(at('field', 'data')); return l; };
  const readable = p => { const t = fs.readFileSync(p, 'utf8'); try { p.endsWith('l') ? t.split('\n').filter(l => l && !torn.get(p)?.some(h => l.startsWith(h))).map(JSON.parse) : t.trim() && JSON.parse(t); return true; } catch { return false; } };
  // A power cut in the middle of writing to a journal leaves half a line. What is written after it must still be readable.
  const torn = new Map(), counted = new Set(); r.torn = 0; r.lostAfterCut = {};
  const tear = () => { for (const p of lists().filter(p => p.endsWith('.jsonl'))) { const b = fs.readFileSync(p); if (b.length < 3 || b.at(-1) !== 10) continue; const from = b.lastIndexOf(10, b.length - 2) + 1, keep = from + some(1, Math.max(1, b.length - from - 2)); const half = b.subarray(from, keep).toString(); fs.writeFileSync(p, b.subarray(0, keep)); torn.set(p, [...(torn.get(p) || []), half]); r.torn++; } };
  const glued = () => { for (const [p, halves] of torn) { let t; try { t = fs.readFileSync(p, 'utf8').split('\n'); } catch { continue; } for (const h of [...halves]) { const l = t.find(l => l.startsWith(h) && l.length > h.length); if (!l || counted.has(p + l)) continue; try { JSON.parse(l); } catch { r.lostAfterCut[path.basename(p)] = (r.lostAfterCut[path.basename(p)] || 0) + 1; counted.add(p + l); } } } };
  const flowFile = path.join(me, 'flow-test.json'), reminders = () => { try { return JSON.parse(fs.readFileSync(flowFile, 'utf8')).reminders || []; } catch { return []; } };

  const type = async q => { try { await page.keyboard.press('Escape'); await page.keyboard.press('Escape'); await page.fill('#find', q, { timeout: 5000 }); await sleep(250); await page.keyboard.press('Enter'); await sleep(350); } catch (e) { wrong('the box could not be typed in', q + ': ' + e.message.split('\n')[0]); await page.screenshot({ path: path.join(out, `${name}-stuck-${today}.png`) }).catch(() => {}); r.stuck = await page.evaluate(() => { const f = document.querySelector('#find'), b = f?.getBoundingClientRect(); return { there: !!f, shown: !!b?.width, off: f?.disabled, body: document.body.className, text: document.body.innerText.slice(0, 500) }; }).catch(String); } };

  const owed = new Map(); // every reminder made and not yet ticked off here, whatever the program says
  try {
    for (const [i, date] of dates.entries()) {
      today = date; r.days++; setClock(date, '08:30:00');
      // what arrived since yesterday
      if (i === 0 && k.many) for (let n = 0; n < k.many; n++) make(at('downloads'), `old ${n}.${ending()}`, some(2, 900));
      for (let n = some(0, 8); n--;) { const stem = k.other && chance(.5) ? pick(foreign) : chance(.04) ? 'very long name '.repeat(12).trim() : pick(stems); make(at('downloads'), `${stem} ${date}-${n}.${ending()}`); }
      if (chance(.2)) make(at('downloads'), `just arrived ${date}.pdf`, 0);
      const known = reminders().filter(x => !x.done).map(x => x.id);
      const planFile = chance(.7) ? make(at('work'), `plan ${date}.txt`, 0) : null;
      if (!await signIn()) { kill('-k9'); continue; }
      for (const id of known) if (!reminders().some(x => x.id === id)) wrong('a reminder was gone after signing in', id);

      // the morning: what waits, a few things to be reminded of, things said in the box
      const l = await api('flow/waiting'); if (!l.ok) wrong('what waits could not be read', l.v);
      for (let n = some(0, 3); n--;) { const when = pick(whens), q = `remind me to ${pick(chores)} ${when}`.trim(); const had = new Set(reminders().map(x => x.id)); const a = await api('flow/do', { what: 'remind', name: q }); if (!a.ok) continue; r.reminders++; const now = reminders().filter(x => !had.has(x.id)); if (now.length !== 1) wrong('a reminder was not written down', q); else if (!now[0].at && when) wrong('a reminder lost its time', q); for (const x of now) owed.set(x.id, x.text); }
      for (let n = some(4, 12); n--;) { const q = pick(said); r.requests++; if (chance(.3)) await type(q); else await api('ask', { name: q }, 'ask: ' + q); }
      if (planFile) { const p = planFile, q = `plan ${date}`; const f = await api('find?q=' + encodeURIComponent(q), null, 'find'); if (k.has && p && f.ok && !JSON.stringify(f.v).includes(path.basename(p))) { r.notFound = (r.notFound || 0) + 1; r.notFoundSaid = q + ' -> ' + JSON.stringify(f.v).slice(0, 300); } }
      if (i % 5 === 1) for (const q of ['settings', 'this pc', 'files', 'games', 'privacy', 'network']) await type(q);
      // the page must fit its screen
      if (i % 4 === 0) { await type("what's waiting on me"); await sleep(600); const wide = await page.evaluate(() => document.documentElement.scrollWidth - innerWidth).catch(() => 0); if (wide > 1) wrong('the page is wider than the screen', wide + ' px'); if (i % 12 === 0) await page.screenshot({ path: path.join(out, `${name}-${date}.png`) }).catch(() => {}); }

      // evening: the PC has slept, hours have gone
      setClock(date, '18:45:00'); if (!real) await page.clock.setSystemTime(new Date(date + 'T13:00:00Z')).catch(() => {}); await sleep(1500);
      const w2 = await api('flow/waiting'); const text = JSON.stringify(w2.v);
      for (const x of reminders()) if (!real && !x.done && x.at && new Date(x.at) <= new Date(date + 'T00:00:00Z')) { if (!text.includes(x.id)) wrong('a reminder that is due is not on the list', `${x.text} at ${x.at}`); else r.fired++; }
      for (const x of reminders().filter(x => !x.done)) { if (chance(.35)) { const d = await api('flow/do', { what: 'done', id: x.id }); if (d.ok && !x.every) owed.delete(x.id); } else if (chance(.1)) await api('flow/do', { what: 'later', id: x.id, name: pick(['evening', 'tomorrow']) }); }
      if (k.has && chance(.6)) {
        const plan = await api('away/plan', { name: 'downloads' }); if (plan.ok && plan.v.files) {
          const go = plan.v.files.filter(f => f.place && !f.taken).map(f => f.name);
          for (const f of plan.v.files) if (/\.(crdownload|part)$/.test(f.name)) wrong('a half-finished download was offered', f.name);
          if (go.length) { const d = await api('away/do', { id: plan.v.id, names: go }); if (d.ok) r.moved += go.length; if (chance(.25)) { const u = await api('away/undo', {}); if (u.ok) r.undone++; else wrong('undo of put away failed', u.v); } }
        }
      }
      if (k.has && chance(.15)) { await type('siege for 30 minutes'); await sleep(500); await type('end'); await api('flow/do', { what: 'end' }); }

      r.rss.push(rss());
      const cut = chance(.12); await signOut(cut); glued(); if (cut) tear();

      // what must still be true
      for (const [id, text] of owed) if (!reminders().some(x => x.id === id)) { wrong('a reminder is gone', text); owed.delete(id); }
      glued();
      for (const p of lists()) if (!readable(p)) { wrong(cut ? 'a list could not be read after a power cut' : 'a list can not be read', path.basename(p)); fs.rmSync(p); }
      const have = found(), lost = [...made].filter(([id]) => !have.has(id)); if (lost.length) { wrong('files were lost', lost.slice(0, 5).map(x => x[1]).join(', ')); for (const [id] of lost) made.delete(id); }
      r.data.push(lists().reduce((n, p) => n + fs.statSync(p).size, 0) / 1024 | 0);

      // a damaged list: it has to start, and must not write over what is there
      if (i % 9 === 4) for (const p of [flowFile, path.join(me, 'history.json')]) {
        if (!fs.existsSync(p)) continue; const whole = fs.readFileSync(p), half = whole.subarray(0, whole.length >> 1); fs.writeFileSync(p, half); r.damaged++;
        if (await signIn()) { await api('flow/waiting'); await api('flow/do', { what: 'remind', name: 'remind me to check the damaged list' }); await sleep(500); await signOut(false); const now = fs.existsSync(p) ? fs.readFileSync(p) : Buffer.alloc(0); const beside = fs.readdirSync(path.dirname(p)).some(f => f !== path.basename(p) && f.startsWith(path.basename(p)) && fs.readFileSync(path.join(path.dirname(p), f)).equals(half)); if (!now.equals(half) && !beside) (r.overwritten ||= new Set()).add(path.basename(p)); }
        fs.writeFileSync(p, whole);
      }
      if ((i + 1) % 5 === 0) console.log(`${name}: ${i + 1}/${dates.length} days, ${r.requests} requests, ${r.wrong.length} wrong, ${r.rss.at(-1)} MB`);
    }
    // on a real Windows its own programs add themselves too (OneDrive, Edge), so there only what names Duskgrass or this run counts
    const after = startup().split(/\r?\n/).filter(l => l.trim() && !before.includes(l.trim()) && (!real || /duskgrass|dg-/i.test(l))); if (after.length) wrong('something was set to start with Windows', after.join(' | '));
  } catch (e) { wrong('the run itself failed', e.stack || e); }
  finally {
    await browser.close().catch(() => {}); kill('-k9'); program?.kill('SIGKILL'); x?.kill(); ai.close(); if (real && k.has) spawnSync('reg', ['delete', STEAM, '/f'], { stdio: 'ignore' }); r.aiAsked = aiAsked; r.overwritten = [...(r.overwritten || [])];
    fs.writeFileSync(path.join(out, name + '.json'), JSON.stringify(r, null, 1)); fs.rmSync(top, { recursive: true, force: true, maxRetries: 5, retryDelay: 300 });
  }
  return r;
}

const work = fs.mkdtempSync(path.join(os.tmpdir(), 'dg-days-build-')), build = (to, ...a) => execFileSync('go', ['build', '-trimpath', ...a.slice(0, -1), '-o', to, a.at(-1)], { cwd: dir, env: { ...process.env, GOOS: 'windows' }, stdio: 'inherit' });
const exe = process.argv[2] || path.join(work, 'Duskgrass.exe'), stand = path.join(work, 'stand.exe');
(async () => {
    if (real ? !flags.includes('--test-machine') : !faketime) throw new Error(real ? 'This is only for a machine to throw away: --test-machine' : 'libfaketime is needed');
  if (!process.argv[2]) build(exe, '-ldflags', '-H windowsgui', '.'); const given = flags.find(a => a.startsWith('--stand='))?.slice(8); if (given) fs.copyFileSync(given, stand); else build(stand, './test/stand');
  const all = []; for (const n of (process.env.PC || 'full,bare,crowded,big,wide,tall').split(',')) all.push(await run(n));
  for (const r of all) console.log(`\n${r.name}: ${r.days} days, ${r.requests} requests (AI asked ${r.aiAsked}), ${r.reminders} reminders, ${r.filesMade} files, ${r.moved} put away, ${r.undone} undone, ${r.cuts} power cuts, ${r.damaged} damaged lists (written over: ${r.overwritten.join(', ') || 'none'}), ${r.torn} journal lines torn (next entry lost: ${JSON.stringify(r.lostAfterCut)}), start ${Math.max(...r.starts)} ms at worst, Wine let go of ${r.wineGone} starts, slowest ${r.slowest[0]} ms (${r.slowest[1].slice(0, 60)}), memory ${r.rss[0]} → ${r.rss.at(-1)} MB, lists ${r.data.at(-1)} KB, ${r.wrong.length} wrong\n refused: ${JSON.stringify(r.refused)}`);
  fs.rmSync(work, { recursive: true, force: true });
  const bad = all.reduce((n, r) => n + r.wrong.length + r.overwritten.length + Object.keys(r.lostAfterCut).length, 0); console.log('pictures and reports: ' + out + '\nSIMULATED DAYS PASSED: ' + (bad ? 'False' : 'True')); process.exit(bad ? 1 : 0);
})().catch(e => { console.log('FAILED', e.stack || e); process.exit(2); });
