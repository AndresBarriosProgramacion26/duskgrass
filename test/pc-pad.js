// Writing in a text file on Windows, only with files of its own. Run by pc.js.
module.exports = async ({ check, get, post, put, is, dir, box, fs, path, wine, url }) => {
  const raw = n => fs.readFileSync(path.join(box, n)), open = n => get('text', { dir, name: n }), save = (n, text, mark) => post('text', { dir, name: n, text, mark });
  put('pad ü.txt', 'one\r\ntwo\r\n'); if (!wine) fs.writeFileSync(path.join(box, 'pad ü.txt') + ':Zone.Identifier', '[ZoneTransfer]\r\nZoneId=3\r\n');
  let d = await open('pad ü.txt'), e = await save('pad ü.txt', 'one\nද\n', d.mark); check('pad: only what was changed is different', d.text === 'one\ntwo\n' && !e && raw('pad ü.txt').toString() === 'one\r\nද\r\n', e + JSON.stringify(d));
  if (!wine) check('pad: where it came from is kept', /ZoneId=3/.test(fs.readFileSync(path.join(box, 'pad ü.txt') + ':Zone.Identifier', 'utf8')));
  e = await save('pad ü.txt', 'late', d.mark); check('pad: never over something newer', /Something else changed/.test(e) && raw('pad ü.txt').length > 4, e); check('pad: nothing is left lying there', !fs.readdirSync(box).some(n => /^~Duskgrass/.test(n)), fs.readdirSync(box).join());
  let l = await get('files', { dir }); check('pad: undo is offered', l.undo === 'Undo changes to pad ü.txt', l.undo); e = await post('files', { what: 'undo', dir }); check('pad: undo', !e && raw('pad ü.txt').toString() === 'one\r\ntwo\r\n', e);
  put('bytes.bin', Buffer.from([0, 1, 2, 0, 5])); d = await open('bytes.bin'); check('pad: what is no text is refused', /can't be changed here/.test(d.error), JSON.stringify(d));
  put('locked.txt', 'a'); fs.chmodSync(path.join(box, 'locked.txt'), 0o444); d = await open('locked.txt'); e = await save('locked.txt', 'b', d.mark); check('pad: a file that may only be read', /only be read/.test(e) && raw('locked.txt').toString() === 'a', e); fs.chmodSync(path.join(box, 'locked.txt'), 0o666);
  e = await post('files', { what: 'text', dir, to: 'new one.txt' }); const again = await post('files', { what: 'text', dir, to: 'new one.txt' }); check('pad: a new text, once', !e && is('new one.txt') && /taken/.test(again), e + again); l = await get('files', { dir }); e = await post('files', { what: 'undo', dir }); check('pad: undo takes it away', l.undo === 'Undo new file' && !e && !is('new one.txt'), l.undo + e);
};
