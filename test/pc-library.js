// The Library on Windows: it reads Steam's and Windows' own lists, starts nothing and changes nothing of theirs. Run by pc.js.
module.exports = async ({ check, get, post }) => {
  const d = await get('library', {});
  check('library: it answers with games and programs', Array.isArray(d.games) && d.apps?.length > 0, JSON.stringify(d).slice(0, 200));
  console.log(`library: ${d.games?.length} games (${d.games?.filter(g => g.cover).length} with Steam's cover, ${d.games?.filter(g => g.played).length} with a last-played time), ${d.apps?.length} apps`);
  const key = 'app:Duskgrass test entry';
  let e = await post('library', { what: 'hide', key }), h = await get('library', {}); check('library: hiding is kept', !e && h.hidden.includes(key), e);
  e = await post('library', { what: 'show', key }); h = await get('library', {}); check('library: and can be undone', !e && !h.hidden.includes(key), e);
};
