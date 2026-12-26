// More of Windows' own protection on the Privacy page. Run by parts.js.
module.exports = ({ group, check, answers, sent }) => group('protect', async ({ page }) => {
  answers.privacy = [{ where: 'pc', name: 'Antivirus', value: 'On', status: 'ok' }];
  const rows = on => [{ name: 'Block unwanted programs', note: 'Stops adware', on: true }, { name: 'Guard the Windows password store', note: 'Stops programs reading sign-ins', on }];
  answers.protection = { rows: rows(false), add: true, back: false }; answers.do = {};
  const p = await page(), t = () => p.innerText('#open'), last = () => JSON.stringify(sent.at(-1)?.[1]);
  await p.evaluate(() => receive('page', 'privacy')); await p.getByRole('button', { name: 'Turn these on' }).waitFor();
  check('it says what is on and what is off', /Block unwanted programs\s+On\./.test(await t()) && /password store\s+Off\./.test(await t()), await t());
  check('nothing to put back yet', await p.getByRole('button', { name: 'Put back as it was' }).count() === 0);
  sent.length = 0; await p.getByRole('button', { name: 'Turn these on' }).click(); await p.waitForTimeout(100); check('turning on is asked for', last() === '{"what":"protect","name":""}', last());
  answers.protection = { rows: rows(true), add: false, back: true }; await p.keyboard.press('Escape'); await p.evaluate(() => receive('page', 'privacy')); await p.getByRole('button', { name: 'Put back as it was' }).waitFor();
  check('once all are on there is no button for it', await p.getByRole('button', { name: 'Turn these on' }).count() === 0);
  answers.protection = { error: 'Microsoft Defender is not the virus protection in charge on this PC' }; await p.keyboard.press('Escape'); await p.evaluate(() => receive('page', 'privacy'));
  await p.waitForFunction(() => /not the virus protection in charge/.test(document.querySelector('#open').innerText)); check('another antivirus is left alone', await p.getByRole('button', { name: 'Turn these on' }).count() === 0); await p.close();
});
