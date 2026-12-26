// The knowledge base's page, with made-up notes. Run by parts.js.
module.exports = ({ group, check, answers, sent }) => group('knowledge', async ({ page, shot }) => {
  const note = (id, title, status = 'verified') => ({ id, title, summary: '', status, asOf: '2026-12-20', updated: '2026-12-21' });
  const a = note('shop/opening', 'Opening the sample shop'), b = note('shop/returns', 'How sample returns work', '');
  answers.kb = u => { const q = u.get('q'); return { notes: true, total: 2, ask: true, capture: true, pages: q ? [b] : [a, b], unchecked: q ? [] : [b], upkeep: { imported: 40, inbox: 3, findings: q ? [] : [{ title: 'decision number reused', lines: ['0001-a.md and 0001-b.md'] }] } }; };
  answers['kb/page'] = u => ({ page: u.get('id') === a.id ? a : b, text: '# Returns\n\nSee [[shop/opening]].\n\n- One sample line', check: u.get('id') === b.id, retire: true });
  answers['kb/ask'] = () => ({ found: true, answer: 'Within seven sample days.', page: b });
  answers.do = () => ({}); answers.note = () => ({});
  const p = await page(); await p.click('#notes'); const o = p.locator('#open'), has = async re => re.test(await o.innerText());
  await p.waitForSelector('.askarea');
  check('it shows the notes and what to tidy', await has(/2 notes[\s\S]*Opening the sample shop[\s\S]*To tidy[\s\S]*1 page is not checked[\s\S]*3 lines wait[\s\S]*40 old pages/i)); await shot(p, 'knowledge');
  await p.locator('.askarea').pressSequentially('returns'); await p.waitForFunction(() => /Found/i.test(document.querySelector('#open .left').textContent));
  check('typing finds, and the box keeps the words', await p.inputValue('.askarea') === 'returns' && !await has(/Opening the sample shop/));
  await p.keyboard.press('Enter'); await p.waitForFunction(() => /seven sample days/.test(document.querySelector('.told')?.textContent)); check('Enter asks', sent.some(s => s[0] === 'kb/ask' && s[1].name === 'returns')); await shot(p, 'knowledge-answer');
  await o.getByRole('button', { name: /How sample returns work/ }).last().click(); await p.waitForSelector('#open .brief'); check('a note opens with its two ways to tidy', await has(/not checked yet/) && await has(/It is right[\s\S]*Retire it/)); await shot(p, 'knowledge-page');
  await o.getByRole('button', { name: 'It is right' }).click(); await p.waitForTimeout(100); check('a tidy step only names the note', JSON.stringify(sent.at(-1)) === '["do",{"what":"note-checked","name":"shop/returns"}]');
  await o.getByRole('button', { name: 'Back' }).click(); await p.waitForSelector('.askarea'); check('Back steps back inside the page', true);
  await o.getByRole('button', { name: 'Add a note' }).click(); await p.locator('.kbnote').pressSequentially('A sample thing\nto keep'); await p.evaluate(() => receive('state', { areas: [], hide: false, day: {}, options: {}, apps: [], games: [], modes: [] })); check('a new reading keeps what is being typed', await p.inputValue('.kbnote') === 'A sample thing\nto keep'); await shot(p, 'knowledge-add');
  await o.getByRole('button', { name: 'Save on this PC only' }).click(); await p.waitForSelector('.askarea'); check('the note is saved as asked', sent.some(s => s[0] === 'note' && s[1].here === true && s[1].text === 'A sample thing\nto keep'));
  const at = w => p.evaluate(async w => (await import('./knowledge.js')).fresh(w), w);   // as the map opens it
  await at('shop/returns'); await p.waitForSelector('#open .brief'); check('a place on the map opens its note', await has(/How sample returns work/));
  await at('shop/'); await p.waitForFunction(() => /^Shop/i.test(document.querySelector('#open .left h3')?.textContent)); check('or lists its topic', true);
  await o.getByRole('button', { name: 'Back' }).click(); await p.waitForFunction(() => /Changed lately/i.test(document.querySelector('#open .left h3')?.textContent)); check('and Back shows all notes again', true);
  const shown = { areas: [], day: {}, options: {}, apps: [], games: [], modes: [] };
  await p.evaluate(s => receive('state', { ...s, hide: true }), shown); await p.locator('#open .title').filter({ hasText: 'Details are hidden' }).waitFor(); check('hiding takes the notes off the page', !await has(/sample/i));
  await p.evaluate(s => receive('state', { ...s, hide: false }), shown); await p.waitForSelector('.askarea'); check('showing them reads again', await has(/Opening the sample shop/));
});
