// Draws the pages of the parts with made-up readings and checks what they do. node test/parts.js <out folder> [only these pictures] [only this group]
const { chromium } = require('playwright'), http = require('http'), fs = require('fs'), path = require('path');
const out = process.argv[2], only = process.argv[3]?.split(','), web = path.join(__dirname, '../web');
const types = { html: 'text/html', js: 'text/javascript', css: 'text/css', jpg: 'image/jpeg' };
const sent = [], answers = { ai: { list: [] }, parts: { list: [] }, webnames: [], lists: [], watch: { list: [], decoys: false } };   // what the page asked for, and what each address gives back
exports.sent = sent;
answers.files ??= { path: '', items: [], places: [] };
answers.claude ??= { ready: false, list: [] };
answers.netsafe ??= { rows: [], add: false, back: false };
answers.faults ??= []; answers.cleared ??= { on: false, off: {}, lines: [] }; answers['flow/waiting'] ??= { now: [], today: [], soon: [], whenever: [], off: [], written: true };
const srv = http.createServer((q, r) => {
  const u = new URL(q.url, 'http://x'), name = u.pathname.slice(1) || 'index.html'; let b = '';
  q.on('data', d => b += d).on('end', () => {
    const body = () => { try { return JSON.parse(b || '{}'); } catch { return {}; } };   // a dropped file is not JSON
    if (q.method === 'POST') sent.push([name, body()]);
    const a = answers[name]; if (a !== undefined) {
      const v = typeof a === 'function' ? a(q.method === 'POST' ? body() : u.searchParams) : a;
      if (v?.then) return;   // it never answers
      if (v?.bytes) { r.writeHead(200, { 'Content-Type': v.type }); return r.end(v.bytes); }
      r.writeHead(v?.error ? 422 : 200, { 'Content-Type': v?.error ? 'text/plain' : 'application/json' }); return r.end(v?.error || JSON.stringify(v)); }
    if (name === 'year') { r.writeHead(204); return r.end(); }   // nothing was finished a year ago
    try { const f = fs.readFileSync(path.join(web, name)); r.writeHead(200, { 'Content-Type': types[name.split('.').pop()] }); r.end(f); } catch { r.writeHead(404); r.end(); } });
}).listen(0, '127.0.0.1');
const state = { areas: [], hide: false, trial: false, name: 'EXAMPLE', boot: Date.parse('2026-12-22T09:00:00+05:30'), options: {}, day: {}, apps: ['Zen'], games: [], modes: [{ name: 'Work', on: true, about: '' }], drive: { letter: 'D' } };
let bad = 0; const check = (name, ok, more = '') => { if (!ok) bad++; console.log((ok ? 'ok    ' : 'WRONG ') + name, ok ? '' : more); };
const groups = {}, group = (name, f) => { groups[name] = f; };

group('ask', async ({ page, shot }) => {
  const p = await page(), q = (id, more = {}) => ({ id, title: 'Remove Example Player?', lines: ['Its own remover opens and does the rest', 'It frees about 2.1 GB'], yes: 'Remove it', grave: true, ...more });
  let result; answers.answer = () => result ? { error: result } : {};
  const card = p.locator('.askcard'), show = l => p.evaluate(l => receive('asks', l), l);
  await p.evaluate(l => { receive('asks', l); document.querySelector('.askcard .main').click(); }, [q('a'), q('b', { title: 'Close Example Editor?', yes: 'Close it', from: 'Claude', grave: false })]);
  check('the question says what will happen', /Remove Example Player\?[\s\S]*2\.1 GB[\s\S]*can't be undone/.test(await card.innerText()) && /1 more after this/.test(await card.innerText()));
  await p.waitForTimeout(60); check('a click right as it appears is no yes', !sent.some(s => s[0] === 'answer' && s[1].yes));
  await p.waitForTimeout(500); await shot(p, 'ask'); await p.keyboard.type('zen'); check('typing does not reach the box behind it', await p.inputValue('#find') === '');
  await p.keyboard.press('Enter'); check('Enter alone is no yes', !sent.some(s => s[0] === 'answer'));
  await p.getByRole('button', { name: 'Remove it' }).click(); await p.waitForFunction(() => /Close Example/.test(document.querySelector('.askcard')?.textContent)); check('a yes names that question only', JSON.stringify(sent.at(-1)) === '["answer",{"id":"a","yes":true}]');
  check('a file is shown by its name, its folder under it', await p.evaluate(() => { receive('asks', [{ id: 'f', title: 'Send these file names?', from: 'Example AI', yes: 'Send it', lines: ['C:\\Example\\Quote 1.pdf', 'And 3 more, which are not sent'] }]); const c = document.querySelector('.askcard .askfile'), t = c.querySelector('small').textContent + c.firstChild.data; return t === 'C:\\Example\\Quote 1.pdf' && document.querySelectorAll('.askfile').length === 1; }));
  check('who asks is said once', await p.evaluate(() => { receive('asks', [{ id: 'i', title: 'Let “Example AI” use Duskgrass?', from: 'Example AI', yes: 'Let it in', lines: [] }]); return !document.querySelector('.askfrom'); }));
  check('no name can hide who asks', await p.evaluate(() => { receive('asks', [{ id: 'n', title: 'Empty the Recycle Bin?', from: 'the', yes: 'Empty it', lines: [] }]); return document.querySelector('.askfrom')?.textContent === 'the asks'; })); await show([q('b', { title: 'Close Example Editor?', yes: 'Close it', from: 'Claude', grave: false })]);
  check('it says who asks', /Claude asks/.test(await card.innerText()) && !/undone/.test(await card.innerText())); await p.keyboard.press('Escape'); await p.waitForSelector('#asks', { state: 'hidden' }); check('Esc is a no', sent.at(-1)[1].yes === false && sent.at(-1)[1].id === 'b');
  await show([q('c')]); await p.waitForTimeout(500); result = 'That question is no longer open'; await p.getByRole('button', { name: 'Remove it' }).click(); await p.waitForSelector('#say.on'); check('a problem is said', /no longer open/.test(await p.locator('#say').innerText()));
  await p.evaluate(s => receive('state', { ...s, hide: true }), state); await show([q('d')]); await p.waitForTimeout(60); check('hiding covers the question and its yes', !/Example/.test(await p.innerHTML('#asks')) && await p.getByRole('button', { name: 'Remove it' }).count() === 0);
  const b = await page('/bar.html', 1920, 48); await b.evaluate(l => receive('asks', l), [q('a')]); check('the bar says that Duskgrass has a question', /Duskgrass has a question/.test(await b.locator('body').innerText()));
});

require('fs').readdirSync(__dirname).filter(f => /^parts-.*\.js$/.test(f)).forEach(f => require('./' + f)({ group, check, answers, sent, state }));
(async () => {
  fs.mkdirSync(out, { recursive: true });
  const b = await chromium.launch({ executablePath: process.env.CHROME || '/usr/bin/google-chrome', args: ['--use-angle=swiftshader', '--enable-unsafe-swiftshader', '--no-sandbox'] });
  const page = async (at = '/', w = 1920, h = 1080, locale = 'en-US') => { const p = await b.newPage({ viewport: { width: w, height: h }, timezoneId: 'Asia/Colombo', locale }); p.setDefaultTimeout(6000); p.on('pageerror', e => { bad++; console.log('ERROR', e.message); }); p.on('console', m => m.type() === 'error' && !/422/.test(m.text()) && !/favicon/.test(m.location().url) && (bad++, console.log('ERROR', m.text().slice(0, 200), m.location().url)));
    await p.goto(`http://127.0.0.1:${srv.address().port}${at}?step&real&demo=${encodeURIComponent('2026-12-23T10:24:00+05:30')}`); await p.waitForFunction('window.receive'); await p.evaluate(s => receive('state', s), state); return p; };
  // AXE=1 also has axe-core (MPL 2.0, `npm i axe-core` where the tests run) look over every page a picture is taken of, for
  // what a screen reader or a person with weak sight would trip over
  const seen = new Map();
  const listen = async (p, name) => {
    await p.evaluate(require('fs').readFileSync(require.resolve('axe-core'), 'utf8'));
    for (const v of (await p.evaluate(() => axe.run(document, { resultTypes: ['violations'] }))).violations) { const k = v.id + ': ' + v.help; const l = seen.get(k) || seen.set(k, new Set()).get(k); for (const n of v.nodes.slice(0, 6)) l.add(name + ' ' + n.target.join(' ') + (v.id === 'color-contrast' ? ' ' + n.any[0]?.data?.contrastRatio : '')); }
  };
  const shot = async (p, name) => { if (process.env.AXE) await listen(p, name); if (process.env.QUICK) return; /* no pictures: drawing the grass for them takes most of the time */ if (only && !only.includes(name)) return; await p.evaluate(() => { cv.width /= 8; cv.height /= 8; advance(.8); size(); field.settle(); advance(1 / 60); const u = cv.toDataURL('image/jpeg', .92); cv.style.visibility = 'hidden'; document.body.style.background = `url(${u}) 0 0/100% 100%`; }); await p.waitForTimeout(500); await p.screenshot({ path: path.join(out, name + '.jpg'), type: 'jpeg', quality: 88 }); await p.evaluate(() => { cv.style.visibility = ''; }); };
  for (const [n, f] of Object.entries(groups)) { if (process.argv[4] && process.argv[4] !== n) continue; try { await f({ page, shot }); } catch (e) { bad++; console.log('WRONG ', n, 'stopped:', e.message.split('\n').slice(0, 4).join(' ')); } }
  for (const [k, l] of seen) { bad++; console.log('WRONG', k, '\n  ' + [...l].slice(0, 12).join('\n  '), l.size > 12 ? '\n  and ' + (l.size - 12) + ' more' : ''); }
  await b.close(); srv.close(); console.log(bad ? bad + ' wrong' : 'all right'); process.exit(bad ? 1 : 0);
})();
