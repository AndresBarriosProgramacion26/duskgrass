'use strict';
/* Runs after the page: hands it the made-up readings. */
addEventListener('load', () => {
  const h = window.DEMO_HELPER;
  h.tell(); receive('pc', h.pc); receive('windows', h.windows); receive('sound', h.sound);
  setInterval(() => { if (!document.hidden) { h.pc.cpu = 7 + Math.random() * 14; receive('pc', h.pc); } }, 3000);
  document.querySelector('canvas')?.setAttribute('aria-hidden', 'true');
  /* whoever has asked for less motion gets a still field */
  if (matchMedia('(prefers-reduced-motion: reduce)').matches) setTimeout(() => window.livelyWallpaperPlaybackChanged?.('{"IsPaused":true}'), 600);
});
