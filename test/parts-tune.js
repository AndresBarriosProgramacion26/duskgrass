// The everyday pages of Windows' own Settings: mouse, keys and windows, and who may use the camera. Run by parts.js.
module.exports = ({ group, check, answers, sent, state }) => group('tune', async ({ page, shot }) => {
  const c = l => l.map(([value, name]) => ({ value, name })), set = (id, group, title, now, more = {}) => ({ id, group, title, note: '', choices: null, now, words: now ? 'On' : 'Off', ...more });
  let list = [
    set('mouse-speed', 'Mouse', 'Pointer speed', 12, { note: '10 is how Windows comes', words: '12', was: 'Usual', choices: c([[4, 'Slow'], [7, 'Calm'], [10, 'Usual'], [13, 'Quick'], [16, 'Fast']]) }),
    set('mouse-acceleration', 'Mouse', 'Pointer speeds up', 1, { note: 'It goes further when the hand moves fast. Off gives the same distance every time' }),
    set('mouse-lines', 'Mouse', 'The wheel moves', 3, { note: 'Lines at each step', choices: c([[1, '1'], [3, '3'], [5, '5'], [8, '8'], [12, '12']]) }),
    set('mouse-double', 'Mouse', 'Double click', 500, { note: 'How far apart the two clicks may be', choices: c([[300, 'Quick'], [500, 'Usual'], [800, 'Slow']]) }),
    set('mouse-left', 'Mouse', 'Left-handed mouse', 0, { note: 'The right button is the main one' }),
    set('key-delay', 'Keyboard', 'A held key repeats after', 1, { choices: c([[0, '¼ second'], [1, '½'], [2, '¾'], [3, '1 second']]) }),
    set('key-rate', 'Keyboard', 'And then repeats', 31, { choices: c([[0, 'Slowly'], [15, 'Steadily'], [31, 'Fast']]) }),
    set('key-interrupt', 'Keyboard', 'Holding or tapping Shift asks about Sticky Keys', 1, { note: 'Off, pressing Shift five times or holding it does nothing, as is best in games' }),
    set('print-screen', 'Keyboard', 'Print Screen', 0, { note: 'With Duskgrass you draw around a part of the screen, and it is copied and kept in Pictures', choices: c([[0, 'Snipping Tool'], [1, 'Copies it all'], [2, 'Duskgrass']]) }),
    set('dark', 'Windows and programs', 'Dark programs', 1, { note: 'Windows and programs that follow it are dark', was: 'Off' }),
    set('see-through', 'Windows and programs', 'See-through windows', 1), set('animations', 'Windows and programs', 'Windows glide open and shut', 1), set('adverts', 'Windows and programs', 'Windows’ tips and adverts', 0),
    set('game-mode', 'Games', 'Game Mode', 1), set('game-record', 'Games', 'Windows can record games', 0)];
  answers.tune = () => ({ list, zone: { id: 'Sri Lanka Standard Time', name: '(UTC+05:30) Sri Jayawardenepura' } }); answers.do = {};
  answers.zones = q => /berl/i.test(q.get('q')) ? [{ id: 'W. Europe Standard Time', name: '(UTC+01:00) Amsterdam, Berlin, Rome' }] : [];
  const p = await page(), t = () => p.innerText('#open'), last = () => JSON.stringify(sent.filter(s => s[0] === 'do').at(-1)?.[1]), press = async name => { await p.getByRole(typeof name === 'string' ? 'button' : name.role, { name: name.name || name, exact: true }).click(); await p.waitForTimeout(80); };
  await p.evaluate(() => receive('page', 'settings')); await p.getByRole('button', { name: /^Everyday settings/ }).click(); await p.waitForSelector('.tunepage ~ .left .row'); await p.waitForTimeout(80);
  check('a value between the choices is said', /Now 12\. 10 is how Windows comes\. It was Usual/.test(await t()), await t()); await p.mouse.move(5, 5); await shot(p, 'tune');
  await p.locator('[data-id=mouse-speed]').getByRole('button', { name: 'Fast' }).click(); await p.waitForTimeout(80); check('a choice', last() === '{"what":"tune","name":"mouse-speed 16"}', last());
  await press({ role: 'switch', name: 'Dark programs' }); check('a switch', last() === '{"what":"tune","name":"dark off"}', last());
  await press('As it was: Pointer speed'); check('back to how it was', last() === '{"what":"tune-back","name":"mouse-speed"}', last());
  check('what was not changed has no way back', await p.getByRole('button', { name: /^As it was/ }).count() === 2);
  await press('Change'); await p.keyboard.type('atlantis'); await p.waitForSelector('text=Nothing with that name'); check('a place Windows does not have', true);
  await p.getByLabel('City or country').fill('berl'); await p.waitForSelector('.zonelist button'); await p.mouse.move(5, 5); await shot(p, 'tune-zone'); await p.keyboard.press('Enter'); await p.waitForTimeout(80); check('the zone by a city', last() === '{"what":"time-zone","name":"W. Europe Standard Time"}', last());
  answers.do = { error: 'Windows did not let that be changed' }; await press({ role: 'switch', name: 'Game Mode' }); check('a problem is said', /did not let/.test(await p.innerText('#say'))); answers.do = {};

  answers.mayuse = () => [{ id: 'webcam', name: 'Camera', whole: false, on: true, others: true, apps: [{ key: 'Example.Meet_1a', name: 'Meet', on: true, last: '2026-12-22T08:00:00Z' }, { key: 'Example.Chat_1a', name: 'Chat', on: false }], programs: [{ key: 'C:#Example#zen.exe', name: 'Zen', on: true, last: '2026-12-23T03:00:00Z' }] },
    { id: 'microphone', name: 'Microphone', whole: false, on: false, others: true, apps: [], programs: [] }, { id: 'location', name: 'Location', whole: true, on: true, others: true, apps: [], programs: [] }];
  await p.evaluate(() => receive('page', 'mayuse')); await p.waitForSelector('.maypage ~ .left .gear'); check('who used it and when', /Zen\s+Last used it/.test(await t()) && /Chat\s+Has not used it/.test(await t()), await t()); await p.mouse.move(5, 5); await shot(p, 'mayuse');
  await press({ role: 'switch', name: 'Meet' }); check('one program', last() === '{"what":"may-use","name":"webcam|app|Example.Meet_1a|off"}', last());
  await press({ role: 'switch', name: 'All other programs' }); check('all the others', last() === '{"what":"may-use","name":"webcam|others|off"}', last());
  await press('Microphone'); check('off says so and lists nobody', /no program from the Store may use it/.test(await t()) && !/All other/.test(await t()), await t()); await press({ role: 'switch', name: 'Microphone' }); check('and on again', last() === '{"what":"may-use","name":"microphone|on"}', last());
  await press('Location'); check('what is set for the whole PC is said', /off for this whole PC/.test(await t()));
  await p.evaluate(s => receive('state', { ...s, hide: true }), state); await p.evaluate(() => receive('page', 'mayuse')); await p.waitForTimeout(80); check('hidden with the details', /Details are hidden/.test(await t()) && !/Zen/.test(await t()), await t());
  await p.evaluate(s => receive('state', s), state); answers.tune = { error: 'Windows did not answer' }; await p.evaluate(() => receive('page', 'tune')); await p.waitForFunction(() => /did not answer/.test(document.querySelector('#open').innerText)); check('a problem with a way to try again', await p.getByRole('button', { name: 'Try again' }).count() === 1);
  await p.close();
});
