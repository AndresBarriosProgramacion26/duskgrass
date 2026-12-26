// Makes new files and downloads in a folder of its own under Temp, through the program's own address, without a window.
// node test/pc-make.js [Duskgrass.exe]. The download comes from a server of its own on this PC and is answered yes by
// the test; nothing goes to the internet. What needs FFmpeg, LibreOffice or Tesseract is noted and passed over without them.
const http = require('http'), { spawn } = require('child_process'), fs = require('fs'), os = require('os'), path = require('path');
const exe = path.join(__dirname, '..', process.argv[2] || 'Duskgrass.exe'), file = path.join(os.tmpdir(), 'field-make-' + process.pid), box = fs.mkdtempSync(path.join(os.tmpdir(), 'field-try-'));
const sleep = ms => new Promise(r => setTimeout(r, ms)), f = spawn(exe, ['--apart', '--serve=' + file], { stdio: 'ignore' });
let bad = 0; const check = (n, ok, more = '') => { if (!ok) bad++; console.log(ok ? 'ok   ' : 'WRONG', n, ok ? '' : more); };
// a 4 x 4 grey PNG
const dot = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAQAAAAECAAAAACMmsGiAAAAEElEQVR4nGNoQAIMuDkAAKzhEAH1DwBmAAAAAElFTkSuQmCC', 'base64');
// “HARVEST MOON 4721” in black on white
const words = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAWgAAAA8AQAAAABj9h0tAAABwElEQVR4nO3Vv27TUBQH4M+upWZAxWOFUtVPgDp2QKrFxFuwMnZkgOa2YmDMI/QxQOJPWjFko0+ADESIMS0MDnJtBqet3a1MDLmTffXdc373eHDUuMOK74JXeqVX+p91ky98EmVjW1F6nkdROHUqdjmQLpidROGVb7dq/8xl0rOz9u2yyX8vlChoXjru6g+235WNUfE51HsB1UFxXgaY7JUHL0Lo6k0egvEuGpPF4fxHMqlaU4X3O7dvmckxRCK9MJmu2cCxhTjOu3qEqobk6nBJgYY40vSSZNdNNiGEGWMG1Ll5fJ0ghiZhngrst3sZQ/bXECSJvKsJZnWFC70VVBRqN/pk4LGvT0QOs6c5fLzxC6aq0K1dmzBAtnmG6KpzvGxWdmrvlY5sv2lKo8n6826QaCJh7FdH9x4fwRckpAoFmVmPVE1hmMyXsySETBEEvN1qmPZ0tByApg1cqZhbDjQ3vpUk6HxG55hqMrnR91qT9XRpLo0LoiJpq22wiwpCnfd0jLkpnh23p9dH4wd/csM2VujpudxGxGG6eN1uJkfZ/UGLFsoo7+qb+e/vtINZiyb31kn1V7T6X670Sv93+i8LopqpPO8awwAAAABJRU5ErkJggg==', 'base64');
// a quarter of a second of silence
const wav = (() => { const b = Buffer.alloc(44 + 4000); b.write('RIFF'); b.writeUInt32LE(4036, 4); b.write('WAVEfmt ', 8); [16, 0x10001, 8000, 16000, 0x100002].forEach((n, i) => b.writeUInt32LE(n, 16 + 4 * i)); b.write('data', 36); b.writeUInt32LE(4000, 40); return b; })();
let jobs = [], asks = [];
async function listen(r) {   // what the page would hear
  let rest = '';
  for await (const c of r.body) {
    const parts = (rest += Buffer.from(c).toString()).split('\n\n'); rest = parts.pop();
    for (const p of parts) { const m = /^event: (\w+)\ndata: (.*)$/s.exec(p); if (m?.[1] === 'jobs') jobs = JSON.parse(m[2]); if (m?.[1] === 'asks') asks = JSON.parse(m[2]); }
  }
}
const until = async (f, seconds = 20) => { for (let i = 0; i < seconds * 10; i++) { const v = f(); if (v) return v; await sleep(100); } return f(); };
const downloads = path.join(os.homedir(), 'Downloads'), name = 'duskgrass-try-' + process.pid, leftovers = [];
const server = http.createServer((q, r) => { r.writeHead(200, { 'Content-Type': 'image/png', 'Content-Length': words.length }); r.end(q.method === 'HEAD' ? undefined : words); }).listen(0, '127.0.0.1');
(async () => {
  for (let i = 0; i < 50 && !fs.existsSync(file); i++) await sleep(100);
  await sleep(200); const url = new URL(fs.readFileSync(file, 'utf8')), headers = { Cookie: 'k=' + url.searchParams.get('k'), 'X-Field': '1', 'Content-Type': 'application/json' };
  fetch(url.origin + '/events', { headers }).then(listen).catch(() => {});   // keeps the program running
  const post = async (where, body) => { const r = await fetch(url.origin + '/' + where, { method: 'POST', headers, body: JSON.stringify(body) }); return r.ok ? '' : r.status + ' ' + (await r.text()).trim(); };
  const appears = async n => { for (let i = 0; i < 100 && !fs.existsSync(path.join(box, n)); i++) await sleep(200); return fs.existsSync(path.join(box, n)); };
  const make = (names, words) => post('make', { dir: box, names, words });
  const ran = () => until(() => jobs.length && jobs.every(j => j.state !== 'runs') && jobs.at(-1), 120);
  // makes something and says how its job ended
  const made = async (files, said) => { const n = jobs.length, e = await make(files, said); if (e) return { state: 'refused', note: e }; await until(() => jobs.length > n); return await ran(); };
  const without = j => /is not on this PC/.test(j.note);
  const try_ = (what, j, ok) => without(j) ? console.log('note ', what, 'was not tried:', j.note) : check(what, j.state === 'done' && ok(), j.note);
  fs.writeFileSync(path.join(box, 'a.png'), dot); fs.writeFileSync(path.join(box, 'b.png'), dot); fs.writeFileSync(path.join(box, 'note.txt'), 'hello');
  let e = await make(['a.png', 'b.png'], 'turn these into one PDF'); if (/hidden/.test(e)) { bad++; return console.log('Details are hidden in the settings, so nothing was tried'); }
  check('two pictures become one PDF', !e && await appears('a and 1 more.pdf'), e);
  e = await make(['a and 1 more.pdf'], 'split this pdf'); check('and is split into pages', !e && await appears('a and 1 more pages'), e);
  e = await make(['a.png'], 'to jpg'); check('a picture becomes JPG', !e && await appears('a.jpg'), e);
  e = await post('files', { what: 'undo', dir: box }); check('Undo takes the new file back', !e && !fs.existsSync(path.join(box, 'a.jpg')), e);
  e = await make(['note.txt'], 'to pdf');
  if (await appears('note.pdf')) console.log('ok    LibreOffice is here and made a PDF'); else console.log('note  a document was not converted, which is right without LibreOffice', e);
  check('originals are untouched', fs.readFileSync(path.join(box, 'a.png')).equals(dot) && fs.readFileSync(path.join(box, 'note.txt'), 'utf8') === 'hello');
  check('a path as a name is refused', /^422/.test(await make(['..\\x'], 'split')));
  const here = n => path.join(box, n);
  fs.writeFileSync(here('words.png'), words); fs.writeFileSync(here('tone.wav'), wav);
  let j = await made(['words.png'], 'resize this to 50%'); try_('a picture is made half the size', j, () => fs.existsSync(here('words 180x30.png')));
  j = await made(['tone.wav'], 'to mp3'); try_('FFmpeg makes a sound into MP3', j, () => fs.statSync(here('tone.mp3')).size > 0);
  j = await made(['words.png'], 'read the text'); try_('Tesseract reads a picture', j, () => /4721/.test(fs.readFileSync(here('words text.txt'), 'utf8')));
  j = await made(['words.png'], 'make this searchable'); try_('and makes a searchable PDF', j, () => fs.statSync(here('words searchable.pdf')).size > 0);

  // an iPhone photo, a password on and off, and a signature
  fs.copyFileSync(path.join(__dirname, '..', 'convert', 'testdata', 'two.heic'), here('phone.heic'));
  j = await made(['phone.heic'], 'to jpg'); try_('an iPhone photo becomes JPG', j, () => fs.statSync(here('phone.jpg')).size > 0);
  const secretly = async (files, said, secret) => { const n = jobs.length, e = await post('make', { dir: box, names: files, words: said, secret }); if (e) return { state: 'refused', note: e }; await until(() => jobs.length > n); return await ran(); };
  check('no password is taken from the words', /^422/.test(await make(['a and 1 more.pdf'], 'lock this pdf')));
  j = await secretly(['a and 1 more.pdf'], 'lock this pdf', 'open sesame'); try_('a PDF is locked', j, () => fs.existsSync(here('a and 1 more locked.pdf')));
  j = await secretly(['a and 1 more locked.pdf'], 'unlock this pdf', 'wrong'); check('a wrong password opens nothing', j.state === 'failed' && !fs.existsSync(here('a and 1 more unlocked.pdf')), j.note);
  j = await secretly(['a and 1 more locked.pdf'], 'unlock this pdf', 'open sesame'); try_('and the right one unlocks it', j, () => fs.existsSync(here('a and 1 more unlocked.pdf')));
  fs.writeFileSync(here('mine.png'), words);   // dark writing on white stands for a signature
  j = await made(['mine.png'], 'this is my signature'); try_('a signature is kept', j, () => true);
  j = await made(['a and 1 more.pdf'], 'sign this'); try_('and a PDF is signed with it', j, () => fs.existsSync(here('a and 1 more signed.pdf')));
  e = await make([], 'forget my signature'); check('the signature can be forgotten', !e, e);
  j = await made(['a and 1 more.pdf'], 'sign page 1'); check('after which nothing is signed', j.state === 'failed', j.note);

  // other kinds: a 3D model is drawn and converted, and subtitles change kind
  fs.writeFileSync(here('flat.obj'), 'v 0 0 0\nv 10 0 0\nv 0 10 4\nf 1 2 3\n');
  j = await made(['flat.obj'], 'to stl'); try_('a model changes kind', j, () => fs.statSync(here('flat.stl')).size === 134);
  const seen = await fetch(`${url.origin}/raw?dir=${encodeURIComponent(box)}&name=flat.stl`, { headers }); check('and is shown as a picture', seen.ok && /image/.test(seen.headers.get('content-type')), String(seen.status));
  fs.writeFileSync(here('film.srt'), '1\n00:00:01,000 --> 00:00:02,000\nHello\n');
  j = await made(['film.srt'], 'to vtt'); try_('subtitles become VTT', j, () => fs.readFileSync(here('film.vtt'), 'utf8').startsWith('WEBVTT'));

  // a folder whose name has letters from another alphabet
  const far = here('ගිණුම් été'); fs.mkdirSync(far); fs.writeFileSync(path.join(far, 'words.png'), words);
  const n = jobs.length; e = await post('make', { dir: far, names: ['words.png'], words: 'make this searchable' }); await until(() => jobs.length > n); j = await ran();
  try_('and in a folder with other letters in its name', e ? { state: 'refused', note: e } : j, () => fs.existsSync(path.join(far, 'words searchable.pdf')));

  // the newest screenshot needs no choosing
  const shots = path.join(os.homedir(), 'Pictures', 'Screenshots'), shot = path.join(shots, name + '.png'), had = fs.existsSync(shots);
  fs.mkdirSync(shots, { recursive: true }); fs.writeFileSync(shot, words); leftovers.push(shot, path.join(shots, name + ' text.txt'));
  if (!had) leftovers.push(shots);
  j = await made([], 'read my last screenshot'); try_('the newest screenshot is read', j, () => fs.existsSync(path.join(shots, name + ' text.txt')));

  // a download asks, arrives whole, is marked as from the internet, and what is made from it keeps the mark
  const got = path.join(downloads, name + '.png'), jpg = path.join(downloads, name + '.jpg'); leftovers.push(got, jpg);
  e = await post('do', { what: 'download', name: `http://127.0.0.1:${server.address().port}/${name}.png to jpg` });
  const q = await until(() => asks.find(a => a.title.includes(name)));
  check('a download asks first', !e && q && !fs.existsSync(got), e || JSON.stringify(asks));
  if (q) {
    e = await post('answer', { id: q.id, yes: true });
    check('after the yes it arrives whole', !e && await until(() => fs.existsSync(got)) && fs.readFileSync(got).equals(words), e);
    const mark = f => { try { return fs.readFileSync(f + ':Zone.Identifier', 'utf8'); } catch { return ''; } };
    check('it is marked as from the internet', /ZoneId=3/.test(mark(got)), mark(got));
    check('then it is made into a JPG, which keeps the mark', await until(() => fs.existsSync(jpg)) && /ZoneId=3/.test(mark(jpg)), mark(jpg));
    await ran();
    e = await post('files', { what: 'undo', dir: downloads }); check('Undo takes the JPG back', !e && !fs.existsSync(jpg) && fs.existsSync(got), e);
  }
})().catch(e => { bad++; console.log('FAILED', String(e)); }).finally(async () => { console.log('make PASSED:', bad === 0 ? 'True' : 'False'); f.kill(); server.close(); await sleep(300); for (const l of leftovers.sort((a, b) => b.length - a.length)) try { fs.lstatSync(l).isDirectory() ? fs.rmdirSync(l) : fs.unlinkSync(l); } catch {} try { fs.unlinkSync(file); fs.rmSync(box, { recursive: true, force: true }); } catch {} process.exit(); });
