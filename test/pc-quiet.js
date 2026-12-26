// Quiet times. A test copy keeps its own plan and never switches Windows' bell, and this checks that too. Run by pc.js.
module.exports = async ({ check, get, post, wine, sleep }) => {
  const set = name => post('do', { what: 'quiet', name }); let q = await get('quiet'); for (let i = 0; i < 20 && !q.can && !wine; i++) { await sleep(300); q = await get('quiet'); }
  check('quiet: Windows answers about its bell', wine || q.can === true, JSON.stringify(q)); check('quiet: only what it knows', !!await set('forever') && !!await set('daily 7:00-7:00')); if (!q.can) return check('quiet: it says why not', /does not let/.test(await set('30')));
  let e = await set('30'); q = await get('quiet'); check('quiet: half an hour', !e && q.on && Math.abs(q.until - Date.now() - 18e5) < 5000, e + JSON.stringify(q)); e = await set('off'); q = await get('quiet'); check('quiet: off again', !e && !q.on, e + JSON.stringify(q));
  e = await set('daily 23:00-06:30'); q = await get('quiet'); check('quiet: every day', !e && q.daily && q.from === '23:00' && q.to === '06:30', e + JSON.stringify(q)); await set('daily off');
};
