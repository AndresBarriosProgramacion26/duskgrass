// The world map page. Run by parts.js.
module.exports = ({ group, check, answers, sent }) => group('world', async ({ page, shot }) => {
  const hours = h => new Date(Date.now() - h * 36e5).toISOString();
  const it = (id, label, kind, source, title, lat, lon, place, h, more = {}) => ({ id, label, kind, source, title, lat, lon, place, placed: lat !== null, at: hours(h), link: 'https://example.com/' + id, weight: .3, ...more });
  const items = [
    it('a', 'official', 'disaster', 'USGS', 'Magnitude 6.4 earthquake, 40 km south of Example Bay', 35.1, 139.5, '40 km south of Example Bay', 1, { weight: .7, text: '22 km deep' }),
    it('b', 'report', 'conflict', 'Example News', 'Envoys meet again as ceasefire talks resume', 15.6, 32.5, 'Sudan', 2, { named: true, also: ['Second Outlet'] }),
    it('c', 'unconfirmed', 'conflict', 'GDELT', 'Airstrike reported near an example town', 35, 38.5, 'Syria', 3, { named: true }),
    it('d', 'official', 'health', 'WHO', 'Cholera, Example Province', -4, 23, 'Dem. Rep. Congo', 30),
    it('e', 'report', 'politics', 'Example News', 'Parliament votes on the budget <img src=x onerror=alert(1)>', 7.9, 80.7, 'Sri Lanka', 5),
    ...Array.from({ length: 40 }, (_, n) => it('f' + n, n % 3 ? 'official' : 'report', n % 2 ? 'disaster' : 'politics', 'Made up ' + n % 4, 'Made-up line number ' + n, [37, 48, -12, 19, -33, 55, 1, 40][n % 8] + n % 5, [-120, 2, -60, 73, 147, 37, 103, -3][n % 8] + n % 7, 'Somewhere', 6 + n)),
    it('z', 'unconfirmed', 'news', 'my.example', 'A line with no place', null, null, '', 8),
  ];
  const sources = [{ id: 'usgs', name: 'USGS', label: 'official', on: true, read: hours(.1), terms: 'US government work, public domain' }, { id: 'un', name: 'UN News', label: 'report', on: true, why: 'it answered 503', terms: 'Headlines and links' }, { id: 'own/1', name: 'my.example', label: 'unconfirmed', on: true, own: true, read: hours(1), terms: 'Your own feed' }];
  answers.world = { items, sources, reading: false }; answers['world/open'] = {}; answers['world/source'] = {}; answers['world/add'] = {};
  const p = await page(), t = () => p.innerText('#open');
  await p.evaluate(() => receive('page', 'world')); await p.getByRole('button', { name: /Envoys meet/ }).waitFor();
  check('each line says who, when and how sure', /Official · USGS · 1 h ago/.test(await t()) && /Unconfirmed · GDELT/.test(await t()), (await t()).slice(0, 400));
  check('a feed that failed is said', /UN News did not answer/.test(await t()));
  check('words of a feed stay words', await p.locator('#open img').count() === 0);
  if (shot) await shot(p, 'world');
  await p.getByRole('button', { name: /Envoys meet/ }).click(); await p.getByRole('button', { name: 'Open the source' }).click(); await p.waitForTimeout(100);
  check('only the line is named when opening', JSON.stringify(sent.at(-1)) === '["world/open",{"id":"b"}]', JSON.stringify(sent.at(-1)));
  check('a story told twice says so', /Also told by Second Outlet/.test(await t()));
  if (shot) await shot(p, 'world-open');
  await p.fill('[aria-label="Search the world"]', 'cholera'); check('search', await p.locator('.worldlist .worldrow').count() === 1);
  await p.fill('[aria-label="Search the world"]', ''); await p.getByRole('button', { name: 'Conflicts', exact: true }).click(); check('a kind alone', await p.locator('.worldlist .worldrow').count() === 2);
  await p.getByRole('button', { name: 'Conflicts', exact: true }).click(); await p.getByRole('button', { name: 'All', exact: true }).click();
  await p.getByRole('button', { name: 'Near you' }).click(); check('near this PC by its time zone', /Sri Lanka/.test(await t()) && !/Example Bay/.test(await p.innerText('.worldlist')), await p.innerText('.worldlist'));
  await p.getByRole('button', { name: 'All', exact: true }).click(); await p.getByRole('button', { name: 'Sources' }).click();
  check('sources say how they are doing', /Not read: it answered 503/.test(await t()) && /Take away/.test(await t()));
  if (shot) await shot(p, 'world-sources');
  await p.fill('[aria-label="Feed to add"]', 'example.org/feed'); await p.press('[aria-label="Feed to add"]', 'Enter'); await p.waitForTimeout(150); check('a feed can be added', sent.some(s => s[0] === 'world/add' && s[1].address === 'example.org/feed'));
  answers.world = { items: [], sources, reading: false }; await p.getByRole('button', { name: 'Read again' }).click(); await p.getByRole('button', { name: 'Sources' }).click(); await p.waitForTimeout(200); check('an empty world says so', /Nothing has arrived/.test(await t()), await t()); if (shot) await shot(p, 'world-empty');
  await p.close();
});
