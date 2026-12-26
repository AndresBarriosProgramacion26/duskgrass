// What was copied, to paste it again. Run by parts.js.
module.exports = ({ group, check, answers, sent, state }) => group('copied', async ({ page, shot }) => {
  const at = Date.parse('2026-12-23T10:20:00+05:30'), wait = ms => new Promise(r => setTimeout(r, ms)); let refuse = '';
  let v = { on: true, list: [{ id: 5, text: 'Meet at the station at 6,\nplatform 2', at }, { id: 4, secret: true, text: '', at: at - 6e4 }, { id: 3, text: 'https://example.com/tickets?day=friday', at: at - 6e6 }, { id: 2, text: '<b>bold</b> ' + 'a long text that goes on '.repeat(11), more: true, at: at - 9e6 }] };
  answers.copied = () => v; answers.files = () => ({ path: 'C:\\Users\\Example', places: [{ name: 'Example', path: 'C:\\Users\\Example' }], items: [] });
  answers.do = q => { if (refuse) return { error: refuse }; if (q.what === 'copied-forget') v = { ...v, list: q.name === 'all' ? [] : v.list.filter(i => String(i.id) !== q.name) }; if (q.what === 'copied-keep') v = { on: q.name === 'on', list: [] }; return {}; };
  const p = await page(), t = () => p.innerText('#open'), said = () => p.innerText('#say'), last = () => JSON.stringify(sent.filter(s => s[0] === 'do').at(-1)?.[1]), press = async (name, exact = true) => { await p.getByRole('button', { name, exact }).click(); await wait(120); };
  await p.click('.area >> nth=5'); await p.getByRole('button', { name: 'Copied', exact: true }).click(); await p.waitForSelector('.copylist .file'); await shot(p, 'copied');
  check('text is shown as it is, never as a page', /<b>bold<\/b>/.test(await t()) && await p.locator('.copylist b').count() === 0); check('what looks like a password is not shown', /Looks like a password/.test(await t()));
  await p.locator('.copylist .open').first().click(); await wait(120); check('one is copied again', last() === '{"what":"copied-use","name":"5"}' && /Ctrl\+V/.test(await said()), last());
  await p.getByLabel('Find in what you copied').fill('TICKETS'); check('finding', await p.locator('.copylist .file').count() === 1); await p.getByLabel('Find in what you copied').fill('nowhere'); check('and finding nothing', /Nothing copied has that/.test(await t())); await p.getByLabel('Find in what you copied').fill('');
  await press('Forget the password'); check('one is forgotten', last() === '{"what":"copied-forget","name":"4"}' && await p.locator('.copylist .file').count() === 3, last());
  await p.locator('.copylist .open').nth(1).focus(); v = { ...v, list: [{ id: 6, text: 'just now', at }, ...v.list] }; await p.waitForFunction(() => /just now/.test(document.querySelector('.copylist').innerText)); check('a new copy appears, and the place in the list stays', await p.evaluate(() => document.activeElement.dataset.id) === '3');
  refuse = 'It could not be copied'; await p.locator('.copylist .open').first().click(); await wait(120); check('a problem is said', /could not be copied/.test(await said())); refuse = '';
  await press('Forget all'); check('all are forgotten', /Nothing copied yet/.test(await t()) && !await p.getByRole('button', { name: 'Forget all' }).isVisible());
  await p.getByRole('switch', { name: 'Remember what I copy' }).click(); await wait(120); check('it can be turned off', last() === '{"what":"copied-keep","name":"off"}' && /not remembering/.test(await t()), last());
  v = { on: true, list: [{ id: 9, text: 'seen no more', at }] }; await p.evaluate(s => receive('state', { ...s, hide: true }), state); await wait(100); check('hiding covers it', !/seen no more/.test(await p.innerHTML('#open')));
});
