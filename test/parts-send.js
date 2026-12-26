// Send this to…, and receiving. Run by parts.js.
module.exports = ({ group, check, answers, sent, state }) => group('send', async ({ page, shot }) => {
  const wait = ms => new Promise(r => setTimeout(r, ms));
  const phone = { id: 'AA11', name: 'Example phone', kind: 'phone' };
  let v = { names: ['holiday photo.jpg'], path: 'C:\\Users\\Example\\Downloads\\holiday photo.jpg', text: '', looking: true, status: '', devices: [], printers: ['Example LaserJet', 'Microsoft Print to PDF'], usual: 'Example LaserJet', got: [], known: {} };
  answers.send = () => v; answers.files = () => ({ path: 'C:\\Users\\Example\\Downloads', places: [{ name: 'Downloads', path: 'C:\\Users\\Example\\Downloads' }], items: [{ name: 'holiday photo.jpg', size: 2e6, time: Date.parse('2026-12-23T10:20:00+05:30') }, { name: 'notes.txt', size: 90, time: Date.parse('2026-12-23T10:00:00+05:30') }] });
  answers.do = q => { if (q.what === 'receive-on') v = { ...v, until: Date.parse('2026-12-23T14:34:00+05:30') }; if (q.what === 'receive-off') v = { ...v, until: 0 }; return {}; };
  const p = await page(), t = () => p.innerText('#open'), last = () => JSON.stringify(sent.filter(s => s[0] === 'do').at(-1)?.[1]), press = async name => { await p.getByRole('button', { name }).first().click(); await wait(150); };
  await p.click('.area >> nth=5'); await press('Send and receive'); await p.waitForSelector('.sendpage'); await wait(200);
  check('it says it is looking', /Looking…/.test(await t()));
  v = { ...v, looking: false, devices: [phone] }; await p.waitForFunction(() => /Example phone/.test(document.querySelector('#open').innerText)); await shot(p, 'send');
  check('phones, printers and programs on one page', /Example phone[\s\S]*A phone without the app[\s\S]*Example LaserJet[\s\S]*usual printer[\s\S]*Another program/.test(await t()), await t());
  await press(/Example phone/); check('a device is picked by its proven identity', last() === '{"what":"send-to","name":"AA11"}', last());
  await press(/LaserJet/); check('a printer by name', last() === '{"what":"send-print","name":"Example LaserJet"}', last());
  await press(/without the app/); check('the code is still there', /"phone-send"/.test(last()), last());
  await press(/Another program/); check('and another program', last() === '{"what":"send-open","name":""}', last());
  await press(/^Receive/); check('receiving says until when', /Receiving until/.test(await t()));
  v = { ...v, got: [{ from: 'Example phone', name: 'scan.pdf', path: 'C:\\Users\\Example\\Downloads\\scan.pdf' }, { from: 'Example phone', text: '<b>see</b> you' }], known: { AA11: 'Example phone' } };
  await p.waitForFunction(() => /scan\.pdf/.test(document.querySelector('#open').innerText)); await shot(p, 'received');
  check('what arrived is listed, and text is never a page', /<b>see<\/b> you/.test(await t()) && await p.locator('#open b').count() === 0);
  await press(/Forget Example phone/); check('a device can be forgotten', last() === '{"what":"receive-forget","name":"AA11"}', last());
  await press(/Stop receiving/); check('receiving can be stopped', last() === '{"what":"receive-off","name":""}', last());
  await p.evaluate(s => receive('state', { ...s, hide: true }), state); await wait(150); check('hiding covers it', !/Example phone|holiday/.test(await p.innerHTML('#open')));
});
