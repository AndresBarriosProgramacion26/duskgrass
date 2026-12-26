'use strict';
/* What a page sees of itself: stretches in which it could not answer, and where its script failed. Sent once a minute, to
   the helper on this PC only; a place in the code, never a message or anything on the page, and which of Duskgrass's own pages were opened. */
(() => {
  if (new URLSearchParams(location.search).has('demo')) return;
  const opened = [];
  window.opened = name => opened.length < 50 && opened.push(name);
  const where = location.pathname.endsWith('bar.html') ? 'bar' : 'page', slow = [], errors = [];
  try { new PerformanceObserver(l => l.getEntries().forEach(e => slow.length < 50 && slow.push(Math.round(e.duration)))).observe({ entryTypes: ['longtask'] }); } catch {}
  const failed = at => errors.length < 10 && errors.push(at);
  addEventListener('error', e => { if (e.filename) failed(`${e.filename.split('?')[0].split('/').pop()}:${e.lineno}`.toLowerCase()); });
  addEventListener('unhandledrejection', () => failed('promise'));
  setInterval(() => { if (slow.length || errors.length || opened.length) fetch('health', { method: 'POST', headers: { 'X-Field': '1' }, body: JSON.stringify({ where, slow: slow.splice(0), errors: errors.splice(0), opened: opened.splice(0) }) }).catch(() => {}); }, 60000);
})();
