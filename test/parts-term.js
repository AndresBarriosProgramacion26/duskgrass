// The terminal page. Run by parts.js.
module.exports = ({ group, check, answers, sent }) => group('terminal', async ({ page, shot }) => {
  const list = []; let next = 0;
  answers.term = q => q.get ? { list, server: true } : {};
  const p = await page();
  // the helper's side: opening makes a shell, and its words come as a stream
  await p.route('**/term', async r => {
    const q = r.request(); if (q.method() !== 'POST') return r.fulfill({ json: { list, server: true } });
    const b = q.postDataJSON(); sent.push(['term', b]);
    if (b.what === 'open') { list.push({ id: ++next, title: b.where === 'server' ? 'Server' : 'This PC', done: false }); return r.fulfill({ json: { id: next } }); }
    if (b.what === 'close') list.splice(list.findIndex(t => t.id === b.id), 1);
    return r.fulfill({ json: { ok: true } });
  });
  await p.route('**/term/out?*', r => r.fulfill({ contentType: 'text/event-stream', body: 'data: ' + Buffer.from('PS C:\\Users\\Example> \x1b[32mready\x1b[0m').toString('base64') + '\n\n' }));
  const errors = []; p.on('pageerror', e => errors.push(e.message)); p.on('console', m => m.type() === 'error' && errors.push(m.text()));
  await p.evaluate(() => receive('page', 'terminal'));
  await p.waitForFunction(() => document.querySelector('.xterm-rows')?.innerText.includes('ready'), null, { timeout: 8000 }).catch(() => {});
  const words = () => p.locator('.xterm-rows').innerText();
  check('it opens a shell on this PC and shows what it says', /ready/.test(await words()) && sent.filter(s => s[0] === 'term' && s[1].what === 'open').length === 1, errors.join(' | '));
  await p.keyboard.type('dir'); await p.keyboard.press('Enter'); await p.keyboard.press('Escape'); await p.waitForTimeout(200);
  const typed = () => sent.filter(s => s[0] === 'term' && s[1].what === 'type').map(s => s[1].data).join('');
  check('keys go to the shell, in order', typed() === 'dir\r\x1b', JSON.stringify(typed()));
  check('and Esc stays in the terminal', await p.locator('.termbox').count() === 1);
  await p.evaluate(() => receive('pc', { cpu: 1, used: 1, total: 2 })); check('a new reading leaves it alone', /ready/.test(await words()));
  await shot(p, 'terminal');
  await p.getByRole('button', { name: 'New on the server' }).click(); await p.waitForTimeout(300); check('there can be one on the server beside it', await p.getByRole('button', { name: 'Server', exact: true }).getAttribute('aria-pressed') === 'true');
  await p.getByRole('button', { name: 'Close this one' }).click(); await p.waitForTimeout(300); check('closing one leaves the other', list.length === 1 && await p.locator('.termbar button', { hasText: 'This PC' }).count() === 1);
  await p.locator('#open .back').click(); await p.waitForTimeout(200); check('leaving takes it off the page', await p.locator('.termbox').count() === 0);
  check('nothing went wrong on the page', !errors.length, errors.join(' | '));
});
