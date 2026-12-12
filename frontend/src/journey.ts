// A journey between two towns: the heights along the way as a picture, and
// how long it takes in each month. Free of rendering, so it can be tested.

import type { BorderCrossing, Calendar, JourneyProfile } from './api/client';
import { clockText } from './daytime';
import { RELATION_COLOR } from './diplomacy';
import { toHex } from './countries';
import { formatKm } from './measure';
import { nextHighWater } from './moons';
import { formatWhole } from './ui/probe';
import { heightText, metresText, tempText } from './units';

const esc = (s: string): string => s.replace(/[&<>"]/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' })[c] ?? c);

/** What holds a traveller up, in words for a note. */
const HINDRANCE: Record<string, string> = {
  snow: 'snow on the road',
  mud: 'rain and mud',
  heat: 'the heat',
  'sea ice': 'ice at sea',
  storms: 'storms at sea',
};

const HINDRANCE_COLOR: Record<string, string> = { snow: '#cfe3f5', mud: '#a9825a', heat: '#e9843c', 'sea ice': '#9fd3e8', storms: '#7a8fd6' };

/** "12 days", "1 day", "half a day": a journey's length. */
export function daysText(days: number): string {
  if (days < 0.75) return 'half a day';
  const n = Math.round(days);
  return `${formatWhole(n)} ${n === 1 ? 'day' : 'days'}`;
}

/** The season a month falls in north of the equator; month 0 is the first after the northern spring equinox. */
export function northSeason(month: number): string {
  return ['spring', 'summer', 'autumn', 'winter'][Math.floor((((month % 12) + 12) % 12) / 3)];
}

/** "month 4, the north’s summer": how the ruler names a month of the year. */
export const monthWords = (month: number): string => `month ${month + 1}, the north’s ${northSeason(month)}`;

/** The ruler's rows about the journey through the year; none where the climate has no months or the season makes no difference. */
export function seasonRows(p: JourneyProfile): [string, string, string][] {
  const rows: [string, string, string][] = [];
  const climb = p.climbM >= 50 ? [`${heightText(p.climbM)} of climbing`] : [];
  if (p.highestM >= 400) climb.push(`highest at ${heightText(p.highestM)}`);
  const rivers = p.marks.filter((m) => m.kind === 'river');
  if (rivers.length) {
    const named = [...new Set(rivers.map((r) => r.name).filter(Boolean))];
    climb.push(named.length ? `crosses the ${named.slice(0, 3).join(', the ')}${named.length > 3 ? ' and more' : ''}` : `${rivers.length} river ${rivers.length === 1 ? 'crossing' : 'crossings'}`);
  }
  if (climb.length) rows.push(['The way', climb.join(' · '), '']);
  if (!p.months || p.months.length !== 12) {
    rows.push(['In fair weather', daysText(p.fairDays), 'the hills counted in']);
    return rows;
  }
  const best = p.months[p.best];
  const worst = p.months[p.worst];
  if (worst.days < best.days * 1.08 + 0.5) {
    rows.push(['Any time of year', daysText(best.days), best.note ? `${HINDRANCE[best.note] ?? best.note} all year` : 'the season makes little difference']);
    return rows;
  }
  rows.push(['Best time', daysText(best.days), monthWords(p.best)]);
  const why = [monthWords(p.worst), HINDRANCE[worst.note ?? ''] ?? ''].filter(Boolean).join(' · ');
  rows.push(['Worst time', daysText(worst.days), worst.closed ? `${why} · part of the way is all but shut` : why]);
  return rows;
}

/** The heights along the way: land as a filled line, sea as a flat band, with the towns, the top and the rivers marked. */
export function profileSVG(p: JourneyProfile, width = 260, height = 96): string {
  const left = 30;
  const right = 6;
  const top = 12;
  const bottom = 16;
  const w = width - left - right;
  const hgt = height - top - bottom;
  const total = Math.max(p.km, 1);
  const peak = Math.max(500, Math.ceil(p.highestM / 500) * 500);
  const x = (km: number) => left + (w * km) / total;
  const y = (m: number) => top + hgt * (1 - Math.min(m, peak) / peak);
  const f = (v: number) => v.toFixed(1);
  const parts: string[] = [];
  parts.push(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ${width} ${height}" width="${width}" height="${height}" role="img" aria-label="${esc(`Heights along the way: ${formatKm(p.km)}, highest at ${formatWhole(p.highestM)} m`)}">`);
  // The sea first, as bands along the foot.
  let from = -1;
  p.samples.forEach((s, i) => {
    const wet = !!s.sea;
    if (wet && from < 0) from = i;
    if ((!wet || i === p.samples.length - 1) && from >= 0) {
      const a = p.samples[Math.max(0, from - 1)].km;
      parts.push(`<rect x="${f(x(a))}" y="${f(y(0) - 3)}" width="${f(Math.max(1, x(s.km) - x(a)))}" height="3" fill="#3f7fb8"><title>By sea</title></rect>`);
      from = -1;
    }
  });
  const line = p.samples.map((s) => `${f(x(s.km))},${f(y(s.h))}`).join(' ');
  parts.push(`<polygon points="${f(x(0))},${f(y(0))} ${line} ${f(x(total))},${f(y(0))}" fill="#c9a66b" fill-opacity="0.28"/>`);
  parts.push(`<polyline points="${line}" fill="none" stroke="#e2c08a" stroke-width="1.4" stroke-linejoin="round"/>`);
  const text = (px: number, py: number, s: string, anchor: string, colour = '#95a2b4') =>
    `<text x="${f(px)}" y="${f(py)}" font-size="8" fill="${colour}" text-anchor="${anchor}" font-family="Inter Variable, system-ui, sans-serif">${esc(s)}</text>`;
  for (const m of p.marks) {
    const px = x(m.km);
    if (m.kind === 'river') {
      parts.push(`<line x1="${f(px)}" x2="${f(px)}" y1="${f(y(m.h))}" y2="${f(y(0))}" stroke="#5aa9e6" stroke-width="1.2"><title>${esc(m.name ? `The ${m.name}` : 'A river')} · ${formatKm(m.km)}</title></line>`);
    } else if (m.kind === 'border') {
      // A border crossed: a dashed line the whole height, in the colour of how the two countries stand.
      const b = (p.borders ?? []).find((c) => c.km === m.km && c.toName === m.name);
      const colour = b?.relation ? toHex(RELATION_COLOR[b.relation]) : '#b9b4a6';
      parts.push(
        `<line data-border="${esc(b?.relation ?? '')}" x1="${f(px)}" x2="${f(px)}" y1="${f(top)}" y2="${f(y(0))}" stroke="${colour}" stroke-width="1" stroke-dasharray="2 2"><title>${esc(b ? borderText(b) : `Into ${m.name}`)} · ${formatKm(m.km)}</title></line>`,
      );
    } else if (m.kind === 'top') {
      parts.push(`<path d="M${f(px - 3)},${f(y(m.h) - 2)} L${f(px)},${f(y(m.h) - 7)} L${f(px + 3)},${f(y(m.h) - 2)} Z" fill="#f3a73b"><title>${esc(m.name || 'The highest point')} · ${heightText(m.h)}</title></path>`);
    } else {
      parts.push(`<circle cx="${f(px)}" cy="${f(y(m.h))}" r="1.8" fill="#f6f1e3"><title>${esc(m.name)} · ${formatKm(m.km)} · ${heightText(m.h)}</title></circle>`);
    }
  }
  parts.push(text(left - 3, y(peak) + 6, heightText(peak), 'end'));
  parts.push(text(left - 3, y(0), '0', 'end'));
  parts.push(text(left, height - 3, '0', 'start'));
  parts.push(text(left + w, height - 3, formatKm(p.km), 'end'));
  parts.push('</svg>');
  return parts.join('');
}

/** The days the journey takes in each of the twelve months, as bars; a bar is coloured by what holds the traveller up. */
export function seasonSVG(p: JourneyProfile, width = 260, height = 64): string {
  if (!p.months || p.months.length !== 12) return '';
  const left = 30;
  const right = 6;
  const top = 6;
  const bottom = 14;
  const w = width - left - right;
  const hgt = height - top - bottom;
  const most = Math.max(...p.months.map((m) => m.days), 1);
  const col = w / 12;
  const f = (v: number) => v.toFixed(1);
  const parts: string[] = [];
  parts.push(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ${width} ${height}" width="${width}" height="${height}" role="img" aria-label="${esc(`The journey month by month: from ${daysText(p.months[p.best].days)} to ${daysText(p.months[p.worst].days)}`)}">`);
  p.months.forEach((m, i) => {
    const bar = (hgt * m.days) / most;
    const colour = m.note ? (HINDRANCE_COLOR[m.note] ?? '#95a2b4') : '#7fbf7a';
    const why = m.note ? ` · ${HINDRANCE[m.note] ?? m.note}${m.closed ? ', all but shut' : ''}` : '';
    const air = p.nights && m.dayC !== undefined && m.nightC !== undefined ? ` · ${degrees(m.dayC)} by day, ${degrees(m.nightC)} at night` : '';
    parts.push(`<rect x="${f(left + i * col + col * 0.16)}" y="${f(top + hgt - bar)}" width="${f(col * 0.68)}" height="${f(bar)}" fill="${colour}"${m.closed ? ' fill-opacity="0.55"' : ''}><title>${esc(`Month ${i + 1}: ${daysText(m.days)}${why}${air}`)}</title></rect>`);
  });
  const text = (px: number, py: number, s: string, anchor: string) =>
    `<text x="${f(px)}" y="${f(py)}" font-size="8" fill="#95a2b4" text-anchor="${anchor}" font-family="Inter Variable, system-ui, sans-serif">${esc(s)}</text>`;
  parts.push(text(left - 3, top + 6, `${Math.round(most)} d`, 'end'));
  for (const i of [0, 3, 6, 9]) parts.push(text(left + (i + 0.5) * col, height - 3, String(i + 1), 'middle'));
  parts.push('</svg>');
  return parts.join('');
}

// ---- the journey on the clock ---------------------------------------------------

const degrees = (v: number): string => tempText(v);

/** The month of the year a day of the clock falls in, 0 to 11: the clock's first day is the northern spring equinox. */
export function monthOfDay(calendar: Pick<Calendar, 'yearDays'> | undefined, day: number): number {
  const year = calendar && calendar.yearDays > 0 ? calendar.yearDays : 360;
  const into = (((day % year) + year) % year) / year;
  return Math.min(11, Math.floor(into * 12));
}

/** When a traveller sets out: the clock, the month, and the sky the tides follow. */
export interface JourneyNow {
  /** The moons the tides follow; without it no sailing waits for the water. */
  calendar?: Calendar;
  /** The clock, in days at longitude 0. */
  time: number;
  /** The month the traveller sets out in, 0 to 11. */
  month: number;
  /** The hours of the planet's day. */
  dayHours: number;
}

/** A sea leg as the clock has it: when the traveller reaches the quay and when the ship sails. Times are days at longitude 0. */
export interface SailingPlan {
  port: string;
  reach: number;
  sail: number;
  /** The harbour's own day, from 0, and the hour of it as a share of the day, when the ship sails. */
  day: number;
  local: number;
  /** The water the ship sails on, metres above the lowest low water; null where the tide is not waited for. */
  highM: number | null;
}

/** The least tide a ship waits for, metres at springs: below it the water hardly moves. */
const TIDE_WORTH_WAITING = 0.15;

/**
 * Every sea leg of a journey begun now: the ship leaves on the first high
 * water after the traveller reaches the quay, and the wait at one harbour
 * makes the traveller later at the next.
 */
export function sailingPlans(p: JourneyProfile, now: JourneyNow): SailingPlan[] {
  let waited = 0;
  return (p.sailings ?? []).map((s) => {
    const reach = now.time + (s.days?.[now.month] ?? s.fairDays) + waited;
    const high = now.calendar && s.rangeM >= TIDE_WORTH_WAITING ? nextHighWater(now.calendar, { site: s.site, lon: s.lon, rangeM: s.rangeM }, reach) : null;
    const sail = high ? high.time : reach;
    waited += sail - reach;
    // The harbour's own clock: east of longitude 0 it runs ahead.
    const own = sail + s.lon / 360;
    return { port: s.port, reach, sail, day: Math.floor(own), local: own - Math.floor(own), highM: high ? high.m : null };
  });
}

const hoursText = (days: number, dayHours: number): string => {
  const hours = Math.round(days * (dayHours > 0 ? dayHours : 24));
  return hours < 1 ? 'under an hour' : `${hours} ${hours === 1 ? 'hour' : 'hours'}`;
};

/** "into Venis, a rival · the border is disputed": one border crossed, in words. */
export function borderText(b: BorderCrossing): string {
  const words: Record<string, string> = { ally: 'an ally', friend: 'on good terms', neutral: 'neutral', tense: 'tense', rival: 'a rival' };
  const how = words[b.relation ?? ''] ?? '';
  return `${b.sea ? 'Lands in' : 'Into'} ${b.toName}${how ? `, ${how}` : ''}${b.disputed ? ' · the border is disputed' : ''}`;
}

/** The borders a traveller might rather go round: into a rival's land or a tense neighbour's, or over a disputed border; each country once. */
export function uneasyBorders(p: JourneyProfile): BorderCrossing[] {
  const last = p.borders?.length ? p.borders[p.borders.length - 1].to : 0;
  const seen = new Set<number>();
  return (p.borders ?? []).filter((b) => {
    if (!(b.relation === 'rival' || b.relation === 'tense' || b.disputed)) return false;
    // Home and the country the journey ends in cannot be gone round.
    if (b.to === p.home || b.to === last || seen.has(b.to)) return false;
    seen.add(b.to);
    return true;
  });
}

/**
 * The ruler's rows for a journey begun now: how long it takes in this month
 * with the waits for the tide, the afternoons and nights on the way, every
 * sailing, and the borders crossed. countryName names a country by id.
 */
export function nowRows(p: JourneyProfile, now: JourneyNow, countryName: (id: number) => string = () => ''): [string, string, string][] {
  const rows: [string, string, string][] = [];
  const plans = sailingPlans(p, now);
  const month = p.months?.length === 12 ? p.months[now.month] : null;
  const waited = plans.reduce((sum, s) => sum + (s.sail - s.reach), 0);
  if (month) {
    const wait = waited * now.dayHours >= 1 ? ` · ${hoursText(waited, now.dayHours)} of it waiting for the tide` : '';
    rows.push(['Setting out now', daysText(month.days + waited), `${monthWords(now.month)}${wait}`]);
    if (p.nights && month.dayC !== undefined && month.nightC !== undefined) {
      const ends = [month.coldC !== undefined ? `coldest night ${degrees(month.coldC)}` : '', month.hotC !== undefined ? `warmest afternoon ${degrees(month.hotC)}` : ''].filter(Boolean).join(' · ');
      rows.push(['On the way', `${degrees(month.dayC)} by day, ${degrees(month.nightC)} at night`, ends]);
    }
  }
  plans.forEach((s) => {
    const when = `day ${s.day + 1} at ${clockText(s.local, now.dayHours)}`;
    const wait = s.sail - s.reach;
    const note =
      s.highM === null
        ? now.calendar
          ? 'as soon as the ship is loaded: the water hardly moves here'
          : 'as soon as the ship is loaded'
        : `on the high water, ${metresText(s.highM)} · ${hoursText(wait, now.dayHours)} after reaching the quay · the harbour’s own clock`;
    rows.push([s.port ? `Sails from ${s.port}` : 'Puts to sea', when, note]);
  });
  return [...rows, ...borderRows(p, countryName)];
}

/** The ruler's rows for the borders a journey crosses and the countries it was told to keep out of. */
export function borderRows(p: JourneyProfile, countryName: (id: number) => string = () => ''): [string, string, string][] {
  const rows: [string, string, string][] = [];
  const borders = p.borders ?? [];
  if (borders.length) {
    const uneasy = borders.filter((b) => b.relation === 'rival' || b.relation === 'tense' || b.disputed).length;
    const value = `${borders.length} crossed${uneasy ? `, ${uneasy} uneasy` : ''}`;
    rows.push([borders.length === 1 ? 'Border' : 'Borders', value, borders.map(borderText).join(' · ')]);
  }
  const kept = (p.avoided ?? []).map(countryName).filter(Boolean);
  if (kept.length) rows.push(['Keeping out of', kept.join(', '), 'the way goes round']);
  return rows;
}
