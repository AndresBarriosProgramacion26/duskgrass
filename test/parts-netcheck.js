// The network check page. Run by parts.js.
module.exports = ({ group, check, answers, sent }) => group('netcheck', async ({ page, shot }) => {
  answers.netcheck = { slow: [{ name: 'Answers are quick right now', note: 'Internet 24 ms' }, { name: 'Wi-Fi disconnected 8 times in 7 days', note: 'Update the driver or use a cable', bad: true }], safe: [{ name: 'Wi-Fi lock', note: 'Newest kind' }], using: [{ name: 'Now', note: '12 KB a second in' }], near: [{ name: '192.168.1.1', note: 'Your router' }], restart: true };
  answers['netcheck/reach'] = q => [{ name: q.get('to'), note: 'Reached at 192.168.1.20' }, { name: 'Printing', note: 'Answers on port 9100' }]; answers.do = {};
  const p = await page(), t = () => p.innerText('#open'), last = () => JSON.stringify(sent.at(-1)?.[1]);
  await p.evaluate(() => receive('page', 'netcheck')); await p.getByRole('button', { name: 'Restart the network card' }).waitFor();
  check('it says why, and whether it is safe', /disconnected 8 times/.test(await t()) && /Newest kind/.test(await t()) && /Your router/.test(await t()), await t());
  await p.fill('[aria-label="Machine to reach"]', 'printer'); await p.press('[aria-label="Machine to reach"]', 'Enter'); await p.waitForFunction(() => /9100/.test(document.querySelector('#open').innerText));
  check('a machine can be tried', /Reached at/.test(await t()));
  sent.length = 0; await p.getByRole('button', { name: 'Restart the network card' }).click(); await p.waitForTimeout(100); check('a restart is asked for', last() === '{"what":"net-restart","name":""}', last());
  if (shot) await shot(p, 'netcheck');
  const see = async name => { await p.keyboard.press('Escape'); await p.evaluate(() => receive('page', 'netcheck')); await p.getByRole('button', { name }).waitFor(); };
  answers.netcheck = { slow: [{ name: 'Not connected', note: 'Check the cable', bad: true }], safe: [], using: [], near: [] };
  await p.evaluate(() => receive('page', 'pc')); await see('Check again'); await p.waitForFunction(() => /No other device/.test(document.querySelector('#open').innerText), null, { timeout: 5000 }).catch(() => {}); check('an empty network says so', /No other device heard yet/.test(await t()), await t()); if (shot) await shot(p, 'netcheck-empty');
  answers.netcheck = { error: 'Windows did not say how the network is doing' };
  await p.evaluate(() => receive('page', 'pc')); await see('Try again'); check('a failed reading is not called read', /did not say/.test(await t()) && !/Read just now/.test(await t())); if (shot) await shot(p, 'netcheck-failed');
  answers.netcheck = () => new Promise(() => {});
  await p.evaluate(() => receive('page', 'pc')); await see('Check again'); check('it says it is reading', /Reading…/.test(await t())); if (shot) await shot(p, 'netcheck-reading');
  await p.close();
});
