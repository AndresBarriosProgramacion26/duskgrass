/* "Make…" for the chosen files: one PDF, another kind, pages of a PDF. The helper does the work and writes new files;
   here are only the words to ask it with. */
const ENDS = { picture: 'jpg jpeg jfif png gif bmp tif tiff webp heic heif dng cr2 cr3 nef arw orf rw2 raf pef srw psd psb sketch fig kra ora xd', model: 'stl obj 3mf', subtitles: 'srt vtt', pdf: 'pdf', sound: 'mp3 wav flac m4a aac ogg opus wma aif aiff amr wv ape ac3 mka caf', video: 'mp4 mkv mov webm avi m4v wmv flv 3gp ts mts m2ts mpg mpeg ogv vob', document: 'doc docx odt rtf txt xls xlsx ods csv ppt pptx odp' };
const kind = n => Object.keys(ENDS).find(k => ENDS[k].split(' ').includes(n.split('.').pop().toLowerCase())) || '';

/* a request typed into the ask box that is about the chosen files */
export const WORDS = /^(please )?((turn|make|combine|merge|join|put|convert|save)\b.*\b(pdfs?|jpe?gs?|pngs?|webp|gif|mp3|mp4|wav|flac|m4a|webm|docx|odt|txt|xlsx|csv|srt|vtt|stl|obj|3mf|(to|into|as) (a )?(word|excel)( (document|sheet|file))?|smaller)|(combine|merge|join|split)( (these|them|this|it|these pdfs|this pdf))?$|(compress|shrink|rotate)( (these|them|this|it|pages?)\b.*| left| right)?$|(remove|delete|take out|extract) pages? .+|(watermark|stamp|add (the )?(text|watermark|stamp)) .+|(zip|pack|unzip|unpack|extract)( (these|them|this|it|up))*|(make |into |in |to )?(a |one )?zip( file)?|(to|as) (an? )?(jpg|png|pdf|mp3|mp4|docx|csv|stl|obj|3mf|srt|vtt)$|one pdf$|sign( (this|it|these|them|the (pdf|document|file)|this (pdf|document|file)|these (pdfs|documents|files)))?( (on )?(page \d+|every page|all pages|each page))?( (on|at|in) the (bottom|top) (left|right|middle|cent(er|re)))?$|add my signature\b.*|(this is|save this as|use this as|keep this as|forget|remove|delete) my signature$|(read|get|copy|extract|grab|pull)( out)?( all)?( the)? (text|words|writing)\b.*|(read|ocr)( (these|them|this|it)( (pictures?|photos?|images?|pdfs?|pages?|screenshots?|scans?|files?))?| (the |my )?((last|latest|newest) )?(screenshot|scan))?$|what does (this|it|(my |the )?((last|latest|newest) )?screenshot) say|make\b.*\bsearchable$|(a )?searchable pdf$|(resize|scale|downscale|halve)( (down|these|them|this|it|to|the (files?|pictures?|photos?|images?|videos?|screenshots?)|my (last |latest |newest )?screenshot)\b.*)?$|(shrink|reduce|make|compress|get|fit)\b.*(\d ?(%|percent|px|pixels|wide|tall|high|mb)|\d{3,4} ?p|\bhalf( the)?( size)?|\d ?[x×] ?\d+))/i;
/* anything about a password. It is never sent anywhere as typed, in case the password is in it: the tools ask for it */
export const LOCK = /^(please )?((password[- ]?protect|protect|lock|encrypt|unlock|decrypt) (this|it|these|them|(the |this |these )?(pdfs?|documents?|files?))\b.*|password[- ]?protect\b.*|(add|set|put) (a )?password\b.*|(remove|take off|delete) (the |its )?password\b.*)$/i;
const UNLOCKS = /^(please )?(unlock|decrypt|remove|take off|delete)\b/i;
/* "sign" alone is not offered as words: "sign out" is something else */
export const SIGNING = /^(please )?(sign\b|add my signature|(this is|save this as|use this as|keep this as|forget|remove|delete) my signature)/i;
/* the newest screenshot is meant, whatever is chosen; "this screenshot" is it too when nothing is */
export const OWN_SHOT = /\b(my|last|latest|newest) screenshot\b/i, SHOT = /\bscreenshot\b/i;
export const ADDRESS = /^download ((https?:\/\/\S+)( .+)?)$/i;   // with what to do with it afterwards
export const ARCHIVE = /\.(zip|7z|rar|tar|tgz|gz|xz|zst|tzst|bz2|cbz|cbr|jar|apk)$/i;
/* “put it in Business”, for what is chosen or was made last */
export const PUT = /^(?:please )?(?:put|move) (?:it|this|these|them|that) (?:in|into|to) (?:my |the )?(.+?)(?: files| folder)?$/i;

export function choices(names) {
  const kinds = names.map(kind), all = (...k) => kinds.every(x => k.includes(x)), out = [];
  if (!kinds.length) return out;
  if (all('pdf', 'picture', 'document') && (names.length > 1 || !all('pdf'))) out.push(['One PDF', 'one pdf']);
  if (all('picture')) out.push(['To JPG', 'to jpg'], ['To PNG', 'to png']);
  if (all('sound', 'video')) out.push(['To MP3', 'to mp3']);
  if (all('video')) out.push(['To MP4', 'to mp4']);
  if (all('model')) out.push(['To STL', 'to stl'], ['To 3MF', 'to 3mf'], ['To OBJ', 'to obj'], ['To PNG', 'to png']);
  if (all('subtitles')) out.push(['To SRT', 'to srt'], ['To VTT', 'to vtt']);
  const ends = names.map(n => n.split('.').pop().toLowerCase()), every = list => ends.every(e => list.includes(e));
  if (every(['pdf', 'doc', 'odt', 'rtf'])) out.push(['To Word', 'to docx']);
  if (every(['xls', 'xlsx', 'ods'])) out.push(['To CSV', 'to csv']);
  if (all('pdf')) out.push(['Turn right', 'rotate right'], ['Split', 'split'], ['Sign', 'sign this'], ['Lock', 'lock this']);
  if (all('pdf') || all('picture') || all('video')) out.push(['Make smaller', 'make smaller']);
  if (all('pdf', 'picture')) out.push(['Read text', 'read text']);
  return out;
}

/* what needs no reading of words: a zip, and what is in one */
const ZIP = /^(?:please )?(?:(?:zip|pack)(?: (?:it|this|these|them|up))*|(?:(?:make|turn|put) (?:it |this |these |them )?(?:into |in |to |as )?)?(?:a |one )?zip(?: file)?)$/i, OPEN = /^(?:please )?(?:unzip|unpack|extract)(?: (?:it|this))?$/i;
export function making({ el, button, post, say, archive, S, writeNote }) {
  let on = '', typed = '', why = '', secret = '';   // secret is the words that wait for a password
  const key = (dir, names) => JSON.stringify([dir, names]);
  /* gives why it did not work, or nothing */
  async function words(dir, names, text) {
    if (ZIP.test(text.trim())) return await archive('zip', dir, names, '', true) || ''; if (OPEN.test(text.trim()) && names.length === 1) return await archive('extract', dir, names, '', true) || '';
    const r = await post('make', { dir, names, words: text }); return r.ok ? '' : (await r.text()).trim() || 'That didn’t happen';
  }
  function start(dir, names, words = '') { on = key(dir, names); typed = why = ''; secret = LOCK.test(words) ? (UNLOCKS.test(words) ? 'unlock this pdf' : 'lock this pdf') : ''; }
  return {
    start,
    stop() { const was = !!on; on = ''; return was; },
    words,
    /* the tools that stand in the list's place while something is being made, or nothing */
    tools(dir, names, redraw, done) {
      if (on !== key(dir, names)) return null;
      const end = () => { on = ''; redraw(); };
      if (secret) {
        const open = secret.startsWith('unlock'), i = el('input', 'name'); i.type = 'password'; i.autocomplete = 'off'; i.placeholder = open ? 'Its password' : 'A new password'; i.setAttribute('aria-label', open ? 'Password of the PDF' : 'New password for the PDF');
        const go = async () => { if (!i.value) return i.focus(); const r = await post('make', { dir, names, words: secret, secret: i.value }); if (r.ok) { on = secret = ''; done(); } else { say((await r.text()).trim() || 'That did not work'); i.select(); } };
        const show = button('btn', 'Show', () => { i.type = i.type === 'text' ? 'password' : 'text'; show.textContent = i.type === 'text' ? 'Hide' : 'Show'; i.focus(); });
        i.addEventListener('keydown', e => { e.stopPropagation(); if (e.key === 'Enter') go(); if (e.key === 'Escape') end(); }); setTimeout(() => i.focus());
        return [i, show, button('btn main', open ? 'Unlock it' : 'Lock it', go), !open && el('span', 'quiet', 'A forgotten password can’t be got back'), button('btn making', 'Cancel', end)].filter(Boolean);
      }
      const run = async text => { if (!text.trim()) return; if (LOCK.test(text.trim())) { start(dir, names, text.trim()); return redraw(); } why = await words(dir, names, text); if (!why) { on = ''; done(); } else { say(why); redraw(); } };
      const list = [...choices(names), names.length === 1 && ARCHIVE.test(names[0]) ? ['Extract', 'extract'] : ['A zip', 'zip']], note = S.state?.capture && button('btn', 'A note about ' + (names.length === 1 ? 'it' : 'them'), () => { on = ''; writeNote(names); });
      const go = list.map(([name, words]) => button('btn', name, () => run(words))), stop = button('btn making', 'Cancel', end); if (list.length < 2) return [...go, note, stop].filter(Boolean);   // no words fit such a file
      const i = el('input', 'name'); i.value = typed; i.placeholder = 'Or say what, such as remove page 2'; i.setAttribute('aria-label', 'What to make from the chosen files');
      i.addEventListener('input', () => { typed = i.value; });
      i.addEventListener('keydown', e => { e.stopPropagation(); if (e.key === 'Enter') run(i.value); if (e.key === 'Escape') end(); });
      return [...go, note, i, stop].filter(Boolean);
    },
  };
}
