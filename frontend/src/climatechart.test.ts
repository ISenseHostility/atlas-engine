import { describe, expect, it } from 'vitest';
import { chartCaption, chartScale, chartSpot, climateChartSVG, dayRange, swingText, tempAtHour, type ClimateChart } from './climatechart';

const temperate: ClimateChart = {
  lon: 10,
  lat: 50,
  temp: [8, 12, 15, 18, 19, 17, 14, 10, 6, 3, 2, 4],
  rain: [60, 70, 80, 75, 65, 70, 80, 90, 95, 85, 70, 60],
  tempMean: 10.7,
  rainYear: 900,
  code: 'Cfb',
  zone: 'Temperate oceanic',
};

describe('climate charts', () => {
  it('rounds the axes out to whole steps, never narrower than -10 to 30 °C and 100 mm', () => {
    expect(chartScale(temperate)).toEqual({ tMin: -10, tMax: 30, rMax: 100 });
    expect(chartScale({ temp: [-34, -20, 5, 41, 0, 0, 0, 0, 0, 0, 0, 0], rain: [0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 420] })).toEqual({ tMin: -40, tMax: 50, rMax: 450 });
  });

  it('says the mean, the rain and the class in one line', () => {
    expect(chartCaption(temperate)).toBe('10.7 °C · 900 mm a year · Cfb');
    expect(chartCaption({ ...temperate, code: undefined, sea: true, tempMean: -2.25, rainYear: 1234.4 })).toBe('−2.3 °C · 1,234 mm a year · open sea');
  });

  it('draws twelve bars and a line through twelve points', () => {
    const svg = climateChartSVG(temperate);
    expect(svg.startsWith('<svg')).toBe(true);
    expect(svg.match(/<title>Month/g)?.length).toBe(12);
    const line = /<polyline points="([^"]+)"/.exec(svg);
    expect(line?.[1].split(' ').length).toBe(12);
    // The warmest month stands highest: the smallest y.
    const ys = line![1].split(' ').map((p) => Number(p.split(',')[1]));
    expect(ys.indexOf(Math.min(...ys))).toBe(4);
    // A dashed freezing line, as the axis runs below 0 °C.
    expect(svg).toContain('stroke-dasharray');
  });

  it('escapes the title', () => {
    expect(climateChartSVG(temperate, 188, 92, 'Fort <Rock> & "Bay"')).toContain('aria-label="Fort &lt;Rock&gt; &amp; &quot;Bay&quot;"');
  });

  it('draws the band from the cold nights to the warm afternoons', () => {
    const swing = [10, 11, 12, 13, 14, 13, 12, 10, 9, 8, 8, 9];
    const svg = climateChartSVG({ ...temperate, swing, swingMean: 10.8 });
    const band = /<polygon class="chart-swing" points="([^"]+)"/.exec(svg);
    expect(band?.[1].split(' ').length).toBe(24);
    // The first point is month 1's afternoon, the last its night: the same x, the night lower on the page.
    const points = band![1].split(' ').map((q) => q.split(',').map(Number));
    expect(points[0][0]).toBe(points[23][0]);
    expect(points[23][1]).toBeGreaterThan(points[0][1]);
    expect(svg).toContain('Month 5: 65 mm, 19.0 °C, 26 °C by day and 12 °C at night');
    expect(climateChartSVG(temperate)).not.toContain('chart-swing');
    // The axis makes room for the afternoons and the nights.
    expect(chartScale({ temp: [28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28], rain: temperate.rain, swing: new Array(12).fill(16) })).toEqual({ tMin: -10, tMax: 40, rMax: 100 });
    expect(chartCaption({ ...temperate, swingMean: 10.8 })).toBe('10.7 °C · 900 mm a year · Cfb · days swing 11 °C');
    expect(chartCaption({ ...temperate, code: undefined, sea: true, swingMean: 1 })).toBe('10.7 °C · 900 mm a year · open sea');
  });

  it('says how warm the afternoon and how cold the night', () => {
    expect(dayRange(20, 12)).toEqual({ high: 26, low: 14 });
    expect(dayRange(20, -3)).toEqual({ high: 20, low: 20 });
    expect(swingText(20.4, 13.2)).toBe('27 °C by day, 14 °C at night');
    expect(swingText(-3, 8)).toBe('1 °C by day, −7 °C at night');
    // By the clock: warmest in mid-afternoon, coldest in the small hours, the mean between them.
    expect(tempAtHour(20, 12, 0.625)).toBeCloseTo(26);
    expect(tempAtHour(20, 12, 0.125)).toBeCloseTo(14);
    expect(tempAtHour(20, 12, 0.375)).toBeCloseTo(20);
    expect(swingText(20, 12, 0.625)).toBe('26 °C by day, 14 °C at night · 26 °C now');
  });

  it('reads one chart per tenth of a degree', () => {
    expect(chartSpot(10.04, -3.26)).toBe('10.0,-3.3');
    expect(chartSpot(10.04, -3.26)).toBe(chartSpot(10.01, -3.29));
  });
});
