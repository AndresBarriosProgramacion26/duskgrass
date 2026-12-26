/* Reading aloud, and Windows' text size. Only voices that are on this PC are used: the others send the words away. */

/* Text in lists, questions, Start and the bar is drawn this much larger (access.css). The bar has one low line, so it stops sooner. */
export function larger(percent, most = 2.25) {
  document.documentElement.style.setProperty('--larger', String(Math.min(most, Math.max(1, (percent || 100) / 100))));
}

const voiceHere = () => { const l = speechSynthesis.getVoices().filter(v => v.localService), want = navigator.language.slice(0, 2); return l.find(v => v.default && v.lang.startsWith(want)) || l.find(v => v.lang.startsWith(want)) || l[0]; };
/* one breath at a time: a very long utterance is cut off by the browser */
export const breaths = text => text.split(/\n+|(?<=[.!?])\s+/).flatMap(s => s.match(/.{1,200}(\s|$)|.{1,200}/g) || []).map(s => s.trim()).filter(Boolean);

export function reading({ $, say }) {
  speechSynthesis.getVoices();   // the list is filled only after it was first asked for
  let speaking = false, turn = 0;
  const shown = e => e && e.offsetParent !== null && e.innerText.trim();
  /* what is chosen with the mouse; else the row or file the keyboard is on; else the answer, the open page, the day */
  function words() {
    const picked = String(getSelection()).trim(); if (picked) return picked;
    const at = document.activeElement?.closest?.('#open .row, #open .file, .askcard, #launch'); if (at) return at.innerText;
    const asked = $('asks'); if (!asked.hidden) return asked.innerText;
    if ($('reply').classList.contains('on') && $('reply').innerText.trim()) return $('reply').innerText;
    return (shown($('open').closest('.view.on') && $('open')) || shown($('today')) || '').toString();
  }
  function stop() { if (!speaking) return false; speaking = false; turn++; speechSynthesis.cancel(); return true; }
  function speak(text) {
    stop(); const voice = voiceHere(), parts = breaths(text || '');
    if (!voice) return say('Windows has no voice on this PC that reads without the internet');
    if (!parts.length) return say('There is nothing here to read');
    const me = ++turn; speaking = true;
    parts.forEach((p, i) => { const u = new SpeechSynthesisUtterance(p); u.voice = voice; u.lang = voice.lang; if (i === parts.length - 1) u.onend = u.onerror = () => { if (me === turn) speaking = false; }; speechSynthesis.speak(u); });
  }
  return { words, say: speak, stop, toggle: () => stop() || speak(words()) };
}
