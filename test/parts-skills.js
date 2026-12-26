// The Skills page: what is added, what was found, and that adding goes through the question. Run by parts.js.
module.exports = ({ group, check, answers, sent }) => group('skills', async ({ page, shot }) => {
  sent.length = 0; answers.do = {};
  answers.skills = () => ({ folder: 'C:\\Example\\skills', added: [{ name: 'quotes', about: 'Write a price quote when a customer asks what it costs', dir: 'C:\\Example\\skills\\quotes' }, { name: 'old-one', about: 'An example that changed', dir: 'C:\\Example\\skills\\old-one', changed: true }],
    found: [{ name: 'frontend-design', about: 'Design web pages that don’t look generic', dir: 'C:\\Example\\.claude\\skills\\frontend-design', runs: true }] });
  const p = await page(); await p.evaluate(() => receive('page', 'skills')); await p.waitForSelector('text=frontend-design');
  const text = await p.locator('#open').innerText();
  check('added skills and found ones are listed', /quotes[\s\S]*\/quotes[\s\S]*original has changed[\s\S]*frontend-design[\s\S]*never run/.test(text), text);
  await shot(p, 'skills');
  await p.getByRole('button', { name: 'Add frontend-design' }).click(); await p.waitForTimeout(80);
  check('adding asks by the folder that was found', JSON.stringify(sent.at(-1)) === '["do",{"what":"skill-add","name":"C:\\\\Example\\\\.claude\\\\skills\\\\frontend-design"}]', JSON.stringify(sent.at(-1)));
  await p.getByRole('button', { name: 'Remove quotes' }).click(); await p.waitForTimeout(80);
  check('removing names the skill', JSON.stringify(sent.at(-1)) === '["do",{"what":"skill-remove","name":"quotes"}]', JSON.stringify(sent.at(-1)));
  await p.evaluate(s => receive('state', s), { areas: [], hide: true, options: {}, day: {}, apps: [], games: [], modes: [] }); await p.waitForTimeout(150);
  check('hiding covers the list', !/frontend-design/.test(await p.locator('#open').innerText()));
  await p.close();
});
