// The programs that run behind Duskgrass. Run by parts.js.
module.exports = ({ group, check, answers, sent }) => group('behind', async ({ page, shot }) => {
  const list = [{ name: 'Tailscale', about: 'The private network between this PC and your other machines', do: 'tailscale-status', here: true, running: false }, { name: 'Ollama', about: 'The AI models that run on this PC', do: 'ollama-loaded', here: true, running: true }, { name: 'mpv', about: 'Music from your Music folder, played with no window', do: 'music-now', here: false, running: false }];
  const cards = { 'tailscale-status': { program: 'Tailscale', title: 'Connected', rows: [{ name: 'example-server', detail: 'linux · Online' }, { name: 'old-laptop', detail: 'windows · Offline' }], buttons: [{ label: 'Disconnect', do: 'tailscale-disconnect' }] },
    'ollama-loaded': { program: 'Ollama', title: 'Models in memory', rows: [{ name: 'example:8b', detail: '5.0 GB on the graphics card', buttons: [{ label: 'Free the memory', do: 'ollama-free', name: 'example:8b' }] }], buttons: [{ label: 'All models', do: 'ollama-models', reads: true }] },
    'ollama-models': { program: 'Ollama', title: 'Models on this PC', rows: [{ name: 'tiny:1b', detail: '668 MB' }], buttons: [] } };
  answers.program = q => q.get('do') ? cards[q.get('do')] : { list }; let refuse = ''; answers.do = () => refuse ? { error: refuse } : {};
  const p = await page(), t = () => p.innerText('#open'), wait = () => p.waitForTimeout(500), press = async name => { await p.getByRole('button', { name }).click(); await wait(); };
  await p.evaluate(() => receive('page', 'behind')); await wait();
  check('the programs are listed, with which are running', /Behind Duskgrass[\s\S]*Tailscale[\s\S]*Ollama[\s\S]*running now[\s\S]*mpv[\s\S]*not on this PC/i.test(await t()), await t()); await shot(p, 'behind');
  await p.locator('#open button.row', { hasText: 'Tailscale' }).click(); await wait(); check('its card in the same look', /Connected[\s\S]*example-server[\s\S]*Online/.test(await t()), await t()); await shot(p, 'behind-network');
  await press('Disconnect'); check('a button is the same action the box has', JSON.stringify(sent.at(-1)) === '["do",{"what":"tailscale-disconnect","name":""}]', JSON.stringify(sent.at(-1)));
  await press('Back'); await p.locator('#open button.row', { hasText: 'Ollama' }).click(); await wait(); await shot(p, 'behind-models'); await press('Free the memory'); check('a button on a row names the thing', JSON.stringify(sent.at(-1)) === '["do",{"what":"ollama-free","name":"example:8b"}]', JSON.stringify(sent.at(-1)));
  const before = sent.length; await press('All models'); check('looking only opens', /tiny:1b/.test(await t()) && sent.length === before, await t());
  await p.evaluate(() => receive('page', 'program tailscale-status')); await wait(); check('the box can open a card', /example-server/.test(await t()), await t());
  refuse = 'Tailscale did not answer'; await press('Disconnect'); check('a problem is said', /did not answer/.test(await p.innerText('#say'))); refuse = '';
  await p.evaluate(() => receive('state', { areas: [], hide: true, options: {}, day: {}, apps: [], games: [], modes: [], drive: {}, boot: 0, name: 'EXAMPLE' })); await wait(); check('hidden details hide it', !/example-server/.test(await t()), await t());
});
