// The network's protection on the Privacy page. Run by parts.js.
module.exports = ({ group, check, answers, sent }) => group('netsafe', async ({ page }) => {
  answers.privacy = [{ where: 'net', name: 'Connection', value: 'Straight to the internet, no VPN', status: '' }];
  const rows = on => [{ name: 'Encrypt address lookups', note: 'Sent to Cloudflare', on }];
  answers.protection = { rows: [], add: false, back: false }; answers.netsafe = { rows: rows(false), add: true, back: false }; answers.do = {};
  const p = await page(), t = () => p.innerText('#open'), last = () => JSON.stringify(sent.at(-1)?.[1]);
  await p.evaluate(() => receive('page', 'privacy')); await p.getByRole('button', { name: 'Protect this network' }).waitFor();
  check('it says what is off', /Encrypt address lookups\s+Off\./.test(await t()), await t());
  sent.length = 0; await p.getByRole('button', { name: 'Protect this network' }).click(); await p.waitForTimeout(100); check('protecting is asked for', last() === '{"what":"net-safe","name":""}', last());
  answers.netsafe = { rows: rows(true), add: false, back: true }; await p.keyboard.press('Escape'); await p.evaluate(() => receive('page', 'privacy')); await p.getByRole('button', { name: 'Undo network protection' }).waitFor();
  check('once on there is no button for it', await p.getByRole('button', { name: 'Protect this network' }).count() === 0); await p.close();
});
