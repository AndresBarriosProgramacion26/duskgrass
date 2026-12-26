// Asking a cloud AI says so each time, with its name. Run by parts.js.
module.exports = ({ group, check, answers }) => group('cloud', async ({ page }) => {
  const was = [answers.ai, answers.ask]; answers.apps = []; answers.make = {}; answers.find = { whole: true, files: [] };
  answers.ai = { list: [{ name: 'claude', cloud: true }, { name: 'local', cloud: false }], use: 'claude', box: 'claude', jobs: 'claude', ready: true };
  answers.ask = () => new Promise(() => {});   // it never answers, so the wait stays on the screen
  const p = await page();
  for (const q of ['why is the sky blue at noon', 'and why is it red at dusk']) {
    await p.fill('#find', q); await p.getByText('claude · leaves this PC').first().waitFor(); await p.keyboard.press('Enter'); await p.waitForTimeout(150);
    check('the wait says it goes to the cloud, and to whom', await p.innerText('#reply') === 'Asking claude, in the cloud…', await p.innerText('#reply'));
    await p.keyboard.press('Escape');
  }
  await p.close(); [answers.ai, answers.ask] = was;
});
