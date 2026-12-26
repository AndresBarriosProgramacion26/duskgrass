// Tries the limits on an outside AI against a running Duskgrass, as that AI. A person, or whoever drives the screen, answers
// the questions as each line says. node test/limits-lab.js <full path of Duskgrass.exe> [program to open, Notepad if none]
const { spawn } = require('child_process');
const [exe, program = 'Notepad'] = process.argv.slice(2), ai = spawn(exe, ['--mcp=Lab AI'], { stdio: ['pipe', 'pipe', 'inherit'] });
let buffer = '', id = 0, bad = 0; const waiting = new Map();
ai.stdout.on('data', d => { buffer += d; const lines = buffer.split('\n'); buffer = lines.pop(); for (const l of lines) { let m; try { m = JSON.parse(l); } catch { continue; } waiting.get(m.id)?.(m); waiting.delete(m.id); } });
ai.on('exit', () => { console.log('WRONG the connection ended'); process.exit(1); });
const write = m => ai.stdin.write(JSON.stringify({ jsonrpc: '2.0', ...m }) + '\n');
const ask = (method, params) => new Promise(done => { waiting.set(++id, done); write({ id, method, params }); });
const call = async (name, arg) => { const r = (await ask('tools/call', { name, arguments: arg === undefined ? {} : { name: arg } })).result; return { ok: !!r && !r.isError, said: (r?.content || []).map(c => c.text).join(' | ') }; };
const check = (what, ok, said = '') => { if (!ok) bad++; console.log((ok ? 'ok    ' : 'WRONG ') + what + (ok ? '' : ': ' + said)); };
(async () => {
  const hello = await ask('initialize', { protocolVersion: '2025-06-18', capabilities: {}, clientInfo: { name: 'lab', version: '1' } }); write({ method: 'notifications/initialized' });
  check('it is told that a yes is for one thing', /not permission/.test(hello.result?.instructions || ''), hello.result?.instructions);
  console.log('>> PRESS "Let it in"'); let r = await call('names'); check('let in', r.ok, r.said);
  for (let i = 0; i < 5; i++) r = await call('app', program);
  check('five of the same go through', r.ok, r.said);
  r = await call('app', program); check('the sixth is refused as a loop', !r.ok && /too many times/.test(r.said), r.said);
  console.log('>> PRESS "Leave it" (never the yes: it restarts the PC)'); r = await call('restart'); check('a no does nothing', !r.ok && /did not say yes/.test(r.said), r.said);
  r = await call('restart'); check('and is not asked again', !r.ok && /said no to this/.test(r.said), r.said);
  console.log('>> OPEN Settings > AI access and PRESS Stop beside Lab AI (two minutes)');
  for (let i = 0; i < 24; i++) { r = await call('names'); if (!r.ok) break; await new Promise(go => setTimeout(go, 5000)); }
  check('Stop ends it', !r.ok && /stopped this AI/.test(r.said), r.said);
  console.log('>> That page should list these calls. Then change one letter in data\\ai.log, open the page again: it should say the list was changed');
  console.log(bad ? bad + ' wrong' : 'all right'); ai.removeAllListeners('exit'); ai.stdin.end(); ai.kill(); process.exit(bad ? 1 : 0);
})();
