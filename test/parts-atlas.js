// The map of everything, walked on a page. Run by parts.js.
module.exports = ({ group, check, answers }) => group('atlas', async ({ page, shot }) => {
  const x = (id, name, kind, how) => ({ id, name, kind, how });
  const nodes = {
    pc: { id: 'pc', name: 'This PC', kind: 'area', path: [], holds: [x('running', 'Running now', 'area')] },
    running: { id: 'running', name: 'Running now', kind: 'area', path: [x('pc', 'This PC', 'area')], holds: [x('service:t', 'Example Tunnel', 'service')] },
    'service:t': { id: 'service:t', name: 'Example Tunnel', kind: 'service', facts: ['running'], path: [x('pc', 'This PC', 'area'), x('running', 'Running now', 'area')], counts: [{ kind: 'drive', n: 1 }, { kind: 'process', n: 2 }], stops: [x('drive:S', 'Server drive', 'drive'), x('app:s', 'syncd', 'process', 'through Server drive')] },
  };
  answers.atlas = q => q.get('q') ? { found: q.get('q') === 'tun' ? [x('service:t', 'Example Tunnel', 'service', 'Running now > Example Tunnel')] : [] } : nodes[q.get('at')] || nodes.pc;
  const p = await page(), t = () => p.innerText('#open'), waitFor = r => p.waitForFunction(r => new RegExp(r).test(document.querySelector('#open')?.innerText), r);
  await p.evaluate(() => receive('page', 'pc')); await p.getByRole('button', { name: 'Map of everything' }).click(); await waitFor('Running now');
  await p.getByRole('button', { name: /^Running now/ }).click(); await waitFor('Example Tunnel'); await p.getByRole('button', { name: /^Example Tunnel/ }).click(); await waitFor('If it goes');
  check('a thing says where it is and what goes with it', /This PC › Running now › Example Tunnel[\s\S]*joined to 1 drive, 2 processes[\s\S]*Server drive[\s\S]*syncd[\s\S]*through Server drive/.test(await t()), await t());
  await shot(p, 'atlas');
  await p.getByRole('button', { name: 'Up to Running now' }).click(); await waitFor('In here'); check('and leads back up', !/If it goes/.test(await t()), await t());
  await p.fill('#open .name', 'tun'); await waitFor('Found on the map[\\s\\S]*Example Tunnel'); await p.getByRole('button', { name: /^Example Tunnel/ }).click(); await waitFor('If it goes'); check('a thing found by name opens', await p.inputValue('#open .name') === '');
  await p.close();
});
