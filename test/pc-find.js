// Names on whole drives. It prints how many drives and how long it took, never a name that is not its own. Run by pc.js.
module.exports = async ({ check, get, put, wine, fs, path, sleep }) => {
  const own = 'field-find-' + process.pid + ' ü.txt', root = wine ? process.env.WINE_DRIVE : process.env.PUBLIC, file = path.join(root, own); let r, t = Date.now();
  try {
    fs.writeFileSync(file, '');
    for (r = await get('find', { all: '', q: 'field-find-' + process.pid }); !r.error && !r.whole && Date.now() - t < 90000; r = await get('find', { all: '', q: 'field-find-' + process.pid })) await sleep(500);
    console.log(`find: all drives read true/false: ${r.whole} after ${((Date.now() - t) / 1000).toFixed(1)} s`);
    check('find: a file outside the own folders', r.files?.some(f => f.name === own), r.error || `${r.files?.length} found`); check('find: every drive to its end', r.whole === true, r.error || '');
    t = Date.now(); await get('find', { all: '', q: 'report 20' }); const ms = Date.now() - t; console.log(`find: the next search took ${ms} ms`); check('find: the next search is quick', ms < 700, ms + ' ms');
    r = await get('find', { q: 'field-find-' + process.pid }); check('find: the box keeps to the own folders', r.files && !r.files.some(f => f.name === own), r.error || '');
  } finally { fs.rmSync(file, { force: true }); }
};
