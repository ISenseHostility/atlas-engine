// A journey between two towns: the heights along the way as a picture, and
// how long it takes in each month. Free of rendering, so it can be tested.

import type { JourneyProfile } from './api/client';
import { formatKm } from './measure';
import { formatWhole } from './ui/probe';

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
  const climb = p.climbM >= 50 ? [`${formatWhole(p.climbM)} m of climbing`] : [];
  if (p.highestM >= 400) climb.push(`highest at ${formatWhole(p.highestM)} m`);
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
    } else if (m.kind === 'top') {
      parts.push(`<path d="M${f(px - 3)},${f(y(m.h) - 2)} L${f(px)},${f(y(m.h) - 7)} L${f(px + 3)},${f(y(m.h) - 2)} Z" fill="#f3a73b"><title>${esc(m.name || 'The highest point')} · ${formatWhole(m.h)} m</title></path>`);
    } else {
      parts.push(`<circle cx="${f(px)}" cy="${f(y(m.h))}" r="1.8" fill="#f6f1e3"><title>${esc(m.name)} · ${formatKm(m.km)} · ${formatWhole(m.h)} m</title></circle>`);
    }
  }
  parts.push(text(left - 3, y(peak) + 6, `${formatWhole(peak)} m`, 'end'));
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
    parts.push(`<rect x="${f(left + i * col + col * 0.16)}" y="${f(top + hgt - bar)}" width="${f(col * 0.68)}" height="${f(bar)}" fill="${colour}"${m.closed ? ' fill-opacity="0.55"' : ''}><title>${esc(`Month ${i + 1}: ${daysText(m.days)}${why}`)}</title></rect>`);
  });
  const text = (px: number, py: number, s: string, anchor: string) =>
    `<text x="${f(px)}" y="${f(py)}" font-size="8" fill="#95a2b4" text-anchor="${anchor}" font-family="Inter Variable, system-ui, sans-serif">${esc(s)}</text>`;
  parts.push(text(left - 3, top + 6, `${Math.round(most)} d`, 'end'));
  for (const i of [0, 3, 6, 9]) parts.push(text(left + (i + 0.5) * col, height - 3, String(i + 1), 'middle'));
  parts.push('</svg>');
  return parts.join('');
}
