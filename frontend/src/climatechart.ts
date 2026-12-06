// A climate chart: the year at one place, rain as bars and temperature as a
// line, drawn as SVG text so it can be tested and dropped into the readout,
// the country card or a page of the gazetteer alike.

import { rainText, rainUnit, tempSpanText, tempText } from './units';

/** The twelve months at one place, as the server reads them. */
export interface ClimateChart {
  lon: number;
  lat: number;
  /** Month 0 starts at the northern spring equinox. °C and mm. */
  temp: number[];
  rain: number[];
  tempMean: number;
  rainYear: number;
  /** The Köppen class, absent over the sea. */
  code?: string;
  zone?: string;
  height?: number;
  sea?: boolean;
  /**
   * Each month's daily swing, °C: an afternoon is about half of it warmer
   * than the month's mean, the hour before dawn half of it colder. Missing
   * on an older server.
   */
  swing?: number[];
  /** The year's mean daily swing, °C. */
  swingMean?: number;
}

/** The widest daily swing the server's layer holds, °C. */
export const SWING_MAX = 26;

/** A month's warm afternoon and its cold hour before dawn, °C: the mean and half the swing either way. */
export function dayRange(mean: number, swing: number): { high: number; low: number } {
  const half = Math.max(0, swing) / 2;
  return { high: mean + half, low: mean - half };
}

/**
 * The temperature at an hour of the day, °C. local is the time of day as a
 * share of the day, 0 at midnight: the warmest hour comes in mid-afternoon,
 * five-eighths through the day, and the coldest half a day from it.
 */
export function tempAtHour(mean: number, swing: number, local: number): number {
  return mean + (Math.max(0, swing) / 2) * Math.cos(2 * Math.PI * (local - 0.625));
}

const degrees = (v: number): string => tempText(v);

/**
 * The readout's line, short enough for its narrow column: "27 °C by day,
 * 14 °C at night", and with the hour of the clock given, as a share of the
 * day, what it comes to at that hour: "… · 25 °C now".
 */
export function swingText(mean: number, swing: number, local: number | null = null): string {
  const { high, low } = dayRange(mean, swing);
  const now = local === null ? '' : ` · ${degrees(tempAtHour(mean, swing, local))} now`;
  return `${degrees(high)} by day, ${degrees(low)} at night${now}`;
}

/** The axes a chart is drawn on: temperature in steps of 10 °C, rain in steps of 50 mm, so two charts side by side read alike. */
export function chartScale(c: Pick<ClimateChart, 'temp' | 'rain' | 'swing'>): { tMin: number; tMax: number; rMax: number } {
  // With the daily swing known, the axis holds the afternoons and the nights too.
  const half = (m: number) => (c.swing?.[m] ?? 0) / 2;
  const lo = Math.min(...c.temp.map((t, m) => t - half(m)));
  const hi = Math.max(...c.temp.map((t, m) => t + half(m)));
  const wet = Math.max(...c.rain);
  return {
    tMin: Math.min(-10, Math.floor(lo / 10) * 10),
    tMax: Math.max(30, Math.ceil(hi / 10) * 10),
    rMax: Math.max(100, Math.ceil(wet / 50) * 50),
  };
}

/** One line under the chart: "14.2 °C · 812 mm a year · Cfb, temperate oceanic". */
export function chartCaption(c: ClimateChart): string {
  const zone = c.code ? ` · ${c.code}` : c.sea ? ' · open sea' : '';
  const swing = c.swingMean !== undefined && !c.sea ? ` · days swing ${tempSpanText(c.swingMean)}` : '';
  return `${tempText(c.tempMean, 1)} · ${rainText(c.rainYear)} a year${zone}${swing}`;
}

const esc = (s: string) => s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;');

/**
 * The chart as an SVG document, width × height pixels. Rain bars are blue,
 * the temperature line amber; the 0 °C line is dashed. The six months of the
 * north's summer (months 2 to 7) sit on a faint band. Where the daily swing
 * is known, a soft amber band runs from each month's cold nights to its
 * warm afternoons.
 */
export function climateChartSVG(c: ClimateChart, width = 188, height = 92, title = ''): string {
  const { tMin, tMax, rMax } = chartScale(c);
  const left = 24;
  const right = 26;
  const top = 6;
  const bottom = 14;
  const w = width - left - right;
  const hgt = height - top - bottom;
  const col = w / 12;
  const yT = (t: number) => top + hgt * (1 - (t - tMin) / (tMax - tMin));
  const yR = (r: number) => top + hgt * (1 - Math.min(r, rMax) / rMax);
  const f = (v: number) => v.toFixed(1);
  const parts: string[] = [];
  parts.push(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ${width} ${height}" width="${width}" height="${height}" role="img" aria-label="${esc(title || `Climate chart: ${chartCaption(c)}`)}">`);
  // The north's summer half-year.
  parts.push(`<rect x="${f(left + col)}" y="${top}" width="${f(col * 6)}" height="${hgt}" fill="#ffffff" fill-opacity="0.04"/>`);
  for (let m = 0; m < 12; m++) {
    const y = yR(c.rain[m]);
    const day = c.swing ? dayRange(c.temp[m], c.swing[m]) : null;
    const swung = day ? `, ${degrees(day.high)} by day and ${degrees(day.low)} at night` : '';
    parts.push(`<rect x="${f(left + m * col + col * 0.18)}" y="${f(y)}" width="${f(col * 0.64)}" height="${f(top + hgt - y)}" fill="#4f9fdc"><title>Month ${m + 1}: ${rainText(c.rain[m])}, ${tempText(c.temp[m], 1)}${swung}</title></rect>`);
  }
  if (c.swing) {
    // From the afternoons, month by month, and back along the nights.
    const at = (m: number, t: number) => `${f(left + (m + 0.5) * col)},${f(yT(t))}`;
    const highs = c.temp.map((t, m) => at(m, dayRange(t, c.swing![m]).high));
    const lows = c.temp.map((t, m) => at(m, dayRange(t, c.swing![m]).low)).reverse();
    parts.push(`<polygon class="chart-swing" points="${[...highs, ...lows].join(' ')}" fill="#f3a73b" fill-opacity="0.22"/>`);
  }
  if (tMin < 0 && tMax > 0) {
    parts.push(`<line x1="${left}" x2="${left + w}" y1="${f(yT(0))}" y2="${f(yT(0))}" stroke="#95a2b4" stroke-width="0.8" stroke-dasharray="2 2"/>`);
  }
  const points = c.temp.map((t, m) => `${f(left + (m + 0.5) * col)},${f(yT(t))}`).join(' ');
  parts.push(`<polyline points="${points}" fill="none" stroke="#f3a73b" stroke-width="1.8" stroke-linejoin="round" stroke-linecap="round"/>`);
  // Axes: temperature on the left, rain on the right, months under.
  const label = (x: number, y: number, text: string, anchor: string, colour: string) =>
    `<text x="${f(x)}" y="${f(y)}" font-size="8" fill="${colour}" text-anchor="${anchor}" font-family="Inter Variable, system-ui, sans-serif">${esc(text)}</text>`;
  // The axes keep their round steps of °C and mm; their labels are in the units picked.
  const ends = (t: number) => tempText(t).replace(/ °[CF]$/, '°');
  parts.push(label(left - 3, yT(tMax) + 6, ends(tMax), 'end', '#f3a73b'));
  parts.push(label(left - 3, yT(tMin), ends(tMin), 'end', '#f3a73b'));
  parts.push(label(left + w + 3, yR(rMax) + 6, rainText(rMax).replace(/ (mm|in)$/, ''), 'start', '#4f9fdc'));
  parts.push(label(left + w + 3, top + hgt, rainUnit(), 'start', '#4f9fdc'));
  for (const m of [0, 3, 6, 9]) parts.push(label(left + (m + 0.5) * col, height - 3, String(m + 1), 'middle', '#95a2b4'));
  parts.push(`<rect x="${left}" y="${top}" width="${f(w)}" height="${hgt}" fill="none" stroke="#263143" stroke-width="0.8"/>`);
  parts.push('</svg>');
  return parts.join('');
}

/** Where a chart is read: whole tenths of a degree, so a pointer resting on one cell asks once. */
export const chartSpot = (lonDeg: number, latDeg: number): string => `${lonDeg.toFixed(1)},${latDeg.toFixed(1)}`;
