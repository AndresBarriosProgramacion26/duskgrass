'use strict';
/* Quiet things to come across. Each answers only its whole phrase, so none stands in the way of a search; none makes a sound or keeps anything
   running; and all of them are gone with "Small surprises". Not listed anywhere else on purpose. */
import * as sky from './sky.js';

const BY_HOUR = h => h >= 5 && h < 12 ? 'Good morning' : h >= 12 && h < 17 ? 'Good afternoon' : 'Good evening';
const SEASONS = { winter: 'Winter', spring: 'Spring', summer: 'Summer', autumn: 'Autumn', monsoon: 'The monsoon', after: 'After the rains', dry: 'The dry season' };

/* whole days to the next full moon, 0 when it is full now */
export function toFull(t) {
  if (sky.phaseName(sky.phase(t)) === 'Full moon') return 0;
  let was = sky.phase(t);
  for (let h = 3; h <= 32 * 24; h += 3) { const is = sky.phase(t + h * 36e5); if (was < 180 && is >= 180) return Math.max(1, Math.round(h / 24)); was = is; }
}

/* the rows for a phrase, or none */
export function typed(words, { field, say, writeGrass, now, zone }) {
  const t = words.replace(/[.!?]+$/, ''), row = (name, kind, run) => [{ name, kind, run }];
  if (/^(?:hello|good (?:morning|afternoon|evening))$/.test(t)) { const hi = BY_HOUR(new Date(now).getHours()); return row(hi, 'The grass answers', () => { field.gust?.(); say(hi); }); }
  if (/^(?:thank you|thanks)(?: duskgrass)?$/.test(t)) return row('You’re welcome', 'Any time of day', () => { field.gust?.(); say('You’re welcome'); });
  if (/^(?:(?:what(?:['’]?s| is) the moon(?: (?:doing|like))?)|(?:the )?moon tonight|tonight['’]?s moon)$/.test(t)) {
    const name = sky.phaseName(sky.phase(now)), days = toFull(now), when = days === 0 ? 'Full tonight' : `Full in ${days} day${days === 1 ? '' : 's'}`;
    return row(name, when, () => say(days === 0 ? name : name + '. ' + when));
  }
  if (/^(?:what season is it|which season is it)$/.test(t)) { const name = SEASONS[sky.season(now, zone).name]; return row(name, 'The breeze and the light follow it', () => { field.gust?.(); say(name + ', where this PC is set'); }); }
  if (/^make a wish$/.test(t)) { const night = sky.dark(now) > .5; return row('Make a wish', night ? 'Watch the sky' : 'Stars come out after dark', () => { if (!night) return say('Ask again after dark'); field.star?.(); say('Kept between you and the field'); }); }
  if (/^(?:what(?: is|['’]s) duskgrass|why duskgrass)$/.test(t)) return row('Duskgrass', 'Grass at the end of the day', () => writeGrass('duskgrass'));
  return [];
}

/* what was finished a year ago to the day, as one line; '' when there is nothing to say */
export function yearAgo(days, now) {
  const d = new Date(now), was = `${d.getFullYear() - 1}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`, did = days?.find(x => x.day === was)?.did;
  return !did?.length ? '' : did.length === 1 ? `A year ago today you finished ${did[0].text}` : `A year ago today you finished ${did.length} things`;
}
