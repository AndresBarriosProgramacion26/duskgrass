'use strict';
/* How much longer, in words. The helper works out when something should be done (package eta); this counts down to it and
   names the clock time for anything longer than a few minutes, as a map does. */
const span = s => s < 50 ? Math.max(5, Math.ceil(s / 5) * 5) + ' s' : s < 3570 ? Math.max(1, Math.round(s / 60)) + ' min' : Math.floor(Math.round(s / 60) / 60) + ' h' + (Math.round(s / 60) % 60 ? ' ' + Math.round(s / 60) % 60 + ' min' : '');
const clock = t => new Date(t).toLocaleTimeString([], { hour: 'numeric', minute: '2-digit' });
export function timeLeft(j, now = Date.now()) {
  if (!j) return '';
  if (j.takes) return 'about ' + span(j.takes);
  if (j.late) return 'Longer than usual';
  if (!j.ends) return '';
  const left = (j.ends - now) / 1000;
  if (j.latest > j.early) {
    const a = span(Math.max(0, (j.early - now) / 1000)), b = span(Math.max(0, (j.latest - now) / 1000)), unit = x => x.replace(/^\d+ /, '');
    return (a === b ? 'About ' + b : (unit(a) === unit(b) ? a.split(' ')[0] : a) + ' to ' + b) + ' left';
  }
  if (left < 3) return 'Almost done';
  return span(left) + ' left' + (left >= 300 ? ' · ' + clock(j.ends) : '');
}
