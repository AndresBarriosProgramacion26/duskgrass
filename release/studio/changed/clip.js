// Puts the 60 second "what changed" clip together from the pages capture.py took. node release/studio/changed/clip.js <work> wide|tall
const { chromium } = require('playwright'), fs = require('fs'), path = require('path');
const [work, shape] = process.argv.slice(2), tall = shape === 'tall', FPS = 30, SECS = 60;
const view = tall ? { width: 540, height: 960 } : { width: 1280, height: 720 }, dpr = tall ? 2 : 1.5;
const out = path.join(work, 'clip-' + shape); fs.mkdirSync(out, { recursive: true });
const R = JSON.parse(fs.readFileSync(path.join(work, 'rects.json')));
const NARROW = ['list', 'open', 'ask', 'done'], sub = n => tall && NARROW.includes(n) ? 'tall' : '';
const img = n => 'data:image/jpeg;base64,' + fs.readFileSync(path.join(work, sub(n), n + '.jpg')).toString('base64');
if (tall) { const T = JSON.parse(fs.readFileSync(path.join(work, 'tall', 'rects.json'))); for (const n of ['row', 'put', 'yes']) R[n] = T[n]; }
const clamp = x => Math.min(1, Math.max(0, x)), ease = x => (x = clamp(x)) * x * (3 - 2 * x), back = x => { x = clamp(x); return 1 + 2.7 * (x - 1) ** 3 + 1.7 * (x - 1) ** 2; };
const mix = (a, b, u) => a.map((v, i) => v + (b[i] - v) * u);
const centre = n => [R[n][0] + R[n][2] * .5, R[n][1] + R[n][3] * .55];
// the part of the 1280x720 page that is shown: x, y, width (the height follows the frame)
const C = tall ? { home: [360, 40, 560], pc: [770, 190, 460], list: [256, 212, 336], driver: [262, 250, 322], open: [256, 212, 336], ask: [14, 40, 612], done: [150, 222, 440] }
  : { home: [0, 0, 1280], pc: [0, 0, 1280], list: [236, 190, 730], driver: [252, 205, 710], open: [236, 190, 730], ask: [270, 170, 740], done: [166, 190, 900] };
const F = tall ? { x: 10, y: 130, w: 520, h: 600 } : { x: 120, y: 24, w: 1040, h: 540 };
// from, state, camera
const SHOTS = [[7, 'home', C.home], [13, 'pc', C.pc], [18, 'list', C.list], [27.5, 'list', C.driver], [32, 'list', C.list], [36, 'open', C.open], [40.5, 'ask', C.ask], [46, 'done', C.done], [53.5, null]];
const NOTES = [[7.4, 13, 'Duskgrass runs on top of Windows.\nOpen This PC.'], [13.4, 18, 'Then, Go back.'], [18.4, 22.8, 'Settings, start-up, drivers,\nthe printer, DNS.'],
  [22.8, 27.5, 'From what, to what,\nand between which times.'], [27.9, 32, 'Where it can’t do it for you,\nit says where to go.'], [32.3, 36, 'Where Windows allows it, it can.'], [36.3, 40.5, 'Put it back.'], [40.9, 46, 'It asks first.'], [46.6, 53.5, 'Back.\nAnd it notes that it did.']];
// where the pointer goes: arrives at, x, y on the page, and whether it presses
const POINT = [[7.2, 1100, 640], [11.6, ...centre('area'), 1], [13.2, ...centre('area')], [16.8, ...centre('goback'), 1], [18.5, ...centre('goback')], [21, 1060, 600], [33, 1060, 600], [35.4, R.row[0] + 250, R.row[1] + 22, 1], [36.6, R.row[0] + 250, R.row[1] + 22],
  [39.8, ...centre('put'), 1], [41.5, ...centre('put')], [45.3, ...centre('yes'), 1], [46.5, ...centre('yes')], [48.5, 1100, 560]];
const man = { secs: SECS, cuts: [0, 7, 13, 18, 32, 40.5, 46, 53.5], ticks: [], blooms: [46.3], scratches: [], thumps: [.3, 3.2, 53.6] };

(async () => {
  const b = await chromium.launch({ args: ['--use-gl=swiftshader', '--enable-unsafe-swiftshader', '--ignore-gpu-blocklist'] });
  const ctx = await b.newContext({ viewport: view, deviceScaleFactor: dpr });
  const fonts = path.join(__dirname, '../story/fonts');
  const face = (name, file, weight = 400) => `@font-face{font-family:"${name}";font-weight:${weight};src:url(data:font/woff2;base64,${fs.readFileSync(path.join(fonts, file + '.woff2')).toString('base64')})}`;
  const faces = face('Anton', 'anton') + face('Courier Prime', 'courierprime') + face('Courier Prime', 'courierprime-bold', 700);
  // the red grass behind the paper: the opening page with its paper taken away
  const g = await ctx.newPage(); await g.clock.install({ time: new Date('2026-12-23T18:00:00') });
  await g.route('https://fonts.googleapis.com/**', r => r.fulfill({ contentType: 'text/css', body: faces }));
  await g.goto('file://' + path.join(__dirname, '../story/opening.html') + '?step'); await g.addStyleTag({ content: '#desk{display:none!important} .said{display:none!important}' });
  await g.evaluate(() => window.advance(3)); await g.clock.runFor(1000); await g.evaluate(() => window.advance(.1));
  const grass = 'data:image/jpeg;base64,' + (await g.screenshot({ type: 'jpeg', quality: 92, timeout: 0 })).toString('base64'); await g.close();

  const page = await ctx.newPage(); page.on('pageerror', e => { console.error('page: ' + e.message); process.exitCode = 1; });
  await page.setContent(`<style>${faces}
    body{margin:0;width:${view.width}px;height:${view.height}px;overflow:hidden;background:#12060a}
    div{box-sizing:border-box} #bg{position:absolute;inset:0;width:100%;height:100%}
    #frame{position:absolute;left:${F.x - 8}px;top:${F.y - 8}px;width:${F.w + 16}px;height:${F.h + 16}px;background:#eceae4;padding:8px;box-shadow:0 18px 36px rgba(0,0,0,.6)}
    #view{position:relative;width:${F.w}px;height:${F.h}px;overflow:hidden;background:#12060a} #ui,#old{position:absolute;left:0;top:0;width:1280px;height:720px;transform-origin:0 0}
    #cur{position:absolute;left:0;top:0;width:26px;height:36px;z-index:3} #ring{position:absolute;border:3px solid #f4f2ea;border-radius:50%;z-index:2}
    .paper{position:absolute;background:#f4f2ea;color:#171314;box-shadow:0 10px 22px rgba(0,0,0,.55);text-align:center}
    #note{font:700 ${tall ? 25 : 27}px/1.3 "Courier Prime",monospace;padding:12px 22px;white-space:pre;z-index:4}
    .big{width:${tall ? 470 : 860}px;left:${tall ? 35 : 210}px;font:400 ${tall ? 56 : 68}px/1.12 Anton,sans-serif;padding:26px 24px;text-transform:uppercase}
    #q1{top:${tall ? 250 : 130}px} #q2{top:${tall ? 560 : 390}px;font:700 ${tall ? 30 : 36}px/1.4 "Courier Prime",monospace;text-transform:none}
    #end{position:absolute;left:0;right:0;top:${tall ? 190 : 80}px;text-align:center;color:#f4ecef}
    #end .patch{display:inline-block;background:#12060a;padding:16px 44px 18px} #end b{display:block;font:400 ${tall ? 66 : 92}px/1.1 Anton,sans-serif;letter-spacing:.04em} #end span{display:block;font:700 19px/1.6 "Courier Prime",monospace}
    #say{position:relative;display:inline-block;margin-top:28px;width:${tall ? 470 : 820}px;font:400 ${tall ? 40 : 52}px/1.15 Anton,sans-serif;text-transform:uppercase;padding:22px 20px}
    #fine{display:inline-block;margin-top:28px;background:#12060a;padding:10px 20px;font:400 ${tall ? 15 : 18}px/1.5 "Courier Prime",monospace;white-space:pre}
    </style><img id="bg" src="${grass}">
    <div id="frame"><div id="view"><img id="old"><img id="ui"><div id="ring"></div>
      <svg id="cur" viewBox="0 0 26 36"><path d="M2 2V29L9 23L14 34L19 32L14 21H23Z" fill="#f4f2ea" stroke="#171314" stroke-width="2.4" stroke-linejoin="round"/></svg></div></div>
    <div class="paper" id="note"></div>
    <div class="paper big" id="q1">Something on your PC is different.</div><div class="paper big" id="q2">And you don’t know what.</div>
    <div id="end"><div class="patch"><b>DUSKGRASS</b><span>for Windows · early beta<br>free and open source</span></div><br><div class="paper" id="say">See what changed on your PC, and put it back.</div><br>
      <div id="fine">Made-up data. It starts noting the day you install it,\nand it can miss changes.</div></div>`);
  await page.evaluate(() => document.fonts.ready);
  const images = Object.fromEntries(['home', 'pc', 'list', 'open', 'ask', 'done'].map(n => [n, img(n)]));
  await page.evaluate(async m => { window.I = m; await Promise.all(Object.values(m).map(src => { const i = new Image(); i.src = src; return i.decode(); })); }, images);

  const pointer = t => { if (tall && t >= 18 && t < 33) return [545, 575]; let i = 0; while (i < POINT.length - 1 && POINT[i + 1][0] <= t) i++; const a = POINT[i], n = POINT[i + 1]; if (!n) return [a[1], a[2]]; const from = Math.max(a[0], n[0] - 1.3); return mix([a[1], a[2]], [n[1], n[2]], ease((t - from) / (n[0] - from))); };
  for (let i = 0; i < SECS * FPS; i++) {
    const t = i / FPS; if (process.env.EVERY && i % +process.env.EVERY) continue;
    let k = -1; while (k < SHOTS.length - 1 && SHOTS[k + 1][0] <= t) k++;
    const shot = SHOTS[k], prev = SHOTS[k - 1];
    let ui = null;
    if (shot && shot[1]) {
      const from = prev ? prev[2] : shot[2], move = ease((t - shot[0]) / .7), cam = mix(from, shot[2], prev && prev[1] === shot[1] ? move : ease((t - shot[0]) / .45));
      const push = 1 - .025 * clamp((t - shot[0]) / 6), w = cam[2] * push, h = w * F.h / F.w, x = cam[0] + (cam[2] - w) / 2, y = cam[1] + (cam[2] - w) * F.h / F.w / 2;
      const press = POINT.find(p => p[3] && t >= p[0] && t < p[0] + .4);
      ui = { narrow: tall ? NARROW : [], state: shot[1], old: prev && !(tall && NARROW.includes(prev[1]) !== NARROW.includes(shot[1])) ? prev[1] : null, fade: clamp((t - shot[0]) / .25), s: F.w / w, x, y, p: pointer(t), press: press ? { x: press[1], y: press[2], u: (t - press[0]) / .4 } : null };
    }
    const note = NOTES.find(n => t >= n[0] && t < n[1]);
    await page.evaluate(s => {
      const q = x => document.querySelector(x), show = (e, v) => e.style.visibility = v ? 'visible' : 'hidden';
      show(q('#frame'), s.ui); show(q('#cur'), s.ui); if (!s.ui) { show(q('#ui'), false); show(q('#old'), false); } show(q('#ring'), s.ui?.press);
      if (s.ui) {
        const u = s.ui, at = (x, y) => [(x - u.x) * u.s, (y - u.y) * u.s];
        for (const [el, state] of [[q('#ui'), u.state], [q('#old'), u.old]]) { show(el, state); if (!state) continue; if (el.dataset.s !== state) { el.dataset.s = state; el.src = window.I[state]; el.style.width = (s.ui.narrow.includes(state) ? 640 : 1280) + 'px'; el.style.height = (s.ui.narrow.includes(state) ? 738 : 720) + 'px'; } el.style.transform = `translate(${-u.x * u.s}px,${-u.y * u.s}px) scale(${u.s})`; }
        q('#ui').style.opacity = u.fade;
        const [cx, cy] = at(...u.p); q('#cur').style.transform = `translate(${cx}px,${cy}px)`;
        if (u.press) { const [rx, ry] = at(u.press.x, u.press.y), d = 14 + 46 * u.press.u; Object.assign(q('#ring').style, { left: rx - d / 2 + 'px', top: ry - d / 2 + 'px', width: d + 'px', height: d + 'px', opacity: 1 - u.press.u }); }
      }
      const n = q('#note'); show(n, s.note); if (s.note) { n.textContent = s.note.text; n.style.top = s.note.y + 'px'; n.style.left = (s.width - n.offsetWidth) / 2 + 'px'; n.style.transform = `rotate(${s.note.rot}deg) scale(${s.note.a})`; }
      for (const [id, v] of [['#q1', s.q1], ['#q2', s.q2]]) { const e = q(id); show(e, v !== null); if (v !== null) e.style.transform = `rotate(${id === '#q1' ? -1.3 : 1.2}deg) scale(${v})`; }
      const e = q('#end'); show(e, s.end !== null); if (s.end !== null) { e.style.opacity = s.end; q('#say').style.transform = 'rotate(-1deg)'; }
    }, { ui, width: view.width, note: note ? { text: note[2], y: tall ? 770 : 604, a: back((t - note[0]) / .25), rot: NOTES.indexOf(note) % 2 ? 1 : -1.2 } : null,
      q1: t < 7 ? back((t - .2) / .3) : null, q2: t >= 3.1 && t < 7 ? back((t - 3.1) / .3) : null, end: t >= 53.5 ? ease((t - 53.5) / .5) : null });
    await page.screenshot({ path: path.join(out, String(i).padStart(4, '0') + '.jpg'), type: 'jpeg', quality: 92, timeout: 0 });
  }
  fs.writeFileSync(path.join(work, 'clip-' + shape + '.json'), JSON.stringify(man));
  await b.close();
})();
