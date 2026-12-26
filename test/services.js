// Checks "your own services" on the Server page, with a made-up helper and made-up services. node test/services.js <out folder>
const { chromium } = require('playwright'), http = require('http'), fs = require('fs'), path = require('path');
const out = process.argv[2], web = path.join(__dirname, '../web'), day = JSON.parse(fs.readFileSync(path.join(__dirname, 'day.json')));
const types = { html: 'text/html', js: 'text/javascript', css: 'text/css', jpg: 'image/jpeg' };
const catalog = [['files', 'Files', 'Your own file cloud: browse, upload and share folders from a web page', false, true], ['sync', 'Sync', 'Keeps folders the same on your devices, with no company in between', true, true], ['notes', 'Notes', 'Short notes and a journal, written in Markdown', false, false], ['media', 'Media', 'Your films, series and music, played in a web page or an app', false, false], ['photos', 'Photos', 'Your pictures and videos, found by date, place and what is in them', false, true]].map(([id, name, about, sync, password]) => ({ id, name, about, sync, password }));
const svc = (id, state, backups = [], more = {}) => ({ id, state, bytes: 1 << 20, reach: false, backups, timed: false, night: '', nightAt: '', ...more });
let services = { catalog, pc: { added: false, on: false, reach: false, backups: [] }, copies: { files: { on: true, newest: '20261223-213000-timed-89abcdef', wait: '' }, photos: { on: true, newest: '', wait: 'Waiting for your connection' }, media: { on: false, newest: '20261220-213000-timed-89abcdef', wait: '' } }, server: [svc('files', 'running', ['20261224-080000-manual-0123abcd']), svc('sync', 'none'), svc('notes', 'exited'), svc('media', 'kept'), svc('photos', 'running', ['20261223-120000-update-0123abcd', '20261222-213000-timed-89abcdef'], { timed: true, night: 'nospace', nightAt: '20261222-213000' })] };
const sent = [];
const srv = http.createServer((q, r) => { const u = new URL(q.url, 'http://x'), give = v => { r.writeHead(200, { 'Content-Type': 'application/json' }); r.end(JSON.stringify(v)); };
  if (u.pathname === '/services') return give(services); if (u.pathname === '/server') return give({ known: false }); if (u.pathname === '/apps') return give([]);
  if (q.method === 'POST') { let b = ''; return q.on('data', d => b += d).on('end', () => { sent.push([u.pathname, JSON.parse(b || '{}')]); give(u.pathname === '/services/password' ? { password: '0123456789abcdef01234567' } : {}); }); }
  const p = path.join(web, u.pathname.replace(/^\/$/, '/index.html')); if (!fs.existsSync(p)) { r.writeHead(204); return r.end(); }
  r.writeHead(200, { 'Content-Type': types[p.split('.').pop()], 'Content-Security-Policy': "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:" }); r.end(fs.readFileSync(p)); }).listen(0);
const state = { areas: [], hide: false, name: 'EXAMPLE', boot: Date.parse('2026-12-23T09:00:00+05:30'), options: {}, day, apps: [], games: [], modes: [] };
let bad = 0; const check = (name, ok, more = '') => { if (!ok) bad++; console.log((ok ? 'ok    ' : 'WRONG ') + name, ok ? '' : more); };
(async () => {
  const chrome = '/usr/bin/google-chrome', b = await chromium.launch({ executablePath: fs.existsSync(chrome) ? chrome : undefined, args: ['--use-angle=swiftshader', '--enable-unsafe-swiftshader', '--no-sandbox'] });
  const p = await b.newPage({ viewport: { width: 1920, height: 1080 }, timezoneId: 'Asia/Colombo' }); p.setDefaultTimeout(6000); p.on('pageerror', e => { bad++; console.log('ERROR', e.message); });
  await p.goto(`http://127.0.0.1:${srv.address().port}/?step&real&demo=${encodeURIComponent('2026-12-23T14:24:00+05:30')}`); await p.waitForFunction('window.receive');
  const now = (o = {}) => p.evaluate(s => receive('state', s), { ...state, ...o }), text = s => p.locator(s).innerText(), wait = ms => p.waitForTimeout(ms), by = n => p.getByRole('button', { name: n, exact: true }), line = n => p.locator('#open .left button.row', { hasText: n }).first();
  const asked = () => sent.filter(s => s[0] === '/do').at(-1)?.[1];
  const shot = async name => { await p.evaluate(() => { cv.width /= 8; cv.height /= 8; advance(.8); size(); field.settle(); advance(1 / 60); const u = cv.toDataURL('image/jpeg', .92); cv.style.visibility = 'hidden'; document.body.style.background = `url(${u}) 0 0/100% 100%`; }); await wait(700); await p.screenshot({ path: path.join(out, name + '.jpg'), quality: 88, type: 'jpeg' }); await p.evaluate(() => { cv.style.visibility = ''; }); };
  fs.mkdirSync(out, { recursive: true }); await now(); await p.evaluate(() => receive('page', 'server')); await wait(900);
  check('each service has its line', await p.locator('#open .left button.row').count() === 6, await text('#open .left'));
  await line('Files').click(); await wait(100); await shot('services');
  await by('Open').click(); await wait(80); check('Open', asked().what === 'service-open' && asked().name === 'server files', JSON.stringify(asked()));
  await by('Back up').click(); await wait(80); check('a change names what, where and which', asked().what === 'service' && asked().name === 'backup server files', JSON.stringify(asked()));
  await p.getByRole('button', { name: /^Go back to 24 December at 13:30/ }).click(); await wait(80); check('and which backup', asked().name === 'restore server files 20261224-080000-manual-0123abcd', asked().name);
  check('the line says how old the copy here is', /Copy here from 24 December/.test(await line('Files').innerText()), await line('Files').innerText());
  await by('Copy all backups here now').click(); await wait(80); check('a copy can be asked for now', asked().name === 'copy server files', asked().name);
  check('and why there is none yet', /No copy here yet: waiting for your connection/.test(await line('Photos').innerText()), await line('Photos').innerText());
  await by('Sign-in password').click(); await wait(150); check('the password shows when asked', /0123456789abcdef01234567/.test(await text('#open')));
  await by('Back up every night').click(); await wait(80); check('nightly backups can be asked for', asked().name === 'timed server files', asked().name);
  check('a failed night is said on the line', /Last night’s backup failed/.test(await line('Photos').innerText()), await line('Photos').innerText());
  await line('Photos').click(); await wait(100); await shot('photos'); await by('Stop nightly backups').click(); await wait(80); check('and stopped', asked().name === 'untimed server photos');
  await p.getByRole('button', { name: /^Go back to the night of 23 December at 03:00/ }).click(); await wait(80); check('the last night has its own way back', asked().name === 'restore server photos 20261222-213000-timed-89abcdef', asked().name);
  await line('Files').click(); await wait(100); await by('Sign-in password').click(); await wait(150);
  await line('Notes').click(); await wait(100); check('and goes when another line is picked', !/0123456789abcdef/.test(await p.innerHTML('#open'))); check('a stopped one can be started', await by('Start').count() === 1 && await by('Open').count() === 0);
  await line('Media').click(); await wait(100); await by('Put this PC’s copy back').click(); await wait(80); check('a copy can be put back on a server without backups', asked().name === 'putback server media', asked().name);
  await by('Delete what it kept').click(); await wait(80); check('what a removed one kept can be deleted', asked().name === 'delete server media');
  await line('Sync on this PC').click(); await wait(100); await by('Add').click(); await wait(80); check('syncing on this PC', asked().name === 'add pc sync', asked().name);
  await now({ hide: true }); await wait(150); check('hidden details leave nothing behind', !/file cloud|Media|pictures/.test(await p.innerHTML('#open'))); await now(); await wait(100);
  services = { ...services, server: undefined, why: 'The server has neither Docker nor Podman, which services run in. Duskgrass does not install it by itself' }; await p.evaluate(() => receive('page', 'glance')); await wait(200); await p.evaluate(() => receive('page', 'server')); await wait(900);
  check('without an engine it says so', /neither Docker nor Podman/.test(await text('#open .left'))); await shot('services-none');
  await b.close(); srv.close(); process.exit(bad ? 1 : 0);
})().catch(e => { console.log('FAILED', String(e)); process.exit(1); });
