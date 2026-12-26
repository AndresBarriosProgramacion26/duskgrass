// Runs in a world of its own inside the page: what = 'read', 'click', 'type', 'where', 'state' or 'signin'.
// The page's own scripts can't reach the list of controls kept here, but they share the document,
// so each use checks the control again.
function (what, ref, kind, name, text) {
  const most = { text: 20000, controls: 300, name: 120 };
  const clean = s => (s || '').replace(/\s+/g, ' ').trim();

  if (what === 'where') return location.href;
  if (what === 'state') return document.readyState;
  if (what === 'signin') { // is a password box being filled in? Only what the box is gets looked at, never what is in it
    let e = document.activeElement;
    for (;;) {
      let inner = e && e.shadowRoot && e.shadowRoot.activeElement;
      try { inner = inner || (e && e.tagName === 'IFRAME' && e.contentDocument.activeElement); } catch {} // another site's frame stays closed
      if (!inner) break;
      e = inner;
    }
    if (!e || e.tagName !== 'INPUT') return '';
    const hidden = (e.getAttribute('type') || '').toLowerCase() === 'password' || !['', 'none'].includes(e.ownerDocument.defaultView.getComputedStyle(e).webkitTextSecurity || '');
    return hidden ? location.protocol + '//' + location.host : '';
  }

  const seen = el => {
    const r = el.getBoundingClientRect(), s = getComputedStyle(el);
    return r.width > 0 && r.height > 0 && s.visibility !== 'hidden' && s.opacity !== '0';
  };
  const kindOf = el => {
    const tag = el.tagName, type = (el.getAttribute('type') || '').toLowerCase(), auto = (el.getAttribute('autocomplete') || '').toLowerCase();
    if (tag === 'INPUT' || tag === 'TEXTAREA') {
      if (type === 'password' || /password|one-time-code|cc-/.test(auto) ||
        /passw|\bpin\b|cvv|cvc|card.?n|\botp\b|secret/i.test([el.name, el.id, el.placeholder, el.getAttribute('aria-label')].join(' '))) return 'secret';
      if (type === 'file') return 'file';
      if (['button', 'submit', 'reset', 'image'].includes(type)) return 'button';
      if (['checkbox', 'radio'].includes(type)) return 'choice';
      if (type === 'search' || el.getAttribute('role') === 'searchbox' || el.getAttribute('role') === 'combobox' && /^q$|search/i.test(el.name)) return 'search';
      return 'field';
    }
    if (tag === 'A' && el.href) return 'link';
    if (tag === 'SELECT') return 'choice';
    if (el.isContentEditable) return 'field';
    return 'button';
  };
  const nameOf = el => clean(el.getAttribute('aria-label') ||
    (el.labels && el.labels[0] && el.labels[0].innerText) ||
    (el.tagName === 'INPUT' ? (['button', 'submit', 'reset'].includes(el.type) ? el.value : el.placeholder || el.name) : el.innerText) ||
    el.getAttribute('title') || el.getAttribute('alt') || el.querySelector('img[alt]')?.alt || el.placeholder || el.name || '').slice(0, most.name);

  // every control in the page's order, open shadow roots included; the same walk for reading and for using
  const usable = 'a[href],button,input:not([type=hidden]),textarea,select,summary,[role=button],[role=link],[role=tab],[role=menuitem],[contenteditable=""],[contenteditable=true]';
  const controls = (root, list) => {
    for (const el of root.querySelectorAll('*')) {
      if (el.shadowRoot) controls(el.shadowRoot, list);
      if (el.matches(usable) && seen(el)) list.push(el);
    }
    return list;
  };
  const all = controls(document, []);

  if (what === 'read') {
    const out = all.slice(0, most.controls).map((el, i) => {
      const kind = kindOf(el), c = { ref: 'e' + (i + 1), kind, name: nameOf(el) };
      if (kind === 'link') { c.href = el.href; if (el.hasAttribute('download')) c.saves = true; }
      if (kind === 'search') c.value = clean(el.value).slice(0, most.name);
      if (kind === 'choice') c.value = el.tagName === 'SELECT' ? clean(el.selectedOptions[0]?.text) : String(el.checked);
      return c;
    });
    // innerText leaves out most of what is hidden, where orders meant only for an AI like to sit
    const body = (document.body ? document.body.innerText : '').replace(/[ \t]+/g, ' ').replace(/\n\s*\n+/g, '\n').trim();
    return { url: location.href, title: document.title.slice(0, 300), text: body.slice(0, most.text), controls: out, cut: all.length > most.controls || body.length > most.text };
  }

  // find the control again by its place, and check that it is still the one that was asked about
  const el = all[Number(ref.slice(1)) - 1];
  if (!el || kindOf(el) !== kind || nameOf(el) !== name) return 'stale';
  el.scrollIntoView({ block: 'center' });
  if (what === 'click') { el.click(); return 'ok'; }
  if (what === 'type') {
    if (kind !== 'field' && kind !== 'search') return 'stale';
    el.focus();
    if (el.isContentEditable) el.textContent = text;
    else Object.getOwnPropertyDescriptor(Object.getPrototypeOf(el), 'value').set.call(el, text);
    el.dispatchEvent(new Event('input', { bubbles: true }));
    el.dispatchEvent(new Event('change', { bubbles: true }));
    return 'ok';
  }
  return 'stale';
}
