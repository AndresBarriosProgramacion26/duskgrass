/* The window of the Office service, as a person uses it: open it, write, save, bring the file to this PC, close the window
   and open it again. It needs the real service, so TestReal in hosting runs it:
   DUSKGRASS_REAL_HOSTING=office DUSKGRASS_WINDOW=$PWD/test/officereal.js go test ./hosting -run Real -v */
const { chromium } = require('playwright'), fs = require('fs');
const [url, password, folder] = process.argv.slice(2), words = 'Written in LibreOffice on the server, seen from Duskgrass.';
(async () => {
  const b = await chromium.launch();
  const window_ = async () => {
    const c = await b.newContext({ viewport: { width: 1280, height: 800 }, acceptDownloads: true, httpCredentials: { username: 'duskgrass', password } });
    const p = await c.newPage(); await p.goto(url); await p.waitForTimeout(20000); return p;
  };
  let p = await window_();
  await p.mouse.click(640, 186); await p.keyboard.press('Escape'); await p.waitForTimeout(3000);   // the first start's welcome, wherever it lands
  await p.mouse.click(600, 400); await p.keyboard.type(words, { delay: 40 }); await p.keyboard.press('Control+s'); await p.waitForTimeout(5000);
  await p.keyboard.type('proof'); await p.keyboard.press('Enter'); await p.waitForTimeout(5000);
  if (!fs.existsSync(folder + '/proof.odt')) { await p.screenshot({ path: process.env.SHOT || folder + '/../again.png' }); throw new Error('not saved'); }
  console.log('saved on the server');
  await p.mouse.click(7, 400); await p.waitForTimeout(1500);
  await p.getByText(/^files$/i).first().click(); await p.getByText(/download files/i).first().click(); await p.waitForTimeout(3000);
  await p.screenshot({ path: folder + '/../files.png' });
  const got = p.waitForEvent('download');
  await p.mouse.click(1022, 333);   // the download mark on the first file's line
  const d = await got, to = folder + '/../brought-back.odt'; await d.saveAs(to);
  if (!fs.readFileSync(to).equals(fs.readFileSync(folder + '/proof.odt'))) throw new Error('the file that came back is another');
  console.log('brought to this PC, the same file');
  await p.context().close();
  p = await window_();
  await p.screenshot({ path: process.env.SHOT || folder + '/../again.png' });
  console.log('closed and opened again');
  await b.close();
})().catch(e => { console.error(e.message); process.exit(1); });
