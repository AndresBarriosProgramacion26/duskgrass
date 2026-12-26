// What slowed the PC earlier. A test copy reads and writes no file; it only shows that the page can be read. Run by pc.js.
module.exports = async ({ check, get, post, got, sleep }) => {
  const p = await get('earlier'); check('earlier: read', Array.isArray(p.spells) && Math.abs(p.since - Date.now()) < 36e5 && p.spells.every(s => s.to >= s.from && Array.isArray(s.who)), JSON.stringify(p).slice(0, 300));
  const e = await post('do', { what: 'earlier-forget', name: '' }); await sleep(200); const q = got.asks?.at(-1); check('earlier: forgetting asks first', !e && /^Forget what/.test(q?.title), e); if (q) await post('answer', { id: q.id, yes: false });
};
