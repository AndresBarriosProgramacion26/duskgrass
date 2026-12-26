// Films "Lost: one evening" from the approved opening page. node release/studio/story/film.js <work> wide|tall
// <work> needs real/, the close-ups of the product that prep.py cuts from capture.py's frames.
const { chromium } = require('playwright'), fs = require('fs'), path = require('path');
const [work, shape] = process.argv.slice(2), tall = shape === 'tall', FPS = 30, SECS = 24.5, END = +(process.env.UNTIL || SECS);
const view = tall ? { width: 540, height: 960 } : { width: 1280, height: 720 }, dpr = tall ? 2 : 1.5;
const out = path.join(work, 'story-' + shape); fs.mkdirSync(out, { recursive: true });
const ease = x => (x = Math.min(1, Math.max(0, x))) * x * (3 - 2 * x), back = x => { x = Math.min(1, Math.max(0, x)); return 1 + 2.7 * (x - 1) ** 3 + 1.7 * (x - 1) ** 2; };
const man = { secs: SECS, cuts: [0, 3, 9.6, 11.6, 14.4, 19.4], ticks: [], blooms: [], scratches: [], thumps: [.22] };

(async () => {
  const b = await chromium.launch({ args: ['--use-gl=swiftshader', '--enable-unsafe-swiftshader', '--ignore-gpu-blocklist'] });
  const page = await (await b.newContext({ viewport: view, deviceScaleFactor: dpr })).newPage();
  page.on('pageerror', e => { console.error('page: ' + e.message); process.exitCode = 1; });
  await page.clock.install({ time: new Date('2026-12-23T18:00:00') });
  const face = (name, file, weight = 400) => `@font-face{font-family:"${name}";font-weight:${weight};src:url(data:font/woff2;base64,${fs.readFileSync(path.join(__dirname, 'fonts', file + '.woff2')).toString('base64')})}`;
  const faces = face('Anton', 'anton') + face('Gochi Hand', 'gochihand') + face('VT323', 'vt323') + face('Courier Prime', 'courierprime') + face('Courier Prime', 'courierprime-bold', 700);
  await page.route('https://fonts.googleapis.com/**', r => r.fulfill({ contentType: 'text/css', body: faces }));   // the page asks Google; the film brings its own
  if (!tall) await page.addInitScript(() => { window.FILMK = 1.35; });   // a wide screen sees the middle of the page, larger
  await page.goto('file://' + path.join(__dirname, 'opening.html') + '?step');
  await page.addStyleTag({ content: `
    #till,#found{transition:none!important} #get,#thread,#name,#till a,#till button{display:none!important}
    .note{position:absolute;box-sizing:border-box;font:700 21px/1.25 "Courier Prime",monospace;color:#171314;background:#eceae4;padding:9px 14px;text-align:center;box-shadow:0 10px 22px rgba(0,0,0,.55);visibility:hidden;z-index:6;white-space:pre}
    #photo{position:absolute;left:25px;width:340px;box-sizing:border-box;background:#eceae4;padding:10px 10px 44px;box-shadow:0 18px 36px rgba(0,0,0,.6);visibility:hidden;z-index:5}
    #photo img{display:block;width:320px;height:340px}
    #photo p{position:absolute;left:0;right:0;bottom:4px;margin:0;text-align:center;font:26px/36px "Gochi Hand",cursive;color:#171314}
    #end{position:absolute;left:45px;width:300px;box-sizing:border-box;padding:14px 0 16px;background:#12060a;text-align:center;color:#f4ecef;visibility:hidden;z-index:6}
    #end b{display:block;font:400 48px/1.1 Anton,sans-serif;letter-spacing:.04em}
    #end span{display:block;font:700 17px/1.5 "Courier Prime",monospace;margin-top:6px}` });
  await page.evaluate(() => {
    const d = document.querySelector('#desk'), add = h => d.insertAdjacentHTML('beforeend', h);
    add('<div class="note" id="n1"></div><div id="photo"><div class="tape"></div><img id="shot" alt=""><p id="under"></p></div><div id="end"><b>DUSKGRASS</b><span>for Windows · early beta<br>free and open source</span></div>');
  });
  if (!tall) await page.evaluate(() => { const f = window.field.flowers; // and the four flowers stand either side of the paper, lower, so that nothing lies over them
    window.field.flowers = (l, g) => f.call(window.field, l.map((b, i) => ({ ...b, x: innerWidth * [.14, .26, .74, .86][i % 4], y: innerHeight - 6, h: b.h * .55 })), g); });
  await page.evaluate(() => document.fonts.ready); await page.evaluate(() => dispatchEvent(new Event('resize')));
  const real = n => 'data:image/jpeg;base64,' + fs.readFileSync(path.join(work, 'real', n)).toString('base64');
  const list = k => fs.readdirSync(path.join(work, 'real')).filter(f => f.startsWith(k)).sort();
  const photos = { flower: list('flower'), ask: list('ask'), list: list('list') };
  await page.evaluate(() => window.advance(3));   // the grass settles before the first frame

  // the four jobs: when the marker starts and how long the stroke takes. Each goes a little faster.
  const CROSS = [[3.9, .62], [5.5, .5], [6.7, .4], [7.5, .34]];
  let drag = null, shown = '';
  const Y = tall ? { flyer: 130, scrap: 190, note: 508, photo: 172, pnote: 84, till: 52, end: 410 } : { flyer: 205, scrap: 180, note: 300, photo: 160, pnote: 300, till: 140, end: 500 };
  const frames = Math.round(Math.min(END, SECS) * FPS);
  for (let i = 0; i < frames; i++) {
    const t = i / FPS;
    const s = { t, Y, tall };
    // the flyer: slapped down, torn away, and back at the end with the news
    const found = t >= 19.4;
    const fly = found ? back((t - 19.4) / .35) : t < 3 ? back(t / .28) : 1 - ease((t - 3) / .35);
    s.flyer = { vis: t < 3.4 || found, y: Y.flyer, x: found || t < 3 ? 0 : -(1 - fly) * 520, scale: found || t < 3 ? 1 + (1 - Math.min(1, fly)) * .1 : 1, rot: -1.3 - (found || t < 3 ? 0 : (1 - fly) * 14), found };
    const sIn = back((t - 3.1) / .4), sOut = ease((t - 9.3) / .35);
    s.scrap = { vis: t >= 3.1 && t < 9.7, y: Y.scrap + (1 - sIn) * 620, x: sOut * 520, rot: 1.6 + sOut * 12 };
    s.n1 = t >= 3.5 && t < 9.3 ? { text: 'cross it off.\nsomething grows.', y: tall ? Y.note + 30 : Y.note, a: back((t - 3.5) / .3), rot: -2 }
      : t >= 9.85 && t < 14.4 ? (([text, from, rot]) => ({ text, y: Y.pnote, a: back((t - from) / .25), rot }))(
          t < 11.6 ? ['and the real thing,\non your PC.', 9.85, -2] : t < 12.5 ? ['you ask.', 11.6, 1.5] : ['it shows you first.\nnothing moves yet.', 12.5, -1.5]) : null;
    const pIn = back((t - 9.55) / .45), pOut = ease((t - 14.1) / .3);
    s.photo = { vis: t >= 9.55 && t < 14.45, y: Y.photo + (1 - pIn) * 700 - pOut * 800, rot: t < 11.6 ? -2 : 1.4, under: t < 11.6 ? 'a flower for a finished job' : t < 12.5 ? 'one box' : 'made-up files' };
    // the till prints in little steps, then is torn off
    const p = Math.floor(Math.min(1, Math.max(0, (t - 14.5) / 1.9)) * 22) / 22, gone = ease((t - 19.1) / .3);
    s.till = { vis: t >= 14.5 && t < 19.4, p, y: Y.till - gone * 900, rot: -1 - gone * 9 };
    s.stamp = t >= 17.4 && t < 19.4 ? { a: back((t - 17.4) / .25) } : null;
    s.end = t >= 20.1 ? { a: ease((t - 20.1) / .5), y: Y.end + (1 - back((t - 20.1) / .5)) * 30 } : null;
    // the flower shot starts just before its first bloom opens
    const seq = t < 11.6 ? photos.flower : t < 12.5 ? photos.ask : photos.list, at = t < 11.6 ? 55 + Math.floor((t - 9.55) * FPS * 1.1) : 0;
    const name = seq[Math.min(seq.length - 1, Math.max(0, at))];
    if (s.photo.vis && name !== shown) { shown = name; s.shot = real(name); }
    await page.evaluate(async s => {
      const q = x => document.querySelector(x), show = (e, v) => e.style.visibility = v ? 'visible' : 'hidden';
      const f = q('#flyer'); show(f, s.flyer.vis); f.style.top = s.flyer.y + 'px'; f.style.transform = `translateX(${s.flyer.x}px) scale(${s.flyer.scale}) rotate(${s.flyer.rot}deg)`;
      if (s.flyer.found && !f.dataset.found) { f.dataset.found = 1; q('#flyer h1').innerHTML = 'FOUND<span>ONE EVENING.</span>'; q('#flyer p').innerHTML = 'Turned up in the grass, in good health. Four flowers beside it. <b>Duskgrass</b> grows on top of Windows.'; }
      const c = q('#scrap'); show(c, s.scrap.vis); c.style.top = s.scrap.y + 'px'; c.style.transform = `translateX(${s.scrap.x}px) rotate(${s.scrap.rot}deg)`;
      for (const x of [c, ...c.children]) if (x.id === 'hint' || x.classList?.contains('job')) x.style.visibility = s.scrap.vis ? '' : 'hidden';
      const n = q('#n1'); show(n, s.n1); if (s.n1) { n.textContent = s.n1.text; n.style.top = s.n1.y + 'px'; n.style.left = (s.tall ? (390 - n.offsetWidth) / 2 : -130 - n.offsetWidth / 2) + 'px'; n.style.transform = `rotate(${s.n1.rot}deg) scale(${s.n1.a})`; }
      const ph = q('#photo'); show(ph, s.photo.vis); ph.style.top = s.photo.y + 'px'; ph.style.transform = `rotate(${s.photo.rot}deg)`; q('#under').textContent = s.photo.under;
      if (s.shot) { q('#shot').src = s.shot; await q('#shot').decode(); }
      const till = q('#till'); till.style.visibility = s.till.vis ? 'visible' : 'hidden'; till.style.top = '0px'; till.style.transform = `translateY(${s.till.y - (1 - s.till.p) * (till.offsetHeight + s.Y.till)}px) rotate(${s.till.rot}deg)`;
      const st = q('#found'); st.style.opacity = s.stamp ? 1 : 0; st.style.top = (s.Y.till + 8) + 'px'; st.style.right = '2px'; st.style.transform = `rotate(12deg) scale(${s.stamp ? 2 - s.stamp.a : 1})`;
      const e = q('#end'); show(e, s.end); if (s.end) { e.style.top = s.end.y + 'px'; e.style.opacity = s.end.a; }
    }, s);
    // the marker, held and dragged through each job as a finger would
    for (let j = 0; j < CROSS.length; j++) {
      const [at, len] = CROSS[j];
      if (!drag && t >= at && t < at + len) {
        const r = await page.evaluate(j => { const e = document.querySelectorAll('.job')[j], x = document.createRange(); x.selectNodeContents(e); const a = x.getBoundingClientRect(); return { x0: a.left - 8, x1: a.right + 14, y: a.top + a.height * .56 }; }, j);
        drag = { j, at, len, ...r }; await page.mouse.move(r.x0, r.y); await page.mouse.down(); man.scratches.push([+t.toFixed(3), len]);
      }
    }
    if (drag) {
      const u = (t - drag.at) / drag.len, v = ease(u);
      await page.mouse.move(drag.x0 + (drag.x1 - drag.x0) * v, drag.y + Math.sin(v * 9 + drag.j) * 3.5 - v * 6, { steps: 2 });
      if (u >= 1 - 1 / (drag.len * FPS)) { await page.mouse.move(drag.x1, drag.y - 6); await page.mouse.up(); man.blooms.push(+(t + .05).toFixed(3)); drag = null; }
    }
    if (s.till.vis && s.till.p < 1 && i % 3 === 0) man.ticks.push(+t.toFixed(3));
    if (i === Math.round(17.45 * FPS)) man.thumps.push(17.45);
    if (i === Math.round(19.6 * FPS)) { man.thumps.push(19.6); man.blooms.push(20.2); await page.evaluate(() => window.field.gust()); }
    await page.clock.runFor(1000 / FPS);
    await page.evaluate(d => window.advance(d), 1 / FPS);
    if (!process.env.EVERY || i % +process.env.EVERY === 0) await page.screenshot({ path: path.join(out, String(i).padStart(4, '0') + '.jpg'), type: 'jpeg', quality: 92, timeout: 0 });
  }
  man.done = await page.evaluate(() => document.querySelectorAll('.job.done').length);
  fs.writeFileSync(path.join(work, 'story-' + shape + '.json'), JSON.stringify(man));
  await b.close();
  if (END >= 9 && man.done !== 4) { console.error('only ' + man.done + ' of 4 jobs crossed off'); process.exitCode = 1; }
})();
