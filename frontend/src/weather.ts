// The weather of a day: the Weather layer's key, a day in words, a run of
// days as a small picture, and a journey followed day by day. The server
// makes the weather from the climate; this file only says it, in the units
// picked. Free of rendering, so it can be tested.

import type { JourneyLog, JourneyLogDay, WeatherDay } from './api/client';
import { tempAtHour } from './climatechart';
import { clockText } from './daytime';
import { OKABE_ITO } from './palettes';
import { GLYPH } from './patterns';
import { distanceText, INCHES_PER_MM, metresText, speedText, tempText, unitSystem } from './units';

/** One kind of day, as the weather layer numbers them. */
export interface Sky {
  id: number;
  key: string;
  name: string;
  color: string;
  /** The colour in the palette safe for colour-blind eyes, and the glyph laid over it with Patterns on. */
  safe: string;
  glyph: number;
}

/** The skies by id, as the server's table has them. Clear and fair days are left as the terrain on the map. */
export const SKIES: Sky[] = [
  { id: 1, key: 'clear', name: 'Clear', color: '#f4d35e', safe: OKABE_ITO.yellow, glyph: -1 },
  { id: 2, key: 'fair', name: 'Fair, some cloud', color: '#d9d7a8', safe: '#e8e4b8', glyph: -1 },
  { id: 3, key: 'cloudy', name: 'Overcast', color: '#a9b1ba', safe: '#b5b5b5', glyph: GLYPH.hlines },
  { id: 4, key: 'fog', name: 'Fog', color: '#c9c2d6', safe: '#d9d9d9', glyph: GLYPH.dots },
  { id: 5, key: 'showers', name: 'Showers', color: '#8fc1e3', safe: OKABE_ITO.sky, glyph: GLYPH.dots },
  { id: 6, key: 'rain', name: 'Rain', color: '#4f9fdc', safe: '#3a8fd0', glyph: GLYPH.vlines },
  { id: 7, key: 'downpour', name: 'Heavy rain', color: '#2a5fb0', safe: OKABE_ITO.blue, glyph: GLYPH.hatch },
  { id: 8, key: 'thunder', name: 'Thunderstorm', color: '#7a4fc2', safe: OKABE_ITO.purple, glyph: GLYPH.crosshatch },
  { id: 9, key: 'sleet', name: 'Sleet', color: '#9fd3d0', safe: OKABE_ITO.green, glyph: GLYPH.tundra },
  { id: 10, key: 'snow', name: 'Snow', color: '#f2f6fa', safe: '#ffffff', glyph: GLYPH.snow },
  { id: 11, key: 'blizzard', name: 'Blizzard', color: '#b6c9e6', safe: '#c8d4e8', glyph: GLYPH.snow },
  { id: 12, key: 'gale', name: 'Gale', color: '#e0a35a', safe: OKABE_ITO.orange, glyph: GLYPH.waves },
  { id: 13, key: 'storm', name: 'Storm', color: '#c2553f', safe: OKABE_ITO.vermillion, glyph: GLYPH.waves },
  { id: 14, key: 'greatstorm', name: 'Great storm', color: '#8c1d40', safe: '#000000', glyph: GLYPH.rings },
];

/** The skies the map leaves as terrain: a clear day and a fair one. */
export const OPEN_SKIES = new Set([1, 2]);

export const skyOf = (id: number): Sky | undefined => SKIES.find((s) => s.id === id);
export const skyName = (id: number): string => skyOf(id)?.name ?? '';

const POINTS = ['north', 'north-east', 'east', 'south-east', 'south', 'south-west', 'west', 'north-west'];

/** A direction in degrees clockwise from north, as one of eight points: "south-west". */
export const compassWord = (deg: number): string => POINTS[Math.round((((deg % 360) + 360) % 360) / 45) % 8];

/** The wind in words: "calm", "a breeze from the south-west, 6 m/s". */
export function windText(d: Pick<WeatherDay, 'windMs' | 'windFrom'>): string {
  if (d.windMs < 1.5) return 'calm';
  const word = d.windMs < 5.5 ? 'a light wind' : d.windMs < 11 ? 'a fresh wind' : d.windMs < 17 ? 'a strong wind' : d.windMs < 28 ? 'a gale' : 'a hurricane wind';
  return `${word} from the ${compassWord(d.windFrom)}, ${speedText(d.windMs)}`;
}

/** What falls in a day: "5.2 mm of rain", "about 8 cm of snow"; '' for a dry day. A mm of water is about a cm of snow. */
export function fallText(d: Pick<WeatherDay, 'rainMm' | 'snow'>): string {
  if (!(d.rainMm > 0)) return '';
  const imperial = unitSystem() === 'imperial';
  if (d.snow) {
    const cm = d.rainMm;
    if (imperial) return `about ${Math.max(0.1, cm / 2.54).toFixed(cm / 2.54 >= 10 ? 0 : 1)} in of snow`;
    return `about ${cm >= 10 ? cm.toFixed(0) : cm.toFixed(1).replace(/\.0$/, '')} cm of snow`;
  }
  if (imperial) return `${Math.max(0.01, d.rainMm * INCHES_PER_MM).toFixed(2)} in of rain`;
  return `${d.rainMm >= 10 ? d.rainMm.toFixed(0) : d.rainMm.toFixed(1)} mm of rain`;
}

/** "9 to 16 °C": the cold before dawn and the afternoon. */
export function rangeText(d: Pick<WeatherDay, 'lowC' | 'highC'>): string {
  return `${tempText(d.lowC).replace(/ °[CF]$/, '')} to ${tempText(d.highC)}`;
}

/** The temperature at an hour of a day, °C; local is the time of day as a share of the day. */
export const tempAt = (d: Pick<WeatherDay, 'lowC' | 'highC'>, local: number): number => tempAtHour((d.highC + d.lowC) / 2, d.highC - d.lowC, local);

/**
 * A day in a line: "Rain · 9 to 16 °C · 5.2 mm of rain · a fresh wind from
 * the south-west, 6 m/s", and with the hour of the clock given, as a share
 * of the day, what it is now.
 */
export function dayText(d: WeatherDay, local: number | null = null): string {
  const parts = [skyName(d.skyId) || d.sky, rangeText(d)];
  if (local !== null) parts[1] += `, ${tempText(tempAt(d, local))} now`;
  const fall = fallText(d);
  if (fall) parts.push(fall);
  parts.push(windText(d));
  if (d.ice) parts.push('the sea is frozen');
  return parts.join(' · ');
}

const esc = (s: string): string => s.replace(/[&<>"]/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' })[c] ?? c);

/**
 * A run of days as a small picture: a chip of each day's sky along the top,
 * under it the day from its cold night to its warm afternoon as a bar, and
 * the rain as blue bars from the foot. The first day is the clock's.
 */
export function forecastSVG(days: WeatherDay[], width = 188, height = 70): string {
  if (!days.length) return '';
  const left = 24;
  const right = 6;
  const top = 12;
  const bottom = 12;
  const w = width - left - right;
  const hgt = height - top - bottom;
  const col = w / days.length;
  const lo = Math.floor(Math.min(...days.map((d) => d.lowC)) / 5) * 5;
  const hi = Math.max(lo + 10, Math.ceil(Math.max(...days.map((d) => d.highC)) / 5) * 5);
  const wet = Math.max(10, ...days.map((d) => d.rainMm));
  const y = (t: number) => top + hgt * (1 - (t - lo) / (hi - lo));
  const f = (v: number) => v.toFixed(1);
  const parts: string[] = [];
  const said = `The weather of ${days.length} days from day ${days[0].day + 1}: ${days.map((d) => (skyName(d.skyId) || d.sky).toLowerCase()).join(', ')}`;
  parts.push(`<svg class="forecast" xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ${width} ${height}" width="${width}" height="${height}" role="img" aria-label="${esc(said)}">`);
  if (lo < 0 && hi > 0) parts.push(`<line x1="${left}" x2="${left + w}" y1="${f(y(0))}" y2="${f(y(0))}" stroke="#95a2b4" stroke-width="0.8" stroke-dasharray="2 2"/>`);
  days.forEach((d, i) => {
    const x = left + i * col;
    const sky = skyOf(d.skyId);
    const title = `<title>${esc(`Day ${d.day + 1}: ${dayText(d)}`)}</title>`;
    if (d.rainMm > 0) {
      const bar = (hgt * 0.6 * d.rainMm) / wet;
      parts.push(`<rect x="${f(x + col * 0.2)}" y="${f(top + hgt - bar)}" width="${f(col * 0.6)}" height="${f(bar)}" fill="${d.snow ? '#dfe9f3' : '#4f9fdc'}" fill-opacity="0.55"/>`);
    }
    parts.push(`<rect x="${f(x + col * 0.36)}" y="${f(y(d.highC))}" width="${f(col * 0.28)}" height="${f(Math.max(1.5, y(d.lowC) - y(d.highC)))}" rx="1.5" fill="#f3a73b"/>`);
    parts.push(`<rect class="forecast-sky" data-sky="${esc(d.sky)}" x="${f(x + col * 0.12)}" y="2" width="${f(col * 0.76)}" height="6" rx="2" fill="${sky?.color ?? '#95a2b4'}"/>`);
    // The whole column answers to the pointer.
    parts.push(`<rect x="${f(x)}" y="0" width="${f(col)}" height="${height}" fill="transparent">${title}</rect>`);
  });
  const label = (px: number, py: number, text: string, anchor: string, colour = '#95a2b4') =>
    `<text x="${f(px)}" y="${f(py)}" font-size="8" fill="${colour}" text-anchor="${anchor}" font-family="Inter Variable, system-ui, sans-serif">${esc(text)}</text>`;
  const ends = (t: number) => tempText(t).replace(/ °[CF]$/, '°');
  parts.push(label(left - 3, y(hi) + 6, ends(hi), 'end', '#f3a73b'));
  parts.push(label(left - 3, y(lo), ends(lo), 'end', '#f3a73b'));
  parts.push(label(left + col / 2, height - 2, `day ${days[0].day + 1}`, 'middle'));
  if (days.length > 3) parts.push(label(left + w - col / 2, height - 2, String(days[days.length - 1].day + 1), 'middle'));
  parts.push('</svg>');
  return parts.join('');
}

/** One line under a run of days: "rain on 3 of 7 days · 4 to 19 °C". */
export function forecastCaption(days: WeatherDay[]): string {
  if (!days.length) return '';
  const wet = days.filter((d) => d.rainMm > 0);
  const snow = wet.filter((d) => d.snow).length;
  const what = snow === wet.length && snow > 0 ? 'snow' : snow > 0 ? 'rain or snow' : 'rain';
  const span = `${days.length} ${days.length === 1 ? 'day' : 'days'}`;
  const fall = wet.length ? `${what} on ${wet.length} of ${span}` : `dry for ${span}`;
  return `${fall} · ${rangeText({ lowC: Math.min(...days.map((d) => d.lowC)), highC: Math.max(...days.map((d) => d.highC)) })}`;
}

// ---- a journey day by day -----------------------------------------------------

/** What held a traveller up on a day, in words. */
export const LOG_NOTE: Record<string, string> = {
  snow: 'snow on the road',
  mud: 'rain and mud',
  heat: 'the heat',
  'sea ice': 'ice at sea',
  storms: 'a storm',
  calm: 'becalmed',
  headwind: 'beating against the wind',
  fog: 'fog',
  tide: 'waiting for the tide',
  harbour: 'held in harbour',
};

const HELD: Record<string, string> = { storms: 'by a storm', 'sea ice': 'by ice', calm: 'by a calm' };

const wholeDays = (days: number): string => {
  if (days < 0.75) return 'half a day';
  const n = Math.round(days);
  return `${n.toLocaleString('en-US')} ${n === 1 ? 'day' : 'days'}`;
};

const hoursText = (days: number, dayHours: number): string => {
  const hours = Math.round(days * (dayHours > 0 ? dayHours : 24));
  return hours < 1 ? 'under an hour' : `${hours} ${hours === 1 ? 'hour' : 'hours'}`;
};

/** A wait in words: hours under a day, days from there. */
const waitText = (days: number, dayHours: number): string => (days < 1 ? hoursText(days, dayHours) : wholeDays(days));

/** "day 14 at 16:20": a moment by the clock of a place, given in days at longitude 0 and the place's longitude in degrees. */
export function momentText(time: number, lonDeg: number, dayHours: number): string {
  const own = time + lonDeg / 360;
  const day = Math.floor(own);
  return `day ${day + 1} at ${clockText(own - day, dayHours)}`;
}

/**
 * The ruler's rows for a journey followed day by day: how long it takes
 * from now and when it ends, the weather met on the way, and every sailing
 * with what it waited for.
 */
export function logRows(log: JourneyLog, dayHours: number): [string, string, string][] {
  const rows: [string, string, string][] = [];
  if (!log.entries.length) return rows;
  const last = log.entries[log.entries.length - 1];
  const waits = [
    log.tideDays * dayHours >= 1 ? `${waitText(log.tideDays, dayHours)} waiting for the tide` : '',
    log.heldDays > 0 ? `${waitText(log.heldDays, dayHours)} held in harbour by the weather` : '',
  ].filter(Boolean);
  const ends = log.done ? `arriving on ${momentText(log.arrive, last.lon, dayHours)} there` : 'not there yet when the log ends';
  rows.push(['Setting out now', log.done ? wholeDays(log.days) : `more than ${wholeDays(log.days)}`, [ends, ...waits].join(' · ')]);
  const days = log.entries.map((e) => e.weather);
  const wet = days.filter((d) => d.rainMm > 0).length;
  const slowed = log.entries.filter((e) => e.note && e.note !== 'tide').length;
  const cold = Math.min(...days.map((d) => d.lowC));
  const hot = Math.max(...days.map((d) => d.highC));
  rows.push([
    'Weather on the way',
    wet ? `rain or snow on ${wet} of ${days.length} ${days.length === 1 ? 'day' : 'days'}` : 'dry all the way',
    [`coldest night ${tempText(cold)}`, `warmest afternoon ${tempText(hot)}`, slowed ? `${slowed} ${slowed === 1 ? 'day' : 'days'} slowed or lost` : ''].filter(Boolean).join(' · '),
  ]);
  for (const s of log.sailings) {
    const wait = s.sail - s.reach;
    const notes = [
      s.highM === null ? 'as soon as the ship is loaded' : `on the high water, ${metresText(s.highM)}`,
      s.heldDays > 0 ? `held ${waitText(s.heldDays, dayHours)} ${HELD[s.held ?? ''] ?? 'by the weather'}` : '',
      wait * dayHours >= 1 ? `${waitText(wait, dayHours)} after reaching the quay` : '',
      'the harbour’s own clock',
    ].filter(Boolean);
    rows.push([s.port ? `Sails from ${s.port}` : 'Puts to sea', momentText(s.sail, s.lon, dayHours), notes.join(' · ')]);
  }
  return rows;
}

/** One day of the log in a line: "Day 13 · rain, 4 to 11 °C · 24 km · rain and mud". */
export function logLine(e: JourneyLogDay): string {
  const made = e.toKm - e.fromKm;
  const way = made < 0.05 ? (e.port ? `in ${e.port}` : 'no way made') : `${distanceText(made)}${e.sea ? ' at sea' : ''}`;
  const why = e.note ? (e.note === 'harbour' || e.note === 'tide' ? `${LOG_NOTE[e.note]}${e.port && made >= 0.05 ? ` at ${e.port}` : ''}` : (LOG_NOTE[e.note] ?? e.note)) : '';
  return [`Day ${e.day + 1}`, `${(skyName(e.weather.skyId) || e.weather.sky).toLowerCase()}, ${rangeText(e.weather)}`, way, why].filter(Boolean).join(' · ');
}

/** The most days of a log the ruler lists; a longer journey is cut in the middle. */
export const LOG_LINES = 60;

/**
 * The log as lines, the first days and the last where it is too long to list
 * whole: skipped days were left out after the first `head` lines.
 */
export function logLines(log: JourneyLog, most = LOG_LINES): { lines: { text: string; sky: string }[]; skipped: number; head: number } {
  const all = log.entries.map((e) => ({ text: logLine(e), sky: skyOf(e.weather.skyId)?.color ?? '#95a2b4' }));
  if (all.length <= most) return { lines: all, skipped: 0, head: all.length };
  const head = Math.ceil(most * 0.7);
  const tail = most - head;
  return { lines: [...all.slice(0, head), ...all.slice(all.length - tail)], skipped: all.length - most, head };
}
