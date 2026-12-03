// A climate chart: the year at one place, rain as bars and temperature as a
// line, drawn as SVG text so it can be tested and dropped into the readout,
// the country card or a page of the gazetteer alike.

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
}

/** The axes a chart is drawn on: temperature in steps of 10 °C, rain in steps of 50 mm, so two charts side by side read alike. */
export function chartScale(c: Pick<ClimateChart, 'temp' | 'rain'>): { tMin: number; tMax: number; rMax: number } {
  const lo = Math.min(...c.temp);
  const hi = Math.max(...c.temp);
  const wet = Math.max(...c.rain);
  return {
    tMin: Math.min(-10, Math.floor(lo / 10) * 10),
    tMax: Math.max(30, Math.ceil(hi / 10) * 10),
    rMax: Math.max(100, Math.ceil(wet / 50) * 50),
  };
}

/** One line under the chart: "14.2 °C · 812 mm a year · Cfb, temperate oceanic". */
export function chartCaption(c: ClimateChart): string {
  const mm = Math.round(c.rainYear).toLocaleString('en-US');
  const zone = c.code ? ` · ${c.code}` : c.sea ? ' · open sea' : '';
  const mean = `${c.tempMean < 0 ? '−' : ''}${Math.abs(c.tempMean).toFixed(1)} °C`;
  return `${mean} · ${mm} mm a year${zone}`;
}

const esc = (s: string) => s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;');

/**
 * The chart as an SVG document, width × height pixels. Rain bars are blue,
 * the temperature line amber; the 0 °C line is dashed. The six months of the
 * north's summer (months 2 to 7) sit on a faint band.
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
    parts.push(`<rect x="${f(left + m * col + col * 0.18)}" y="${f(y)}" width="${f(col * 0.64)}" height="${f(top + hgt - y)}" fill="#4f9fdc"><title>Month ${m + 1}: ${Math.round(c.rain[m])} mm, ${c.temp[m].toFixed(1)} °C</title></rect>`);
  }
  if (tMin < 0 && tMax > 0) {
    parts.push(`<line x1="${left}" x2="${left + w}" y1="${f(yT(0))}" y2="${f(yT(0))}" stroke="#95a2b4" stroke-width="0.8" stroke-dasharray="2 2"/>`);
  }
  const points = c.temp.map((t, m) => `${f(left + (m + 0.5) * col)},${f(yT(t))}`).join(' ');
  parts.push(`<polyline points="${points}" fill="none" stroke="#f3a73b" stroke-width="1.8" stroke-linejoin="round" stroke-linecap="round"/>`);
  // Axes: temperature on the left, rain on the right, months under.
  const label = (x: number, y: number, text: string, anchor: string, colour: string) =>
    `<text x="${f(x)}" y="${f(y)}" font-size="8" fill="${colour}" text-anchor="${anchor}" font-family="Inter Variable, system-ui, sans-serif">${esc(text)}</text>`;
  parts.push(label(left - 3, yT(tMax) + 6, `${tMax}°`, 'end', '#f3a73b'));
  parts.push(label(left - 3, yT(tMin), `${tMin < 0 ? '−' : ''}${Math.abs(tMin)}°`, 'end', '#f3a73b'));
  parts.push(label(left + w + 3, yR(rMax) + 6, `${rMax}`, 'start', '#4f9fdc'));
  parts.push(label(left + w + 3, top + hgt, 'mm', 'start', '#4f9fdc'));
  for (const m of [0, 3, 6, 9]) parts.push(label(left + (m + 0.5) * col, height - 3, String(m + 1), 'middle', '#95a2b4'));
  parts.push(`<rect x="${left}" y="${top}" width="${f(w)}" height="${hgt}" fill="none" stroke="#263143" stroke-width="0.8"/>`);
  parts.push('</svg>');
  return parts.join('');
}

/** Where a chart is read: whole tenths of a degree, so a pointer resting on one cell asks once. */
export const chartSpot = (lonDeg: number, latDeg: number): string => `${lonDeg.toFixed(1)},${latDeg.toFixed(1)}`;
