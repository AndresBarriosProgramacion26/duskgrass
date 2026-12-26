// What is running on Windows. It ends only a copy of Duskgrass that it started itself. Run by pc.js.
module.exports = async ({ check, get, post, box, sleep, wine, exe, win, fs, path, spawn, got }) => {
  const other = path.join(box, 'field-try-other.exe'), sign = path.join(box, 'other.txt'); fs.copyFileSync(exe, other);
  const args = ['--apart', '--serve=' + win(sign)], p = wine ? spawn(wine, [other, ...args], { stdio: 'ignore' }) : spawn(other, args, { stdio: 'ignore' }); let ended = false; p.on('exit', () => { ended = true; });
  for (let i = 0; i < 100 && !fs.existsSync(sign); i++) await sleep(100);
  let t = Date.now(), l = await get('running'), all = l.programs || []; check('running: read within two seconds', !l.error && Date.now() - t < 2000, l.error || Date.now() - t); await sleep(500); l = await get('running'); all = l.programs || [];
  const self = all.filter(x => x.keep === 'This is Duskgrass itself'); check('running: Duskgrass is there, and can not be ended', self.length === 1, JSON.stringify(all.map(x => [x.title, x.keep]))); check('running: memory and Windows itself', l.used > 0 && l.total > l.used && all.some(x => x.kind === 'windows' && x.keep) && all.every(x => x.cpu >= 0 && x.cpu <= 100 && !('Path' in x)));
  const doing = (what, name) => post('do', { what, name }), before = new Set(all.map(x => x.id)); let e = await doing('end-program', self[0]?.id); check('running: not Duskgrass', /can't be ended/.test(e), e);
  e = await doing('end-program', all.find(x => x.kind === 'windows')?.id); check('running: not Windows', /can't be ended/.test(e), e); e = await doing('close-program', 'field-try-other'); check('running: one without a window can only be ended', /no window/.test(e), e);
  e = await doing('end-program', 'field-try-other.exe'); await sleep(200); const q = got.asks?.[0]; check('running: ending asks first', !e && /^End .*\?$/.test(q?.title) && !ended, e + JSON.stringify(q));
  e = await post('answer', { id: q?.id, yes: true }); for (let i = 0; i < 30 && !ended; i++) await sleep(100); check('running: and ends exactly that one', !e && ended, e); await sleep(500);
  l = await get('running'); check('running: it is off the list, Duskgrass is not', !e && l.programs.some(x => x.id === self[0]?.id) && l.programs.length < before.size + 5 && /not running/.test(await doing('end-program', 'field-try-other.exe')));
  const s = await get('starts'); check('starts: read, with a title each', Array.isArray(s) && s.every(x => x.id && x.title), JSON.stringify(s).slice(0, 300)); e = await doing('startup', '#0|off'); check('starts: only what is on the list', !!e, e); e = await doing('startup', 'Run|off'); check('starts: only by its number', !!e, e);
  if (wine) {   // switching is tried only where it can't change anybody's PC
    const reg = (...a) => new Promise(r => { let o = ''; const c = spawn(wine, ['reg', ...a]); c.stdout.on('data', d => o += d); c.on('exit', () => r(o)); }), run = 'HKCU\\Software\\Microsoft\\Windows\\CurrentVersion\\', find = async () => (await get('starts')).find(x => x.title === 'Duskgrass try');
    await reg('add', run + 'Run', '/v', 'Duskgrass try', '/d', '"C:\\nothing\\try.exe" --key=secret', '/f'); let x = await find(); check('starts: a new one is on', x?.on === true && !/secret/.test(JSON.stringify(x)), JSON.stringify(x));
    e = await doing('startup', x.id + '|off'); check('starts: off', !e && (await find()).on === false && /0300/.test(await reg('query', run + 'Explorer\\StartupApproved\\Run')), e); e = await doing('startup', x.id + '|on'); check('starts: on again', !e && (await find()).on === true, e); await doing('startup-off', 'Duskgrass try'); await sleep(150); check('starts: the AI has to ask', /Stop Duskgrass try from starting/.test(got.asks?.at(-1)?.title) && (await find()).on === true);
    await reg('delete', run + 'Run', '/v', 'Duskgrass try', '/f');
  }
};
