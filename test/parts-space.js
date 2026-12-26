// What fills the disk. Run by parts.js.
module.exports = ({ group, check, answers }) => group('space', async ({ page, shot }) => {
  let reads = 0; answers.space = q => { const at = q.get('path');
    if (!at) return { drives: [{ path: 'C:\\', label: 'System', size: 1e12, free: 2e11 }] };
    if (at === 'C:\\') return { path: 'C:\\', size: 8e11, done: ++reads > 1, files: 1234, unread: 3, items: [{ name: 'Games', size: 6e11, folder: true }, { name: 'pagefile.sys', size: 2e10 }], more: 4 };
    return { path: at, size: 6e11, done: true, files: 1234, items: [{ name: 'Example Game', size: 6e11, folder: true }] }; };
  const p = await page(), t = () => p.innerText('#open'), line = name => p.locator('.spacelist .open', { hasText: name });
  await p.evaluate(() => receive('page', 'space')); await p.waitForSelector('text=Choose a drive'); check('each drive with what is free', /C: System/.test(await t()), await t());
  await line('C: System').click(); await p.waitForSelector('text=Still reading'); check('what is read so far is shown', /1,234 files so far/.test(await t()), await t()); await p.waitForSelector('text=kept 3 folders closed');
  check('the largest first, and what is left out is said', /Games[\s\S]*pagefile\.sys[\s\S]*4 smaller ones/.test(await t()), await t()); await p.mouse.move(5, 5); await shot(p, 'space');
  await line('Games').click(); await p.waitForSelector('text=Example Game'); check('into a folder', /C:\\Games holds/.test(await t()), await t()); await p.getByRole('button', { name: 'Up' }).click(); await p.waitForSelector('text=pagefile.sys'); await p.getByRole('button', { name: 'Up' }).click(); await p.waitForSelector('text=Choose a drive'); check('and back up to the drives', true);
  await p.close();
});
