// The digital profile. Run by parts.js.
module.exports = ({ group, check, answers, sent }) => group('you', async ({ page }) => {
  answers.privacy = []; answers.protection = { rows: [], add: false, back: false }; answers.do = {};
  answers.you = { files: ['C:\\Users\\x\\Downloads\\passwords.csv'], requests: [{ id: 'r1', name: 'Old Shop', kind: 'erasure', sent: '2026-10-01T00:00:00Z', due: '2026-11-01T00:00:00Z', late: true }],
    accounts: [{ id: 'a1', name: 'Forum', login: 'a@example.com', breached: '2024-05-01', shared: 2, page: true, mail: true }, { id: 'a2', name: 'Quiet Site', state: 'gone' },
      ...Array.from({ length: 80 }, (_, i) => ({ id: 'n' + i, name: 'Site ' + i }))] };
  const p = await page(), t = () => p.innerText('#open'), last = () => JSON.stringify(sent.at(-1)?.[1]);
  await p.evaluate(() => receive('page', 'you')); await p.getByRole('button', { name: 'Read passwords.csv' }).waitFor();
  check('it counts what is at risk', /82 accounts, 1 at risk/.test(await t()), await t());
  check('it says what is wrong', /lost passwords on 1 May 2024[\s\S]*2 other sites/.test(await t()), await t());
  check('a long list is not drawn whole', /22 more/.test(await t()));
  check('a late letter is said to be late', /Delete at Old Shop[\s\S]*No answer by/.test(await t()), await t());
  sent.length = 0; await p.getByRole('button', { name: 'Write to them' }).click(); await p.waitForTimeout(100); check('writing is the person\'s press', last() === '{"what":"you-write","name":"a1 erasure"}', last());
  await p.getByRole('textbox', { name: 'Find an account' }).pressSequentially('site 7'); check('finding narrows the list', /Site 7\b/.test(await t()) && !/Forum/.test(await p.innerText('.youlist')), await t());
  sent.length = 0; await p.getByRole('button', { name: 'Read passwords.csv' }).click(); await p.waitForTimeout(100); check('reading an export', /you-import/.test(last()), last());
  await p.screenshot({ path: require('path').join(process.argv[2] || '.', 'you.png') }); await p.close();
});
