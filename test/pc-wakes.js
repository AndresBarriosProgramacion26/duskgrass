// Starting what waits until it is needed. The server's drive is not connected here: that would change the PC. Run by pc.js.
module.exports = async ({ check, get, post, dir, wine }) => {
  const l = await get('files', { dir }), there = l.places.some(p => /^VPS [A-Z]:$/.test(p.name)); check('wakes: the drive is offered only while it is away', !(there && l.missing), JSON.stringify([l.places, l.missing]));
  if (wine) { const e = await post('do', { what: 'vps-connect', name: '' }); check('wakes: without its entry nothing is started', /not on the list/.test(e), e); }
};
