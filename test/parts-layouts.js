// Window layouts and the code for the phone. Run by parts.js.
module.exports = ({ group, check, answers, sent }) => group('layouts', async ({ page, shot }) => {
  answers.layouts = () => ({ list: [{ name: 'Work', windows: 3 }] }); answers.do = {};
  const p = await page(), t = () => p.innerText('#open'), last = () => JSON.stringify(sent.at(-1)?.[1]);
  await p.evaluate(() => receive('page', 'layouts')); await p.waitForSelector('.copylist .open'); check('each layout with its windows', /Work\s+3 windows/.test(await t()), await t());
  await p.locator('.copylist .open').click(); await p.waitForTimeout(80); check('bring one back', last() === '{"what":"layout","name":"Work"}', last());
  await p.getByLabel('Name of the layout').fill('Study'); await p.keyboard.press('Enter'); await p.waitForTimeout(80); check('save this one', last() === '{"what":"layout-save","name":"Study"}', last());
  await p.getByRole('button', { name: 'Forget Work' }).click(); await p.waitForTimeout(80); check('forget one', last() === '{"what":"layout-forget","name":"Work"}', last()); await p.mouse.move(5, 5); await shot(p, 'layouts');
  const png = 'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8/5+hHgAHggJ/PchI7wAAAABJRU5ErkJggg==';
  let v = { name: 'a photo.jpg', url: 'http://192.168.1.5:5000/ABC', code: png, until: Date.parse('2026-12-23T10:34:00+05:30'), times: 0 }; answers.phone = () => v;
  await p.evaluate(() => receive('page', 'phone')); await p.waitForSelector('.phonecode'); check('the code, the file and until when', /a photo\.jpg is offered until 10:34 AM/.test(await t()), await t()); await shot(p, 'phone');
  v = {}; await p.getByRole('button', { name: 'Stop offering it' }).click(); await p.waitForSelector('text=Nothing is being offered'); check('stopping it', last() === '{"what":"phone-stop","name":""}', last());
  await p.close();
});
