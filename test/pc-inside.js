// Words inside files. It prints how many files were read in about a minute, newest first, never a name or a line that is not its own. Run by pc.js.
module.exports = async ({ check, get, wine, fs, path, sleep }) => {
  const word = 'fieldinside' + process.pid, root = wine ? process.env.WINE_DRIVE : process.env.PUBLIC, file = path.join(root, `field-inside-${process.pid} ü.txt`); let r, t = Date.now(), first = 0;
  try {
    fs.writeFileSync(file, 'one\r\nthe ' + word.toUpperCase() + ' is here');
    for (r = await get('inside', { q: word }); !r.error && !r.done && Date.now() - t < 75000 && !(first && Date.now() - t > 45000); r = await get('inside', { q: word })) { if (!first && r.files.length) first = Date.now() - t; await sleep(400); }
    const s = ((Date.now() - t) / 1000).toFixed(1); console.log(`inside: ${r.read} of ${r.of} files read, ended ${!!r.done}, after ${s} s; its own file after ${first ? (first / 1000).toFixed(1) : s} s`);
    check('inside: the words in a file', r.files?.length === 1 && r.files[0].line === 'one the ' + word.toUpperCase() + ' is here', r.error || `${r.files?.length} found`);
    r = await get('inside', { q: ' ' }); check('inside: it can be ended', r.done === true && !r.files.length, r.error || '');
  } finally { fs.rmSync(file, { force: true }); }
};
