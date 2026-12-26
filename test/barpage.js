// Helper of bar.ps1: asks the bar's own page what it shows.
const fs = require('fs'), path = require('path');
setTimeout(() => { console.log('page: no answer'); process.exit(); }, 12000);
(async () => {
  const l = (await (await fetch('http://127.0.0.1:9377/json')).json()).filter(x => x.type === 'page'); console.log('pages:', l.map(x => new URL(x.url).pathname).join(' '));
  const t = l.find(x => /bar\.html/.test(x.url)); if (!t) return;
  const ws = new WebSocket(t.webSocketDebuggerUrl); await new Promise(r => ws.onopen = r); let n = 0; const w = {}; ws.onmessage = m => { const d = JSON.parse(m.data); w[d.id]?.(d.result); };
  const send = (method, params) => new Promise(r => { w[++n] = r; ws.send(JSON.stringify({ id: n, method, params })); });
  const r = await send('Runtime.evaluate', { returnByValue: true, expression: `({ hidden: document.hidden, size: innerWidth + 'x' + innerHeight, entries: document.querySelectorAll('#open button').length, time: document.querySelector('#time')?.textContent, sound: document.querySelector('#sound')?.textContent })` });
  console.log('bar page:', JSON.stringify(r.result?.value));
  const p = await send('Page.captureScreenshot', { format: 'png' }); if (p?.data) fs.writeFileSync(path.join(__dirname, 'on-pc-bar-page.png'), Buffer.from(p.data, 'base64')); console.log('page picture:', !!p?.data);
})().catch(e => console.log('page: ' + e)).finally(() => process.exit());
