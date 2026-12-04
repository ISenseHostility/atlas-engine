import { describe, expect, it } from 'vitest';
import type { JourneyProfile } from './api/client';
import { daysText, monthWords, northSeason, profileSVG, seasonRows, seasonSVG } from './journey';

const months = (days: number[], notes: Record<number, string> = {}, closed: number[] = []) => days.map((d, i) => ({ days: d, ...(notes[i] ? { note: notes[i] } : {}), ...(closed.includes(i) ? { closed: true } : {}) }));

const journey: JourneyProfile = {
  found: true,
  km: 900,
  roadKm: 600,
  seaKm: 300,
  samples: [
    { km: 0, h: 120, biome: 4, lon: 0, lat: 0 },
    { km: 300, h: 1400, biome: 6, lon: 3, lat: 0 },
    { km: 600, h: 0, biome: 0, sea: true, lon: 6, lat: 0 },
    { km: 900, h: 0, biome: 0, sea: true, lon: 9, lat: 0 },
  ],
  marks: [
    { km: 0, kind: 'town', name: 'Velm', h: 120 },
    { km: 150, kind: 'river', name: 'Anduin', h: 300 },
    { km: 300, kind: 'top', name: 'High <Pass>', h: 1400 },
    { km: 900, kind: 'town', name: 'Thi', h: 0 },
  ],
  climbM: 1280,
  dropM: 1400,
  highestM: 1400,
  fairDays: 26.2,
  months: months([27, 27, 27, 27, 27, 28, 30, 34, 41, 52, 49, 33], { 8: 'snow', 9: 'snow', 10: 'snow' }, [9]),
  best: 0,
  worst: 9,
};

describe('a journey', () => {
  it('counts days in words', () => {
    expect([0.4, 1.2, 12.5, 1260].map(daysText)).toEqual(['half a day', '1 day', '13 days', '1,260 days']);
    expect([0, 2, 3, 8, 11].map(northSeason)).toEqual(['spring', 'spring', 'summer', 'autumn', 'winter']);
    expect(monthWords(9)).toBe('month 10, the north’s winter');
  });
  it('says when to go and when not to', () => {
    expect(seasonRows(journey)).toEqual([
      ['The way', '1,280 m of climbing · highest at 1,400 m · crosses the Anduin', ''],
      ['Best time', '27 days', 'month 1, the north’s spring'],
      ['Worst time', '52 days', 'month 10, the north’s winter · snow on the road · part of the way is all but shut'],
    ]);
  });
  it('says so when the season makes no difference', () => {
    const even = { ...journey, months: months(Array(12).fill(27)), worst: 0, climbM: 0, highestM: 100, marks: [] };
    expect(seasonRows(even)).toEqual([['Any time of year', '27 days', 'the season makes little difference']]);
    const stormy = { ...even, months: months(Array(12).fill(30), Object.fromEntries(Array.from({ length: 12 }, (_, i) => [i, 'storms']))) };
    expect(seasonRows(stormy)[0][2]).toBe('storms at sea all year');
  });
  it('falls back to fair weather where the climate has no months', () => {
    const bare = { ...journey, months: null, marks: [{ km: 5, kind: 'river', name: '', h: 3 }], climbM: 0, highestM: 0 };
    expect(seasonRows(bare)).toEqual([
      ['The way', '1 river crossing', ''],
      ['In fair weather', '26 days', 'the hills counted in'],
    ]);
    expect(seasonSVG(bare)).toBe('');
  });
  it('draws the heights and the months', () => {
    const svg = profileSVG(journey);
    expect(svg.startsWith('<svg')).toBe(true);
    expect(svg).toContain('High &lt;Pass&gt; · 1,400 m');
    expect(svg).toContain('<title>By sea</title>');
    expect(svg).toContain('The Anduin');
    expect(svg).toContain('1,500 m');
    const bars = seasonSVG(journey);
    expect(bars.match(/<rect/g)).toHaveLength(12);
    expect(bars).toContain('Month 10: 52 days · snow on the road, all but shut');
  });
});
