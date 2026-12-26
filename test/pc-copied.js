// The list of what was copied. A test copy never reads the clipboard, so only the switch and the empty list are tried. Run by pc.js.
module.exports = async ({ check, get, post }) => {
  let l = await get('copied', {}); check('copied: a test copy reads nothing', l.on === false && l.list.length === 0, JSON.stringify(l));
  let e = await post('do', { what: 'copied-keep', name: 'on' }); l = await get('copied', {}); check('copied: it can be turned on', !e && l.on && !l.list.length, e + JSON.stringify(l));
  e = await post('do', { what: 'copied-use', name: '1' }); check('copied: what is not there is not copied', /not on the list/.test(e), e); e = await post('do', { what: 'copied-keep', name: 'off' }); check('copied: and off', !e && !(await get('copied', {})).on, e);
};
