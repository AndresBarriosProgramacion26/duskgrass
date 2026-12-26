// Getting about with the arrow keys, on pages and in a question. Run by parts.js.
module.exports = ({ group, check, answers, sent }) => group('keys', async ({ page }) => {
  sent.length = 0; answers.do = {}; answers.answer = {}; answers.power = () => ({ plans: [{ id: 'a', name: 'Balanced', on: true }], rest: { screen: 10, sleep: 0 }, screens: [] });
  const p = await page(), at = () => p.evaluate(() => document.activeElement.innerText.split('\n')[0]), press = async (...l) => { for (const k of l) await p.keyboard.press('Arrow' + k); return at(); };
  await p.evaluate(() => receive('page', 'power')); await p.waitForSelector('.right .choices'); await p.evaluate(() => document.activeElement.blur());
  await press('Down'); await p.locator('text=Lock').first().focus(); check('right goes to the next answer', await press('Right') === 'Sleep', await at()); check('left goes back', await press('Left') === 'Lock', await at());
  check('down goes to the row below', await press('Down') === 'Never', await at()); check('up comes back', await press('Up') === 'Lock', await at()); check('nothing is there to the left of the first', await press('Left') === 'Lock', await at()); check('moving does nothing by itself', !sent.some(s => s[0] === 'do'), JSON.stringify(sent));
  await p.evaluate(() => receive('asks', [{ id: 'q1', title: 'Shut down?', lines: ['Two programs are open'], yes: 'Shut down' }])); await p.waitForSelector('.askcard'); check('in a question the first key goes to its first answer', await press('Right') === 'Shut down', await at()); check('and the next to Leave it', await press('Right') === 'Leave it', await at());
  await p.keyboard.press('Escape'); await p.waitForTimeout(80); check('Esc leaves it', JSON.stringify(sent.at(-1)) === '["answer",{"id":"q1","yes":false}]', JSON.stringify(sent.at(-1))); await p.close();
});
