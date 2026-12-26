'use strict';
/* Plain ways of asking for two everyday things, understood at once and without the AI: to pick up where the work was left, and to
   have a folder put away. The whole sentence has to fit; one that says anything more is left for the AI. */
const any = (...l) => '(?:' + l.join('|') + ')', maybe = (...l) => '(?:' + l.join('|') + ')?', whole = s => new RegExp('^' + s.replaceAll(' ', '\\s*') + '$');   // a space here may be nothing: the words are held apart by \b
const when = maybe('last time', 'last night', 'last', 'yesterday', 'before', 'earlier', 'today', 'this morning', 'the other day', 'before the break');

const asks = new RegExp('^' + any('please', 'hey', 'hi', 'ok(?:ay)?', 'right', 'so', 'now', 'just', 'duskgrass', "let'?s", 'let me', 'help me(?: to)?', '(?:can|could|would|will) (?:you|we|i)', "i(?:'d| would) like(?: you)? to", 'i (?:want|need)(?: you)? to', 'time to', 'go ahead and') + '\\s+');
const ends = /\s+(?:please|now|again|for me|thanks|thank you|then)$/;
/* the words alone: no capitals, no punctuation, and none of the politeness around them */
export function bare(q) {
  let s = q.toLowerCase().replace(/[’‘]/g, "'").replace(/[^\p{L}\p{N}']+/gu, ' ').trim(), was; do { was = s; s = s.replace(asks, '').replace(ends, ''); } while (s !== was);
  return s;
}

/* ---------- pick up where I left off ---------- */
const left = `\\b${any('where', 'wherever', 'whatever', 'what', 'the (?:place|point|thing|spot|work)(?: (?:where|that))?')}\\b ${any('i', 'we')} \\b${maybe('last', 'had', 'just')} ${any('left', 'stopped', 'was', 'were', 'had', 'got', 'finished')}\\b ${maybe('it', 'things', 'off', 'to', 'at', 'up to', 'open', 'doing', 'working on', 'busy with', 'in the middle of', 'it off', 'things off', 'last working on', 'working')} ${when}`;
const again = any('(?:pick|take)(?: (?:it|this|things|everything|my work|the work|work))?(?: back)? up', '(?:pick|take) up(?: (?:my work|the work|work|things))?', 'carry on', 'continue', 'resume', 'go on', 'keep going', 'keep working', 'start(?: again)?', '(?:get|go|jump|head)(?: right| straight)? back', 'return', '(?:take|bring|put|get) me(?: right| straight)?(?: back)?', '(?:open|show me|show|reopen|restore|bring back)', 'go', 'back');
const link = maybe('in', 'from', 'to', 'with', 'at', 'on', 'into');
const WHERE = whole(`${again} \\b${maybe('with', 'on')} ${maybe('my work', 'the work', 'work', 'working', 'things')} \\b${link} ${maybe('right', 'exactly', 'just')} ${left}`);
const WAS = whole(any(`where (?:was|were) ${any('i', 'we')}(?: up to| at| working)? ${when}`, `where did ${any('i', 'we')} (?:leave|stop|get to|get up to)(?: it| off| things| working)* ${when}`, `what (?:was|were) ${any('i', 'we')} (?:last )?(?:doing|working on|up to|in the middle of|busy with|on) ${when}`));
const LAST = whole(`${any('(?:pick|take)(?: back)? up', 'carry on', 'continue', 'resume', '(?:get|go|jump|head)(?: right| straight)? back', 'return', '(?:take|bring|put|get) me back', 'reopen', 'restore', 'bring back', 'open', 'back')} ${link} \\b${any(`${any('my', 'the', 'our')} (?:last|previous|latest|unfinished|earlier) (?:work|task|thing|job|project|area|place|session)`, `${any("yesterday's", "last night's", "last time's", "this morning's", "last week's", "today's")} (?:work|session|tasks?|things|stuff)`, `(?:my|the) (?:work|session|things) (?:from|of) ${any('last time', 'last night', 'yesterday', 'before', 'earlier', 'this morning', 'last week', 'the other day')}`, `${any('my work', 'the work', 'work', 'working', 'my session', 'the session', 'what i was doing', 'what i was working on')} ${when}`)}`);
const TIME = whole(`${any('(?:pick|take)(?: (?:it|this|things))?(?: back)? up', 'carry on', 'continue', 'resume', 'keep going', 'go on', 'start again')} from ${any('last time', 'last night', 'yesterday', 'before', 'earlier', 'this morning', 'the other day')}`);
const INTO = new RegExp(`^${any('(?:pick|take)(?: back)? up', 'carry on', 'continue', 'resume', '(?:get|go|jump|head)(?: right| straight)? back', 'return', '(?:take|bring|put|get) me back', 'back')}(?: ${any('in', 'to', 'with', 'on', 'into', 'working on')})?(?: ${any('my', 'the', 'our')})? (.+?)(?: ${any('work', 'stuff', 'things')})?(?: (?:from )?${left.replaceAll(' ', '\\s*')})?$`);

/* true for the last area, the id of the one that is named, or '' when it is something else. areas: [{ id, name, words }] */
export function pickUp(q, areas = []) {
  const s = bare(q); if (WHERE.test(s) || WAS.test(s) || LAST.test(s) || TIME.test(s)) return true;
  const end = / (?:in|on|with|for) (?:my |the )?(\S.*)$/.exec(s), named = n => n && areas.find(a => [a.name, a.id, ...(a.words || [])].some(w => bare(w) === n))?.id;
  return named(INTO.exec(s)?.[1]) || end && WHERE.test(s.slice(0, end.index)) && named(end[1]) || '';
}

/* ---------- put this away ---------- */
const downloads = `(?:(?:all|everything|the files|the stuff|the things|files|stuff) (?:of |in |from )?)?(?:my |the )?(?:downloads?(?: (?:folder|stuff|things|files))?|downloaded (?:files|things|stuff)|files (?:i(?:'ve| have)? downloaded|(?:in|from) (?:my |the )?downloads?(?: folder)?)|what i(?:'ve| have)? downloaded)`;
const desktop = `(?:(?:all|everything|the files|the stuff|the things|files|stuff|the icons) (?:of |on |from )?)?(?:my |the )?(?:desktop(?: (?:folder|files|icons|stuff|things))?|files on (?:my |the )?desktop)`;
const these = any('this', 'it', 'that', 'these', 'those', 'them', 'everything(?: here| in here)?', '(?:all )?(?:of )?(?:this|these|those|that|the|my)(?: (?:mess|folder|stuff|files|things|lot|clutter))?', '(?:files|stuff|things)', 'all of it', 'all');
const what = `(?:(?<down>${downloads})|(?<desk>${desktop})|(?<these>${these}))`, gap = s => new RegExp('^' + s + '$');
const belongs = "(?:where|to where|into place|in place|(?:back )?in(?:to)? (?:its|their|the)(?: own)?(?: right| proper| correct)? (?:places?|folders?|homes?|spots?)|to (?:its|their|the)(?: own)?(?: right| proper| correct) (?:places?|folders?))(?: (?:it|they|everything|each)(?: all)?(?: belongs?| goe?s?| should (?:go|be)))?";
const AWAY = [`(?:put|clear|tidy|file|pack|move) ${what} away`, `(?:put|file|tidy|pack) away ${what}`, `(?:put|move|sort|file) ${what} ${belongs}`, `(?:tidy|clean|sort|clear) ${what} (?:up|out)`, `(?:tidy|clean|clear) up ${what}`, `sort out ${what}`, `(?:tidy|organi[sz]e|declutter|arrange) ${what}`, `get ${what} (?:tidy|tidied|sorted|organi[sz]ed|in order|cleaned up)`, `${what} (?:is|are|looks?)(?: such| in)? a(?: bit of a| total| real)? mess`, `(?:tidy|clean)(?: up)? here`, '(?:tidy up|clean up|put away)', `file ${any('these', 'those', 'all this', 'all these', 'all of this', 'all of these')}`].map(gap);
const NAMED = gap(`(?:clean|clear|sort|file)(?: out| through)? (?:(?<down>${downloads})|(?<desk>${desktop})|(?:(?:all )?(?:of )?(?:this|these|those|the|my) )(?:files|folder|mess|stuff))`);   // with “this” alone it could mean something else

/* 'downloads', 'desktop', 'this' for the folder on the screen, or '' */
export function putAway(q) {
  const s = bare(q); for (const r of [...AWAY, NAMED]) { const g = r.exec(s)?.groups; if (g) return g.down ? 'downloads' : g.desk ? 'desktop' : 'this'; if (r.test(s)) return 'this'; }
  return '';
}
