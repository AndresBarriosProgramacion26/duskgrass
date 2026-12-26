// The Backup page. Run by parts.js.
module.exports = ({ group, check, answers, sent, state }) => group('backup', async ({ page, shot }) => {
  const place = (folder, name, note) => ({ folder, name, note });
  const made = { file: 'E:\\Duskgrass copies\\Duskgrass 2026-12-24.duskgrass', name: 'Duskgrass 2026-12-24.duskgrass', in: 'Stick (E:)', when: '2026-12-24T08:00:00Z', size: 4096 };
  let now = { places: [place('C:\\Users\\Example\\Documents\\Duskgrass copies', 'Documents', 'On this PC'), place('E:\\Duskgrass copies', 'Stick (E:)', 'Another drive')], copies: [], refused: '' };
  answers.backup = () => now; answers['backup/save'] = () => ({ file: made.file, files: 12, left: [] }); answers['backup/restore'] = () => ({ asked: true }); answers['backup/undo'] = () => ({ asked: true }); answers.answer = {};
  const p = await page(), t = () => p.innerText('#open'), box = n => p.getByRole('textbox', { name: n }).or(p.getByLabel(n)), last = () => JSON.stringify(sent.at(-1));
  await p.evaluate(() => receive('page', 'settings')); await p.getByRole('button', { name: /^Backup/ }).click(); await p.getByRole('button', { name: 'Save a copy' }).waitFor();
  check('it says what a copy leaves out', /Not in a copy[\s\S]*passwords/.test(await t()), await t());
  check('no copy yet is said', /No copy yet/.test(await t()), await t()); await p.getByRole('button', { name: 'Stick (E:)' }).click();
  await box('A passphrase, 8 letters or more').fill('example words'); await box('The same again').fill('example wards');
  sent.length = 0; await p.getByRole('button', { name: 'Save a copy' }).click(); await p.waitForTimeout(60); check('two different passphrases save nothing', !sent.length);
  now = { ...now, copies: [made] };
  await box('The same again').fill('example words'); await p.getByRole('button', { name: 'Save a copy' }).click(); await p.waitForFunction(() => /Saved and checked: 12 files/.test(document.querySelector('#open').innerText));
  check('the chosen place and the passphrase go to the helper', last() === JSON.stringify(['backup/save', { folder: 'E:\\Duskgrass copies', passphrase: 'example words' }]), last());
  check('the passphrase does not stay on the page', await box('A passphrase, 8 letters or more').inputValue() === ''); await p.mouse.move(5, 5); await shot(p, 'backup');
  await box('Its passphrase').fill('example words'); await p.getByRole('button', { name: 'Restore', exact: true }).click(); await p.waitForTimeout(60);
  check('restoring sends the copy that was just made', last() === JSON.stringify(['backup/restore', { file: made.file, passphrase: 'example words' }]), last());
  answers['backup/restore'] = { error: 'That passphrase does not open this copy' }; await box('Its passphrase').fill('wrong words'); await p.getByRole('button', { name: 'Restore', exact: true }).click(); await p.waitForFunction(() => /does not open/.test(document.querySelector('#say').textContent)); check('a wrong passphrase is said', true);
  now = { ...now, undo: made.when }; await p.keyboard.press('Escape'); check('Esc goes back to the settings', /Settings/.test(await t()));
  await p.getByRole('button', { name: /^Backup/ }).click(); await p.getByRole('button', { name: 'Take it back' }).click(); await p.waitForTimeout(60); check('the last restore can be taken back', sent.at(-1)[0] === 'backup/undo');
  await p.evaluate(s => receive('state', { ...s, hide: true }), state); await p.waitForTimeout(60); check('hidden details show no copy', !/duskgrass copies/i.test(await t()), await t()); await p.close();
});
