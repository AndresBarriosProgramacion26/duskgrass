// The receiver of Duskgrass's opt-in weekly usage summary. It takes one shape of message and nothing else, keeps the
// day it came and the summary, and drops it after 90 days. It never reads or keeps who sent it: no address, no header
// beyond the content type, no id. The shape is the one report.Sum makes (report/report.go).
const KEEP_DAYS = 90, MOST_BYTES = 32 * 1024, MOST_A_DAY = 2000, MOST_LINES = 200;

const NAMES = {
  used: /^(open\.[a-z]+|do\.[a-z0-9-]+)$/,
  faults: /^((page|bar):([a-z0-9_-]+\.js:[0-9]{1,6}|promise)|(do|web)\.[a-z0-9-]+|bar\.missing|broke|fail)$/,
  times: /^(do\.[a-z0-9-]+|(page|bar)\.stall|bar\.switch|start\.page|sheet\.ask)$/,
};
const whole = n => Number.isSafeInteger(n) && n >= 0;
const only = (o, keys) => !!o && typeof o === 'object' && !Array.isArray(o) && Object.keys(o).every(k => keys.includes(k));

// clean gives the summary rebuilt field by field, or null when anything in it is not as it should be.
export function clean(s) {
  if (!only(s, ['build', 'windows', 'days', 'used', 'faults', 'times'])) return null;
  if (!/^([0-9a-f]{8}|unknown)$/.test(s.build) || !/^Windows 1[01], build [0-9]{4,6}$/.test(s.windows) || !whole(s.days) || s.days > 31) return null;
  const out = { build: s.build, windows: s.windows, days: s.days };
  for (const [list, name] of Object.entries(NAMES)) {
    if (!Array.isArray(s[list]) || s[list].length > MOST_LINES) return null;
    out[list] = [];
    for (const l of s[list]) {
      if (!only(l, ['name', 'n', 'avgMs', 'maxMs', 'slow']) || typeof l.name !== 'string' || l.name.length > 60 || !name.test(l.name)) return null;
      const line = { name: l.name, n: l.n };
      for (const k of ['avgMs', 'maxMs', 'slow']) if (l[k] !== undefined) line[k] = l[k];
      if (!Object.entries(line).every(([k, v]) => k === 'name' || whole(v))) return null;
      out[list].push(line);
    }
  }
  return out;
}

const answer = status => new Response(null, { status });
const dayOf = ms => new Date(ms).toISOString().slice(0, 10);

/* the body, read no further than the limit, whatever length the sender claims */
async function small(request) {
  const parts = []; let size = 0;
  for await (const part of request.body || []) {
    if ((size += part.length) > MOST_BYTES) return null;
    parts.push(part);
  }
  return new Response(new Blob(parts)).text();
}

export default {
  async fetch(request, env) {
    if (new URL(request.url).pathname !== '/usage') return answer(404);
    if (request.method !== 'POST') return answer(405);
    if (request.headers.get('Content-Type') !== 'application/json') return answer(415);
    const body = await small(request);
    if (body === null) return answer(413);
    let summary = null;
    try { summary = clean(JSON.parse(body)); } catch {}
    if (!summary) return answer(400);
    const day = dayOf(Date.now());
    // a ceiling for the whole day, so that a flood cannot fill the database; it needs no record of who sends
    const r = await env.DB.prepare('INSERT INTO usage (day, summary) SELECT ?1, ?2 WHERE (SELECT COUNT(*) FROM usage WHERE day = ?1) < ?3')
      .bind(day, JSON.stringify(summary), MOST_A_DAY).run();
    return answer(r.meta.changes ? 204 : 429);
  },
  async scheduled(_, env) {
    await env.DB.prepare('DELETE FROM usage WHERE day < ?1').bind(dayOf(Date.now() - KEEP_DAYS * 864e5)).run();
  },
};
