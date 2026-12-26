// Fetches the file locked and opens it here. The key is after the # of the address, which a browser never sends.
(async () => {
  const say = t => document.getElementById('say').textContent = t;
  try {
    const key = Uint8Array.from(atob(location.hash.slice(1).replace(/-/g, '+').replace(/_/g, '/')), c => c.charCodeAt(0));
    if (key.length !== 32) return say('This address is not whole. Scan the code again');
    const r = await fetch(location.pathname + '/data', { cache: 'no-store' });
    if (!r.ok) return say('The PC has stopped offering it. Offer it again there');
    const reader = r.body.getReader(), parts = [], nonce = new Uint8Array(24);
    let held = new Uint8Array(0), name = null, count = 0, size = 0, got = 0, whole = false, started = false;
    for (;;) {
      const { done, value } = await reader.read();
      if (value) { const next = new Uint8Array(held.length + value.length); next.set(held); next.set(value, held.length); held = next; }
      if (!started && held.length >= 16) { nonce.set(held.subarray(0, 16)); held = held.slice(16); started = true; }
      while (started && held.length >= 4) {
        const n = new DataView(held.buffer, held.byteOffset).getUint32(0);
        if (held.length < 4 + n) break;
        const box = held.subarray(4, 4 + n);
        new DataView(nonce.buffer).setUint32(16, count++);
        let open = null;
        for (const last of [0, 1]) { nonce[23] = last; if ((open = nacl.secretbox.open(box, nonce, key))) { whole = !!last; break; } }
        if (!open) return say('It did not arrive as it was sent. Scan the code again');
        held = held.slice(4 + n);
        if (name === null) { const head = JSON.parse(new TextDecoder().decode(open)); name = head.name; size = head.size; }
        else { parts.push(open); got += open.length; say(size ? `Opening… ${Math.floor(got / size * 100)}%` : 'Opening…'); }
      }
      if (done) break;
    }
    if (!whole || got !== size) return say('Only part of it arrived. Scan the code again');
    const a = document.getElementById('save');
    a.href = URL.createObjectURL(new Blob(parts, { type: 'application/octet-stream' })); a.download = name; a.textContent = 'Save ' + name; a.style.display = 'inline-block';
    say('It is here');
  } catch (e) { say('That did not work. Scan the code again'); }
})();
