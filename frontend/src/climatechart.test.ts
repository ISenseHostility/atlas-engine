import { describe, expect, it } from 'vitest';
import { chartCaption, chartScale, chartSpot, climateChartSVG, type ClimateChart } from './climatechart';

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

  it('reads one chart per tenth of a degree', () => {
    expect(chartSpot(10.04, -3.26)).toBe('10.0,-3.3');
    expect(chartSpot(10.04, -3.26)).toBe(chartSpot(10.01, -3.29));
  });
});
