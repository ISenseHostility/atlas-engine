import { describe, expect, it } from 'vitest';
import type { Calendar, JourneyProfile } from './api/client';
import { borderText, daysText, monthOfDay, monthWords, northSeason, nowRows, profileSVG, sailingPlans, seasonRows, seasonSVG, uneasyBorders } from './journey';
import { tideHeight } from './moons';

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

describe('a journey on the clock', () => {
  const calendar: Calendar = { dayHours: 24, yearHours: 8640, yearDays: 360, moons: [{ days: 29.5, hours: 708, size: 1, tide: 1 }], months: 12, monthDays: 29.5, oddDays: 6, tide: 1.46 };
  const air = (p: JourneyProfile): JourneyProfile => ({
    ...p,
    nights: true,
    months: p.months!.map((m, i) => ({ ...m, dayC: 20 - i, nightC: 8 - i, hotC: 27 - i, coldC: -2 - i })),
  });
  const abroad: JourneyProfile = {
    ...air(journey),
    home: 1,
    marks: [...journey.marks.slice(0, 3), { km: 420, kind: 'border', name: 'Venis', h: 600 }, journey.marks[3]],
    borders: [
      { km: 420, from: 1, to: 2, fromName: 'Orsa', toName: 'Venis', lon: 4, lat: 0, relation: 'rival', disputed: true },
      { km: 880, from: 2, to: 3, fromName: 'Venis', toName: 'Thiland', lon: 9, lat: 0, sea: true, relation: 'friend' },
    ],
    sailings: [{ km: 600, site: 4, port: 'Hesan', lon: 6, lat: 0, rangeM: 3.2, seaKm: 300, fairDays: 20, days: Array.from({ length: 12 }, (_, i) => 20.5 + i) }],
  };
  const now = { calendar, time: 3.25, month: 2, dayHours: 24 };

  it('finds the month a day of the clock falls in', () => {
    expect([0, 29, 30, 359, 360, 395].map((d) => monthOfDay(calendar, d))).toEqual([0, 0, 1, 11, 0, 1]);
    expect(monthOfDay(undefined, 45)).toBe(1);
  });
  it('sails on the first high water after the quay is reached', () => {
    const [plan] = sailingPlans(abroad, now);
    expect(plan.port).toBe('Hesan');
    expect(plan.reach).toBeCloseTo(3.25 + 22.5, 6);
    // Never before the traveller is there, and never a whole tide later.
    expect(plan.sail).toBeGreaterThan(plan.reach);
    expect(plan.sail - plan.reach).toBeLessThan(0.56);
    // It is a high water: the water stands lower a little before and a little after.
    const port = { site: 4, lon: 6, rangeM: 3.2 };
    const at = (t: number) => tideHeight(calendar, port, t);
    expect(at(plan.sail)).toBeGreaterThan(at(plan.sail - 0.02));
    expect(at(plan.sail)).toBeGreaterThan(at(plan.sail + 0.02));
    expect(plan.highM).toBeCloseTo(at(plan.sail), 1);
    // The harbour's own clock runs ahead of longitude 0 by its longitude.
    expect(plan.day + plan.local).toBeCloseTo(plan.sail + 6 / 360, 6);
    // Where the water hardly moves, and under a sky that is not known, no ship waits.
    const still = { ...abroad, sailings: [{ ...abroad.sailings![0], rangeM: 0.05 }] };
    expect(sailingPlans(still, now)[0]).toMatchObject({ highM: null, sail: 25.75 });
    expect(sailingPlans(abroad, { ...now, calendar: undefined })[0].highM).toBeNull();
    // A wait at the first harbour makes the traveller later at the second.
    const twice = { ...abroad, sailings: [abroad.sailings![0], { ...abroad.sailings![0], km: 800, port: 'Thi', fairDays: 24, days: undefined }] };
    const [first, second] = sailingPlans(twice, now);
    expect(second.reach).toBeCloseTo(now.time + 24 + (first.sail - first.reach), 6);
  });
  it('tells the journey begun now', () => {
    const rows = nowRows(abroad, now, (id) => ['', 'Orsa', 'Venis', 'Thiland'][id] ?? '');
    expect(rows.map((r) => r[0])).toEqual(['Setting out now', 'On the way', 'Sails from Hesan', 'Borders']);
    expect(rows[0][1]).toMatch(/^2[78] days$/);
    expect(rows[0][2]).toMatch(/^month 3, the north’s spring( · \d+ hours? of it waiting for the tide)?$/);
    expect(rows[1]).toEqual(['On the way', '18 °C by day, 6 °C at night', 'coldest night −4 °C · warmest afternoon 25 °C']);
    expect(rows[2][1]).toMatch(/^day \d+ at \d\d:\d\d$/);
    expect(rows[2][2]).toMatch(/^on the high water, \d\.\d m · .* after reaching the quay · the harbour’s own clock$/);
    expect(rows[3]).toEqual(['Borders', '2 crossed, 1 uneasy', 'Into Venis, a rival · the border is disputed · Lands in Thiland, on good terms']);
    // A way that keeps out of a country says so.
    expect(nowRows({ ...abroad, avoided: [2] }, now, (id) => ['', 'Orsa', 'Venis'][id] ?? '').at(-1)).toEqual(['Keeping out of', 'Venis', 'the way goes round']);
    // An older server knows of none of it.
    expect(nowRows(journey, now)).toEqual([['Setting out now', '27 days', 'month 3, the north’s spring']]);
    expect(nowRows({ ...journey, months: null }, now)).toEqual([]);
  });
  it('offers a way round an uneasy neighbour, but not round the journey’s end', () => {
    expect(uneasyBorders(abroad).map((b) => b.toName)).toEqual(['Venis']);
    const ends = { ...abroad, borders: [abroad.borders![0]] };
    expect(uneasyBorders(ends)).toEqual([]);
    expect(uneasyBorders(journey)).toEqual([]);
    expect(borderText({ km: 1, from: 0, to: 5, toName: 'Efled', lon: 0, lat: 0 })).toBe('Into Efled');
  });
  it('marks the borders on the heights and the nights on the months', () => {
    const svg = profileSVG(abroad);
    expect(svg).toContain('data-border="rival"');
    expect(svg).toContain('Into Venis, a rival · the border is disputed · 420 km');
    expect(svg.match(/<circle/g)).toHaveLength(2);
    expect(seasonSVG(abroad)).toContain('Month 10: 52 days · snow on the road, all but shut · 11 °C by day, −1 °C at night');
  });
});
