// The server's drive, connected from the list of places. Run by parts.js.
module.exports = ({ group, check, answers, sent }) => group('wakes', async ({ page, shot }) => {
  let on = false, slow; const wait = ms => new Promise(r => setTimeout(r, ms)), home = 'C:\\Users\\Example\\Documents';
  answers.files = () => ({ path: home, places: [{ name: 'Documents', path: home }, ...(on ? [{ name: 'VPS V:', path: 'V:\\' }] : [])], items: [], missing: on ? undefined : [{ name: "The server's drive", do: 'vps-connect' }] });
  answers.do = q => { if (q.what !== 'vps-connect') return {}; if (slow) return { error: 'The server has not answered yet. It may still come' }; on = true; return {}; };
  const p = await page(); await p.route('**/do', async r => { await wait(300); await r.continue(); }); await p.click('.area >> nth=5'); const b = p.getByRole('button', { name: 'Connect the server\'s drive' }); await b.waitFor(); sent.length = 0; await shot(p, 'wakes');
  slow = true; await b.click(); await wait(100); check('it says what it does', /Connecting/.test(await p.locator('#say').innerText())); await wait(500); check('a server that is away is said plainly', /not answered yet/.test(await p.locator('#say').innerText()) && await b.count() === 1, await p.locator('#say').innerText());
  slow = false; await b.click(); await p.getByRole('button', { name: 'VPS V:' }).waitFor(); check('its drive takes the place of the button', await b.count() === 0);
  check('nothing else was asked for', sent.filter(s => s[0] === 'do').every(s => s[1].what === 'vps-connect'), JSON.stringify(sent));
});
