// Parts of Windows that can be switched off. Run by parts.js.
module.exports = ({ group, check, answers, sent, state }) => group('lighter', async ({ page, shot }) => {
  const M = 1048576, part = (id, title, state, mem, later) => ({ id, title, instead: 'Example of what does it instead', state, mem, later });
  let list = [part('widgets', 'Widgets', 'on', 118 * M), part('edge', 'Edge waiting in the background', 'off', 96 * M, true), part('index', 'Windows’ file index', 'off', 41 * M), part('reports', 'Usage reports', 'none', 0)];
  answers.lighter = () => list; answers.do = {}; answers.answer = {};
  const p = await page(), t = () => p.innerText('#open'), last = () => JSON.stringify(sent.at(-1)?.[1]);
  await p.evaluate(() => receive('page', 'settings')); await p.getByRole('button', { name: /^A lighter PC/ }).click(); await p.waitForSelector('.lighterpage ~ .left .row'); await p.waitForTimeout(100);
  check('each part says what it costs', /Holds 118 MB now/.test(await t()) && /Off\. It held 41 MB/.test(await t()) && /Off from the next time you sign in\. It held 96 MB/.test(await t()) && /Already off on this PC/.test(await t()), await t());
  check('only what is really gone is counted', /2 switched off, which held 41 MB/.test(await t()), await t()); await p.mouse.move(5, 5); await shot(p, 'lighter');
  sent.length = 0; await p.getByRole('button', { name: 'Switch off: Widgets' }).click(); await p.waitForTimeout(60); check('switching off is asked for', last() === '{"what":"lighter-off","name":"widgets"}', last());
  await p.getByRole('button', { name: 'Bring back: Windows’ file index' }).click(); await p.waitForTimeout(60); check('and bringing back', last() === '{"what":"lighter-back","name":"index"}', last());
  check('a part that was off before has no button', await p.getByRole('button', { name: /Usage reports/ }).count() === 0);
  list = list.map(x => x.id === 'widgets' ? part('widgets', 'Widgets', 'off', 118 * M) : x);
  await p.evaluate(() => receive('asks', [{ id: 'w', title: 'Switch off Widgets?', yes: 'Switch it off', lines: [] }])); await p.waitForTimeout(500); await p.getByRole('button', { name: 'Switch it off' }).click(); await p.waitForFunction(() => /3 switched off/.test(document.querySelector('#open').innerText)); check('the page follows after a yes', true);
  answers.do = { error: 'That is off already on this PC' }; await p.getByRole('button', { name: 'Bring back: Widgets' }).click(); await p.waitForSelector('#say.on'); check('a problem is said', /off already/.test(await p.innerText('#say')));
  await p.keyboard.press('Escape'); check('Esc goes back to the settings', /Settings/.test(await t()));
  answers.lighter = { error: 'The note of how this PC was can’t be read, so nothing is switched' }; await p.evaluate(() => receive('page', 'lighter')); await p.waitForFunction(() => /can’t be read/.test(document.querySelector('#open').innerText)); check('a damaged note is said, and nothing can be switched', await p.locator('#open .row button').count() === 0); await p.close();
});
