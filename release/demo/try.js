'use strict';
const app = () => document.querySelector('iframe').contentWindow;

/* a suggestion is typed into Duskgrass's own box, for the person to press Enter on */
for (const b of document.querySelectorAll('.tries button:not(#music)')) b.addEventListener('click', () => {
  const w = app(); if (!w.receive) return;
  w.receive('page', 'home'); const f = w.document.getElementById('find');
  setTimeout(() => { w.focus(); f.focus(); f.value = b.textContent; f.dispatchEvent(new w.Event('input')); }, 60);
});

/* a soft made-up tune, so the grass can be seen moving to sound */
let audio, timers = [];
document.getElementById('music').addEventListener('click', e => {
  const b = e.currentTarget;
  if (audio) { timers.forEach(clearInterval); audio.close(); audio = null; b.textContent = 'Play music'; b.setAttribute('aria-pressed', 'false'); return; }
  audio = new AudioContext(); b.textContent = 'Stop music'; b.setAttribute('aria-pressed', 'true');
  const out = audio.createGain(), an = audio.createAnalyser(); out.gain.value = .16; an.fftSize = 256; an.smoothingTimeConstant = .5; out.connect(an); an.connect(audio.destination);
  const tone = (f, long, loud, shape = 'sine') => { const o = audio.createOscillator(), g = audio.createGain(), t = audio.currentTime; o.type = shape; o.frequency.value = f; g.gain.setValueAtTime(0, t); g.gain.linearRampToValueAtTime(loud, t + .02); g.gain.exponentialRampToValueAtTime(.001, t + long); o.connect(g).connect(out); o.start(t); o.stop(t + long); };
  let n = 0; const scale = [220, 261.6, 293.7, 329.6, 392, 440, 523.3], bins = new Uint8Array(128);
  timers = [setInterval(() => { if (n % 4 === 0) tone(n % 16 < 8 ? 55 : 65.4, .9, 1); tone(scale[(n * 3 + (n >> 3)) % scale.length], 1.1, .28, 'triangle'); n++; }, 340),
    setInterval(() => { an.getByteFrequencyData(bins); app().livelyAudioListener?.(Array.from(bins, v => v / 255)); }, 62)];
});
