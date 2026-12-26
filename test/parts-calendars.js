// The Your calendars page: what is added and how it stands, adding and removing, and the day's page showing what is on them. Run by parts.js.
module.exports = ({ group, check, answers, sent, state }) => group('calendars', async ({ page, shot }) => {
  sent.length = 0;
  let list = [{ id: 'c1', name: 'Work', area: 'business', read: Date.now(), count: 3, left: 0, problem: '' }, { id: 'c2', name: 'Old', area: 'personal', read: 0, count: 0, left: 0, problem: 'The calendar’s address was refused. It may have been reset or unpublished' }];
  answers.calendars = () => list; answers['calendars/add'] = () => list; answers['calendars/remove'] = () => list;
  const p = await page(); await p.evaluate(() => receive('page', 'calendars')); await p.waitForSelector('#open >> text=Business.');
  let text = await p.locator('#open').innerText();
  check('each calendar says how it stands, and how to find an address', /Work[\s\S]*Business\. 3 things coming[\s\S]*Old[\s\S]*was refused[\s\S]*Secret address[\s\S]*Publish a calendar[\s\S]*iCloud/.test(text), text);
  const address = p.getByLabel('The calendar’s address'), secret = 'webcal://p1.example.invalid/published/abc123';
  check('the address is typed hidden', await address.getAttribute('type') === 'password');
  await address.fill(secret); await p.getByLabel('A name for it, such as Work').fill('Family');
  await p.evaluate(s => receive('state', s), { areas: [], options: {}, day: {}, apps: [], games: [], modes: [] }); await p.waitForTimeout(80);
  check('what is typed stays while the page is drawn again', await address.inputValue() === secret);
  await shot(p, 'calendars');
  await p.getByRole('button', { name: 'Add', exact: true }).click(); await p.waitForTimeout(150);
  const [path, body] = JSON.parse(JSON.stringify(sent.at(-1)) || '[]');
  check('adding sends it once, to the calendars alone', path === 'calendars/add' && body.address === secret && body.name === 'Family' && body.area === 'personal', JSON.stringify(sent.at(-1)));
  check('and clears it', await address.inputValue() === '');
  await p.getByRole('button', { name: 'Remove Work' }).click(); await p.waitForTimeout(100);
  check('removing names the calendar', JSON.stringify(sent.at(-1)) === '["calendars/remove",{"id":"c1"}]', JSON.stringify(sent.at(-1)));
  const soon = new Date('2026-12-23T12:30:00+05:30'), mid = new Date('2026-12-23T00:00:00+05:30');   // the page's clock stands at 10:24 that day
  const day = { events: [{ area: 'personal', title: 'Made up dentist', start: soon.toISOString(), end: new Date(+soon + 36e5).toISOString() }], days: [{ area: 'personal', title: 'Made up holiday', start: mid.toISOString(), end: new Date(+mid + 864e5).toISOString() }] };
  await p.evaluate(s => receive('state', s), { ...state, day });
  await p.evaluate(() => receive('page', 'personal')); await p.waitForSelector('#open >> text=The week ahead').catch(() => {}); await p.waitForTimeout(300); await shot(p, 'personal-calendar');
  text = await p.locator('#open').innerText();
  check('whole days show as whole days on the personal page', /Made up holiday\s*Today, all day/.test(text) && /Made up dentist/.test(text) && !/12 AM to 12 AM/.test(text), text);
  await p.evaluate(s => receive('state', s), { areas: [], hide: true, options: {}, day, apps: [], games: [], modes: [] });
  await p.evaluate(() => receive('page', 'calendars')); await p.waitForTimeout(150);
  text = await p.locator('#open').innerText();
  check('hiding covers the list', /Details are hidden/.test(text) && !/Work|Old/.test(text), text);
  await p.close();
});
