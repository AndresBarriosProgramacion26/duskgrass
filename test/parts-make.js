// Making new files from chosen ones, and downloading by address. Run by parts.js.
module.exports = ({ group, check, answers, sent }) => group('make', async ({ page, shot }) => {
  const at = Date.parse('2026-12-23T09:10:00+05:30');
  let result;
  answers.make = () => result ? { error: result } : {}; answers.do = {}; answers.apps = []; answers.find = { whole: true, files: [] };
  answers.files = q => q.get ? { path: 'C:\\Users\\Example\\Downloads', up: 'C:\\', places: [{ name: 'Downloads', path: 'C:\\Users\\Example\\Downloads' }], items: ['bill.pdf', 'form.pdf', 'photo.jpg', 'clip.mkv', 'setup.iso.crdownload'].map((name, i) => ({ name, size: 5e5, time: at - i * 1e6 })) } : {};
  const p = await page(), o = p.locator('#open'), tools = () => p.locator('.filetools'), button = name => p.getByRole('button', { name, exact: true }), pick = name => p.getByRole('checkbox', { name: 'Choose ' + name }).click();
  await p.click('.area >> nth=5'); await o.locator('.file .open').first().waitFor();
  await pick('bill.pdf'); await pick('photo.jpg'); await button('Make…').click();
  check('a PDF and a picture can become one PDF', await button('One PDF').count() === 1 && await button('Split').count() === 0 && await button('To JPG').count() === 0, await tools().innerText());
  await shot(p, 'make'); sent.length = 0; await button('One PDF').click(); await p.waitForTimeout(100);
  check('the helper is told the files, in the order chosen', JSON.stringify(sent[0]) === JSON.stringify(['make', { dir: 'C:\\Users\\Example\\Downloads', names: ['bill.pdf', 'photo.jpg'], words: 'one pdf' }]), JSON.stringify(sent[0]));
  await pick('bill.pdf'); await button('Make…').click(); check('one PDF can be turned, split or shrunk', await button('Split').count() === 1 && await button('Turn right').count() === 1 && await button('One PDF').count() === 0); await shot(p, 'make-pdf'); sent.length = 0; await button('Read text').click(); await p.waitForTimeout(100); check('and have its words read', sent[0]?.[1].words === 'read text', JSON.stringify(sent));
  await pick('photo.jpg'); await button('Make…').click(); check('a picture can be shrunk or read', await button('Make smaller').count() === 1 && await button('Read text').count() === 1); await shot(p, 'make-picture'); await button('Cancel').click(); await button('Choose none').click(); await pick('bill.pdf'); await button('Make…').click();
  const box = p.getByLabel('What to make from the chosen files'); result = 'It has 2 pages. Say them like 2 or 1-3, 5'; await box.fill('remove page 9'); sent.length = 0; await box.press('Enter'); await p.waitForSelector('#say.on');
  check('words go as they are, and a problem is said', sent[0][1].words === 'remove page 9' && /has 2 pages/.test(await p.innerText('#say')) && await box.inputValue() === 'remove page 9');
  await box.press('Escape'); check('Esc puts the usual tools back', await button('Make…').count() === 1 && await button('Choose none').count() === 1); result = '';
  await button('Choose none').click(); await pick('clip.mkv'); await button('Make…').click(); check('a video can become sound or MP4', await button('To MP3').count() === 1 && await button('To MP4').count() === 1); await button('Cancel').click(); await button('Choose none').click();
  await pick('setup.iso.crdownload'); sent.length = 0; await button('Carry on downloading').click(); await p.waitForTimeout(100);
  check('a stopped download can carry on', sent[0][0] === 'do' && sent[0][1].what === 'download' && sent[0][1].name === 'setup.iso.crdownload', JSON.stringify(sent));
  await button('Back').click(); await p.fill('#find', 'download https://example.com/a.zip'); check('an address is offered as a download', /^Download it/.test(await p.innerText('#results button >> nth=0')));
  await p.fill('#find', 'turn these into one pdf'); const offered = await p.innerText('#results'); check('nothing is offered for files when none are chosen', !/chosen/.test(offered), offered);
  await p.fill('#find', ''); await p.click('.area >> nth=5'); await o.locator('.file .open').first().waitFor(); await pick('bill.pdf'); await pick('form.pdf'); await button('Back').click();
  await p.fill('#find', 'turn these into one pdf'); check('the box offers it for what is chosen', /turn these into one pdf\s+2 items chosen/.test(await p.innerText('#results button >> nth=0')), await p.innerText('#results'));
  sent.length = 0; await p.press('#find', 'Enter'); await p.waitForTimeout(150); check('and sends the choice with it', sent.some(s => s[0] === 'make' && s[1].names.join() === 'bill.pdf,form.pdf' && s[1].words === 'turn these into one pdf'), JSON.stringify(sent));
  // a password is typed into its own box, and the words that are sent never hold one
  await p.fill('#find', ''); await p.click('.area >> nth=5'); await o.locator('.file .open').first().waitFor(); await button('Choose none').click({ timeout: 800 }).catch(() => {});
  await pick('bill.pdf'); await button('Make…').click(); check('one PDF can be signed or locked', await button('Sign').count() === 1 && await button('Lock').count() === 1);
  await button('Lock').click(); const pass = p.getByLabel('New password for the PDF'); await pass.waitFor(); await shot(p, 'make-lock'); sent.length = 0; await pass.fill('open sesame'); await pass.press('Enter'); await p.waitForTimeout(150);
  check('the password goes beside the words, not in them', sent[0]?.[0] === 'make' && sent[0][1].words === 'lock this pdf' && sent[0][1].secret === 'open sesame' && sent[0][1].names.length === 1, JSON.stringify(sent));
  await pick('bill.pdf'); await button('Back').click(); sent.length = 0; await p.fill('#find', 'protect this pdf with password hunter2'); check('words with a password are kept here', /^Lock with a password/.test(await p.innerText('#results button >> nth=0')), await p.innerText('#results')); await p.press('#find', 'Enter'); await p.getByLabel('New password for the PDF').waitFor();
  check('and never sent', !JSON.stringify(sent).includes('hunter2'), JSON.stringify(sent)); await button('Cancel').click();
  for (const words of ['sign this', 'sign page 2', 'sign this pdf on every page', 'this is my signature', 'unlock this pdf']) check('the box knows ' + words, await p.evaluate(async w => { const m = await import('/make.js'); return m.WORDS.test(w) || m.LOCK.test(w); }, words));
  for (const words of ['sign out', 'sign me out', 'lock', 'lock my pc', 'unlock achievements', 'protect my privacy']) check('and leaves ' + words, !await p.evaluate(async w => { const m = await import('/make.js'); return m.WORDS.test(w) || m.LOCK.test(w); }, words));
  await button('Back').click().catch(() => {});
  await p.fill('#find', ''); await button('Choose none').click().catch(() => {}); sent.length = 0; await p.fill('#find', 'read my last screenshot'); check('the newest screenshot needs no choosing', /Your newest screenshot/.test(await p.innerText('#results button >> nth=0')), await p.innerText('#results')); await p.press('#find', 'Enter'); await p.waitForTimeout(150);
  check('and no other file goes with it', sent.some(s => s[0] === 'make' && !s[1].names.length && s[1].words === 'read my last screenshot'), JSON.stringify(sent));
  for (const words of ['resize these to 50%', 'make this video under 25 mb', 'what does this say', 'make them 1920x1080', 'halve this']) check('the box knows ' + words, await p.evaluate(async w => (await import('/make.js')).WORDS.test(w), words));
  for (const words of ['read my mail', 'make a note', 'what does this mean', 'get the news', 'scale of the universe']) check('and leaves ' + words, !await p.evaluate(async w => (await import('/make.js')).WORDS.test(w), words));
  // a large one that waits for the person's connection says why, and can be let through
  answers.job = {};
  await p.evaluate(() => receive('jobs', [{ id: '7', title: 'Downloading big.iso', done: 0, total: 0, state: 'waits', note: 'Waiting for your connection' }, { id: '8', title: 'Updating Example', done: 0, total: 0, state: 'runs', stays: true }]));
  const strip = p.locator('#jobs'); check('a waiting one says why', /big\.iso[\s\S]*Waiting for your connection/.test(await strip.innerText()), await strip.innerText()); await shot(p, 'make-waits');
  check('an installer at work has no Stop', await strip.locator('.job >> nth=1').getByRole('button').count() === 0);
  sent.length = 0; await strip.getByRole('button', { name: 'Use this connection' }).click(); await p.waitForTimeout(80); check('the connection can be picked there', JSON.stringify(sent[0]) === JSON.stringify(['job', { use: '7', now: '7' }]), JSON.stringify(sent));
  await p.close();
});
