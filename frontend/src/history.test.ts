import { describe, expect, it } from 'vitest';
import type { HistoryData } from './api/client';
import { COUNTRY_UNCLAIMED, countryColor } from './countries';
import { eraAt, eraLayer, eraLegend, eraPalette, eraReadout, eraRows, byHouse, eraTownCount, eraTowns, lifespan, lostHolder, ordinal, reignLine, rulerRow, pastEras, presentPalette, timelineEras } from './history';
import { historyTicks, yearsAgo } from './ui/timeline';

/** Two countries today, Ostra (1) and Velm (2); a hundred years ago the Empire of Kor (3) held both. */
const HISTORY: HistoryData = {
  stepYears: 50,
  provinces: [
    { name: 'Ostra Town', lon: 10, lat: 20, country: 1, culture: 1, areaKm2: 300, people: 3000, settled: 0 },
    { name: 'Velm Town', lon: 15, lat: 22, country: 2, culture: 1, areaKm2: 100, people: 500, settled: 1 },
  ],
  polities: [
    { id: 1, name: 'Ostra', culture: 1, color: 0, country: 1, from: 2, to: 2 },
    { id: 2, name: 'Velm', culture: 1, color: 1, country: 2, from: 2, to: 2 },
    { id: 3, name: 'Empire of Kor', culture: 1, color: 2, country: 0, empire: true, from: 0, to: 1 },
  ],
  eras: [
    { yearsAgo: 100, states: [{ id: 1, polity: 3, capital: 0, labelLon: 11, labelLat: 20, areaKm2: 300, people: 3000, provinces: 1 }], events: [{ kind: 'rise', text: 'The first state rose: the Empire of Kor.', lon: 10, lat: 20, polities: [3] }] },
    { yearsAgo: 50, states: [{ id: 1, polity: 3, capital: 0, labelLon: 12, labelLat: 21, areaKm2: 400, people: 3500, provinces: 2 }], events: [{ kind: 'settle', text: 'The Empire of Kor spread to Velm Town.', lon: 15, lat: 22, polities: [3] }] },
    {
      yearsAgo: 0,
      states: [
        { id: 1, polity: 1, capital: 0, labelLon: 10, labelLat: 20, areaKm2: 300, people: 3000, provinces: 1 },
        { id: 2, polity: 2, capital: 1, labelLon: 15, labelLat: 22, areaKm2: 100, people: 500, provinces: 1 },
      ],
      events: null,
    },
  ],
};

describe('eras', () => {
  it('names the layers and counts the past', () => {
    expect(eraLayer(0)).toBe('era00');
    expect(eraLayer(12)).toBe('era12');
    expect(pastEras(HISTORY)).toBe(2);
    expect(pastEras(undefined)).toBe(0);
    expect(eraAt(HISTORY, 1)).toBe(1);
    // The last stop and anything past it is the present.
    expect(eraAt(HISTORY, 2)).toBeNull();
    expect(eraAt(HISTORY, null)).toBeNull();
    expect(eraAt(undefined, 0)).toBeNull();
  });

  it('turns an era into rows the map can name and ring', () => {
    const [row] = eraRows(HISTORY, 1);
    expect(row).toMatchObject({ id: 1, name: 'Empire of Kor', capital: 'Ostra Town', lon: 10, lat: 20, labelLon: 12, labelLat: 21, areaKm2: 400, color: 2 });
    expect(eraRows(HISTORY, 2).map((r) => r.name)).toEqual(['Ostra', 'Velm']);
  });

  it('colours states by their polity, and today by the history', () => {
    expect(eraPalette(HISTORY, 0).get(1)).toEqual(countryColor(2));
    expect(presentPalette(HISTORY).get(2)).toEqual(countryColor(1));
    expect(presentPalette(HISTORY).has(3)).toBe(false);
  });

  it('reads out a state, its seat and its years', () => {
    expect(eraReadout(HISTORY, 1, 1)).toBe('Empire of Kor · 400 km² · seat Ostra Town · until 50 years ago');
    expect(eraReadout(HISTORY, 1, COUNTRY_UNCLAIMED)).toBe('held by no state');
    expect(eraReadout(HISTORY, 1, 7)).toBeNull();
    expect(lifespan(HISTORY, 2, 2)).toBe('risen in the last 50 years');
    expect(lifespan(HISTORY, 1, 2)).toBe('since 50 years ago');
    expect(lifespan(HISTORY, 0, 2)).toBe('since the first states');
    expect(lifespan(HISTORY, 1, 1)).toBe('50 to 50 years ago');
  });

  it('keys an era', () => {
    expect(eraLegend(HISTORY, 0)).toEqual(['1 state', 'Largest: Empire of Kor, 75.0% of the land', 'Empire: Kor', "75% of today's countries' land held", 'Land where 3,000 live today']);
  });

  it('hands the timeline the past eras, a note per stop and the events', () => {
    const t = timelineEras(HISTORY);
    expect(t.years).toEqual([100, 50]);
    expect(t.notes).toEqual(['1 state', '1 state', '2 states']);
    expect(t.events.map((e) => e.length)).toEqual([1, 1, 0]);
    expect(t.events[1][0]).toEqual({ kind: 'settle', text: 'The Empire of Kor spread to Velm Town.', lon: 15, lat: 22 });
    expect(timelineEras(undefined).years).toEqual([]);
  });
});

describe('history timeline', () => {
  it('says how long ago', () => {
    expect(yearsAgo(0)).toBe('Now');
    expect(yearsAgo(1250)).toBe('1,250 years ago');
  });

  it('places round years between the first era and now', () => {
    const ticks = historyTicks([2000, 1950, 1900]);
    expect(ticks[0]).toEqual({ label: '2,000 years ago', at: 0, end: 'start' });
    expect(ticks[ticks.length - 1]).toEqual({ label: 'Now', at: 1, end: 'end' });
    expect(ticks.slice(1, -1).map((t) => [t.label, t.at])).toEqual([
      ['1,500', 0.25],
      ['1,000', 0.5],
      ['500', 0.75],
    ]);
    expect(historyTicks([])).toEqual([]);
  });
});

describe('the towns of an era', () => {
  /** The same history from a server that counts the towns: Velm Town is founded in the second era, and Old Kor stood in the first two. */
  const PEOPLED: HistoryData = {
    ...HISTORY,
    provinces: HISTORY.provinces.map((p, k) => ({ ...p, founded: k })),
    eras: HISTORY.eras.map((e, k) => ({ ...e, towns: [[400, 0], [900, 60], [1200, 150]][k], people: [1500, 2600, 3500][k] })),
    lost: [{ name: 'Old Kor', lon: 11, lat: 21, province: 0, from: 0, to: 1, peak: 300, cause: 'war' }],
  };

  it('lists the towns that stood, without the seats, at their size then', () => {
    expect(eraTowns(PEOPLED, 0)).toEqual([{ name: 'Old Kor', lon: 11, lat: 21, country: 0, population: 300 }]);
    expect(eraTowns(PEOPLED, 1).map((t) => [t.name, t.population])).toEqual([
      ['Velm Town', 60],
      ['Old Kor', 300],
    ]);
    // Today both towns seat a country, and the lost town is gone.
    expect(eraTowns(PEOPLED, 2)).toEqual([]);
    expect(eraTownCount(PEOPLED, 0)).toBe(2);
    expect(eraTownCount(PEOPLED, 1)).toBe(3);
  });

  it('ties a lost town to whoever held it: its province, or the march an outpost stood in', () => {
    const [kor] = PEOPLED.lost!;
    const owners = PEOPLED.eras.map((e) => e.owner?.[0] ?? 0);
    expect([0, 1, 2].map((e) => lostHolder(PEOPLED, e, kor))).toEqual(owners);
    // An outpost in the wild: the province it is told with is held by one state, the march by another.
    const outpost = { name: 'Fesur', lon: 30, lat: 40, province: 0, from: 1, to: 1, peak: 200, cause: 'march', of: 7 };
    const wild: HistoryData = {
      ...PEOPLED,
      marches: [{ name: 'Fesur', lon: 30, lat: 40, culture: 1, areaKm2: 5000, from: 1, to: 1 }],
      eras: PEOPLED.eras.map((e, k) => ({ ...e, marches: [k === 1 ? 7 : 0] })),
    };
    expect([0, 1, 2].map((e) => lostHolder(wild, e, outpost))).toEqual([0, 7, 0]);
    // A server that lists no marches: the province's holder stands in.
    expect(lostHolder(PEOPLED, 1, outpost)).toBe(owners[1]);
    expect(lostHolder(PEOPLED, 9, outpost)).toBe(0);
  });

  it('gives a seat its size then, and counts the people of the time', () => {
    expect(eraRows(PEOPLED, 0)[0].capitalPopulation).toBe(400);
    expect(eraLegend(PEOPLED, 0).at(-1)).toBe('1,500 people in 2 towns and the land around');
  });

  it('has no towns of the past from a server that does not tell them', () => {
    expect(eraTowns(HISTORY, 1)).toEqual([]);
    expect(eraTownCount(HISTORY, 1)).toBeNull();
    expect(eraRows(HISTORY, 1)[0].capitalPopulation).toBe(0);
  });
});

describe('rulers', () => {
  const RULED: HistoryData = {
    ...HISTORY,
    polities: HISTORY.polities.map((p, k) => (k === 0 ? { ...p, ruler: 'Queen Ysa III', house: 'House of Ostra Town', reigns: 23 } : k === 1 ? { ...p, ruler: 'Consul Arn Velk', reigns: 1 } : p)),
    eras: HISTORY.eras.map((e, k) => (k === 1 ? { ...e, states: e.states.map((s) => ({ ...s, ruler: 'Emperor Kor II' })) } : e)),
  };

  it('names who rules a country today', () => {
    expect(rulerRow(RULED, 1)).toEqual(['Queen Ysa III', 'House of Ostra Town · the 23rd ruler']);
    expect(rulerRow(RULED, 2)).toEqual(['Consul Arn Velk', 'Chosen, not born to it · the first ruler']);
    expect(rulerRow(HISTORY, 1)).toBeNull();
    expect(rulerRow(undefined, 1)).toBeNull();
    expect([1, 2, 3, 4, 11, 12, 13, 21, 102, 111, 1203].map(ordinal)).toEqual(['1st', '2nd', '3rd', '4th', '11th', '12th', '13th', '21st', '102nd', '111th', '1,203rd']);
  });

  it('reads out who ruled a state of the past', () => {
    expect(eraReadout(RULED, 1, 1)).toBe('Empire of Kor · 400 km² · seat Ostra Town · Emperor Kor II · until 50 years ago');
  });

  it('writes a reign list house by house', () => {
    const reigns = [
      { name: 'Arn I', title: 'King', epithet: 'the Founder', house: 'House of Arn', fromYearsAgo: 1220, toYearsAgo: 1198, deeds: ['founded Ostra'] },
      { name: 'Ysa I', title: 'Queen', house: 'House of Arn', fromYearsAgo: 1198, toYearsAgo: 1190 },
      { name: 'Bel', title: 'King', house: 'House of Velm', fromYearsAgo: 1190, toYearsAgo: 0 },
    ];
    expect(reigns.map(reignLine)).toEqual(['King Arn I the Founder · 1,220 to 1,198 years ago · founded Ostra', 'Queen Ysa I · 1,198 to 1,190 years ago', 'King Bel · since 1,190 years ago']);
    expect(byHouse(reigns).map((g) => [g.house, g.reigns.length])).toEqual([
      ['House of Arn', 2],
      ['House of Velm', 1],
    ]);
  });
});
