// Seeing and hearing: Windows' text size, reading aloud with a voice on this PC only, and words for every sound. Run by parts.js.
module.exports = ({ group, check, answers, sent, state }) => group('access', async ({ page, shot }) => {
  answers.do = {}; answers.apps = []; answers.appicon = { bytes: '', type: 'image/png' }; answers.files = q => q.get ? { path: 'C:\\Users\\Example\\Downloads', up: 'C:\\', places: [{ name: 'Downloads', path: 'C:\\Users\\Example\\Downloads' }], items: [{ name: 'a.txt', size: 5, time: 1 }] } : {};
  const p = await page();
  // a made-up pair of voices: one on this PC, one that is not
  await p.evaluate(() => { window.spoken = []; window.SpeechSynthesisUtterance = class { constructor(t) { this.text = t; } };
    Object.defineProperty(window, 'speechSynthesis', { configurable: true, value: { getVoices: () => [{ name: 'Far away', localService: false, default: true, lang: 'en-US' }, { name: 'Here', localService: true, lang: 'en-US' }], speak: u => window.spoken.push([u.voice.name, u.text]), cancel: () => { window.cancelled = true; } } }); });
  await p.evaluate(() => receive('page', 'menu')); await p.getByRole('button', { name: /^Seeing and hearing/ }).click(); await shot(p, 'seeing');
  await p.getByRole('button', { name: /^Read this page aloud/ }).click(); const said = await p.evaluate(() => window.spoken);
  check('it reads the page, with the voice on this PC only', said.length > 0 && said.every(s => s[0] === 'Here'), JSON.stringify(said));
  await p.keyboard.press('Escape'); check('Esc stops the reading', await p.evaluate(() => window.cancelled === true));
  await p.evaluate(() => receive('page', 'menu')); await p.getByRole('button', { name: /^Seeing and hearing/ }).click(); sent.length = 0; await p.getByRole('button', { name: /^Live captions/ }).click(); await p.waitForTimeout(60); check('captions are asked of Windows', sent.some(s => s[1].what === 'captions'), JSON.stringify(sent));
  await p.evaluate(() => receive('flash', 'A job has finished')); check('what a sound was for is written', /A job has finished/.test(await p.locator('#say').innerText()));
  const size = () => p.evaluate(() => document.querySelector('.files .open').getBoundingClientRect().height);
  await p.click('.area >> nth=5'); await p.waitForSelector('.files .open'); await p.waitForTimeout(600); const before = await size();
  await p.evaluate(s => receive('state', { ...s, options: { textSize: 150 } }), state); const after = await size(); check('a list follows Windows’ text size', after > before * 1.4, before + ' ' + after); await shot(p, 'large-files');
  await p.evaluate(() => receive('asks', [{ id: 'a', title: 'Empty the Recycle Bin?', lines: Array.from({ length: 12 }, (_, i) => 'A line ' + i), yes: 'Empty it' }])); await p.waitForTimeout(400);
  const card = await p.locator('.askcard').boundingBox(); check('a long question still fits the screen', card.y >= 0 && card.y + card.height <= 1080, JSON.stringify(card)); await shot(p, 'large-ask');
  // the screen reader and the keyboard
  await p.evaluate(() => receive('asks', [])); await p.keyboard.press('Escape'); await p.keyboard.press('Escape'); await p.evaluate(s => receive('state', s), state);
  await p.fill('#find', 'a'); await p.keyboard.press('ArrowDown');
  check('the box says which result Enter would take', await p.evaluate(() => { const f = document.querySelector('#find'), at = document.getElementById(f.getAttribute('aria-activedescendant')); return f.getAttribute('aria-expanded') === 'true' && at?.getAttribute('aria-selected') === 'true'; }));
  await p.fill('#find', ''); await p.click('#settings'); await p.waitForSelector('#open .title[role=heading]'); await shot(p, 'settings'); check('a page says its name as it opens', await p.locator('#where').textContent() === 'Settings');
  await p.keyboard.press('Escape'); await p.evaluate(s => receive('state', { ...s, modes: [{ name: 'Work', on: false }, { name: 'Game', on: false }] }), state);
  await p.locator('#modes').focus(); check('the modes are reached by the keyboard while none is on', await p.getByRole('button', { name: 'Game', exact: true }).isVisible());
  await p.close();
});
