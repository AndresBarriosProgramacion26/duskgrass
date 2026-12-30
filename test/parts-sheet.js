// Asking about a spreadsheet. Run by parts.js.
module.exports = ({ group, check, answers, sent, state }) => group('sheet', async ({ page, shot }) => {
  let have = { engine: false }; answers.sheet = () => have;
  answers['sheet/drop'] = () => (have = { engine: true, name: 'orders.csv', rows: 1200, cols: ['Month', 'Amount', 'Status'], notes: ['Read as numbers: Amount'] });
  answers['sheet/ask'] = b => /profit/.test(b.q) ? { said: '', query: '', rows: [], missing: ['profit'] }
    : /pending/.test(b.q) ? { said: 'Counts rows', query: 'SELECT 1', cols: ['Share'], rows: [['77']], doubt: ['Worked out a second way, it came out differently'], other: { said: 'Adds amounts', query: 'SELECT 2', cols: ['Share'], rows: [['88']] } }
    : /fewest/.test(b.q) ? { said: 'Counts rows', query: 'SELECT 3', cols: ['Trainer'], rows: [['Ana'], ['Raj']], tie: true, counted: 'This counts rows marked Cancelled. The file has 3 such rows in all', without: { cols: ['Trainer'], rows: [['Meera'], ['Raj']] } }
    : /colour/.test(b.q) ? { said: 'There is no column for colour', query: '', rows: [] }
    : /each/.test(b.q) ? { said: 'Adds Amount for each Month', query: 'SELECT "Month", sum("Amount") AS "Total" FROM sheet GROUP BY 1', cols: ['Month', 'Total'], rows: [['April', '1234567.5'], ['May', '900']] }
    : { said: 'Adds Amount over every row', query: 'SELECT sum("Amount") AS "Total" FROM sheet', cols: ['Total'], rows: [['1235467.5']] };
  const p = await page(), t = () => p.innerText('#open');
  const drop = name => p.evaluate(name => { const d = new DataTransfer(); d.items.add(new File(['Month,Amount\nApril,1'], name)); for (const e of ['dragover', 'drop']) dispatchEvent(new DragEvent(e, { dataTransfer: d, cancelable: true, bubbles: true })); }, name);
  await p.evaluate(() => receive('page', 'sheet')); await p.waitForSelector('text=Get DuckDB'); check('without the engine it says so and offers it', /about 20 MB/.test(await t()), await t());
  have = { engine: true }; await p.getByRole('button', { name: 'Look again' }).click(); await p.waitForSelector('text=Choose a file');
  await drop('orders.csv'); await p.waitForSelector('.sheetask'); check('a dropped file is read', /orders\.csv, 1,200 rows/.test(await t()) && /Read as numbers: Amount/.test(await t()), await t());
  const ask = async q => { await p.fill('.sheetask input', q); await p.keyboard.press('Enter'); };
  await ask('total amount'); await p.waitForSelector('.sheetone'); check('one figure, large, with its working', /1,235,467\.5/.test(await t()) && /Adds Amount over every row/.test(await t()), await t());
  await ask('total for each month'); await p.waitForSelector('.sheetanswer table'); check('a table, the newest answer first', /April\s+1,234,567\.5[\s\S]*May\s+900[\s\S]*1,235,467\.5/.test(await t()), await t());
  await p.getByRole('button', { name: 'The query that was run' }).first().click(); check('the query that was run can be seen', /GROUP BY 1/.test(await t()));
  await p.locator('.sheetone').first().click(); check('a click on an answer stays on the page', await p.locator('.sheetask').count() === 1);
  await ask('what profit'); await p.waitForSelector('text=records nothing on: profit'); check('what the file does not record is refused', true);
  await ask('share still pending'); await p.waitForSelector('text=No sure answer'); const doubt = () => p.locator('.sheetanswer').first().innerText();
  check('a figure in doubt is not shown as an answer', !/77|88/.test(await doubt()) && /came out differently/.test(await doubt()), await doubt());
  await p.getByRole('button', { name: 'See what it worked out' }).click(); check('both can be seen when asked for', /77[\s\S]*Adds amounts[\s\S]*88/.test(await doubt()), await doubt());
  await ask('who has fewest'); await p.waitForSelector('text=It is a tie');
  check('a tie and rows called off are said', /Ana[\s\S]*Raj/.test(await doubt()) && /marked Cancelled/.test(await doubt()) && !/Meera/.test(await doubt()), await doubt());
  await p.getByRole('button', { name: 'See it without them' }).click(); check('the figure without them is offered', /Without them[\s\S]*Meera/.test(await doubt()), await doubt());
  await ask('which colour sells'); await p.waitForSelector('text=There is no column for colour'); check('what cannot be answered is said', true);
  await p.mouse.move(5, 5); await shot(p, 'sheet');
  await p.evaluate(s => receive('state', { ...s, hide: true }), state); check('hiding covers it', !/orders|April|1,23/.test(await t()), await t());
  await p.close();

  const q = await page(); have = { engine: true };
  answers.files = x => x.get ? { path: 'C:\\Users\\Example\\Downloads', up: 'C:\\', places: [], items: [{ name: 'orders.csv', folder: false, size: 900, time: 1 }] } : {};
  answers.peek = () => ({ kind: 'table', rows: [['Month', 'Amount'], ['April', '1']], name: 'orders.csv', size: 900, time: 1 });
  answers['sheet/file'] = () => (have = { engine: true, name: 'orders.csv', rows: 1, cols: ['Month', 'Amount'] });
  await q.click('.area >> nth=5'); await q.locator('#open .files .open', { hasText: 'orders.csv' }).click(); await q.getByRole('button', { name: 'Ask about it' }).click(); await q.waitForSelector('.sheetask');
  check('a spreadsheet on the Files page can be asked about', sent.some(s => s[0] === 'sheet/file' && s[1].name === 'orders.csv') && /orders\.csv, 1 row/.test(await q.innerText('#open')), await q.innerText('#open'));
  await q.close();

  // The same data should follow the window's language, including decimals.
  have = { engine: true, name: 'orders.csv', rows: 1200, cols: ['Amount'] };
  answers['sheet/ask'] = () => ({ said: 'Adds Amount', query: 'SELECT 1', cols: ['Total'], rows: [['9007199254740993.50']] });
  for (const [locale, count, figure] of [
    ['en-US', '1,200 rows', '9,007,199,254,740,993.5'],
    ['de-DE', '1.200 rows', '9.007.199.254.740.993,5'],
  ]) {
    const local = await page('/', 1920, 1080, locale);
    await local.evaluate(() => receive('page', 'sheet'));
    await local.waitForSelector('.sheetask');
    check(locale + ' groups the row count', (await local.innerText('#open')).includes(count));
    await local.fill('.sheetask input', 'total amount'); await local.keyboard.press('Enter');
    await local.waitForSelector('.sheetone');
    check(locale + ' formats an exact large answer', (await local.innerText('.sheetone b')) === figure, await local.innerText('.sheetone b'));
    await local.close();
  }
});
