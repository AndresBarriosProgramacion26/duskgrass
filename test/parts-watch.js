// The watch for attacks on the Privacy page. Run by parts.js.
module.exports = ({ group, check, answers, sent }) => group('watch', async ({ page }) => {
  answers.privacy = [{ where: 'pc', name: 'Antivirus', value: 'On', status: 'ok' }]; answers.protection = { rows: [], add: false, back: false };
  answers.watch = { list: [{ id: 'p1', title: 'Example is doing something that attacks do', why: 'It downloads something from the internet and runs it at once', do: 'Pause it', pid: 1, pause: true }], decoys: false };
  answers.do = {}; answers['watch/scam'] = { level: 'scam', why: ['It tries to hurry you'], wants: 'pay a fee' };
  const p = await page(), t = () => p.innerText('#open'), last = () => JSON.stringify(sent.at(-1)?.[1]);
  await p.evaluate(() => receive('page', 'privacy')); await p.getByRole('button', { name: 'Pause it' }).waitFor();
  check('what was found is shown with its reason', /doing something that attacks do[\s\S]*runs it at once/.test(await t()), await t());
  sent.length = 0; await p.getByRole('button', { name: 'Pause it' }).click(); await p.waitForTimeout(100); check('pausing is only by the press', last() === '{"what":"watch-pause","name":"p1"}', last());
  await p.getByRole('textbox', { name: 'Is this a scam?' }).fill('Your parcel is held'); await p.getByRole('button', { name: 'Check it' }).click(); await p.waitForTimeout(200);
  check('a verdict with its reasons', /looks like a scam[\s\S]*hurry you[\s\S]*pay a fee/.test(await t()), await t());
  check('what was typed stays when the page is drawn again', await p.getByRole('textbox', { name: 'Is this a scam?' }).inputValue() === 'Your parcel is held');
  await p.screenshot({ path: require('path').join(process.argv[2] || '.', 'watch.png') }); await p.close();
});
