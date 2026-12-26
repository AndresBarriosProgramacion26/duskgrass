// What any desktop does: programs kept on the bar, signs that something is watching or listening, files out to other programs
// and drives taken out. Run by parts.js.
module.exports = ({ group, check, answers, sent, state }) => group('basics', async ({ page, shot }) => {
  const at = Date.parse('2026-12-23T09:10:00+05:30'), here = 'C:\\Users\\Example\\Downloads';
  answers.do = {}; answers.appicon = { bytes: '', type: 'image/png' }; answers.files = q => q.get ? { path: q.get('dir') || here, up: 'C:\\', places: [{ name: 'Downloads', path: here }], out: [{ name: 'STICK E:', path: 'E:\\' }], items: [{ name: 'a.txt', size: 5, time: at }, { name: 'b.txt', size: 6, time: at }] } : {};
  answers.drag = {}; answers.eject = {}; answers.apps = ['Example Editor', 'Example Paint']; answers.find = { files: [] };
  const win = (id, app) => ({ id, app, title: app + ' window' }), pinned = { ...state, options: { pins: ['Example Editor', 'Maker Paint'] } };

  // the bar with no demo in its address, so that what it asks for reaches the server; its news is handed to it here
  const b = await page('/bar.html', 1920, 48), names = () => b.locator('#open button').allInnerTexts();
  await b.addInitScript(() => { window.EventSource = class { addEventListener(k, f) { window['on_' + k] = d => f({ data: JSON.stringify(d) }); } }; });
  await b.goto(b.url().split('?')[0]); await b.waitForFunction('window.on_state');
  const news = (k, d) => b.evaluate(([k, d]) => window['on_' + k](d), [k, d]);
  await news('state', pinned); await news('windows', [win('1', 'Alpha'), win('2', 'Paint')]);
  check('what is kept comes first, open or not, and once each', JSON.stringify((await names()).map(n => n.trim())) === '["Example Editor","Paint","Alpha"]', await names());
  sent.length = 0; await b.getByRole('button', { name: 'Example Editor' }).click(); await b.waitForTimeout(60); check('one that is not open starts', sent.some(x => x[1].what === 'app' && x[1].name === 'Example Editor'), JSON.stringify(sent));
  check('no sign while nothing is in use', await b.locator('#signs').isHidden() && await b.locator('#offline').isHidden());
  await news('signs', { camera: ['Alpha'], mic: ['Alpha'], location: [], offline: true });
  check('camera and microphone are said, and who', await b.locator('#signs').innerText() === 'Camera and microphone in use' && /Microphone: Alpha/.test(await b.locator('#signs').getAttribute('title')) && await b.locator('#offline').innerText() === 'No internet');
  sent.length = 0; await b.locator('#signs').click(); await b.waitForTimeout(60); check('a press goes to the program that has it', sent.some(x => x[1].what === 'window' && x[1].name === '1'), JSON.stringify(sent));
  await news('state', { ...pinned, hide: true }); check('hidden details keep the sign and drop the names', await b.locator('#signs').isVisible() && !/Alpha|Example/.test(await b.locator('#signs').getAttribute('title') + await b.locator('#signs').getAttribute('aria-label')) && !/Example Editor/.test(await b.innerHTML('#open')), await b.innerHTML('body'));
  await b.close();

  const p = await page();
  await p.evaluate(([s, w]) => { receive('state', s); receive('windows', w); }, [pinned, [win('1', 'Alpha')]]);
  await p.evaluate(() => receive('page', 'of:Alpha')); sent.length = 0; await p.getByRole('button', { name: 'Keep on the bar' }).click(); await p.waitForTimeout(60); check('an open program can be kept', sent.some(x => x[1].what === 'pin' && x[1].name === 'Alpha'), JSON.stringify(sent));
  await p.evaluate(() => receive('page', 'of:Example Editor')); sent.length = 0; await p.getByRole('button', { name: 'Take off the bar' }).click(); await p.waitForTimeout(60); check('and one that is not open taken off', sent.some(x => x[1].what === 'unpin'), JSON.stringify(sent));
  await p.evaluate(() => receive('page', 'menu')); const menu = await p.locator('#launch').innerText(); await shot(p, 'menu'); check('the machine menu reaches what is on the bar', /Calendar/.test(menu) && /Waiting/.test(menu), menu); await p.keyboard.press('Escape');
  await p.evaluate(() => receive('page', 'start')); await shot(p, 'start'); await p.keyboard.press('Escape');
  await p.evaluate(() => receive('page', 'calendar')); await p.waitForTimeout(600); await shot(p, 'calendar'); await p.keyboard.press('Escape');

  // what a screen reader and a keyboard need
  await shot(p, 'home'); await p.fill('#find', 'a'); await p.keyboard.press('ArrowDown');
  check('the box says which result Enter would take', await p.evaluate(() => { const f = document.querySelector('#find'), at = document.getElementById(f.getAttribute('aria-activedescendant')); return f.getAttribute('aria-expanded') === 'true' && at?.getAttribute('aria-selected') === 'true'; }));
  await p.fill('#find', ''); await p.click('#settings'); await p.waitForSelector('#open .title[role=heading]'); await shot(p, 'settings'); check('a page says its name as it opens', await p.locator('#where').textContent() === 'Settings');
  await p.keyboard.press('Escape'); await p.evaluate(s => receive('state', { ...s, modes: [{ name: 'Work', on: false }, { name: 'Game', on: false }] }), pinned);
  await p.locator('#modes').focus(); check('the modes are reached by the keyboard while none is on', await p.getByRole('button', { name: 'Game', exact: true }).isVisible());
  await p.evaluate(s => receive('state', s), { ...pinned, options: { ...pinned.options, reader: true } });

  await p.click('.area >> nth=5'); await p.waitForSelector('.files .open');
  sent.length = 0; await p.getByRole('checkbox', { name: 'Choose a.txt' }).click(); await p.getByRole('button', { name: 'Copy', exact: true }).click(); await p.waitForTimeout(80);
  check('Copy puts them where other programs can paste', sent.some(x => x[0] === 'files' && x[1].what === 'clip' && x[1].to === 'copy' && x[1].names[0] === 'a.txt'), JSON.stringify(sent));
  await p.getByRole('button', { name: 'Cancel' }).click(); sent.length = 0; await p.locator('.files .open >> nth=0').focus(); await p.keyboard.press('Control+v'); await p.waitForTimeout(80); check('Ctrl+V takes what another program copied', sent.some(x => x[1].what === 'paste' && x[1].dir === here), JSON.stringify(sent));
  sent.length = 0; await p.getByRole('checkbox', { name: 'Choose a.txt' }).click(); await p.getByRole('checkbox', { name: 'Choose b.txt' }).click(); await p.evaluate(() => document.querySelector('.files .open').dispatchEvent(new DragEvent('dragstart', { bubbles: true, cancelable: true }))); await p.waitForTimeout(80);
  check('dragging a chosen file takes all that are chosen', sent.some(x => x[0] === 'drag' && x[1].names.length === 2), JSON.stringify(sent));
  sent.length = 0; await p.getByRole('button', { name: 'Take out STICK E:' }).click(); await p.waitForSelector('#say.on'); await p.waitForFunction(() => /pulled out/.test(document.querySelector('#say').innerText)); check('a drive is taken out and said', sent.some(x => x[0] === 'eject' && x[1].dir === 'E:\\'), JSON.stringify(sent));
  await p.close();
});
