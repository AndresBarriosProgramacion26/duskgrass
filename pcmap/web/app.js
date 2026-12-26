'use strict';
const $ = id => document.getElementById(id);
// Builds an element. Text is always set as text, so a program's or file's name can never become markup.
function el(tag, props, ...kids) {
  const e = document.createElement(tag);
  for (const k in props) k in e ? e[k] = props[k] : e.setAttribute(k, props[k]);
  for (const k of kids) if (k != null && k !== false) e.append(k);
  return e;
}
const clamp = (v, a, b) => Math.max(a, Math.min(b, v));
const size = b => b >= 1e12 ? (b / 1099511627776).toFixed(1) + ' TB' : b >= 1023e6 ? (b / 1073741824).toFixed(b > 1e11 ? 0 : 1) + ' GB' : b >= 1e6 ? Math.round(b / 1048576) + ' MB' : b >= 1024 ? Math.round(b / 1024) + ' KB' : Math.round(b) + ' B';
const rate = b => size(b) + '/s';
const pct = v => (v >= 10 || v < .05 ? Math.round(v) : v.toFixed(1)) + '%';
const time = ms => new Date(ms).toLocaleTimeString([], { hour: 'numeric', minute: '2-digit' });
const plural = (n, w) => n + ' ' + w + (n === 1 ? '' : 's');

/* ---------- the map: six planes on three levels, and a strip for the modes ---------- */
const PLANES = {
  apps: { name: 'Apps', x: 0, y: 0, w: 1040, h: 640, z: 2 },
  world: { name: 'World', x: 1130, y: 0, w: 430, h: 640, z: 2 },
  windows: { name: 'Windows', x: 0, y: 0, w: 1040, h: 640, z: 1 },
  files: { name: 'Files', x: 1130, y: 0, w: 430, h: 640, z: 1 },
  hardware: { name: 'Hardware', x: 0, y: 0, w: 1040, h: 640, z: 0 },
  devices: { name: 'Devices', x: 1130, y: 0, w: 430, h: 640, z: 0 },
  modes: { name: 'Modes', x: 0, y: -290, w: 1040, h: 220, z: 2 },
};
const LIFT = 420;
let slow = null, fast = null, nodes = new Map(), links = [], hist = {}, moves = [];
let sel = null, hover = null, focus = null, listing = false, motion = !matchMedia('(prefers-reduced-motion: reduce)').matches;
try { if (localStorage.motion) motion = localStorage.motion === '1'; } catch {}

// Nodes keep their place for as long as the window is open, so the map can be learned.
const slots = {};
function place(area, ids, box, ratio = 1.5) {
  const s = slots[area] ||= { at: new Map(), n: 0 };
  const live = new Set(ids);
  for (const id of s.at.keys()) if (!live.has(id)) s.at.delete(id);
  if (ids.length > s.n) {
    s.n = Math.ceil(ids.length * 1.1); s.at.clear();
    s.cols = Math.max(1, Math.round(Math.sqrt(s.n * box.w / box.h / ratio)));
  }
  const used = new Set(s.at.values()); let k = 0;
  for (const id of ids) if (!s.at.has(id)) { while (used.has(k)) k++; used.add(k); s.at.set(id, k); }
  const rows = Math.ceil(s.n / s.cols);
  return id => { const i = s.at.get(id), r = Math.floor(i / s.cols); return [box.x + (i % s.cols + .5 + (r % 2 ? .18 : -.18)) * box.w / s.cols, box.y + box.h - (r + .5) * box.h / rows]; };
}

function build() {
  const old = nodes; nodes = new Map(); links = [];
  const m = slow.machine;
  const add = (id, plane, name, x, y, r, o = {}) => {
    const p = PLANES[plane], was = old.get(id), n = { id, plane, name, x: p.x + x, y: p.y + y, z: p.z, r, load: 0, pri: r, ...o };
    n.born = was ? was.born : old.size ? performance.now() : 0;
    n.shown = was ? was.shown : r;
    nodes.set(id, n); return n;
  };
  const link = (a, b, text, level = 0, always = level > 0) => { if (a !== b && nodes.has(a) && nodes.has(b)) links.push({ a, b, text, level: clamp(level, 0, 1), always }); };

  /* hardware */
  const g = fast.gpu, mem = fast.mem;
  add('cpu', 'hardware', short(m.cpu) || 'Processor', 330, 330, 34, { kind: 'Processor', load: fast.cpu / 100, value: pct(fast.cpu), pri: 99 });
  const cores = coreList(); 
  cores.forEach((c, i) => { const a = -Math.PI / 2 + i * 2 * Math.PI / cores.length; add('core:' + i, 'hardware', c.eff ? 'E' + (c.n + 1) : 'P' + (c.n + 1), 330 + Math.cos(a) * 118, 330 + Math.sin(a) * 118, c.eff ? 7 : 10, { kind: c.eff ? 'Efficiency core' : 'Performance core', load: c.load / 100, value: pct(c.load), pri: 3 }); });
  add('memory', 'hardware', 'Memory', 330, 545, 27, { kind: 'Memory', load: mem.used / mem.total, value: size(mem.used) + ' of ' + size(mem.total), pri: 90, steady: true });
  add('board', 'hardware', m.board || 'Motherboard', 560, 110, 17, { kind: 'Motherboard', pri: 40 });
  if (g) add('gpu', 'hardware', short(g.name), 640, 330, 32, { kind: 'Graphics card', load: g.load / 100, value: pct(g.load), pri: 98 });
  m.gpus && m.gpus.filter(x => !g || x !== g.name).forEach((x, i) => add('igpu:' + i, 'hardware', short(x), 800 + i * 90, 210, 12, { kind: 'Built-in graphics', pri: 30 }));
  fast.disks.forEach((d, i) => add('disk:' + d.n, 'hardware', d.name || 'Disk ' + d.n, 930, 300 + i * 125, 20, { kind: d.bus === 'USB' ? 'External disk' : 'Disk', d, load: Math.min(1, (d.read + d.write) / 3e8), value: rate(d.read + d.write), pri: 70 }));
  fast.nets.forEach((n, i) => add('net:' + n.id, 'hardware', n.name, 560 + i % 4 * 120, 565 - Math.floor(i / 4) * 60, n.up ? 13 : 7, { kind: 'Network adapter', n, dim: !n.up, load: Math.min(1, (n.in + n.out) / 1.2e7), value: n.up ? rate(n.in + n.out) : 'Not connected', pri: n.up ? 50 : 6 }));
  add('usb', 'hardware', 'USB', 815, 80, 13, { kind: 'USB ports', pri: 35 });
  add('bluetooth', 'hardware', 'Bluetooth', 930, 130, 10, { kind: 'Bluetooth radio', pri: 20 });
  cores.forEach((c, i) => link('cpu', 'core:' + i, 'Core', c.load / 160, true));
  for (const x of ['cpu', 'usb']) link('board', x, 'On the board', 0, true);
  link('cpu', 'memory', 'Memory bus', 0, true); link('cpu', 'gpu', 'PCI Express', 0, true);

  /* devices */
  const kinds = { display: 'Display', audio: 'Sound', camera: 'Camera', keyboard: 'Keyboard', mouse: 'Mouse', storage: 'Storage', printer: 'Printer', other: 'Device' };
  const at = place('devices', slow.devices.map(d => d.id), { x: 40, y: 50, w: 350, h: 550 }, 1.1);
  const kindIds = {};
  for (const d of slow.devices) {
    const id = 'dev:' + d.id, main = d.kind !== 'other';
    add(id, 'devices', d.name, ...at(d.id), main ? 15 : 9, { kind: kinds[d.kind], dev: d, dim: d.off || d.disabled, warn: d.problem, pri: main ? 60 : 15 });
    (kindIds[d.kind] ||= []).push(id);
    if (d.bus === 'USB') link(id, 'usb', 'Plugged into', 0, true);
    if (d.bus === 'Bluetooth') link(id, 'bluetooth', 'Paired with', 0, true);
    if (d.kind === 'display') link(id, 'gpu', 'Driven by', g ? g.load / 200 : 0, true);
    if (d.kind === 'storage') fast.disks.filter(x => x.bus === 'USB' && similar(x.name, d.name)).forEach(x => link(id, 'disk:' + x.n, 'Same drive', 0, true));
  }

  /* files */
  const later = [], vols = slow.volumes, step = 540 / Math.max(1, vols.length);
  vols.forEach((v, i) => {
    const id = 'vol:' + v.letter, y = 590 - step * (i + .5) + 10, used = v.size ? 1 - v.free / v.size : 0;
    add(id, 'files', (v.label || (v.remote ? 'Network drive' : 'Drive')) + ' (' + v.letter + ':)', 76, y, v.size ? clamp(9 + Math.sqrt(v.size / 1e12) * 13, 10, 25) : 10, { kind: 'Drive', v, load: used > .92 ? used : 0, value: v.size ? size(v.free) + ' free' : '', pri: 80, dim: v.stale });
    link(id, 'disk:' + v.disk, 'Stored on', 0, true);
    if (v.remote) { const cloud = /google|onedrive|dropbox/i.test(v.label); for (const x of cloud ? ['googledrivefs', 'onedrive', 'dropbox'] : ['rclone', 'sshfs']) if (fast.apps.some(q => q.id === x)) later.push([id, 'app:' + x, 'Kept in step by']); }
    const kids = v.folders.map(f => ({ id: 'dir:' + v.letter + ':\\' + f, name: f, kind: 'Folder', path: v.letter + ':\\' + f }))
      .concat(slow.library.filter(x => x.path[0].toUpperCase() === v.letter).map(x => ({ id: 'item:' + x.name, name: x.name, kind: x.kind === 'game' ? 'Game' : 'AI model', path: x.path, size: x.size })));
    const pos = place('vol' + v.letter, kids.map(k => k.id), { x: 128, y: y - step * .44, w: 285, h: step * .88 }, 1.3);
    for (const k of kids) { add(k.id, 'files', k.name, ...pos(k.id), k.size ? clamp(4 + Math.sqrt(k.size / 1e9) * .9, 5, 15) : 3.5, { ...k, value: k.size ? size(k.size) : '', pri: k.size ? 25 : 2 }); link(k.id, id, 'On', 0, true); }
  });

  /* apps and Windows */
  const big = (a, b) => b.mem - a.mem, by = k => fast.apps.filter(a => a.kind === k).sort(big), wa = by('app'), ba = by('background'), sys = by('windows');
  const pa = place('app', wa.map(a => a.id), { x: 60, y: 345, w: 920, h: 255 }), pb = place('bg', ba.map(a => a.id), { x: 60, y: 45, w: 920, h: 270 }), ps = place('sys', sys.map(a => a.id), { x: 590, y: 40, w: 425, h: 560 }, 1.5);
  const services = {}; for (const s of slow.services) (services[s.app] ||= []).push(s.name);
  for (const a of fast.apps) {
    const id = 'app:' + a.id, w = a.kind === 'windows', p = (w ? ps : a.kind === 'app' ? pa : pb)(a.id), mb = a.mem / 1048576;
    add(id, w ? 'windows' : 'apps', a.id === 'svchost' ? 'Windows services' : a.title, ...p, clamp(3 + Math.sqrt(mb) * .33, 3.5, 25), { kind: w ? 'Part of Windows' : a.kind === 'app' ? 'App with a window' : 'Background app', a, svc: services[a.id] || [], load: Math.max(a.cpu / 25, a.gpu / 100), value: size(a.mem), lead: a.focus, pri: (a.kind === 'app' ? 45 : 8) + Math.sqrt(mb) + (a.focus ? 50 : 0) });
    keep(id, a.cpu, a.mem);
  }
  const ps2 = place('set', slow.settings.map(s => s.id), { x: 30, y: 40, w: 520, h: 560 }, 1.9);
  for (const s of slow.settings) add('set:' + s.id, 'windows', s.name, ...ps2(s.id), 5, { kind: s.group + ' setting', s, value: s.value, pri: 12, dim: s.value === 'Off' });

  /* world */
  const to = { internet: ['Internet', 215, 170, 26], tailnet: ['Tailscale network', 125, 400, 18], lan: ['Home network', 310, 400, 15] };
  const count = {}; for (const c of fast.conns) count[c.to] = (count[c.to] || 0) + c.n;
  for (const k in to) add('w:' + k, 'world', to[k][0], ...to[k].slice(1), { kind: 'Outside this PC', value: count[k] ? plural(count[k], 'connection') : 'Nothing connected', pri: 85, dim: !count[k] && k !== 'tailnet' });
  const vps = vols.filter(v => v.remote && /vps/i.test(v.label)), remote = fast.conns.filter(c => c.to === 'tailnet' && /^(ssh|rclone|sshfs)$/.test(c.app));
  if (vps.length || remote.length) add('w:vps', 'world', 'VPS', 125, 545, 19, { kind: 'Your server', value: remote.length ? 'Connected' : vps.some(v => !v.stale) ? 'Drive ready' : 'Not connected', dim: !remote.length && !vps.some(v => !v.stale), pri: 86 });

  /* modes, and what they steer */
  const x = slow.extra, playing = fast.apps.some(a => a.id === 'lively'), models = x.ai && x.ai.loaded || [];
  x.modes.forEach((q, i) => add('mode:' + q.name, 'modes', q.name, 75 + i * 112, 158, q.on ? 20 : 15, { kind: q.on ? 'Mode, on now' : 'Mode', mode: q, value: q.on ? 'On now' : '', lead: q.on, pri: q.on ? 96 : 75 }));
  x.desktops.forEach((d, i) => add('desk:' + d.name, 'modes', d.name + ' desktop', 130 + i * 170, 38, 8, { kind: 'Virtual desktop', value: d.on ? 'In front' : '', lead: d.on, pri: 22 }));
  if (x.eq) add('eq', 'modes', 'Headphone EQ', 690, 72, 18, { kind: 'Sound shaping', eq: x.eq, value: cap(x.eq.preset), pri: 84 });
  if (x.wallpaper) add('wall', 'modes', 'Live wallpaper', 815, 72, 16, { kind: 'Wallpaper that reacts to sound', value: x.wallpaper + (playing ? '' : ', not running'), dim: !playing, pri: 83 });
  if (x.ai && (x.ai.up || slow.library.some(i => i.kind === 'model'))) add('ai', 'modes', 'Local AI', 945, 72, 18, { kind: 'AI that runs on this PC', ai: x.ai, value: models.length ? models[0].name + ' loaded' : x.ai.up ? 'Ready' : 'Not running', dim: !x.ai.up, load: models.length ? (fast.apps.find(a => a.id === 'ollama') || { gpu: 0 }).gpu / 100 : 0, pri: 84 });

  /* what is using what, right now */
  for (const l of later) link(...l, 0, true);
  for (const v of vols) if (v.remote) link('vol:' + v.letter, /google|onedrive|dropbox/i.test(v.label) ? 'w:internet' : vps.includes(v) ? 'w:vps' : 'w:tailnet', vps.includes(v) ? 'Files on' : 'Reached through', 0, true);
  link('w:vps', 'w:tailnet', 'Reached through', remote.length ? .15 : 0, true);
  for (const c of remote) link('app:' + c.app, 'w:vps', c.app === 'ssh' ? 'Remote session on' : 'Files from', .2);
  for (const a of fast.apps) {
    const id = 'app:' + a.id;
    link(id, 'cpu', 'Uses ' + pct(a.cpu) + ' of the processor', a.cpu >= .4 ? .12 + a.cpu / 30 : 0);
    link(id, 'memory', 'Holds ' + size(a.mem), a.mem / mem.total * 2, a.mem > mem.total * .03);
    if (a.gpu > 0 || a.gmem > 0) link(id, 'gpu', 'Uses ' + pct(a.gpu) + (a.gmem > 1e6 ? ', holds ' + size(a.gmem) : ''), a.gpu / 60, a.gpu >= .5);
    if (a.parent) link(id, 'app:' + a.parent, 'Started by');
    if (a.path) link(id, 'vol:' + a.path[0].toUpperCase(), 'Program is on', a.io / 5e7, a.io > 1e6);
  }
  for (const c of fast.conns) {
    const near = c.to.startsWith('app:');
    link('app:' + c.app, near ? c.to : 'w:' + c.to, plural(c.n, 'connection'), .12 + Math.min(.5, c.n / 40));
    if (c.via && !near) { link('app:' + c.app, 'net:' + c.via, 'Connects through'); if (!links.some(l => l.a === 'net:' + c.via && l.b === 'w:' + c.to)) { const n = nodes.get('net:' + c.via); link('net:' + c.via, 'w:' + c.to, 'Carries traffic to', n ? .15 + n.load : .1); } }
  }
  const lead = fast.apps.find(a => a.focus), dev = (k, name) => slow.devices.filter(d => d.kind === k && (!name || d.name && similar(name, d.name) || d.parts.some(p => p.includes(name)))).map(d => 'dev:' + d.id);
  if (lead) { for (const k of ['keyboard', 'mouse']) for (const d of dev(k)) link(d, 'app:' + lead.id, 'Controls', 0, true); for (const d of dev('display')) link('app:' + lead.id, d, 'In front on', .1); }
  for (const a of fast.audio.play) for (const d of dev('audio', fast.audio.out)) link('app:' + a, d, 'Playing sound to', .3 + fast.audio.peak);
  for (const a of fast.audio.listen) for (const d of dev('audio', fast.audio.in)) link(d, 'app:' + a, 'Microphone used by', .4);
  for (const s of slow.settings) for (const t of s.links || []) for (const id of nodes.has(t) || t.startsWith('app:') ? [t] : kindIds[t] || []) link('set:' + s.id, id, 'Affects');
  for (const s of slow.startup) if (s.app && nodes.has('app:' + s.app)) nodes.get('app:' + s.app).startup = s.on;
  for (const x of slow.library) for (const a of fast.apps) if (a.path && a.path.toLowerCase().startsWith(x.path.toLowerCase() + '\\') && x.kind === 'game') link('app:' + a.id, 'item:' + x.name, 'Running from', .5);

  const APP = { terminal: 'windowsterminal' }, on = q => q.on ? .12 : 0;
  for (const q of x.modes) {
    const id = 'mode:' + q.name;
    if (q.eq) link(id, 'eq', 'Sound: ' + q.eq, on(q));
    if (q.brightness) for (const d of dev('display')) link(id, d, 'Brightness ' + q.brightness + (+q.warmth ? ', warmer by ' + q.warmth : ''), on(q));
    link(id, 'desk:' + q.desktop, 'Opens on', on(q));
    for (const a of q.apps) link(id, 'app:' + (APP[a.toLowerCase()] || a.toLowerCase()), 'Places its window', on(q));
    if (q.layout) link(id, 'app:powertoys.fancyzones', 'Window layout: ' + q.layout, on(q));
  }
  if (x.eq) for (const d of dev('audio', x.eq.device)) link('eq', d, 'Shapes the sound of', fast.audio.play.length ? .25 + fast.audio.peak : 0, true);
  link('wall', 'app:lively.player.webview2', 'Drawn by', playing ? .1 : 0); link('wall', 'app:lively', 'Played by', 0, true); for (const d of dev('display')) link('wall', d, 'Shown on', 0, true);
  link('ai', 'app:ollama', 'Runs in', models.length ? .3 : 0, true);
  for (const i of slow.library) if (i.kind === 'model') { const m = models.find(m => m.name === i.name), id = 'item:' + i.name; link('ai', id, m ? 'In memory now' : 'Can use', m ? .3 : 0, true); if (m) { nodes.get(id).value = 'In memory'; link(id, m.vram ? 'gpu' : 'memory', 'Holds ' + size(m.vram || m.size), .3); if (m.vram && m.size > m.vram) link(id, 'memory', 'Holds ' + size(m.size - m.vram), .2); } }

  keep('cpu', fast.cpu, 0); keep('memory', mem.used / mem.total * 100, 0); if (g) keep('gpu', g.load, 0);
  keep('net', fast.nets.reduce((s, n) => s + n.in + n.out, 0), 0);
  for (const n of nodes.values()) n.links = [];
  for (const l of links) { l.A = nodes.get(l.a); l.B = nodes.get(l.b); l.A.links.push(l); l.B.links.push(l); l.seed = (l.a.length * 7 + l.b.length * 13) % 17 / 17; }
  if (sel && !nodes.has(sel)) sel = null;
  if (hover && !nodes.has(hover)) hover = null;
}
const cap = s => s && s[0].toUpperCase() + s.slice(1);
const short = s => (s || '').replace(/\(R\)|\(TM\)|NVIDIA GeForce |\d+th Gen |Intel |Core |Graphics/g, '').replace(/\s+/g, ' ').trim();
const similar = (a, b) => { const w = s => s.toLowerCase().split(/[^a-z0-9]+/).filter(x => x.length > 2), B = w(b); return w(a).some(x => B.includes(x)); };
function keep(id, a, b) { const h = hist[id] ||= []; h.push([a, b]); if (h.length > 60) h.shift(); }
// Two threads of one performance core are shown as one core.
function coreList() {
  const out = []; let p = 0, e = 0; const c = fast.cores;
  for (let i = 0; i < c.length; i++) {
    if (c[i].eff) out.push({ eff: true, n: e++, load: c[i].load });
    else if (c.some(x => x.eff) && c[i + 1] && !c[i + 1].eff) { out.push({ n: p++, load: Math.max(c[i].load, c[i + 1].load) }); i++; }
    else out.push({ n: p++, load: c[i].load });
  }
  return out;
}

/* ---------- movements: what changed while you watched ---------- */
let seen = null;
const steered = () => { const x = slow.extra, m = x.modes.find(q => q.on), d = x.desktops.find(q => q.on); return [m && ['mode', ['Mode', m.name, 'mode:' + m.name]], x.eq && ['eq', ['Headphone EQ', x.eq.preset]], x.wallpaper && ['wall', ['Live wallpaper', x.wallpaper]], d && ['desk', ['Desktop', d.name, 'desk:' + d.name]], x.ai && ['ai', ['Local AI', x.ai.loaded.map(m => m.name).join(', ') || (x.ai.up ? 'nothing loaded' : 'not running')]]].filter(Boolean); };
function track() {
  const now = {
    apps: new Map(fast.apps.map(a => [a.id, a.title])), dev: new Map(slow.devices.map(d => [d.id, d.name + (d.off ? ' ' : '')])), vol: new Map(slow.volumes.map(v => [v.letter, v.label + ' (' + v.letter + ':)'])),
    set: new Map(slow.settings.map(s => ['set:' + s.id, [s.name, s.value]]).concat(steered())), sound: new Map(fast.audio.play.map(a => [a, a])), net: new Map(fast.nets.filter(n => n.up).map(n => [n.id, n.name])),
  };
  const say = (text, id) => { moves.unshift({ t: Date.now(), text, id }); moves.length = Math.min(moves.length, 60); };
  const diff = (k, on, off, pre) => { for (const [id, n] of now[k]) if (!seen[k].has(id)) say(n.trim() + ' ' + on, pre + id); for (const [id, n] of seen[k]) if (!now[k].has(id)) say(n.trim() + ' ' + off, pre + id); };
  if (seen) {
    diff('apps', 'started', 'closed', 'app:'); diff('dev', 'connected', 'disconnected', 'dev:'); diff('vol', 'appeared', 'went away', 'vol:'); diff('net', 'went online', 'went offline', 'net:');
    for (const [id, [n, v, to]] of now.set) { const o = seen.set.get(id); if (o && o[1] !== v) say(n + ': ' + o[1] + ' to ' + v, to || id); }
    for (const id of now.sound.keys()) if (!seen.sound.has(id)) say((now.apps.get(id) || id) + ' began playing sound', 'app:' + id);
  }
  seen = now;
}

/* ---------- camera ---------- */
const HOME = { yaw: -.5, pitch: .5, cx: 780, cy: 320, cz: LIFT, k: 1, only: 0 };
let cam = { ...HOME }, goal = { ...HOME }, W = 0, H = 0, D = 1, moved = false;
const cv = $('c'), g2 = cv.getContext('2d', { alpha: true });
function proj(x, y, z, c = cam) {
  const X = x - c.cx, Y = y - c.cy, cs = Math.cos(c.yaw), sn = Math.sin(c.yaw), s = Math.sin(c.pitch), u = Math.cos(c.pitch);
  return [W / 2 + (X * cs - Y * sn) * c.k, H / 2 + ((X * sn + Y * cs) * s - (z * LIFT - c.cz) * u) * c.k];
}
function fit() {
  const f = focus && PLANES[focus], c = f ? { yaw: 0, pitch: Math.PI / 2, cx: f.x + f.w / 2, cy: f.y + f.h / 2 + 12, cz: f.z * LIFT, k: 1, only: 1 } : { ...HOME };
  let x0 = 1e9, x1 = -1e9, y0 = 1e9, y1 = -1e9;
  for (const [k, p] of Object.entries(PLANES)) if (!f || k === focus) for (const a of [0, 1]) for (const b of [0, 1]) { const [x, y] = proj(p.x + a * p.w, p.y + b * p.h, p.z, c); x0 = Math.min(x0, x); x1 = Math.max(x1, x); y0 = Math.min(y0, y); y1 = Math.max(y1, y); }
  c.k = Math.min((W - 60) / (x1 - x0), (H - 84) / (y1 - y0));
  const mx = ((x0 + x1) / 2 - W / 2) * c.k, my = ((y0 + y1) / 2 - H / 2) * c.k;
  c.ox = -mx; c.oy = -my - 8; goal = c; moved = false; wake();
}
cam.ox = cam.oy = 0;
function look(k) { focus = k; for (const b of $('layers').children) b.setAttribute('aria-pressed', String((b.value || null) === k)); fit(); }

/* ---------- drawing ---------- */
const INK = '226,230,242', ACC = '214,96,90', WARM = '255,224,214', HOT = '255,178,150';
const tone = n => n.warn || n.load > .85 && !n.steady ? HOT : n.load > .5 && !n.steady || n.steady && n.load > .85 ? WARM : ACC;
let raf = 0, timer = 0, last = 0, until = 0, stale = false, nearSel = null;
function wake(ms = 700) { until = Math.max(until, performance.now() + ms); next(); }
function redraw() { stale = true; next(); }
function next() { if (!raf && !document.hidden) { clearTimeout(timer); raf = requestAnimationFrame(frame); } }
// The map itself is drawn only when something changes. In between, only the small dots move, about 12 times
// a second and on a layer of their own: that is what keeps an open window cheap.
function frame(t) {
  raf = 0;
  if (document.hidden || !fast || listing) return;
  const busy = t < until;
  if (busy && t - last < 14) { raf = requestAnimationFrame(frame); return; }
  const e = 1 - Math.exp(-Math.min(.1, (t - last) / 1000) * 9); last = t;
  if (busy) for (const k in goal) cam[k] = Math.abs(goal[k] - cam[k]) < 1e-4 ? goal[k] : cam[k] + (goal[k] - cam[k]) * e;
  if (busy || stale) { stale = false; draw(t, busy ? e : 1); }
  dots(t);
  if (busy) raf = requestAnimationFrame(frame);
  else if (motion && document.hasFocus()) { clearTimeout(timer); timer = setTimeout(next, 80); }
}
const g3 = $('d').getContext('2d');
function dots(t) {
  const c = g3, at = sel || hover; c.setTransform(D, 0, 0, D, 0, 0); c.clearRect(0, 0, W, H); if (!motion) return; c.translate(cam.ox, cam.oy);
  for (const l of links) {
    if (!(l.level > 0) || l.text === 'Core' || !(l.always || at) || at && l.a !== at && l.b !== at) continue;
    const a = pathAlpha(l); if (a < .1) continue;
    const n = l.level > .5 ? 3 : l.level > .2 ? 2 : 1, sp = .1 + l.level * .32; c.fillStyle = `rgb(${l.level > .75 ? WARM : INK})`;
    for (let i = 0; i < n; i++) { const f = (t / 1000 * sp + l.seed + i / n) % 1; c.globalAlpha = a * Math.sin(f * Math.PI) * .95; c.beginPath(); c.arc(l.A.sx + (l.B.sx - l.A.sx) * f, l.A.sy + (l.B.sy - l.A.sy) * f, 1.1 + l.level * 1.3, 0, 7); c.fill(); }
  }
}
function alpha(plane) { return !focus && cam.only < .01 ? 1 : plane === focus ? 1 : focus ? 1 - cam.only : 1; }
function draw(t, e) {
  const c = g2; c.setTransform(D, 0, 0, D, 0, 0); c.clearRect(0, 0, W, H); c.translate(cam.ox, cam.oy);
  const at = sel || hover; nearSel = null;
  if (at) { nearSel = new Set([at]); for (const l of nodes.get(at).links) { nearSel.add(l.a); nearSel.add(l.b); } }
  const s = Math.sin(cam.pitch), cs = Math.cos(cam.yaw), sn = Math.sin(cam.yaw), kk = clamp(cam.k * (focus ? .92 : 1.25), .55, 2.4);
  for (const n of nodes.values()) { n.shown += (n.r - n.shown) * e; [n.sx, n.sy] = proj(n.x, n.y, n.z); }
  const names = [];
  for (const lv of [0, 1, 2]) {
    for (const [key, p] of Object.entries(PLANES)) if (p.z === lv) {
      const a = alpha(key); if (a < .02) continue;
      const q = [[0, 0], [1, 0], [1, 1], [0, 1]].map(([i, j]) => proj(p.x + i * p.w, p.y + j * p.h, lv));
      c.globalAlpha = a; c.beginPath(); q.forEach((v, i) => i ? c.lineTo(...v) : c.moveTo(...v)); c.closePath();
      c.fillStyle = 'rgba(24,8,12,.62)'; c.fill(); c.strokeStyle = `rgba(${INK},.13)`; c.lineWidth = 1; c.stroke();
      // the name lies in front of the plane, along its edge
      const [ox, oy] = proj(p.x + 2, p.y + p.h + 32, lv); c.save(); c.transform(cs * cam.k, sn * s * cam.k, -sn * cam.k, cs * s * cam.k, ox, oy);
      c.font = '400 27px "Segoe UI Variable Display","Segoe UI",sans-serif'; c.fillStyle = `rgba(${INK},${.55 * (1 - cam.only)})`; c.fillText(p.name, 0, 0); const long = c.measureText(p.name).width; c.restore();
      const e2 = [[0, 0], [long, 0], [0, -24], [long, -24]].map(([i, j]) => proj(p.x + 2 + i, p.y + p.h + 32 + j, lv)); if (a > .5 && !focus) names.push([Math.min(...e2.map(v => v[0])), Math.min(...e2.map(v => v[1])), Math.max(...e2.map(v => v[0])), Math.max(...e2.map(v => v[1]))]);
    }
  }
  /* links */
  c.lineCap = 'round';
  for (const l of links) {
    const on = at && (l.a === at || l.b === at); if (!on && (!l.always || at)) { if (at && l.always) line(c, l, .05, 1); continue; }
    line(c, l, on ? .5 + l.level * .4 : l.level > 0 ? .16 + l.level * .5 : .12, on ? 1.4 : 1 + l.level);
  }
  /* nodes: each one a small eclipse, its rim lit by how hard it is working */
  const list = [...nodes.values()].sort((a, b) => a.z - b.z || a.sy - b.sy);
  for (const n of list) {
    const pa = alpha(n.plane); if (pa < .02) continue;
    const r = n.shown * kk, x = n.sx, y = n.sy, col = tone(n), far = nearSel && !nearSel.has(n.id), L = n.steady ? .4 : clamp(Math.sqrt(n.load), 0, 1);
    c.globalAlpha = pa * (far ? .2 : n.dim ? .5 : 1);
    if (L > .12 && r > 3) { c.fillStyle = `rgba(${col},${.05 + .13 * L})`; c.beginPath(); c.arc(x, y, r * (1.12 + .5 * L), 0, 7); c.fill(); }
    c.fillStyle = '#12060a'; c.beginPath(); c.arc(x, y, r, 0, 7); c.fill();
    c.strokeStyle = `rgba(${col},.34)`; c.lineWidth = 1; c.stroke();
    c.strokeStyle = `rgba(${n.lead ? INK : col},${.65 + .35 * L})`; c.lineWidth = clamp(r * .13, 1.1, 3.4); c.beginPath(); c.arc(x, y, r, Math.PI * .86, Math.PI * (1.42 + L * .9)); c.stroke();
    if (n.id === sel || n.id === hover || n.lead) { c.strokeStyle = `rgba(${INK},${n.id === sel ? .95 : .5})`; c.lineWidth = 1.2; c.beginPath(); c.arc(x, y, r + 4, 0, 7); c.stroke(); }
    if (n.born && t - n.born < 1600) { const f = (t - n.born) / 1600; c.globalAlpha = 1 - f; c.strokeStyle = `rgb(${INK})`; c.beginPath(); c.arc(x, y, r + 26 * f, 0, 7); c.stroke(); wake(120); }
  }
  /* labels, most important first; any that would collide are left out */
  c.textBaseline = 'middle'; c.lineJoin = 'round';
  const taken = [...names], discs = focus ? list.filter(n => n.plane === focus).map(n => [n.sx, n.sy, n.shown * kk + 1, n]) : [], score = n => (n.id === sel ? 9e3 : n.id === hover ? 8e3 : nearSel && nearSel.has(n.id) ? 2e3 : 0) + n.pri;
  for (const n of list.sort((a, b) => score(b) - score(a))) {
    const pa = alpha(n.plane), near = nearSel && nearSel.has(n.id); if (pa < .5 || nearSel && !near || !near && cam.k * 14 < (n.pri > 69 ? 0 : n.pri > 20 ? 5 : n.pri > 11 ? 9 : 11)) continue;
    const main = n.pri > 40, r = n.shown * kk, name = n.name.length > 30 ? n.name.slice(0, 29) + '…' : n.name, val = n.value && (main || near || focus) ? n.value : '';
    c.font = (main ? '500 13.5' : '400 13') + 'px "Segoe UI Variable Text","Segoe UI",sans-serif';
    const w1 = c.measureText(name).width; c.font = '400 13px "Segoe UI Variable Text","Segoe UI",sans-serif'; const w = Math.max(w1, val ? c.measureText(val).width : 0), h = val ? 32 : 16;
    let spot = null;
    for (const [x, y] of [[n.sx - w / 2, n.sy + r + 4], [n.sx + r + 6, n.sy - h / 2], [n.sx - r - 6 - w, n.sy - h / 2], [n.sx - w / 2, n.sy - r - 5 - h]]) {
      const b = [x - 3, y - 1, x + w + 3, y + h + 1];
      if (b[0] + cam.ox < 2 || b[2] + cam.ox > W - 2 || b[1] + cam.oy < 0 || b[3] + cam.oy > H) continue;
      if (!taken.some(k => b[0] < k[2] && b[2] > k[0] && b[1] < k[3] && b[3] > k[1]) && !discs.some(d => d[3] !== n && d[0] + d[2] > b[0] && d[0] - d[2] < b[2] && d[1] + d[2] > b[1] && d[1] - d[2] < b[3])) { spot = [x, y]; taken.push(b); break; }
    }
    if (!spot) continue;
    c.globalAlpha = pa * (n.dim && !near ? .6 : 1); c.textAlign = 'center'; const mx = spot[0] + w / 2;
    const put = (s, y, f, col) => { c.font = f + 'px "Segoe UI Variable Text","Segoe UI",sans-serif'; c.strokeStyle = 'rgba(10,3,5,.85)'; c.lineWidth = 3.5; c.strokeText(s, mx, y); c.fillStyle = col; c.fillText(s, mx, y); };
    put(name, spot[1] + 8, main ? '500 13.5' : '400 13', main || near ? `rgb(${INK})` : '#cab9bf'); if (val) put(val, spot[1] + 24, '400 13', '#c0aeb4');
  }
  c.globalAlpha = 1; c.textAlign = 'left';
}
const pathAlpha = l => Math.min(alpha(l.A.plane), alpha(l.B.plane));
function line(c, l, a, w) { const p = pathAlpha(l); if (p < .02) return; c.globalAlpha = p * a; c.strokeStyle = `rgb(${l.level > .75 ? WARM : ACC})`; c.lineWidth = w; c.beginPath(); c.moveTo(l.A.sx, l.A.sy); c.lineTo(l.B.sx, l.B.sy); c.stroke(); }

/* ---------- details panel ---------- */
const open = p => fetch('open?' + new URLSearchParams(p), { method: 'POST', headers: { 'X-Field': '1' } });
// The same link read from its other end.
const BACK = { 'Started by': 'Started by this', 'Program is on': 'Its program is here', 'Plugged into': 'Plugged in here', 'Paired with': 'Paired here', 'Driven by': 'Shows its picture', 'Stored on': 'Stored here', On: 'Kept here', 'Files on': 'Its files', 'Remote session on': 'Remote session', 'Files from': 'Brings its files', 'Places its window': 'Places it', 'Opens on': 'Opens here', 'Shapes the sound of': 'Shaped by', 'Drawn by': 'Draws it', 'Played by': 'Plays it', 'Shown on': 'Behind your windows', 'Runs in': 'Runs it', 'Can use': 'Used by', 'Kept in step by': 'It serves this drive', 'Reached through': 'Reached this way', Affects: 'Setting', Controls: 'Controls this', 'In front on': 'In front now', 'Playing sound to': 'Playing sound', 'Microphone used by': 'Its microphone', 'Connects through': 'Uses this adapter', 'Carries traffic to': 'Way out', 'Running from': 'Running now', 'On the board': 'Sits on', 'Same drive': 'Same drive' };
const row = (a, b, id) => { const ok = id && nodes.has(id), r = el(ok ? 'button' : 'div', { className: 'row' }, el('span', { textContent: a, title: a }), el('span', { textContent: b || '' })); if (ok) r.onclick = () => pick(id); return r; };
const more = (rows, n = 12) => { if (rows.length <= n + 2) return rows; const box = el('div', {}, ...rows.slice(0, n)), b = el('button', { className: 'row note', textContent: 'Show ' + (rows.length - n) + ' more' }); b.onclick = () => { opened.add(sel || 'home'); b.replaceWith(...rows.slice(n)); }; if (opened.has(sel || 'home')) return rows; box.append(b); return [box]; };
const opened = new Set();
function spark(v, top) {
  const ns = 'http://www.w3.org/2000/svg', s = document.createElementNS(ns, 'svg'), W = 300, H = 34; s.setAttribute('viewBox', `0 0 ${W} ${H}`); s.setAttribute('preserveAspectRatio', 'none'); s.setAttribute('aria-hidden', 'true');
  const m = top || Math.max(1e-9, ...v) * 1.15, p = v.map((y, i) => `${(W - (v.length - 1 - i) * W / 59).toFixed(1)},${(H - 1 - clamp(y / m, 0, 1) * (H - 3)).toFixed(1)}`);
  const add = (t, a) => { const e = document.createElementNS(ns, t); for (const k in a) e.setAttribute(k, a[k]); s.append(e); };
  add('line', { x1: 0, x2: W, y1: H - .5, y2: H - .5, stroke: 'rgba(227,215,219,.13)', 'vector-effect': 'non-scaling-stroke' });
  if (p.length > 1) { add('polygon', { points: `${p[0].split(',')[0]},${H} ${p.join(' ')} ${W},${H}`, fill: 'rgba(227,215,219,.09)' }); add('polyline', { points: p.join(' '), fill: 'none', stroke: '#d6605a', 'stroke-width': 1.5, 'vector-effect': 'non-scaling-stroke' }); }
  return s;
}
function meter(name, id, v, note, top) { const b = el('button', { textContent: name }); b.onclick = () => pick(id); return el('div', { className: 'meter' }, el('div', {}, nodes.has(id) ? b : el('span', { textContent: name }), el('b', { textContent: v })), el('div', {}, el('small', { textContent: note })), spark((hist[id] || hist.net || []).map(x => x[0]), top)); }
const facts = o => el('dl', {}, ...Object.entries(o).filter(([, v]) => v !== '' && v != null && v !== false).flatMap(([k, v]) => [el('dt', { textContent: k }), el('dd', { textContent: v })]));
const act = (text, f) => { const b = el('button', { className: 'act', textContent: text }); b.onclick = f; return b; };
let dirs = {};
function side() {
  const s = $('side'), top = s.scrollTop, was = s.dataset.id; if (s.contains(document.activeElement) && document.activeElement !== s && !side.force) { side.late = true; return; } side.force = side.late = false;
  const out = sel ? details(nodes.get(sel)) : overview(); s.replaceChildren(...out.flat().filter(Boolean)); s.dataset.id = sel || ''; s.scrollTop = was === (sel || '') ? top : 0;
}
$('side').addEventListener('focusout', () => setTimeout(() => side.late && side(), 50));
function overview() {
  const g = fast.gpu, m = fast.mem, net = fast.nets.reduce((a, n) => [a[0] + n.in, a[1] + n.out], [0, 0]), t = temp(/cpu package/i) ?? temp(/cpu/i), n = fast.apps.reduce((s, a) => s + a.pids.length, 0);
  return [
    el('h2', { textContent: slow.machine.name }), el('p', { className: 'sub', textContent: slow.machine.windows }),
    slow.extra.modes.length > 0 && el('div', { className: 'now' }, ...steered().filter(([id]) => id !== 'desk').map(([id, [k, v, to]]) => row(k, id === 'ai' && slow.extra.ai.loaded.length ? v : cap(v), to || id))),
    meter('Processor', 'cpu', pct(fast.cpu), [fast.mhz && (fast.mhz / 1000).toFixed(1) + ' GHz', t != null && Math.round(t) + ' °C'].filter(Boolean).join(', '), 100),
    meter('Memory', 'memory', size(m.used), 'of ' + size(m.total) + ', ' + plural(n, 'process').replace('processs', 'processes'), 100),
    g && meter('Graphics', 'gpu', pct(g.load), `${Math.round(g.temp)} °C, ${Math.round(g.watts)} of ${Math.round(g.limit)} W, ${size(g.used)} used`, 100),
    meter('Network', 'w:internet', rate(net[0] + net[1]), rate(net[0]) + ' down, ' + rate(net[1]) + ' up'),
    el('h3', { textContent: 'Movements' }),
    ...(moves.length ? moves.slice(0, 14).map(v => row(v.text, time(v.t), v.id)) : [el('p', { className: 'note', textContent: 'Apps starting or closing, devices connecting and settings changing will show here.' })]),
    el('p', { className: 'note', textContent: `The PC is read only while this map is open. Reading it uses ${size(fast.self)} of memory.` }),
  ];
}
const temp = re => { const s = (fast.sensors || []).find(s => s.kind === 'temp' && re.test(s.name)); return s ? s.value : null; };
function details(n) {
  const close = el('button', { className: 'x', textContent: '×', 'aria-label': 'Close details' }); close.onclick = () => pick(null);
  const out = [el('div', { className: 'top' }, el('h2', { textContent: n.name }), close), el('p', { className: 'sub', textContent: n.kind })];
  const a = n.a, h = hist[n.id] || [], g = fast.gpu, M = slow.machine;
  if (a) {
    out.push(meterPlain('Processor', pct(a.cpu), h.map(x => x[0])), meterPlain('Memory', size(a.mem), h.map(x => x[1])));
    const ports = fast.listen.filter(l => l.app === a.id);
    out.push(facts({ Processes: a.pids.length, Threads: a.thr, Graphics: a.gpu || a.gmem ? pct(a.gpu) + (a.gmem ? ', ' + size(a.gmem) : '') : '', 'Reads and writes': a.io ? rate(a.io) : '', 'Running since': new Date((a.start / 1e4) - 11644473600000).toLocaleString([], { weekday: 'short', hour: 'numeric', minute: '2-digit' }), 'Starts with PC': n.startup == null ? '' : n.startup ? 'Yes' : 'Switched off', 'Open ports': ports.map(p => p.port + (p.open ? ' (network)' : '')).slice(0, 10).join(', '), Program: a.path }));
    if (a.path) out.push(act('Show in Explorer', () => open({ p: a.path })));
  }
  if (n.id === 'cpu') out.push(meterPlain('Load', pct(fast.cpu), h.map(x => x[0]), 100), facts({ Model: M.cpu, Speed: fast.mhz ? (fast.mhz / 1000).toFixed(2) + ' GHz' : '', Threads: fast.cores.length, 'Up since': new Date(M.boot).toLocaleString([], { weekday: 'short', hour: 'numeric', minute: '2-digit' }) }));
  if (n.id === 'memory') out.push(meterPlain('In use', n.value, h.map(x => x[0]), 100), facts(Object.fromEntries((M.sticks || []).map(s => [s.slot, `${s.gb} GB ${s.maker} at ${s.speed}`]))));
  if (n.id === 'gpu') out.push(meterPlain('Load', pct(g.load), h.map(x => x[0]), 100), facts({ Model: g.name, Temperature: Math.round(g.temp) + ' °C', Power: `${Math.round(g.watts)} W, limit ${Math.round(g.limit)} W, maximum ${Math.round(g.max)} W`, 'Core clock': g.clock + ' MHz', 'Memory clock': g.mclock + ' MHz', Fan: g.fan < 0 ? '' : pct(g.fan), 'Graphics memory': size(g.used) + ' of ' + size(g.total) }));
  if (n.id === 'board') out.push(facts({ Model: M.board, 'BIOS version': M.bios }));
  if (n.d) out.push(facts({ Type: n.d.bus, Size: size(n.d.size), Drives: n.d.letters, Reading: rate(n.d.read), Writing: rate(n.d.write) }));
  if (n.n) out.push(facts({ Adapter: n.n.desc, Status: n.n.up ? 'Connected' : 'Not connected', 'Link speed': n.n.speed ? Math.round(n.n.speed / 1e6) + ' Mbps' : '', Down: rate(n.n.in), Up: rate(n.n.out), Addresses: n.n.addrs.join(', ') }));
  if (n.dev) { const scr = n.dev.kind === 'display' && slow.displays[0]; out.push(facts({ Connection: n.dev.bus, Status: n.dev.problem ? 'Windows reports a problem' : n.dev.disabled ? 'Switched off in Windows' : n.dev.off ? 'Not connected now' : 'Working', Mode: scr ? `${scr.w} × ${scr.h} at ${scr.hz} Hz` : '', Volume: n.dev.kind === 'audio' && n.dev.parts.some(p => p.includes(fast.audio.out)) ? (fast.audio.mute ? 'Muted' : pct(fast.audio.volume * 100)) : '' })); if (n.dev.parts.length) out.push(el('h3', { textContent: 'What Windows sees' }), ...n.dev.parts.map(p => row(p.slice(p.indexOf(': ') + 2), p.split(': ')[0]))); }
  if (n.s) { out.push(facts({ 'Set to': n.s.value })); if (n.s.uri) out.push(act('Change in Windows Settings', () => open({ uri: n.s.uri }))); }
  if (n.v) out.push(facts({ Free: n.v.size ? size(n.v.free) + ' of ' + size(n.v.size) : 'Not known', Format: n.v.fs, Status: n.v.stale ? 'Not answering' : '' }));
  if (n.mode) { const q = n.mode; out.push(facts({ Keys: q.key, Brightness: q.brightness && q.brightness + '%', Warmth: q.warmth === '0' ? 'Normal colours' : q.warmth, Sound: cap(q.eq), Desktop: q.desktop, 'Window layout': q.layout, Apps: q.apps.join(', '), 'Other windows': q.minimise ? 'Minimised' : '' })); }
  if (n.eq) out.push(facts({ 'Set to': cap(n.eq.preset), 'What it does': cap((n.eq.about.split(': ')[1] || n.eq.about)), Headphones: n.eq.device, Level: n.eq.preamp, Filters: n.eq.bands }));
  if (n.ai) { out.push(facts({ Status: n.ai.up ? 'Running' : 'Not running', Reachable: 'Only from this PC' }), ...(n.ai.loaded.length ? [el('h3', { textContent: 'In memory now' }), ...n.ai.loaded.map(m => row(m.name, size(m.size), 'item:' + m.name))] : [el('p', { className: 'note', textContent: 'No model is in memory. One loads when you ask it something.' })])); }
  if (n.size) out.push(facts({ Size: size(n.size) }));
  const path = n.v ? n.v.letter + ':\\' : n.path;
  if (path) {
    out.push(act('Show in Explorer', () => open({ p: path })));
    if (n.kind === 'Folder' || n.v) {
      const d = dirs[path];
      if (!d) { dirs[path] = 'wait'; fetch('ls?p=' + encodeURIComponent(path)).then(r => r.ok ? r.json() : 'fail').catch(() => 'fail').then(x => { dirs[path] = x; if (sel === n.id) { side.force = true; side(); } }); }
      out.push(el('h3', { textContent: 'Inside' }), ...(Array.isArray(d) ? d.length ? more(d.sort((x, y) => y.dir - x.dir || x.name.localeCompare(y.name)).map(x => row(x.name, x.dir ? '' : size(x.size), 'dir:' + path + x.name))) : [el('p', { className: 'note', textContent: 'Nothing here, or only hidden files.' })] : [el('p', { className: 'note', textContent: d === 'fail' ? 'Windows would not list this folder.' : 'Reading…' })]));
    }
  }
  const re = { cpu: /cpu|core/i, gpu: /gpu/i, board: /./ }[n.id], sn = re && (fast.sensors || []).filter(s => n.id === 'board' ? s.kind === 'fan' : re.test(s.group) && s.value);
  if (sn && sn.length) out.push(el('h3', { textContent: 'Sensors' }), ...more(sn.map(s => row(s.name, s.value + ' ' + s.unit)), 8)); else if (n.id === 'cpu' || n.id === 'board') out.push(el('p', { className: 'note', textContent: 'Temperatures and fan speeds appear here while HWiNFO is running with Shared Memory Support on.' }));
  if (n.id.startsWith('w:')) { const hs = fast.conns.filter(c => 'w:' + c.to === n.id); if (hs.length) out.push(el('h3', { textContent: 'Connected now' }), ...more(hs.flatMap(c => (c.hosts || []).map(x => row(x, (nodes.get('app:' + c.app) || {}).name || c.app, 'app:' + c.app))))); }
  const ls = n.links.filter(l => !(l.text === 'Core')).sort((x, y) => y.level - x.level);
  if (ls.length) out.push(el('h3', { textContent: 'Connected to' }), ...more(ls.map(l => row((l.a === n.id ? l.B : l.A).name, l.a === n.id ? l.text : BACK[l.text] || l.text, l.a === n.id ? l.b : l.a))));
  if (n.svc && n.svc.length) out.push(el('h3', { textContent: 'Services inside' }), ...more(n.svc.map(x => row(x))));
  return out;
}
const meterPlain = (name, v, h, top) => el('div', { className: 'meter' }, el('div', {}, el('span', { textContent: name }), el('b', { textContent: v })), spark(h, top));

/* ---------- list ---------- */
let sort = ['mem', -1];
const COLS = [['name', 'Name'], ['kind', 'What it is'], ['now', 'Now'], ['cpu', 'Processor', 1], ['mem', 'Memory', 1], ['gpu', 'Graphics', 1], ['io', 'Reads and writes', 1]];
const cell = (n, k) => k === 'name' ? n.name : k === 'kind' ? n.kind : k === 'now' ? (n.a ? plural(n.a.pids.length, 'process').replace('processs', 'processes') : n.value || '') : n.a ? n.a[k] : -1;
function list() {
  const box = $('list'), q = $('q').value.trim().toLowerCase(), top = box.scrollTop;
  const rows = [...nodes.values()].filter(n => (!focus || n.plane === focus) && (!q || (n.name + ' ' + n.kind).toLowerCase().includes(q))).sort((a, b) => { const x = cell(a, sort[0]), y = cell(b, sort[0]); return (typeof x === 'string' ? x.localeCompare(y) : x - y) * sort[1] || b.pri - a.pri; });
  const head = el('tr', {}, ...COLS.map(([k, t, num]) => { const b = el('button', { textContent: t }); b.onclick = () => { sort = [k, sort[0] === k ? -sort[1] : num ? -1 : 1]; list(); }; const th = el('th', { className: num ? 'n' : '' }, b); if (sort[0] === k) th.setAttribute('aria-sort', sort[1] > 0 ? 'ascending' : 'descending'); return th; }));
  const f = { cpu: pct, mem: size, gpu: pct, io: v => v ? rate(v) : '' };
  const body = rows.map(n => { const tr = el('tr', { className: n.id === sel ? 'on' : '' }, ...COLS.map(([k, , num]) => { const v = cell(n, k), s = num ? v < 0 ? '' : f[k](v) : v; return el('td', { className: num ? 'n' : '' }, k === 'name' ? el('button', { textContent: s }) : s); })); tr.onclick = () => pick(n.id); return tr; });
  box.replaceChildren(el('table', {}, el('thead', {}, head), el('tbody', {}, ...body))); box.scrollTop = top;
}

/* ---------- input ---------- */
function pick(id) { sel = id && nodes.has(id) ? id : null; if (sel && focus && nodes.get(sel).plane !== focus && !listing) look(null); side.force = true; if (fast) side(); if (listing) list(); wake(); }
function hit(e) { const b = cv.getBoundingClientRect(), x = e.clientX - b.left - cam.ox, y = e.clientY - b.top - cam.oy; let best = null, d = 1e9; for (const n of nodes.values()) { if (alpha(n.plane) < .5) continue; const r = Math.max(9, n.shown * clamp(cam.k * 1.25, .55, 2.4) + 4), q = Math.hypot(n.sx - x, n.sy - y); if (q < r && q - n.z * 2 < d) { d = q - n.z * 2; best = n.id; } } return best; }
let drag = null;
cv.onpointerdown = e => { cv.setPointerCapture(e.pointerId); drag = { x: e.clientX, y: e.clientY, far: 0, turn: e.button === 0 && !e.shiftKey && !focus }; };
cv.onpointermove = e => {
  if (!drag) { const h = hit(e); if (h !== hover) { hover = h; cv.className = h ? 'over' : ''; redraw(); } return; }
  const dx = e.clientX - drag.x, dy = e.clientY - drag.y; drag.x = e.clientX; drag.y = e.clientY; drag.far += Math.abs(dx) + Math.abs(dy); if (drag.far < 5) return;
  cv.className = 'drag'; moved = true;
  if (drag.turn) { goal.yaw = clamp(goal.yaw - dx * .005, -1.4, 1.4); goal.pitch = clamp(goal.pitch + dy * .004, .2, 1.5); } else { goal.ox += dx; goal.oy += dy; }
  wake();
};
cv.onpointerup = e => { if (drag && drag.far < 5 && e.button === 0) pick(hit(e)); drag = null; cv.className = ''; };
cv.onpointercancel = () => { drag = null; };
cv.onpointerleave = () => { if (hover && !drag) { hover = null; redraw(); } };
cv.oncontextmenu = e => e.preventDefault();
cv.ondblclick = e => { if (!hit(e)) look(null); };
cv.addEventListener('wheel', e => { e.preventDefault(); const b = cv.getBoundingClientRect(), k = clamp(goal.k * Math.exp(-e.deltaY * .0014), .2, 5), f = k / goal.k, x = e.clientX - b.left - W / 2, y = e.clientY - b.top - H / 2; goal.ox = x - (x - goal.ox) * f; goal.oy = y - (y - goal.oy) * f; goal.k = k; moved = true; wake(); }, { passive: false });

[[null, 'Everything'], ...Object.entries(PLANES).map(([k, p]) => [k, p.name])].forEach(([k, t], i) => { const b = el('button', { textContent: t, value: k || '', title: 'Key ' + i }); b.setAttribute('aria-pressed', String(!k)); b.onclick = () => { look(k); if (listing) list(); }; $('layers').append(b); });
function setMotion(v) { motion = v; try { localStorage.motion = v ? '1' : '0'; } catch {} $('flow').setAttribute('aria-pressed', String(v)); wake(); }
function setList(v) { listing = v; $('list').hidden = !v; $('table').setAttribute('aria-pressed', String(v)); if (v && fast) list(); wake(); }
$('flow').onclick = () => setMotion(!motion); $('table').onclick = () => setList(!listing); $('flow').setAttribute('aria-pressed', String(motion));
let hits = [], hi = 0;
function find() {
  const q = $('q').value.trim().toLowerCase(), box = $('hits'); if (listing) { box.hidden = true; if (fast) list(); return; }
  if (!q || !fast) { box.hidden = true; hits = []; return; }
  const rank = n => { const s = n.name.toLowerCase(); return s === q ? 0 : s.startsWith(q) ? 1 : s.includes(q) ? 2 : (n.kind + ' ' + (n.a ? n.a.id : '')).toLowerCase().includes(q) ? 3 : 9; };
  hits = [...nodes.values()].map(n => [rank(n), n]).filter(x => x[0] < 9).sort((a, b) => a[0] - b[0] || b[1].pri - a[1].pri).slice(0, 9).map(x => x[1]); hi = clamp(hi, 0, Math.max(0, hits.length - 1));
  box.replaceChildren(...(hits.length ? hits.map((n, i) => { const b = el('button', { className: i === hi ? 'on' : '' }, el('span', { textContent: n.name }), el('span', { textContent: n.kind })); b.onpointerdown = e => { e.preventDefault(); choose(n); }; return b; }) : [el('p', { textContent: 'Nothing on the map has that name.' })])); box.hidden = false;
}
function choose(n) { $('q').value = ''; find(); $('q').blur(); pick(n.id); }
$('q').oninput = () => { hi = 0; find(); }; $('q').onblur = () => { $('hits').hidden = true; }; $('q').onfocus = find;
$('q').onkeydown = e => { if (e.key === 'ArrowDown' || e.key === 'ArrowUp') { e.preventDefault(); hi += e.key === 'ArrowDown' ? 1 : -1; find(); } else if (e.key === 'Enter' && hits[hi]) choose(hits[hi]); };
addEventListener('keydown', e => {
  if (e.key === '/' && document.activeElement !== $('q') || (e.ctrlKey && e.key.toLowerCase() === 'f')) { e.preventDefault(); $('q').focus(); $('q').select(); return; }
  if (e.key === 'Escape') { if (document.activeElement === $('q')) { $('q').value = ''; find(); $('q').blur(); } else if (sel) pick(null); else if (listing) setList(false); else if (focus) look(null); else parent.postMessage('back', location.origin); return; }
  if (e.target === $('q') || e.ctrlKey || e.altKey || e.metaKey) return;
  if (/^[0-7]$/.test(e.key)) $('layers').children[+e.key].click(); else if (e.key.toLowerCase() === 'l') setList(!listing); else if (e.key.toLowerCase() === 'f') setMotion(!motion);
});
function resize() { const b = $('stage').getBoundingClientRect(); W = b.width; H = b.height; D = Math.min(2, (devicePixelRatio || 1) * Math.max(1, +location.hash.slice(1) || 1)); cv.width = Math.round(W * D); cv.height = Math.round(H * D); $('d').width = cv.width; $('d').height = cv.height; if (!moved) { fit(); if (!fast) cam = { ...goal }; } wake(); }
addEventListener('resize', resize); addEventListener('focus', redraw); 

/* ---------- live data ---------- */
function update() {
  if (!slow || !fast) return;
  for (const [o, ks] of [[slow, ['volumes', 'devices', 'displays', 'settings', 'startup', 'services', 'library']], [fast, ['apps', 'conns', 'listen', 'nets', 'disks', 'cores', 'sensors']]]) for (const k of ks) o[k] ||= [];
  const x = slow.extra ||= {}; x.modes ||= []; x.desktops ||= []; if (x.ai) x.ai.loaded ||= [];
  $('off').hidden = true; build(); track(); side(); if (listing) list(); redraw();
}
const es = new EventSource('events');
es.addEventListener('slow', e => { slow = JSON.parse(e.data); update(); });
es.addEventListener('fast', e => { fast = JSON.parse(e.data); update(); });
es.onerror = () => { $('off').hidden = false; $('off').textContent = 'The live reading stopped. Go back and open the map again.'; };
const seenBy = () => fetch('hidden?v=' + (document.hidden ? 1 : 0), { method: 'POST', headers: { 'X-Field': '1' } }).catch(() => {});
document.addEventListener('visibilitychange', () => { seenBy(); wake(); });
resize();
